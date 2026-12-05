package routes

import (
	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/handlers"
	"github.com/user/vidya-pathsala/internal/services"
	"gorm.io/gorm"
)

func RegisterProxyRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	proxyService := services.NewProxyService(db)
	h := handlers.NewProxyHandler(proxyService)

	// API group routes (if needed with token)
	rg.GET("/proxy", h.RenderPage)
	rg.POST("/proxy/auto-assign", h.AutoAssign)
	rg.POST("/proxy/assign", h.AutoAssign)
	rg.POST("/proxy/:id/respond", h.RespondAssignment)
	rg.POST("/proxy/:id/cancel", h.CancelAssignment)
	rg.POST("/proxy/assignments/:id/cancel", h.CancelAssignment)
	rg.POST("/proxy/notifications/:id/read", h.MarkNotificationRead)
}

func RegisterProxyWebRoutes(engine *gin.Engine, db *gorm.DB) {
	proxyService := services.NewProxyService(db)
	h := handlers.NewProxyHandler(proxyService)

	engine.GET("/proxy", h.RenderPage)
	engine.POST("/proxy/auto-assign", h.AutoAssign)
	engine.POST("/proxy/assign", h.AutoAssign)
	engine.POST("/proxy/:id/respond", h.RespondAssignment)
	engine.POST("/proxy/:id/cancel", h.CancelAssignment)
	engine.POST("/proxy/assignments/:id/cancel", h.CancelAssignment)
	engine.POST("/proxy/notifications/:id/read", h.MarkNotificationRead)
}