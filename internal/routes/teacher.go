package routes

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// RegisterTeacherRoutes registers teacher and subject assignment endpoints.
//
// Planned endpoints:
// GET  /api/teachers                - List teachers
// POST /api/teachers                - Add a teacher
// GET  /api/teachers/:id            - Get teacher profile
// POST /api/teachers/assign-subject - Assign subject to teacher
func RegisterTeacherRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	// Feature routes will be implemented by the feature owner.
}
