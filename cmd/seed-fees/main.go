package main

import (
	"fmt"
	"log"
	"time"

	"github.com/user/vidya-pathsala/internal/config"
	"github.com/user/vidya-pathsala/internal/database"
	"github.com/user/vidya-pathsala/internal/models"
	_ "github.com/user/vidya-pathsala/internal/models"
	"github.com/user/vidya-pathsala/internal/utils"
	"gorm.io/gorm/clause"
)

func main() {
	fmt.Println("================================================================")
	fmt.Println("💳 Seeding Data for Fee Receipts & Online Payment (BDT)")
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

	// Ensure Admin
	adminHash, _ := utils.HashPassword(cfg.AdminPassword)
	var admin models.User
	if err := db.Where("email = ?", cfg.AdminEmail).First(&admin).Error; err != nil {
		admin = models.User{
			Name:         "System Administrator",
			Email:        cfg.AdminEmail,
			PasswordHash: adminHash,
			Role:         models.RoleAdmin,
			IsActive:     true,
		}
		db.Create(&admin)
	}

	// Dedicated class & section
	var cls models.Class
	if err := db.Where("name = ?", "Class 8 Fees").First(&cls).Error; err != nil {
		cls = models.Class{Name: "Class 8 Fees"}
		if err := db.Create(&cls).Error; err != nil {
			log.Fatalf("Failed creating class: %v", err)
		}
	}
	var secA models.Section
	if err := db.Where("name = ? AND class_id = ?", "Section A", cls.ID).First(&secA).Error; err != nil {
		secA = models.Section{Name: "Section A", ClassID: cls.ID}
		db.Create(&secA)
	}

	// Active fee structure (2500 BDT / month, due day 10)
	fs := models.FeeStructure{
		ClassID:       cls.ID,
		MonthlyAmount: 2500,
		DueDay:        10,
		IsActive:      true,
	}
	db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "class_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"monthly_amount", "due_day", "is_active"}),
	}).Create(&fs)

	stPassHash, _ := utils.HashPassword("Student123!")
	fixtures := []struct {
		Email  string
		Name   string
		Roll   string
		Gender string
	}{
		{"fee.student1@bidyapathsala.com", "Arafat Rahman", "F801", "male"},
		{"fee.student2@bidyapathsala.com", "Nusrat Jahan", "F802", "female"},
		{"fee.student3@bidyapathsala.com", "Tanvir Hasan", "F803", "male"},
	}

	var students []models.Student
	for _, fx := range fixtures {
		var u models.User
		if err := db.Where("email = ?", fx.Email).First(&u).Error; err != nil {
			u = models.User{
				Name:         fx.Name,
				Email:        fx.Email,
				PasswordHash: stPassHash,
				Role:         models.RoleStudent,
				IsActive:     true,
			}
			db.Create(&u)
		}
		var st models.Student
		if err := db.Where("user_id = ?", u.ID).First(&st).Error; err != nil {
			adm := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)
			st = models.Student{
				UserID:        u.ID,
				RollNumber:    fx.Roll,
				ClassID:       cls.ID,
				SectionID:     secA.ID,
				Gender:        fx.Gender,
				GuardianEmail: "guardian." + fx.Roll + "@example.com",
				GuardianPhone: "01711000" + fx.Roll[1:],
				AdmissionDate: &adm,
			}
			db.Create(&st)
		}
		students = append(students, st)
	}

	// Create mixed paid, partial, due, overdue fees for 2026 (months 1..4) idempotently
	now := time.Now().UTC()
	createdFees := 0
	for sIdx, st := range students {
		for m := 1; m <= 4; m++ {
			var existing models.Fee
			if db.Where("student_id = ? AND month = ? AND year = ?", st.ID, m, 2026).First(&existing).Error == nil {
				continue
			}
			dueDate := time.Date(2026, time.Month(m), 10, 0, 0, 0, 0, time.UTC)
			if m == 4 {
				// Overdue in past compared to now if in 2026, keep Apr 2026 overdue + May upcoming/due
				dueDate = now.AddDate(0, 0, 15)
			}
			var paidAmt float64
			status := models.FeeStatusDue
			var paidAt *time.Time
			switch {
			case m == 1:
				paidAmt = 2500
				status = models.FeeStatusPaid
				t := dueDate.AddDate(0, 0, -2)
				paidAt = &t
			case m == 2 && sIdx == 0:
				paidAmt = 1000
				status = models.FeeStatusPartial
			case m == 3:
				// Guaranteed past due_date for overdue alerts test
				dueDate = now.AddDate(0, 0, -20)
				paidAmt = 0
				status = models.FeeStatusDue
			default:
				paidAmt = 0
				status = models.FeeStatusDue
			}
			f := models.Fee{
				StudentID:  st.ID,
				Month:      m,
				Year:       2026,
				Amount:     2500,
				PaidAmount: paidAmt,
				DueDate:    &dueDate,
				Status:     status,
				PaidAt:     paidAt,
			}
			if err := db.Create(&f).Error; err == nil {
				createdFees++
			}
		}
	}

	fmt.Printf("✅ Seeded Fee Structure (৳%.2f/month) and %d new fee invoice(s) for Class 8 Fees.\n", fs.MonthlyAmount, createdFees)
	fmt.Println("🔑 Demo Logins:")
	fmt.Printf("   Admin:   %s / %s\n", cfg.AdminEmail, cfg.AdminPassword)
	fmt.Println("   Student: fee.student1@bidyapathsala.com / Student123!")
	fmt.Println("   Student: fee.student2@bidyapathsala.com / Student123!")
	fmt.Println("   Demo OTP: 123456 (Magic phones: ...0000 fail, ...1111 cancel, ...9999 expire)")
}
