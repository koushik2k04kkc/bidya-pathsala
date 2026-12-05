package routes

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// RegisterAnalyticsRoutes registers Result Analytics endpoints.
//
// Planned Endpoints:
// GET /api/analytics/lookups      - Classes, sections, sessions, exam types (admin, teacher)
// GET /api/analytics/overview     - Pass/fail overview metrics (admin, teacher)
// GET /api/analytics/subjects     - Per-subject analytics hardest to easiest (admin, teacher)
// GET /api/analytics/distribution - GPA buckets and A+..F grade counts (admin, teacher)
// GET /api/analytics/sections     - Section comparison metrics (admin, teacher)
// GET /api/analytics/trend        - class_test -> term -> final & session trend (admin, teacher)
// GET /api/analytics/export.csv   - CSV export of analytics (admin, teacher)
// GET /analytics                  - Result Analytics web page
func RegisterAnalyticsRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	// Implemented in Step 2.
}
