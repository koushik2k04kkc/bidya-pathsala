package main

import (
	"fmt"
	"log"
	"time"

	"github.com/user/vidya-pathsala/internal/config"
	"github.com/user/vidya-pathsala/internal/database"
	"github.com/user/vidya-pathsala/internal/models"
	_ "github.com/user/vidya-pathsala/internal/models"
	"github.com/user/vidya-pathsala/internal/services"
	"github.com/user/vidya-pathsala/internal/utils"
)

func main() {
	fmt.Println("================================================================")
	fmt.Println("🎫 Seeding Demo Data for Visitor Gate Pass")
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

	adminHash, _ := utils.HashPassword(cfg.AdminPassword)
	var admin models.User
	if err := db.Where("email = ?", cfg.AdminEmail).First(&admin).Error; err != nil {
		admin = models.User{Name: "System Administrator", Email: cfg.AdminEmail, PasswordHash: adminHash, Role: models.RoleAdmin, IsActive: true}
		db.Create(&admin)
	}

	loc := services.DhakaLocation()
	now := time.Now().In(loc)

	seeds := []struct {
		Name        string
		Phone       string
		IDType      string
		RawID       string
		Org         string
		Purpose     string
		HostNote    string
		Status      string
		FromOffset  time.Duration
		UntilOffset time.Duration
		InOffset    *time.Duration
		OutOffset   *time.Duration
	}{
		{"Abdul Hamid", "01711001001", "NID", "1978123456784321", "Parent", "Admissions Inquiry", "Admissions Office", models.VisitorPassStatusIssued, -15 * time.Minute, 8 * time.Hour, nil, nil},
		{"Nasrin Akter", "01711001002", "NID", "1985987654328812", "Guardian", "Fee Payment & Meeting", "Accounts Office", models.VisitorPassStatusCheckedIn, -1 * time.Hour, 6 * time.Hour, durPtr(-45 * time.Minute), nil},
		{"Rashed Chowdhury", "01711001003", "Passport", "BP0987651123", "Sylhet Book House", "Library Book Delivery", "Central Library", models.VisitorPassStatusCheckedIn, -6 * time.Hour, -30 * time.Minute, durPtr(-5 * time.Hour), nil}, // Overstay!
		{"Mahfuzur Rahman", "01711001004", "NID", "1982001122337744", "Board Inspector", "Lab Equipment Audit", "Science Building", models.VisitorPassStatusCheckedOut, -5 * time.Hour, 2 * time.Hour, durPtr(-4 * time.Hour), durPtr(-2 * time.Hour)},
		{"Shafiqul Islam", "01711001005", "DrivingLicense", "DL8877669901", "Vendor", "Cancelled Delivery", "Gate Desk", models.VisitorPassStatusCancelled, -2 * time.Hour, 4 * time.Hour, nil, nil},
	}

	for _, s := range seeds {
		var vis models.Visitor
		if err := db.Where("phone = ?", s.Phone).First(&vis).Error; err != nil {
			vis = models.Visitor{
				Name:           s.Name,
				Phone:          s.Phone,
				IDType:         s.IDType,
				IDNumberMasked: services.MaskIDNumber(s.RawID),
				Organization:   s.Org,
			}
			db.Create(&vis)
		}

		var cnt int64
		db.Model(&models.VisitorPass{}).Where("visitor_id = ? AND purpose = ?", vis.ID, s.Purpose).Count(&cnt)
		if cnt > 0 {
			continue
		}

		var inAt, outAt *time.Time
		if s.InOffset != nil {
			t := now.Add(*s.InOffset)
			inAt = &t
		}
		if s.OutOffset != nil {
			t := now.Add(*s.OutOffset)
			outAt = &t
		}

		vp := models.VisitorPass{
			PassNumber:   fmt.Sprintf("TEMP-%d", time.Now().UnixNano()),
			VisitorID:    vis.ID,
			Purpose:      s.Purpose,
			HostType:     models.VisitorHostOffice,
			HostNote:     s.HostNote,
			ValidFrom:    now.Add(s.FromOffset),
			ValidUntil:   now.Add(s.UntilOffset),
			CheckedInAt:  inAt,
			CheckedOutAt: outAt,
			Status:       s.Status,
			Version:      1,
			IssuedBy:     admin.ID,
		}
		if err := db.Create(&vp).Error; err == nil {
			vp.PassNumber = models.FormatVisitorPassNumber(now.Year(), vp.ID)
			db.Model(&vp).Update("pass_number", vp.PassNumber)

			if inAt != nil {
				db.Create(&models.VisitorLog{PassID: &vp.ID, Action: models.VisitorLogCheckIn, ScannedBy: admin.ID, At: *inAt, Note: "Seeded check-in"})
			}
			if outAt != nil {
				db.Create(&models.VisitorLog{PassID: &vp.ID, Action: models.VisitorLogCheckOut, ScannedBy: admin.ID, At: *outAt, Note: "Seeded check-out"})
			}
		}
	}

	fmt.Println("✅ Seeded 5 Visitor Gate Passes (Issued, Inside, Overstay Inside, Checked Out, Cancelled).")
}

func durPtr(d time.Duration) *time.Duration { return &d }
