package handlers

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/models"
	"github.com/user/vidya-pathsala/internal/services"
)

// userBucket tracks token bucket state for a single user ID.
type userBucket struct {
	tokens     float64
	lastRefill time.Time
}

// GateRateLimiter implements a thread-safe token bucket rate limiter.
type GateRateLimiter struct {
	mu         sync.Mutex
	capacity   float64
	refillRate float64
	buckets    map[uint]*userBucket
}

// NewGateRateLimiter creates a new GateRateLimiter with the specified capacity and refill rate (tokens/sec).
func NewGateRateLimiter(rate, capacity float64) *GateRateLimiter {
	return &GateRateLimiter{
		capacity:   capacity,
		refillRate: rate,
		buckets:    make(map[uint]*userBucket),
	}
}

// Allow reports whether a request for the given userID should be allowed under the rate limit.
func (rl *GateRateLimiter) Allow(userID uint) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	now := time.Now()
	b, exists := rl.buckets[userID]
	if !exists {
		rl.buckets[userID] = &userBucket{
			tokens:     rl.capacity - 1.0,
			lastRefill: now,
		}
		return true
	}

	elapsed := now.Sub(b.lastRefill).Seconds()
	b.tokens += elapsed * rl.refillRate
	if b.tokens > rl.capacity {
		b.tokens = rl.capacity
	}
	b.lastRefill = now

	if b.tokens >= 1.0 {
		b.tokens -= 1.0
		return true
	}
	return false
}

// ScanRequest binds incoming JSON body for gate check-ins.
type ScanRequest struct {
	Token string `json:"token"`
}

// GateHandler manages HTTP handlers for Smart Gate Check-In and ID Cards.
type GateHandler struct {
	svc         *services.GateService
	rateLimiter *GateRateLimiter
}

// NewGateHandler creates a new GateHandler.
func NewGateHandler(svc *services.GateService) *GateHandler {
	return &GateHandler{
		svc:         svc,
		rateLimiter: NewGateRateLimiter(20.0, 20.0), // max 20 req/s
	}
}

// SetRateLimiter allows overriding the rate limiter instance (e.g. for testing).
func (h *GateHandler) SetRateLimiter(rl *GateRateLimiter) {
	h.rateLimiter = rl
}

// parseGateStudentID extracts student ID from route param or query.
func parseGateStudentID(c *gin.Context) uint {
	idStr := c.Param("student_id")
	if idStr == "" {
		idStr = c.Query("student_id")
	}
	if idStr != "" {
		if id, err := strconv.ParseUint(idStr, 10, 32); err == nil {
			return uint(id)
		}
	}
	return 0
}

// ScanAttendance handles POST /api/attendance/scan.
// Accessible to gate_staff and admin.
func (h *GateHandler) ScanAttendance(c *gin.Context) {
	userIDVal, exists := c.Get("user_id")
	userID, _ := userIDVal.(uint)
	if !exists || userID == 0 {
		userID = 1 // fallback for unkeyed callers
	}

	// 1. Rate limiter check (max 20 req/s per user)
	if h.rateLimiter != nil && !h.rateLimiter.Allow(userID) {
		c.JSON(http.StatusTooManyRequests, gin.H{"error": "rate limit exceeded"})
		return
	}

	// 2. Validate request body size (limit to 4KB)
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
	var req ScanRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body", "result": "invalid_request"})
		return
	}

	token := strings.TrimSpace(req.Token)
	if token == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "token is required", "result": "invalid_request"})
		return
	}

	// 3. Process check-in via service
	resp, err := h.svc.CheckIn(token, userID, time.Now(), c.Request.UserAgent())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error(), "result": "internal_error"})
		return
	}

	// 4. Map result status
	switch resp.Result {
	case models.ScanResultGateClosed:
		c.JSON(http.StatusConflict, gin.H{"error": resp.Message, "result": resp.Result})
		return
	case models.ScanResultInvalidToken, models.ScanResultRevokedCard, models.ScanResultInactiveStudent:
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": resp.Message, "result": resp.Result})
		return
	case models.ScanResultStudentNotFound:
		c.JSON(http.StatusNotFound, gin.H{"error": resp.Message, "result": resp.Result})
		return
	}

	// Success response (checked_in, updated_from_absent, already_checked_in)
	var checkInTimeStr *string
	if resp.CheckInTime != nil {
		formatted := resp.CheckInTime.Format(time.RFC3339)
		checkInTimeStr = &formatted
	}

	var studentData gin.H
	if resp.Student != nil {
		studentData = gin.H{
			"id":         resp.Student.ID,
			"name":       resp.Student.Name,
			"roll":       resp.Student.Roll,
			"class":      resp.Student.ClassName,
			"class_name": resp.Student.ClassName,
			"section":    resp.Student.Section,
			"photo":      resp.Student.Photo,
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"result":        resp.Result,
		"status":        resp.Status,
		"check_in_time": checkInTimeStr,
		"message":       resp.Message,
		"student":       studentData,
	})
}

