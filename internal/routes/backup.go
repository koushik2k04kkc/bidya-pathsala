package routes

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// RegisterBackupRoutes registers Activity Backup endpoints and starts the backup scheduler.
//
// Planned Endpoints:
// GET    /api/backups/status       - Disk space, scheduler state, last run status (admin only)
// POST   /api/backups              - Trigger manual database or uploads backup (admin only)
// GET    /api/backups              - List backup records (admin only)
// GET    /api/backups/:id/download - Download verified backup archive (admin only)
// POST   /api/backups/verify/:id   - Recompute & verify SHA256 integrity (admin only)
// DELETE /api/backups/:id          - Delete backup file and mark record deleted (admin only)
// GET    /backups                  - Activity Backups management web page
func RegisterBackupRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	// Implemented in Step 5.
}
