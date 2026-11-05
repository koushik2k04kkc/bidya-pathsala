package routes

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// RegisterProxyRoutes registers Smart Proxy Engine (Substitute Teacher) endpoints.
//
// Planned endpoints:
// POST /api/proxy/assign      - Auto-assign free substitute teacher and notify when teacher is absent
// GET  /api/proxy/list        - List active substitute assignments
// GET  /api/proxy/suggestions - Suggest available teachers without conflicting periods
func RegisterProxyRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	// Feature routes will be implemented by the feature owner.
}