// GetTodaySummary handles GET /api/gate/today.
// Accessible to gate_staff and admin.
func (h *GateHandler) GetTodaySummary(c *gin.Context) {
	var classID, sectionID uint
	if cID := c.Query("class_id"); cID != "" {
		if id, err := strconv.ParseUint(cID, 10, 32); err == nil {
			classID = uint(id)
		}
	}
	if sID := c.Query("section_id"); sID != "" {
		if id, err := strconv.ParseUint(sID, 10, 32); err == nil {
			sectionID = uint(id)
		}
	}

	summary, err := h.svc.TodaySummary(classID, sectionID, time.Now())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"date":           summary.Date,
		"total_enrolled": summary.Total,
		"checked_in":     summary.Present + summary.Late,
		"late":           summary.Late,
		"not_arrived":    summary.NotArrived,
		"on_time":        summary.Present,
		"students":       summary.List,
		"total":          summary.Total,
		"present":        summary.Present,
		"list":           summary.List,
	})
}

// GetStudentQR handles GET /api/gate/qr/:student_id.
// Admin can access any student's QR; student can only access their own; gate_staff & teacher receive 403.
func (h *GateHandler) GetStudentQR(c *gin.Context) {
	roleVal, _ := c.Get("role")
	role, _ := roleVal.(string)
	userIDVal, _ := c.Get("user_id")
	userID, _ := userIDVal.(uint)

	studentID := parseGateStudentID(c)
	var student *models.Student
	var err error

	if studentID == 0 && (c.Param("student_id") == "me" || role == models.RoleStudent) {
		student, err = h.svc.GetStudentByUserID(userID)
	} else if studentID > 0 {
		student, err = h.svc.GetStudent(studentID)
	}

	if err != nil || student == nil {
		if studentID == 0 && c.Param("student_id") != "me" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "student_id is required"})
			return
		}
		c.JSON(http.StatusNotFound, gin.H{"error": "student not found"})
		return
	}

	if role == models.RoleAdmin {
		// allowed
	} else if role == models.RoleStudent {
		if student.UserID != userID {
			c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: cannot view other students' QR"})
			return
		}
	} else {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: insufficient permissions"})
		return
	}

	token, err := h.svc.GetStudentToken(student.ID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to generate student QR token"})
		return
	}

	sqr, err := h.svc.GetOrCreateStudentQR(student.ID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to retrieve QR version"})
		return
	}

	if c.Query("format") == "png" {
		pngBytes, err := services.GenerateQRPNG(token)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to render QR image"})
			return
		}
		c.Data(http.StatusOK, "image/png", pngBytes)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"student_id": student.ID,
		"token":      token,
		"version":    sqr.Version,
		"image_url":  fmt.Sprintf("/api/gate/qr/%d?format=png", student.ID),
	})
}

// GetSingleCardPDF handles GET /api/gate/card/:student_id.
// Admin can access any card; student can only access their own; others receive 403.
func (h *GateHandler) GetSingleCardPDF(c *gin.Context) {
	roleVal, _ := c.Get("role")
	role, _ := roleVal.(string)
	userIDVal, _ := c.Get("user_id")
	userID, _ := userIDVal.(uint)

	studentID := parseGateStudentID(c)
	var student *models.Student
	var err error

	if studentID == 0 && (c.Param("student_id") == "me" || role == models.RoleStudent) {
		student, err = h.svc.GetStudentByUserID(userID)
	} else if studentID > 0 {
		student, err = h.svc.GetStudent(studentID)
	}

	if err != nil || student == nil {
		if studentID == 0 && c.Param("student_id") != "me" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "student_id is required"})
			return
		}
		c.JSON(http.StatusNotFound, gin.H{"error": "student not found"})
		return
	}

	if role == models.RoleAdmin {
		// allowed
	} else if role == models.RoleStudent {
		if student.UserID != userID {
			c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: cannot download other students' card"})
			return
		}
	} else {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: insufficient permissions"})
		return
	}

	token, err := h.svc.GetStudentToken(student.ID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to generate card QR token"})
		return
	}

	pdfBytes, err := services.GenerateSingleCardPDF(student, token, h.svc.GetConfig())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to render student card PDF"})
		return
	}

	roll := student.RollNumber
	if roll == "" {
		roll = fmt.Sprintf("%d", student.ID)
	}
	c.Header("Content-Type", "application/pdf")
	c.Header("Content-Disposition", fmt.Sprintf("inline; filename=\"card-%s.pdf\"", roll))
	c.Data(http.StatusOK, "application/pdf", pdfBytes)
}

