package services

import (
	"log"
	"sync"
	"time"

	"github.com/robfig/cron/v3"
	"gorm.io/gorm"
)

var (
	schedulerOnce sync.Once
	activeCron    *cron.Cron
	cronMu        sync.Mutex
	isExecuting   bool
)

// StartAlertScheduler initializes and starts the recurring parent alert engine cron job.
// It is protected by sync.Once to ensure idempotent execution even if called multiple times.
// Schedule uses ALERT_CRON evaluated in the Asia/Dhaka timezone.
func StartAlertScheduler(db *gorm.DB) {
	schedulerOnce.Do(func() {
		if db == nil {
			log.Println("[AlertScheduler] Database connection is nil; skipping scheduler initialization.")
			return
		}

		cfg := LoadAlertConfig()
		if !cfg.AlertsEnabled {
			log.Println("[AlertScheduler] ALERTS_ENABLED=false: Parent alert scheduler is disabled.")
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

		repo := NewGORMAlertRepository(db)
		emailNotif, smsNotif := BuildNotifiers(cfg)
		svc := NewAlertService(repo, cfg, emailNotif, smsNotif)

		scheduleSpec := cfg.AlertCron
		if scheduleSpec == "" {
			scheduleSpec = DefaultAlertCron
		}

		_, err := c.AddFunc(scheduleSpec, func() {
			cronMu.Lock()
			if isExecuting {
				cronMu.Unlock()
				log.Println("[AlertScheduler] Previous alert run is still executing; skipping this tick.")
				return
			}
			isExecuting = true
			cronMu.Unlock()

			defer func() {
				cronMu.Lock()
				isExecuting = false
				cronMu.Unlock()

				if r := recover(); r != nil {
					log.Printf("[AlertScheduler:panic] Recovered from alert job panic: %v\n", r)
				}
			}()

			now := time.Now()
			log.Printf("[AlertScheduler] Starting scheduled parent alert check at %s (%s)...\n",
				now.In(loc).Format("2006-01-02 15:04:05 MST"), loc.String())

			summary, runErr := svc.RunAll(now)
			if runErr != nil {
				log.Printf("[AlertScheduler:error] Alert run finished with error: %v\n", runErr)
			} else {
				log.Printf("[AlertScheduler:summary] Completed: created=%d, sent=%d, failed=%d, skipped=%d, dups_prevented=%d\n",
					summary.Created, summary.Sent, summary.Failed, summary.Skipped, summary.DuplicatesPrevented)
			}
		})

		if err != nil {
			log.Printf("[AlertScheduler:error] Failed to register cron schedule %q: %v\n", scheduleSpec, err)
			return
		}

		c.Start()
		activeCron = c
		log.Printf("[AlertScheduler] Started parent alert scheduler with cron %q in timezone %s.\n",
			scheduleSpec, loc.String())
	})
}

// StopAlertScheduler gracefully stops the background cron runner (useful in tests/shutdown).
func StopAlertScheduler() {
	if activeCron != nil {
		ctx := activeCron.Stop()
		<-ctx.Done()
		activeCron = nil
	}
}
