package handlers

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/models"
	"github.com/user/vidya-pathsala/internal/services"
	"gorm.io/gorm"
)

type MarginHandler struct {
	db *gorm.DB
}

func NewMarginHandler(db *gorm.DB) *MarginHandler {
	_ = db.AutoMigrate(&models.StudentFace{})
	return &MarginHandler{db: db}
}

// GetMyOrQueryMargin handles GET /api/attendance/margin?student_id=&target=75&end_date=YYYY-MM-DD
func (h *MarginHandler) GetMyOrQueryMargin(c *gin.Context) {
	target := parseTargetPercent(c.Query("target"))
	endDate := parseEndDate(c.Query("end_date"))

	if sidStr := c.Query("student_id"); sidStr != "" {
		sid, err := strconv.ParseUint(sidStr, 10, 64)
		if err != nil || sid == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid student_id"})
			return
		}
		h.respondMargin(c, uint(sid), target, endDate)
		return
	}

	studentID, err := h.resolveLoggedInStudentID(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "please provide a student_id to calculate margin"})
		return
	}

	h.respondMargin(c, studentID, target, endDate)
}

// GetStudentMargin handles GET /api/attendance/margin/:student_id?target=75&end_date=YYYY-MM-DD
func (h *MarginHandler) GetStudentMargin(c *gin.Context) {
	sid, err := strconv.ParseUint(c.Param("student_id"), 10, 64)
	if err != nil || sid == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid student_id"})
		return
	}
	target := parseTargetPercent(c.Query("target"))
	endDate := parseEndDate(c.Query("end_date"))
	h.respondMargin(c, uint(sid), target, endDate)
}

func (h *MarginHandler) respondMargin(c *gin.Context, studentID uint, target float64, endDate time.Time) {
	res, err := services.GetStudentAttendanceMargin(h.db, studentID, target, endDate)
	if err != nil {
		status := http.StatusInternalServerError
		if err.Error() == "student not found" {
			status = http.StatusNotFound
		}
		c.JSON(status, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, res)
}

// ListStudentsForPicker handles GET /api/attendance/margin/students
func (h *MarginHandler) ListStudentsForPicker(c *gin.Context) {
	var students []models.Student
	if err := h.db.Preload("User").Order("roll_number ASC").Find(&students).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load students"})
		return
	}

	type studentOption struct {
		ID         uint   `json:"id"`
		Name       string `json:"name"`
		RollNumber string `json:"roll_number"`
	}

	options := make([]studentOption, 0, len(students))
	for _, s := range students {
		name := ""
		if s.User != nil {
			name = s.User.Name
		}
		options = append(options, studentOption{
			ID:         s.ID,
			Name:       name,
			RollNumber: s.RollNumber,
		})
	}
	c.JSON(http.StatusOK, gin.H{"students": options})
}

type markAttendanceRequest struct {
	StudentID uint   `json:"student_id" binding:"required"`
	Date      string `json:"date" binding:"required"`   // YYYY-MM-DD
	Status    string `json:"status" binding:"required"` // present | absent | late
}

// MarkAttendance handles POST /api/attendance/mark
func (h *MarginHandler) MarkAttendance(c *gin.Context) {
	var req markAttendanceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "student_id, date (YYYY-MM-DD), and status are required"})
		return
	}

	parsedDate, err := time.Parse("2006-01-02", req.Date)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid date format, use YYYY-MM-DD"})
		return
	}

	record, err := services.MarkDailyAttendance(h.db, req.StudentID, parsedDate, req.Status, models.AttendanceSourceManual)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "attendance recorded",
		"record":  record,
	})
}

type checkpointRequest struct {
	Lat float64 `json:"lat" binding:"required"`
	Lng float64 `json:"lng" binding:"required"`
}

// VerifyCheckpoint handles POST /api/attendance/verify-checkpoint
func (h *MarginHandler) VerifyCheckpoint(c *gin.Context) {
	var req checkpointRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "lat and lng are required"})
		return
	}

	locOK, wifiOK, dist := services.VerifyLocationAndWiFi(req.Lat, req.Lng, c.ClientIP())
	c.JSON(http.StatusOK, gin.H{
		"location_ok":     locOK,
		"wifi_ok":         wifiOK,
		"distance_meters": dist,
		"client_ip":       c.ClientIP(),
		"unlocked":        locOK && wifiOK,
	})
}

type registerFaceRequest struct {
	StudentID  uint      `json:"student_id"`
	Descriptor []float64 `json:"descriptor" binding:"required"`
}

// RegisterFace handles POST /api/attendance/face/register
func (h *MarginHandler) RegisterFace(c *gin.Context) {
	var req registerFaceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "valid face descriptor is required"})
		return
	}

	studentID := req.StudentID
	if studentID == 0 {
		var err error
		studentID, err = h.resolveLoggedInStudentID(c)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "student_id is required"})
			return
		}
	}

	if err := services.RegisterStudentFace(h.db, studentID, req.Descriptor); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "face registered successfully"})
}

type faceCheckInRequest struct {
	StudentID  uint      `json:"student_id"`
	Descriptor []float64 `json:"descriptor" binding:"required"`
	Lat        float64   `json:"lat" binding:"required"`
	Lng        float64   `json:"lng" binding:"required"`
}

// FaceCheckIn handles POST /api/attendance/face/checkin
func (h *MarginHandler) FaceCheckIn(c *gin.Context) {
	var req faceCheckInRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "descriptor, lat, and lng are required"})
		return
	}

	studentID := req.StudentID
	if studentID == 0 {
		var err error
		studentID, err = h.resolveLoggedInStudentID(c)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "student_id is required"})
			return
		}
	}

	record, dist, err := services.VerifyAndCheckInFace(h.db, studentID, req.Descriptor, req.Lat, req.Lng, c.ClientIP())
	if err != nil {
		c.JSON(http.StatusForbidden, gin.H{"error": err.Error(), "face_distance": dist})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message":       "face verified and attendance marked present",
		"face_distance": dist,
		"record":        record,
	})
}

// ServeMarginPage renders GET /margin
func (h *MarginHandler) ServeMarginPage(c *gin.Context) {
	c.HTML(http.StatusOK, "margin.html", gin.H{
		"Title": "Attendance Margin Calculator - বিদ্যা পাঠশালা",
	})
}

func (h *MarginHandler) resolveLoggedInStudentID(c *gin.Context) (uint, error) {
	userIDVal, exists := c.Get("user_id")
	if !exists {
		return 0, gorm.ErrRecordNotFound
	}
	var userID uint
	switch v := userIDVal.(type) {
	case uint:
		userID = v
	case float64:
		userID = uint(v)
	case int:
		userID = uint(v)
	}
	var student models.Student
	if err := h.db.Where("user_id = ?", userID).First(&student).Error; err != nil {
		return 0, err
	}
	return student.ID, nil
}

func parseTargetPercent(raw string) float64 {
	if raw == "" {
		return 75.0
	}
	val, err := strconv.ParseFloat(raw, 64)
	if err != nil || val <= 0 || val >= 100 {
		return 75.0
	}
	return val
}

func parseEndDate(raw string) time.Time {
	if raw != "" {
		if t, err := time.Parse("2006-01-02", raw); err == nil {
			return t
		}
	}
	return time.Now().AddDate(0, 1, 0)
}