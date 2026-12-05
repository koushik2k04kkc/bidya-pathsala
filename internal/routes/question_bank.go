package routes

import (
	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/handlers"
	"github.com/user/vidya-pathsala/internal/services"
	"gorm.io/gorm"
)

func RegisterQuestionBankRoutes(api *gin.RouterGroup, db *gorm.DB) {
	service := services.NewQuestionBankService(db)
	handler := handlers.NewQuestionBankHandler(service)

	qb := api.Group("/question-bank")
	{
		qb.GET("", handler.RenderPage)
		qb.POST("", handler.CreateEntry)
		qb.POST("/:id/approve", handler.ApproveEntry)
		qb.POST("/:id/ai-hint", handler.GenerateAIHint)
		qb.POST("/:id/delete", handler.DeleteEntry)
	}
}

func RegisterQuestionBankWebRoutes(r *gin.Engine, db *gorm.DB) {
	service := services.NewQuestionBankService(db)
	handler := handlers.NewQuestionBankHandler(service)

	r.GET("/question-bank", handler.RenderPage)
	r.POST("/question-bank", handler.CreateEntry)
	r.POST("/question-bank/:id/approve", handler.ApproveEntry)
	r.POST("/question-bank/:id/ai-hint", handler.GenerateAIHint)
	r.POST("/question-bank/:id/delete", handler.DeleteEntry)
}