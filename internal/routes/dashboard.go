package routes

import (
	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/handlers"
	"gorm.io/gorm"
)

// RegisterDashboardRoutes registers dashboard metrics and summary endpoints.
func RegisterDashboardRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	handler := handlers.NewDashboardHandler(db)

	rg.GET("/dashboard/stats", handler.GetStats)
	rg.GET("/dashboard/recent-activity", handler.GetRecentActivity)
}