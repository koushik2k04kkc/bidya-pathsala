package routes

import (
	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/handlers"
	"github.com/user/vidya-pathsala/internal/middleware"
	"github.com/user/vidya-pathsala/internal/models"
	"gorm.io/gorm"
)

// RegisterCalendarRoutes registers Unified Academic Calendar endpoints.
//
// Endpoints:
// GET    /api/calendar/events     - Unified feed (custom events + exams + govt holidays)
// GET    /api/calendar/export.ics - Download .ics calendar file
// POST   /api/calendar/events     - Create an academic event (admin/teacher)
// PUT    /api/calendar/events/:id - Update academic event (admin/teacher)
// DELETE /api/calendar/events/:id - Remove academic event (admin/teacher)
// GET    /calendar                - Interactive Academic Calendar web UI
func RegisterCalendarRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	handler := handlers.NewCalendarHandler(db)

	rg.GET("/calendar/events", handler.GetEvents)
	rg.GET("/calendar/export.ics", handler.ExportICS)

	staffOnly := rg.Group("", middleware.RequireRole(models.RoleAdmin, models.RoleTeacher))
	staffOnly.POST("/calendar/events", handler.CreateEvent)
	staffOnly.PUT("/calendar/events/:id", handler.UpdateEvent)
	staffOnly.DELETE("/calendar/events/:id", handler.DeleteEvent)

	engine := getEngine(rg)
	if engine != nil {
		engine.GET("/calendar", handler.ServeCalendarPage)
	}
}