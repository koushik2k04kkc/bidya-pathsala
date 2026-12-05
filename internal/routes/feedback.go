package routes

import (
	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/handlers"
	"github.com/user/vidya-pathsala/internal/middleware"
	"github.com/user/vidya-pathsala/internal/models"
	"github.com/user/vidya-pathsala/internal/services"
	"gorm.io/gorm"
)

// RegisterFeedbackRoutes registers Anonymous Feedback Box endpoints and daily throttle purge scheduler.
//
// Endpoints:
// - GET   /api/feedback/lookups          (student)
// - POST  /api/feedback                  (student)
// - GET   /api/feedback/responses        (student, teacher, admin)
// - GET   /api/feedback/teacher/summary  (teacher)
// - GET   /api/feedback/teacher/comments (teacher)
// - GET   /api/feedback                  (admin)
// - PATCH /api/feedback/:id              (admin)
// - GET   /api/feedback/stats            (admin)
// - GET   /api/feedback/export.csv       (admin)
// - GET   /feedback                      (web page)
func RegisterFeedbackRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	services.StartFeedbackCleanupScheduler(db)

	cfg := services.LoadFeedbackConfig()
	repo := services.NewGORMFeedbackRepository(db)
	svc := services.NewFeedbackService(repo, cfg)
	handler := handlers.NewFeedbackHandler(svc)

	// Static routes MUST be registered before /feedback/:id
	studentOnly := rg.Group("", middleware.RequireRole(models.RoleStudent))
	studentOnly.GET("/feedback/lookups", handler.GetLookups)
	studentOnly.POST("/feedback", handler.Submit)

	nonGate := rg.Group("", middleware.RequireRole(models.RoleStudent, models.RoleTeacher, models.RoleAdmin))
	nonGate.GET("/feedback/responses", handler.ListResponses)

	teacherOnly := rg.Group("", middleware.RequireRole(models.RoleTeacher))
	teacherOnly.GET("/feedback/teacher/summary", handler.GetTeacherSummary)
	teacherOnly.GET("/feedback/teacher/comments", handler.GetTeacherComments)

	adminOnly := rg.Group("", middleware.RequireRole(models.RoleAdmin))
	adminOnly.GET("/feedback/stats", handler.GetStats)
	adminOnly.GET("/feedback/export.csv", handler.ExportCSV)
	adminOnly.GET("/feedback", handler.ListAdmin)
	adminOnly.PATCH("/feedback/:id", handler.Moderate)

	engine := getEngine(rg)
	if engine != nil {
		engine.GET("/feedback", handler.ServeFeedbackPage)
	}
}
