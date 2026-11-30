package routes

import (
	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/handlers"
	"gorm.io/gorm"
)

func RegisterProxyRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	h := handlers.NewProxyHandler(db)

	// API group routes (if needed with token)
	rg.GET("/proxy", h.ProxyPage)
	rg.POST("/proxy/assign", h.AutoAssignForm)
	rg.POST("/proxy/assignments/:id/cancel", h.CancelAssignmentForm)
	rg.POST("/proxy/notifications/:id/read", h.MarkNotificationReadForm)
}

func RegisterProxyWebRoutes(engine *gin.Engine, db *gorm.DB) {
	h := handlers.NewProxyHandler(db)

	engine.GET("/proxy", h.ProxyPage)
	engine.POST("/proxy/assign", h.AutoAssignForm)
	engine.POST("/proxy/assignments/:id/cancel", h.CancelAssignmentForm)
	engine.POST("/proxy/notifications/:id/read", h.MarkNotificationReadForm)
}