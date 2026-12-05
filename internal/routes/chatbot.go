package routes

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// RegisterChatbotRoutes registers AI Chatbot Assistant endpoints.
//
// Planned Endpoints:
// - POST /api/chat
// - GET  /api/chat/status
// - GET  /assistant
func RegisterChatbotRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	// Implemented in Step 4.
}
