package routes

import (
	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/handlers"
	"github.com/user/vidya-pathsala/internal/middleware"
	"github.com/user/vidya-pathsala/internal/models"
	"github.com/user/vidya-pathsala/internal/services"
	"gorm.io/gorm"
)

// RegisterMeritRoutes registers Merit List & Rank Generator endpoints.
//
// Endpoints:
// GET    /api/merit/lookups         - Classes, sections, sessions, exam types (admin, teacher, student)
// GET    /api/merit/toppers         - Top rankers summary (admin, assigned teacher)
// GET    /api/merit/subject-highest - Subject-wise highest scorers with ties (admin, assigned teacher)
// GET    /api/merit/mine            - Student's own published rank (student only)
// GET    /api/merit/export.csv      - CSV export of merit list (admin, assigned teacher)
// GET    /api/merit/export.pdf      - Official PDF export of merit list (admin, assigned teacher)
// GET    /api/merit                 - Full merit list, failed list, incomplete list (admin, assigned teacher)
// POST   /api/merit/publish         - Publish merit list for class/session/exam_type (admin)
// DELETE /api/merit/publish         - Unpublish merit list for class/session/exam_type (admin)
// GET    /merit                     - Merit List web page
func RegisterMeritRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	cfg := services.LoadMeritConfig()
	repo := services.NewGORMMeritRepository(db)
	svc := services.NewMeritService(repo, cfg)
	handler := handlers.NewMeritHandler(svc)

	staffOnly := rg.Group("", middleware.RequireRole(models.RoleAdmin, models.RoleTeacher))
	staffOnly.GET("/merit/toppers", handler.GetToppers)
	staffOnly.GET("/merit/subject-highest", handler.GetSubjectHighest)
	staffOnly.GET("/merit/export.csv", handler.ExportCSV)
	staffOnly.GET("/merit/export.pdf", handler.ExportPDF)
	staffOnly.GET("/merit", handler.GetMerit)

	rg.GET("/merit/lookups", handler.GetLookups)
	rg.GET("/merit/mine", middleware.RequireRole(models.RoleStudent), handler.GetMine)

	adminOnly := rg.Group("", middleware.RequireRole(models.RoleAdmin))
	adminOnly.POST("/merit/publish", handler.Publish)
	adminOnly.DELETE("/merit/publish", handler.Unpublish)

	engine := getEngine(rg)
	if engine != nil {
		engine.GET("/merit", handler.ServeMeritPage)
	}
}
