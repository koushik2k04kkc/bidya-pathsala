package routes

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// RegisterAlertRoutes registers Parent Alert Engine endpoints.
//
// Planned endpoints:
// GET  /api/alerts           - Fetch notification logs and status
// POST /api/alerts/send      - Trigger parent alerts for low attendance (<75%) or overdue fees
// POST /api/alerts/broadcast - Send custom announcement notification to parents
func RegisterAlertRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	// Feature routes will be implemented by the feature owner.
}
