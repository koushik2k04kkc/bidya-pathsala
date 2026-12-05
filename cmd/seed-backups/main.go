package main

import (
	"context"
	"fmt"
	"log"

	"github.com/user/vidya-pathsala/internal/config"
	"github.com/user/vidya-pathsala/internal/database"
	"github.com/user/vidya-pathsala/internal/models"
	_ "github.com/user/vidya-pathsala/internal/models"
	"github.com/user/vidya-pathsala/internal/services"
	"github.com/user/vidya-pathsala/internal/utils"
)

func main() {
	fmt.Println("================================================================")
	fmt.Println("💾 Running Idempotent Initial Snapshot for Activity Backups")
	fmt.Println("================================================================")

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("Config load error: %v", err)
	}
	db, err := database.Connect(cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("Database connection error: %v", err)
	}
	if err := database.Migrate(db); err != nil {
		log.Fatalf("Migration error: %v", err)
	}

	var existing int64
	db.Model(&models.BackupRecord{}).Where("status = ? AND kind IN ?", models.BackupStatusSuccess, []string{models.BackupKindManual, models.BackupKindScheduled}).Count(&existing)
	if existing > 0 {
		fmt.Printf("ℹ️  Backup snapshot already present (%d successful DB record(s)). Nothing to do.\n", existing)
		return
	}

	adminHash, _ := utils.HashPassword(cfg.AdminPassword)
	var admin models.User
	if err := db.Where("email = ?", cfg.AdminEmail).First(&admin).Error; err != nil {
		admin = models.User{Name: "System Administrator", Email: cfg.AdminEmail, PasswordHash: adminHash, Role: models.RoleAdmin, IsActive: true}
		db.Create(&admin)
	}

	bCfg := services.LoadBackupConfig()
	repo := services.NewGORMBackupRepository(db)
	svc := services.NewBackupService(repo, bCfg, services.ExecPgDumpRunner{})

	rec, err := svc.RunBackup(context.Background(), models.BackupKindManual, &admin.ID)
	if err != nil {
		fmt.Printf("⚠️  Database dump skipped/failed (%v); attempting uploads snapshot...\n", err)
		upRec, upErr := svc.RunBackup(context.Background(), models.BackupKindUploads, &admin.ID)
		if upErr != nil {
			log.Fatalf("Backup seed failed: %v", upErr)
		}
		fmt.Printf("✅ Created initial uploads backup archive: %s (%d bytes)\n", upRec.FileName, upRec.SizeBytes)
		return
	}
	fmt.Printf("✅ Created initial compressed database backup: %s (%d bytes, sha256=%s)\n", rec.FileName, rec.SizeBytes, rec.SHA256)
}
