package routes

import (
	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/handlers"
	"github.com/user/vidya-pathsala/internal/middleware"
	"github.com/user/vidya-pathsala/internal/models"
	"github.com/user/vidya-pathsala/internal/services"
	"gorm.io/gorm"
)

// RegisterAlertRoutes registers Parent Alert Engine endpoints.
//
// Endpoints:
// GET  /api/alerts           - Fetch notification logs and status (admin only)
// GET  /api/alerts/stats     - Summary statistics for dashboard cards (admin only)
// POST /api/alerts/run       - Manual trigger of attendance and fee checks (admin only)
// GET  /api/alerts/settings  - Read-only active settings (admin only)
// POST /api/alerts/resend/:id- Re-queue and deliver an alert (admin only)
// GET  /alerts               - Admin web page
func RegisterAlertRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	// Start recurring background scheduler (guarded by sync.Once)
	services.StartAlertScheduler(db)

	cfg := services.LoadAlertConfig()
	repo := services.NewGORMAlertRepository(db)
	emailNotif, smsNotif := services.BuildNotifiers(cfg)
	svc := services.NewAlertService(repo, cfg, emailNotif, smsNotif)
	handler := handlers.NewAlertHandler(svc)

	// Admin-only API endpoints under /api
	adminOnly := rg.Group("", middleware.RequireRole(models.RoleAdmin))

	// Static routes registered before parameterized :id
	adminOnly.GET("/alerts", handler.GetAlerts)
	adminOnly.GET("/alerts/stats", handler.GetStats)
	adminOnly.POST("/alerts/run", handler.RunNow)
	adminOnly.GET("/alerts/settings", handler.GetSettings)

	// Parameterized route
	adminOnly.POST("/alerts/resend/:id", handler.Resend)

	// Web page GET /alerts
	engine := getEngine(rg)
	if engine != nil {
		engine.GET("/alerts", handler.ServeAlertsPage)
	}
}
