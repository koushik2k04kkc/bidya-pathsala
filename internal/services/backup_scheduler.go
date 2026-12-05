package services

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/robfig/cron/v3"
	"github.com/user/vidya-pathsala/internal/models"
	"gorm.io/gorm"
)

var (
	backupSchedulerOnce sync.Once
	backupCronInstance  *cron.Cron
	backupCronMu        sync.Mutex
)

// StartBackupScheduler initializes and starts the recurring database & uploads backup scheduler
// protected by sync.Once, panic-recovered, and SkipIfStillRunning in Asia/Dhaka timezone.
func StartBackupScheduler(db *gorm.DB) {
	backupSchedulerOnce.Do(func() {
		if db == nil {
			log.Println("[BackupScheduler] Database connection is nil; skipping scheduler initialization.")
			return
		}

		cfg := LoadBackupConfig()
		if !cfg.Enabled {
			log.Println("[BackupScheduler] BACKUPS_ENABLED=false: automated backup scheduler is disabled.")
			return
		}

		loc := DhakaLocation()
		c := cron.New(
			cron.WithLocation(loc),
			cron.WithChain(
				cron.Recover(cron.DefaultLogger),
				cron.SkipIfStillRunning(cron.DefaultLogger),
			),
		)

		repo := NewGORMBackupRepository(db)
		svc := NewBackupService(repo, cfg, ExecPgDumpRunner{})

		spec := cfg.Cron
		if spec == "" {
			spec = DefaultBackupCron
		}

		_, err := c.AddFunc(spec, func() {
			defer func() {
				if r := recover(); r != nil {
					log.Printf("[BackupScheduler:panic] Recovered from panic: %v\n", r)
				}
			}()

			now := time.Now().In(loc)
			log.Printf("[BackupScheduler] Starting scheduled backup at %s...\n", now.Format(time.RFC3339))

			rec, runErr := svc.RunBackup(context.Background(), models.BackupKindScheduled, nil)
			if runErr != nil {
				log.Printf("[BackupScheduler:error] Scheduled database backup failed: %v\n", runErr)
			} else if rec != nil {
				log.Printf("[BackupScheduler] Database backup succeeded: %s (%d bytes)\n", rec.FileName, rec.SizeBytes)
			}

			if cfg.IncludeUploads {
				if upRec, upErr := svc.RunBackup(context.Background(), models.BackupKindUploads, nil); upErr != nil {
					log.Printf("[BackupScheduler:error] Scheduled uploads backup failed: %v\n", upErr)
				} else if upRec != nil {
					log.Printf("[BackupScheduler] Uploads backup succeeded: %s (%d bytes)\n", upRec.FileName, upRec.SizeBytes)
				}
			}
		})

		if err != nil {
			log.Printf("[BackupScheduler:error] Invalid BACKUP_CRON %q: %v\n", spec, err)
			return
		}

		c.Start()
		backupCronMu.Lock()
		backupCronInstance = c
		backupCronMu.Unlock()
		log.Printf("[BackupScheduler] Started with cron %q (%s)\n", spec, loc.String())
	})
}

// StopBackupScheduler gracefully stops the recurring backup cron runner.
func StopBackupScheduler() {
	backupCronMu.Lock()
	c := backupCronInstance
	backupCronInstance = nil
	backupCronMu.Unlock()
	if c != nil {
		c.Stop()
	}
}
