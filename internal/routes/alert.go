package routes

import (
	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/services"
	"gorm.io/gorm"
)

// RegisterAlertRoutes registers Parent Alert Engine endpoints.
//
// Planned endpoints:
// GET  /api/alerts           - Fetch notification logs and status
// GET  /api/alerts/stats     - Summary statistics for dashboard cards
// POST /api/alerts/run       - Manual trigger of attendance and fee checks
// POST /api/alerts/resend/:id- Re-queue and deliver an alert
// GET  /api/alerts/settings  - Read-only active settings
// GET  /alerts               - Admin web page
func RegisterAlertRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	// Start recurring background scheduler (guarded by sync.Once)
	services.StartAlertScheduler(db)
}
