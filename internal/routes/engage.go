package routes

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// RegisterEngageRoutes registers Study Streaks & Badges endpoints.
//
// Planned Endpoints:
// - GET  /api/engage/me
// - GET  /api/engage/badges
// - PUT  /api/engage/board-optin
// - GET  /api/engage/board
// - GET  /api/engage/overview
// - POST /api/engage/recalculate
// - GET  /achievements
func RegisterEngageRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	// Implemented in Step 2.
}
