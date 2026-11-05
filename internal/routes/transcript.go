package routes

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// RegisterTranscriptRoutes registers Auto Transcript & Certificate Generator endpoints.
//
// Planned endpoints:
// GET /api/transcripts/:student_id - Generate official transcript / testimonial PDF
// GET /api/transcripts/verify/:code - Verify authenticity of a published certificate
func RegisterTranscriptRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	// Feature routes will be implemented by the feature owner.
}
