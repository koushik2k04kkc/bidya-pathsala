package routes

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// RegisterForecastRoutes registers Grade Forecaster (What-If GPA Simulator) endpoints.
//
// Planned endpoints:
// GET  /api/forecast          - Get predicted GPA and mark projections
// POST /api/forecast/simulate - Run what-if GPA simulation scenarios with expected marks
func RegisterForecastRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	// Feature routes will be implemented by the feature owner.
}
