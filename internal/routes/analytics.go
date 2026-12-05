package routes

import (
	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/handlers"
	"github.com/user/vidya-pathsala/internal/middleware"
	"github.com/user/vidya-pathsala/internal/models"
	"github.com/user/vidya-pathsala/internal/services"
	"gorm.io/gorm"
)

// RegisterAnalyticsRoutes registers Result Analytics endpoints.
//
// Endpoints:
// GET /api/analytics/lookups      - Classes, sections, sessions, exam types (admin, teacher)
// GET /api/analytics/overview     - Pass/fail overview metrics (admin, assigned teacher)
// GET /api/analytics/subjects     - Subject stats ranked hardest to easiest (admin, assigned teacher)
// GET /api/analytics/distribution - GPA buckets and A+..F grade counts (admin, assigned teacher)
// GET /api/analytics/sections     - Section comparison metrics (admin, assigned teacher)
// GET /api/analytics/trend        - class_test -> term -> final & previous session trend (admin, assigned teacher)
// GET /api/analytics/export.csv   - CSV export of result analytics (admin, assigned teacher)
// GET /analytics                  - Result Analytics web page
func RegisterAnalyticsRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	meritSvc := services.NewMeritService(services.NewGORMMeritRepository(db), services.LoadMeritConfig())
	cfg := services.LoadAnalyticsConfig()
	repo := services.NewGORMAnalyticsRepository(db)
	svc := services.NewAnalyticsService(repo, meritSvc, cfg)
	handler := handlers.NewAnalyticsHandler(svc)

	staffOnly := rg.Group("", middleware.RequireRole(models.RoleAdmin, models.RoleTeacher))
	staffOnly.GET("/analytics/lookups", handler.GetLookups)
	staffOnly.GET("/analytics/overview", handler.GetOverview)
	staffOnly.GET("/analytics/subjects", handler.GetSubjects)
	staffOnly.GET("/analytics/distribution", handler.GetDistribution)
	staffOnly.GET("/analytics/sections", handler.GetSections)
	staffOnly.GET("/analytics/trend", handler.GetTrend)
	staffOnly.GET("/analytics/export.csv", handler.ExportCSV)

	engine := getEngine(rg)
	if engine != nil {
		engine.GET("/analytics", handler.ServeAnalyticsPage)
	}
}
