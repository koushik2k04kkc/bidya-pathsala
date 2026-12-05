package main

import (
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
	fmt.Println("🗒️  Running Idempotent Initial Snapshot for Yearly School Report")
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
	db.Model(&models.YearlyReport{}).Count(&existing)
	if existing > 0 {
		fmt.Printf("ℹ️  Yearly report snapshot already present (%d record(s)). Nothing to do.\n", existing)
		return
	}

	var admin models.User
	if err := db.Where("role = ?", models.RoleAdmin).Order("id ASC").First(&admin).Error; err != nil {
		hash, _ := utils.HashPassword(cfg.AdminPassword)
		admin = models.User{
			Name:         "System Administrator",
			Email:        cfg.AdminEmail,
			PasswordHash: hash,
			Role:         models.RoleAdmin,
			IsActive:     true,
		}
		if err := db.Create(&admin).Error; err != nil {
			log.Fatalf("Failed creating admin user: %v", err)
		}
	}

	meritSvc := services.NewMeritService(services.NewGORMMeritRepository(db), services.LoadMeritConfig())
	analyticsSvc := services.NewAnalyticsService(services.NewGORMAnalyticsRepository(db), meritSvc, services.LoadAnalyticsConfig())
	svc := services.NewYearlyReportService(services.NewGORMYearlyReportRepository(db), meritSvc, analyticsSvc, services.LoadYearlyReportConfig())

	lookups, err := svc.GetLookups()
	if err != nil {
		log.Fatalf("Failed querying sessions: %v", err)
	}
	targetSession := lookups.DefaultSession
	if targetSession == "" {
		targetSession = "2026"
	}

	report, err := svc.GetReport(targetSession, true, admin.ID)
	if err != nil {
		log.Fatalf("Yearly report snapshot generation failed: %v", err)
	}

	fmt.Printf("✅ Generated initial Yearly School Report snapshot #%d for session %s (%d highlight(s), hash=%s)\n",
		report.ReportID, report.Session, len(report.Highlights), report.DataHash)
}
