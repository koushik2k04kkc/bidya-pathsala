package routes

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// RegisterGateRoutes registers Smart Gate Check-In (QR Attendance) endpoints.
//
// Planned endpoints:
// POST /api/attendance/scan       - Scan student ID card QR, auto-mark attendance and trigger arrival alert
// GET  /api/attendance/logs       - Fetch gate attendance scan history and logs
// GET  /api/attendance/gate-stats - Real-time gate entry count and statistics for today
func RegisterGateRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	// Feature routes will be implemented by the feature owner.
}
