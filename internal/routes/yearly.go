package routes

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// RegisterYearlyRoutes registers Yearly School Report endpoints.
//
// Planned Endpoints:
// GET /api/yearly-report/lookups - Available academic sessions (admin only)
// GET /api/yearly-report/history - Previously generated report snapshots (admin only)
// GET /api/yearly-report/pdf     - Official A4 yearly report PDF (?session=&force=) (admin only)
// GET /api/yearly-report         - Complete yearly report JSON (?session=&force=) (admin only)
// GET /yearly-report             - Yearly School Report web page
func RegisterYearlyRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	// Implemented in Step 6.
}
