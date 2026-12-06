package routes

import (
	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/handlers"
	"github.com/user/vidya-pathsala/internal/middleware"
	"github.com/user/vidya-pathsala/internal/models"
	"github.com/user/vidya-pathsala/internal/services"
	"gorm.io/gorm"
)

// RegisterResultRoutes registers Exams & Results management endpoints and /results page.
//
// Endpoints:
// - GET    /api/results/lookups (admin, teacher, student)
// - GET    /api/results/exams   (admin, teacher, student)
// - POST   /api/results/exams   (admin, teacher)
// - GET    /api/results/gpa     (admin, teacher, student)
// - GET    /api/results         (admin, teacher, student)
// - POST   /api/results         (admin, teacher)
// - DELETE /api/results/:id     (admin)
// - GET    /results             (web UI)
func RegisterResultRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	repo := services.NewGORMResultRepository(db)
	svc := services.NewResultService(repo)
	h := handlers.NewResultHandler(svc)

	nonGate := rg.Group("", middleware.RequireRole(models.RoleAdmin, models.RoleTeacher, models.RoleStudent))
	nonGate.GET("/results/lookups", h.GetLookups)
	nonGate.GET("/results/exams", h.ListExams)
	nonGate.GET("/results/gpa", h.GetGPASummary)
	nonGate.GET("/results", h.ListResults)

	staffOnly := rg.Group("", middleware.RequireRole(models.RoleAdmin, models.RoleTeacher))
	staffOnly.POST("/results/exams", h.CreateExam)
	staffOnly.POST("/results", h.UpsertMark)

	adminOnly := rg.Group("", middleware.RequireRole(models.RoleAdmin))
	adminOnly.DELETE("/results/:id", h.DeleteResult)

	engine := getEngine(rg)
	if engine != nil {
		engine.GET("/results", h.ServeResultsPage)
	}
}
