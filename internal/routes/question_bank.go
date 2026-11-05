package routes

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// RegisterQuestionBankRoutes registers Question Bank & Suggestion Vault endpoints.
//
// Planned endpoints:
// GET  /api/question-bank              - Past exam papers (filter by subject, session, exam type)
// POST /api/question-bank/upload       - Upload question paper (PDF or Image)
// GET  /api/question-bank/:id/download - Stream/download question paper attachment
func RegisterQuestionBankRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	// Feature routes will be implemented by the feature owner.
}
