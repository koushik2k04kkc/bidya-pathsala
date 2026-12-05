package routes

import (
	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/handlers"
	"github.com/user/vidya-pathsala/internal/middleware"
	"github.com/user/vidya-pathsala/internal/models"
	"github.com/user/vidya-pathsala/internal/services"
	"gorm.io/gorm"
)

// RegisterBackupRoutes registers Activity Backup endpoints and starts the recurring backup scheduler.
//
// Endpoints:
// GET    /api/backups/status       - Disk space, scheduler state, last run status (admin only)
// POST   /api/backups              - Trigger manual database or uploads backup (admin only)
// GET    /api/backups              - List backup records (admin only)
// POST   /api/backups/verify/:id   - Recompute & verify SHA256 integrity (admin only)
// GET    /api/backups/:id/download - Download verified backup archive (admin only)
// DELETE /api/backups/:id          - Delete backup file and record (admin only)
// GET    /backups                  - Activity Backups web UI
func RegisterBackupRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	// Start recurring background backup scheduler (guarded by sync.Once)
	services.StartBackupScheduler(db)

	cfg := services.LoadBackupConfig()
	repo := services.NewGORMBackupRepository(db)
	svc := services.NewBackupService(repo, cfg, services.ExecPgDumpRunner{})
	handler := handlers.NewBackupHandler(svc)

	adminOnly := rg.Group("", middleware.RequireRole(models.RoleAdmin))
	// Static routes registered before parameterized :id routes
	adminOnly.GET("/backups/status", handler.Status)
	adminOnly.POST("/backups/verify/:id", handler.Verify)
	adminOnly.GET("/backups", handler.List)
	adminOnly.POST("/backups", handler.Create)
	adminOnly.GET("/backups/:id/download", handler.Download)
	adminOnly.DELETE("/backups/:id", handler.Delete)

	engine := getEngine(rg)
	if engine != nil {
		engine.GET("/backups", handler.ServeBackupsPage)
	}
}
