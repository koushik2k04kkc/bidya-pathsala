package routes

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// RegisterFeedbackRoutes registers Anonymous Feedback Box endpoints.
//
// Planned Endpoints:
// - GET   /api/feedback/lookups
// - POST  /api/feedback
// - GET   /api/feedback/responses
// - GET   /api/feedback/teacher/summary
// - GET   /api/feedback/teacher/comments
// - GET   /api/feedback
// - PATCH /api/feedback/:id
// - GET   /api/feedback/stats
// - GET   /api/feedback/export.csv
// - GET   /feedback
func RegisterFeedbackRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	// Implemented in Step 3.
}
