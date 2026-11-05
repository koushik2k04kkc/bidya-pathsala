package routes

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// RegisterSeatingRoutes registers Exam Seating Plan Generator endpoints.
//
// Planned endpoints:
// POST /api/seating-plan           - Auto hall allocation with shuffled roll numbers
// GET  /api/seating-plan/:exam_id  - Fetch printable seating plan chart for an exam
func RegisterSeatingRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	// Feature routes will be implemented by the feature owner.
}
