package routes

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// RegisterCalendarRoutes registers Unified Academic Calendar endpoints.
//
// Planned endpoints:
// GET    /api/calendar/events     - Fetch combined calendar events (assignments, class tests, exams)
// POST   /api/calendar/events     - Create an academic event/milestone
// PUT    /api/calendar/events/:id - Update academic event
// DELETE /api/calendar/events/:id - Remove academic event
func RegisterCalendarRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	// Feature routes will be implemented by the feature owner.
}
