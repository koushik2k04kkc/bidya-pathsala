package routes

import (
	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/handlers"
	"github.com/user/vidya-pathsala/internal/middleware"
	"github.com/user/vidya-pathsala/internal/models"
	"github.com/user/vidya-pathsala/internal/services"
	"gorm.io/gorm"
)

// RegisterChatbotRoutes registers AI Chatbot Assistant endpoints for all roles except gate_staff.
//
// Endpoints:
// - POST /api/chat        (student, teacher, admin)
// - GET  /api/chat/status (student, teacher, admin)
// - GET  /assistant       (web page)
func RegisterChatbotRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	cfg := services.LoadChatbotConfig()
	repo := services.NewGORMChatbotRepository(db)
	var llm services.LLMClient
	if cfg.APIKey != "" {
		llm = services.NewHTTPOpenAIClient(cfg.APIKey, cfg.Timeout)
	}
	svc := services.NewChatbotService(repo, llm, cfg)
	handler := handlers.NewChatbotHandler(svc)

	allowed := rg.Group("", middleware.RequireRole(models.RoleStudent, models.RoleTeacher, models.RoleAdmin))
	allowed.GET("/chat/status", handler.GetStatus)
	allowed.POST("/chat", handler.SendMessage)
	allowed.POST("/chat/parse-file", handler.ParseFile)

	engine := getEngine(rg)
	if engine != nil {
		engine.GET("/assistant", handler.ServeAssistantPage)
	}
}
