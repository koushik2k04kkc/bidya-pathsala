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
	return &MarginHandler{db: db}
}

// GetMyOrQueryMargin handles GET /api/attendance/margin?student_id=&target=75
func (h *MarginHandler) GetMyOrQueryMargin(c *gin.Context) {
	target := parseTargetPercent(c.Query("target"))

	if sidStr := c.Query("student_id"); sidStr != "" {
		sid, err := strconv.ParseUint(sidStr, 10, 64)
		if err != nil || sid == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid student_id"})
			return
		}
		h.respondMargin(c, uint(sid), target)
		return
	}

	// Fallback: logged-in student profile
	userIDVal, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "student_id query parameter is required"})
		return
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
		c.JSON(http.StatusBadRequest, gin.H{"error": "please provide a student_id to calculate margin"})
		return
	}

	h.respondMargin(c, student.ID, target)
}

// GetStudentMargin handles GET /api/attendance/margin/:student_id?target=75
func (h *MarginHandler) GetStudentMargin(c *gin.Context) {
	sid, err := strconv.ParseUint(c.Param("student_id"), 10, 64)
	if err != nil || sid == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid student_id"})
		return
	}
	target := parseTargetPercent(c.Query("target"))
	h.respondMargin(c, uint(sid), target)
}

func (h *MarginHandler) respondMargin(c *gin.Context, studentID uint, target float64) {
	res, err := services.GetStudentAttendanceMargin(h.db, studentID, target)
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

	record, err := services.MarkDailyAttendance(h.db, req.StudentID, parsedDate, req.Status)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "attendance recorded",
		"record":  record,
	})
}

// ServeMarginPage renders GET /margin
func (h *MarginHandler) ServeMarginPage(c *gin.Context) {
	c.HTML(http.StatusOK, "margin.html", gin.H{
		"Title": "Attendance Margin Calculator - Bidya Pathsala",
	})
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