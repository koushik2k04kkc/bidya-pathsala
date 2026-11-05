package routes

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// RegisterMarginRoutes registers Attendance Margin Calculator (Safe Bunk Tracker) endpoints.
//
// Planned endpoints:
// GET /api/attendance/margin             - Calculate classes needed to maintain 75% or safely missable classes
// GET /api/attendance/margin/:student_id - Margin projection for a specific student profile
func RegisterMarginRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	// Feature routes will be implemented by the feature owner.
}
