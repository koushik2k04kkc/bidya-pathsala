package routes

import (
	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/handlers"
	"github.com/user/vidya-pathsala/internal/middleware"
	"github.com/user/vidya-pathsala/internal/models"
	"gorm.io/gorm"
)

// RegisterMarginRoutes registers Attendance Margin Calculator & 3-Layer Smart Check-in endpoints.
func RegisterMarginRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	handler := handlers.NewMarginHandler(db)

	staffOnly := rg.Group("", middleware.RequireRole(models.RoleAdmin, models.RoleTeacher))
	staffOnly.GET("/attendance/margin/students", handler.ListStudentsForPicker)
	staffOnly.POST("/attendance/mark", handler.MarkAttendance)

	rg.GET("/attendance/margin", handler.GetMyOrQueryMargin)
	rg.GET("/attendance/margin/:student_id", handler.GetStudentMargin)
	rg.POST("/attendance/verify-checkpoint", handler.VerifyCheckpoint)
	rg.POST("/attendance/face/register", handler.RegisterFace)
	rg.POST("/attendance/face/checkin", handler.FaceCheckIn)

	engine := getEngine(rg)
	if engine != nil {
		engine.GET("/margin", handler.ServeMarginPage)
	}
}