package routes

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// RegisterDashboardRoutes registers dashboard metrics and summary endpoints.
//
// Planned endpoints:
// GET /api/dashboard/stats             - Key statistics at a glance (students, attendance %, due fees)
// GET /api/dashboard/recent-activity   - Recent activity feed across modules
func RegisterDashboardRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	// Feature routes will be implemented by the feature owner.
}
