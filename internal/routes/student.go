package routes

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// RegisterStudentRoutes registers student management endpoints.
//
// Planned endpoints:
// GET    /api/students       - List students (supports filtering by class/section)
// POST   /api/students       - Enroll a new student
// GET    /api/students/:id   - Get detailed student profile
// PUT    /api/students/:id   - Update student details
// DELETE /api/students/:id   - Deactivate or delete student record
func RegisterStudentRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	// Feature routes will be implemented by the feature owner.
}
