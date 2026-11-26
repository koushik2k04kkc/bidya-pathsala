package handlers

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/models"
	"gorm.io/gorm"
)

type DashboardHandler struct {
	db *gorm.DB
}

func NewDashboardHandler(db *gorm.DB) *DashboardHandler {
	return &DashboardHandler{db: db}
}

func (h *DashboardHandler) GetStats(c *gin.Context) {
	var totalStudents int64
	var totalTeachers int64
	var totalClasses int64
	var dueFeesCount int64
	var todayTotal int64
	var todayPresent int64

	if h.db != nil {
		h.db.Model(&models.Student{}).Count(&totalStudents)
		h.db.Model(&models.Teacher{}).Count(&totalTeachers)
		h.db.Model(&models.Class{}).Count(&totalClasses)
		h.db.Model(&models.Fee{}).Where("status IN ?", []string{models.FeeStatusDue, models.FeeStatusPartial}).Count(&dueFeesCount)

		today := time.Now().Format("2006-01-02")
		h.db.Model(&models.Attendance{}).Where("date = ?", today).Count(&todayTotal)
		h.db.Model(&models.Attendance{}).Where("date = ? AND status IN ?", today, []string{models.AttendanceStatusPresent, models.AttendanceStatusLate}).Count(&todayPresent)
	}

	attendancePct := 0.0
	if todayTotal > 0 {
		attendancePct = (float64(todayPresent) / float64(todayTotal)) * 100
	}

	c.JSON(http.StatusOK, gin.H{
		"total_students":       totalStudents,
		"total_teachers":       totalTeachers,
		"total_classes":        totalClasses,
		"due_fees_count":       dueFeesCount,
		"today_attendance_pct": attendancePct,
	})
}

func (h *DashboardHandler) GetRecentActivity(c *gin.Context) {
	type ActivityItem struct {
		Type      string    `json:"type"`
		Message   string    `json:"message"`
		Timestamp time.Time `json:"timestamp"`
	}

	activities := make([]ActivityItem, 0)
	if h.db != nil {
		var recentStudents []models.Student
		h.db.Preload("User").Order("created_at DESC").Limit(5).Find(&recentStudents)
		for _, st := range recentStudents {
			name := st.RollNumber
			if st.User != nil {
				name = st.User.Name
			}
			activities = append(activities, ActivityItem{
				Type:      "student",
				Message:   "New student enrolled: " + name,
				Timestamp: st.CreatedAt,
			})
		}
	}

	c.JSON(http.StatusOK, gin.H{"activities": activities})
}