package routes

import (
	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/handlers"
	"github.com/user/vidya-pathsala/internal/middleware"
	"github.com/user/vidya-pathsala/internal/models"
	"github.com/user/vidya-pathsala/internal/services"
	"gorm.io/gorm"
)

// RegisterEngageRoutes registers Study Streaks & Badges endpoints and starts the daily scheduler.
//
// Endpoints:
// - GET  /api/engage/me          (student)
// - GET  /api/engage/badges      (student, teacher, admin)
// - PUT  /api/engage/board-optin (student)
// - GET  /api/engage/board       (student)
// - GET  /api/engage/overview    (admin, teacher)
// - POST /api/engage/recalculate (admin)
// - GET  /achievements           (web page)
func RegisterEngageRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	services.StartEngageScheduler(db)

	cfg := services.LoadEngageConfig()
	repo := services.NewGORGEngageRepository(db)
	svc := services.NewEngageService(repo, cfg)
	handler := handlers.NewEngageHandler(svc)

	studentOnly := rg.Group("", middleware.RequireRole(models.RoleStudent))
	studentOnly.GET("/engage/me", handler.GetMe)
	studentOnly.PUT("/engage/board-optin", handler.UpdateBoardOptIn)
	studentOnly.GET("/engage/board", handler.GetBoard)

	nonGate := rg.Group("", middleware.RequireRole(models.RoleStudent, models.RoleTeacher, models.RoleAdmin))
	nonGate.GET("/engage/badges", handler.GetBadges)

	staffOnly := rg.Group("", middleware.RequireRole(models.RoleAdmin, models.RoleTeacher))
	staffOnly.GET("/engage/overview", handler.GetOverview)

	adminOnly := rg.Group("", middleware.RequireRole(models.RoleAdmin))
	adminOnly.POST("/engage/recalculate", handler.Recalculate)

	engine := getEngine(rg)
	if engine != nil {
		engine.GET("/achievements", handler.ServeAchievementsPage)
	}
}