// GetBatchCardsPDF handles GET /api/gate/cards.
// Admin only.
func (h *GateHandler) GetBatchCardsPDF(c *gin.Context) {
	cID := c.Query("class_id")
	if cID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "class_id is required"})
		return
	}
	classID64, err := strconv.ParseUint(cID, 10, 32)
	if err != nil || classID64 == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid class_id"})
		return
	}
	classID := uint(classID64)

	var sectionID uint
	if sID := c.Query("section_id"); sID != "" {
		if id, err := strconv.ParseUint(sID, 10, 32); err == nil {
			sectionID = uint(id)
		}
	}

	students, err := h.svc.ListStudentsForCards(classID, sectionID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if len(students) == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "no students found for the selected class/section"})
		return
	}

	tokens := make([]string, len(students))
	for i, st := range students {
		tok, tokErr := h.svc.GetStudentToken(st.ID)
		if tokErr != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to generate student token"})
			return
		}
		tokens[i] = tok
	}

	pdfBytes, err := services.GenerateBatchCardsPDF(students, tokens, h.svc.GetConfig())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to render batch cards PDF"})
		return
	}

	c.Header("Content-Type", "application/pdf")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=\"cards-class-%d.pdf\"", classID))
	c.Data(http.StatusOK, "application/pdf", pdfBytes)
}

// RegenerateQR handles POST /api/gate/qr/:student_id/regenerate.
// Admin only.
func (h *GateHandler) RegenerateQR(c *gin.Context) {
	studentID := parseGateStudentID(c)
	if studentID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "student_id is required"})
		return
	}

	userIDVal, _ := c.Get("user_id")
	userID, _ := userIDVal.(uint)

	sqr, token, err := h.svc.RegenerateQR(studentID, userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"student_id": studentID,
		"version":    sqr.Version,
		"token":      token,
		"message":    "QR code regenerated successfully",
	})
}

// GetLookups handles GET /api/gate/lookups.
// Admin only.
func (h *GateHandler) GetLookups(c *gin.Context) {
	lookups, err := h.svc.GetLookups()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, lookups)
}

// GetPhoto handles GET /api/gate/photo/:student_id.
// Serves the student's photo while enforcing path traversal security.
// Accessible to gate_staff, admin, and the student themselves.
func (h *GateHandler) GetPhoto(c *gin.Context) {
	roleVal, _ := c.Get("role")
	role, _ := roleVal.(string)
	userIDVal, _ := c.Get("user_id")
	userID, _ := userIDVal.(uint)

	studentID := parseGateStudentID(c)
	var student *models.Student
	var err error

	if studentID == 0 && (c.Param("student_id") == "me" || role == models.RoleStudent) {
		student, err = h.svc.GetStudentByUserID(userID)
	} else if studentID > 0 {
		student, err = h.svc.GetStudent(studentID)
	}

	if err != nil || student == nil {
		if studentID == 0 && c.Param("student_id") != "me" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "student_id is required"})
			return
		}
		c.JSON(http.StatusNotFound, gin.H{"error": "student not found"})
		return
	}

	switch role {
	case models.RoleAdmin, models.RoleGateStaff:
		// allowed
	case models.RoleStudent:
		if student.UserID != userID {
			c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: cannot view other students' photo"})
			return
		}
	default:
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: insufficient permissions"})
		return
	}

	photoPath := strings.TrimSpace(student.Photo)
	if photoPath == "" {
		c.JSON(http.StatusNotFound, gin.H{"error": "student photo not available"})
		return
	}

	cleanPath := filepath.Clean(photoPath)
	if strings.Contains(cleanPath, "..") {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid photo path"})
		return
	}

	info, err := os.Stat(cleanPath)
	if err != nil || info.IsDir() {
		c.JSON(http.StatusNotFound, gin.H{"error": "photo file not found"})
		return
	}

	c.File(cleanPath)
}

// ServeGatePage serves GET /gate (the Gate Staff QR Scanner page).
func (h *GateHandler) ServeGatePage(c *gin.Context) {
	c.HTML(http.StatusOK, "gate.html", gin.H{
		"title": "Smart Gate Check-In - Bidya Pathsala",
	})
}

// ServeGateCardsPage serves GET /gate/cards (the ID Cards generation & download page).
func (h *GateHandler) ServeGateCardsPage(c *gin.Context) {
	c.HTML(http.StatusOK, "gate_cards.html", gin.H{
		"title": "Student ID Cards & QR - Bidya Pathsala",
	})
}
