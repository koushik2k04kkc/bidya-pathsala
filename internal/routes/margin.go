package routes

import (
	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/handlers"
	"github.com/user/vidya-pathsala/internal/middleware"
	"github.com/user/vidya-pathsala/internal/models"
	"gorm.io/gorm"
)

// RegisterMarginRoutes registers Attendance Margin Calculator (Safe Bunk Tracker) endpoints.
//
// Endpoints:
// GET  /api/attendance/margin              - Margin for logged-in student or ?student_id=
// GET  /api/attendance/margin/students     - Student list for picker dropdown (admin/teacher)
// GET  /api/attendance/margin/:student_id  - Margin projection for a specific student
// POST /api/attendance/mark                - Record or update daily attendance (admin/teacher)
// GET  /margin                             - Attendance Margin Calculator web UI
func RegisterMarginRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	handler := handlers.NewMarginHandler(db)

	staffOnly := rg.Group("", middleware.RequireRole(models.RoleAdmin, models.RoleTeacher))
	staffOnly.GET("/attendance/margin/students", handler.ListStudentsForPicker)
	staffOnly.POST("/attendance/mark", handler.MarkAttendance)

	rg.GET("/attendance/margin", handler.GetMyOrQueryMargin)
	rg.GET("/attendance/margin/:student_id", handler.GetStudentMargin)

	engine := getEngine(rg)
	if engine != nil {
		engine.GET("/margin", handler.ServeMarginPage)
	}
}