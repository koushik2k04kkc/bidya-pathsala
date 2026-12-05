package services

import (
	"log"
	"sync"
	"time"

	"github.com/robfig/cron/v3"
	"gorm.io/gorm"
)

var (
	engageSchedulerOnce sync.Once
	engageSchedulerCron *cron.Cron
)

// StartEngageScheduler launches the daily badge and streak recalculation cron guarded by sync.Once.
func StartEngageScheduler(db *gorm.DB) {
	if db == nil {
		return
	}
	cfg := LoadEngageConfig()
	if !cfg.Enabled {
		log.Println("[EngageScheduler] Disabled via ENGAGE_ENABLED=false")
		return
	}

	engageSchedulerOnce.Do(func() {
		loc, err := time.LoadLocation(cfg.TimeZone)
		if err != nil {
			loc = time.UTC
		}

		repo := NewGORGEngageRepository(db)
		svc := NewEngageService(repo, cfg)

		engageSchedulerCron = cron.New(
			cron.WithLocation(loc),
			cron.WithChain(cron.SkipIfStillRunning(cron.DefaultLogger), cron.Recover(cron.DefaultLogger)),
		)
		_, addErr := engageSchedulerCron.AddFunc(cfg.CronSchedule, func() {
			evaluated, awarded, err := svc.RecalculateAll()
			if err != nil {
				log.Printf("[EngageScheduler] Daily recalculation error: %v", err)
				return
			}
			log.Printf("[EngageScheduler] Daily recalculation done: evaluated=%d newly_awarded=%d", evaluated, awarded)
		})
		if addErr != nil {
			log.Printf("[EngageScheduler] Invalid ENGAGE_CRON (%q): %v", cfg.CronSchedule, addErr)
			return
		}
		engageSchedulerCron.Start()
		log.Printf("[EngageScheduler] Started daily streak & badge scheduler (%s %s)", cfg.CronSchedule, cfg.TimeZone)
	})
}
