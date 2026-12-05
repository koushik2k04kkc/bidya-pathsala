package routes

import (
	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/handlers"
	"github.com/user/vidya-pathsala/internal/middleware"
	"github.com/user/vidya-pathsala/internal/models"
	"github.com/user/vidya-pathsala/internal/services"
	"gorm.io/gorm"
)

// RegisterYearlyRoutes registers Yearly School Report endpoints.
//
// Endpoints:
// GET /api/yearly-report/lookups - Available academic sessions (admin only)
// GET /api/yearly-report/history - Previously generated report snapshots (admin only)
// GET /api/yearly-report/pdf     - Official A4 yearly report PDF (?session=&force=) (admin only)
// GET /api/yearly-report         - Complete yearly report JSON (?session=&force=) (admin only)
// GET /yearly-report             - Yearly School Report web page
func RegisterYearlyRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	meritSvc := services.NewMeritService(services.NewGORMMeritRepository(db), services.LoadMeritConfig())
	analyticsSvc := services.NewAnalyticsService(services.NewGORMAnalyticsRepository(db), meritSvc, services.LoadAnalyticsConfig())
	cfg := services.LoadYearlyReportConfig()
	repo := services.NewGORMYearlyReportRepository(db)
	svc := services.NewYearlyReportService(repo, meritSvc, analyticsSvc, cfg)
	handler := handlers.NewYearlyReportHandler(svc)

	adminOnly := rg.Group("", middleware.RequireRole(models.RoleAdmin))
	// Register specific static sub-paths before the base route
	adminOnly.GET("/yearly-report/lookups", handler.GetLookups)
	adminOnly.GET("/yearly-report/history", handler.GetHistory)
	adminOnly.GET("/yearly-report/pdf", handler.ExportPDF)
	adminOnly.GET("/yearly-report", handler.GetReport)

	engine := getEngine(rg)
	if engine != nil {
		engine.GET("/yearly-report", handler.ServeYearlyReportPage)
	}
}
