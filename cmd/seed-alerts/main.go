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
	fmt.Println("==================================================")
	fmt.Println("🌱 Seeding Demo Data for Parent Alert Engine")
	fmt.Println("==================================================")

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("Configuration error: %v", err)
	}

	db, err := database.Connect(cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("Database connection error: %v", err)
	}

	if err := database.Migrate(db); err != nil {
		log.Fatalf("Migration error: %v", err)
	}

	// 1. Ensure Default Admin User exists
	adminEmail := cfg.AdminEmail
	if adminEmail == "" {
		adminEmail = "admin@bidyapathsala.com"
	}
	adminPassword := cfg.AdminPassword
	if adminPassword == "" {
		adminPassword = "Admin123456!"
	}
	adminHash, _ := utils.HashPassword(adminPassword)

	var adminUser models.User
	if err := db.Where("email = ?", adminEmail).First(&adminUser).Error; err != nil {
		adminUser = models.User{
			Name:         "System Administrator",
			Email:        adminEmail,
			PasswordHash: adminHash,
			Role:         models.RoleAdmin,
			IsActive:     true,
		}
		if err := db.Create(&adminUser).Error; err != nil {
			log.Printf("Admin creation note: %v\n", err)
		}
	}

	// 2. Create Demo Class and Section
	var class models.Class
	if err := db.Where("name = ?", "Class 9 - Alerts Demo").First(&class).Error; err != nil {
		class = models.Class{Name: "Class 9 - Alerts Demo"}
		if err := db.Create(&class).Error; err != nil {
			log.Fatalf("Failed to create class: %v", err)
		}
	}

	var section models.Section
	if err := db.Where("name = ? AND class_id = ?", "Section A", class.ID).First(&section).Error; err != nil {
		section = models.Section{Name: "Section A", ClassID: class.ID}
		if err := db.Create(&section).Error; err != nil {
			log.Fatalf("Failed to create section: %v", err)
		}
	}

	// 3. Define 10 Students with intentional contact variants & attendance profiles
	studentDefs := []struct {
		Name          string
		Roll          string
		Email         string
		GuardianName  string
		GuardianEmail string
		GuardianPhone string
		AttendancePct float64 // target attendance over 20 school days
		OverdueMonths []int   // overdue fee months (e.g. 9, 10)
		HasFutureFee  bool
	}{
		// 1: Good attendance (90%), fees paid
		{"Karim Hossain", "901", "student.alert.01@bidyapathsala.com", "Hossain Ali", "parent.01@bidyapathsala.com", "01711000001", 90.0, nil, false},
		// 2: Good attendance (85%), fees paid
		{"Nusrat Jahan", "902", "student.alert.02@bidyapathsala.com", "Jahanara Begum", "parent.02@bidyapathsala.com", "01711000002", 85.0, nil, false},
		// 3: Boundary test: EXACTLY 75% attendance (15/20 present) -> Should NOT get attendance alert
		{"Tanvir Ahmed", "903", "student.alert.03@bidyapathsala.com", "Ahmed Kabir", "parent.03@bidyapathsala.com", "01711000003", 75.0, nil, true},
		// 4: Low attendance (60%), 1 overdue fee
		{"Sadia Islam", "904", "student.alert.04@bidyapathsala.com", "Rafiqul Islam", "parent.04@bidyapathsala.com", "01711000004", 60.0, []int{10}, false},
		// 5: Low attendance (50%), 2 overdue fees combined (Sep + Oct)
		{"Farhan Labib", "905", "student.alert.05@bidyapathsala.com", "Labib Rahman", "parent.05@bidyapathsala.com", "01711000005", 50.0, []int{9, 10}, false},
		// 6: Low attendance (40%), overdue fee. Missing email, valid phone
		{"Ayesha Siddiqua", "906", "student.alert.06@bidyapathsala.com", "Abu Bakar", "", "01711000006", 40.0, []int{10}, false},
		// 7: Low attendance (55%), overdue fee. Valid email, invalid phone
		{"Tahmid Hasan", "907", "student.alert.07@bidyapathsala.com", "Kamal Hasan", "parent.07@bidyapathsala.com", "01234invalid", 55.0, []int{10}, false},
		// 8: Low attendance (35%), overdue fee. BOTH email and phone missing
		{"Mehedi Miraj", "908", "student.alert.08@bidyapathsala.com", "Miraj Uddin", "", "", 35.0, []int{10}, false},
		// 9: Good attendance (95%), overdue fee (Oct). Gets fee alert ONLY
		{"Tasnim Zarina", "909", "student.alert.09@bidyapathsala.com", "Zarina Akter", "parent.09@bidyapathsala.com", "01711000009", 95.0, []int{10}, false},
		// 10: Low attendance (50%), all fees paid. Gets attendance alert ONLY
		{"Arif Chowdhury", "910", "student.alert.10@bidyapathsala.com", "Chowdhury Miah", "parent.10@bidyapathsala.com", "01711000010", 50.0, nil, false},
	}

	studentPassHash, _ := utils.HashPassword("Student123456!")
	createdStudents := make([]models.Student, 0, len(studentDefs))

	for _, sd := range studentDefs {
		var user models.User
		if err := db.Where("email = ?", sd.Email).First(&user).Error; err != nil {
			user = models.User{
				Name:         sd.Name,
				Email:        sd.Email,
				PasswordHash: studentPassHash,
				Role:         models.RoleStudent,
				IsActive:     true,
			}
			if err := db.Create(&user).Error; err != nil {
				log.Fatalf("Failed to create student user %s: %v", sd.Email, err)
			}
		}

		var st models.Student
		if err := db.Where("user_id = ?", user.ID).First(&st).Error; err != nil {
			st = models.Student{
				UserID:        user.ID,
				RollNumber:    sd.Roll,
				ClassID:       class.ID,
				SectionID:     section.ID,
				GuardianName:  sd.GuardianName,
				GuardianEmail: sd.GuardianEmail,
				GuardianPhone: sd.GuardianPhone,
			}
			if err := db.Create(&st).Error; err != nil {
				log.Fatalf("Failed to create student record: %v", err)
			}
		} else {
			// Update guardian contact details if already existing to match demo
			st.GuardianName = sd.GuardianName
			st.GuardianEmail = sd.GuardianEmail
			st.GuardianPhone = sd.GuardianPhone
			db.Save(&st)
		}
		createdStudents = append(createdStudents, st)
	}
	fmt.Printf("✅ Created/verified %d demo students with intentional contact variations.\n", len(createdStudents))

	// 4. Generate 20 School Days of Attendance over the last 30 days
	loc := services.DhakaLocation()
	now := time.Now().In(loc)
	todayMidnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)

	var schoolDays []time.Time
	for d := 28; d >= 1 && len(schoolDays) < 20; d-- {
		candidate := todayMidnight.AddDate(0, 0, -d)
		// Skip weekends (Friday & Saturday in Bangladesh school system)
		if candidate.Weekday() != time.Friday && candidate.Weekday() != time.Saturday {
			schoolDays = append(schoolDays, candidate)
		}
	}

	for idx, st := range createdStudents {
		targetPct := studentDefs[idx].AttendancePct
		// Calculate how many days should be present out of 20
		presentCount := int((targetPct / 100.0) * float64(len(schoolDays)))

		for dayIdx, sDate := range schoolDays {
			status := models.AttendanceStatusAbsent
			if dayIdx < presentCount {
				status = models.AttendanceStatusPresent
			}

			var att models.Attendance
			if err := db.Where("student_id = ? AND date = ?", st.ID, sDate).First(&att).Error; err != nil {
				att = models.Attendance{
					StudentID: st.ID,
					Date:      sDate,
					Status:    status,
					Source:    models.AttendanceSourceManual,
				}
				db.Create(&att)
			} else {
				att.Status = status
				db.Save(&att)
			}
		}
	}
	fmt.Printf("✅ Seeded 20 days of historical attendance per student (Good: 85-95%%, Boundary: 75%%, Low: 35-60%%).\n")

	// 5. Seed Fees (Paid, Future Due, and Overdue)
	year := now.Year()
	pastDueDate := todayMidnight.AddDate(0, 0, -15) // 15 days overdue
	futureDueDate := todayMidnight.AddDate(0, 0, 15) // due in 15 days

	for idx, st := range createdStudents {
		sd := studentDefs[idx]

		// Regular paid month (August)
		var feePaid models.Fee
		if err := db.Where("student_id = ? AND month = ? AND year = ?", st.ID, 8, year).First(&feePaid).Error; err != nil {
			paidAt := pastDueDate.AddDate(0, -1, 0)
			feePaid = models.Fee{
				StudentID:  st.ID,
				Month:      8,
				Year:       year,
				Amount:     1200,
				PaidAmount: 1200,
				Status:     models.FeeStatusPaid,
				DueDate:    &pastDueDate,
				PaidAt:     &paidAt,
			}
			db.Create(&feePaid)
		}

		// Future fee if configured
		if sd.HasFutureFee {
			var feeFuture models.Fee
			if err := db.Where("student_id = ? AND month = ? AND year = ?", st.ID, 12, year).First(&feeFuture).Error; err != nil {
				feeFuture = models.Fee{
					StudentID:  st.ID,
					Month:      12,
					Year:       year,
					Amount:     1200,
					PaidAmount: 0,
					Status:     models.FeeStatusDue,
					DueDate:    &futureDueDate,
				}
				db.Create(&feeFuture)
			}
		}

		// Overdue months
		for _, m := range sd.OverdueMonths {
			var feeOverdue models.Fee
			if err := db.Where("student_id = ? AND month = ? AND year = ?", st.ID, m, year).First(&feeOverdue).Error; err != nil {
				mDueDate := pastDueDate.AddDate(0, -(10 - m), 0)
				feeOverdue = models.Fee{
					StudentID:  st.ID,
					Month:      m,
					Year:       year,
					Amount:     1200,
					PaidAmount: 0,
					Status:     models.FeeStatusDue,
					DueDate:    &mDueDate,
				}
				db.Create(&feeOverdue)
			}
		}
	}
	fmt.Println("✅ Seeded fee records (Paid, Future due, and Overdue).")

	fmt.Println("\n==================================================")
	fmt.Println("📋 Seeding Complete! Credentials & Testing Guide:")
	fmt.Println("--------------------------------------------------")
	fmt.Printf("👨‍💼 Administrator Login:\n   Email:    %s\n   Password: %s\n", adminEmail, adminPassword)
	fmt.Println("--------------------------------------------------")
	fmt.Println("🎯 What to verify on http://localhost:8080/alerts:")
	fmt.Println("1. Click '⚡ Run Check Now':")
	fmt.Println("   - Students 4, 5, 6, 7, 8, 10 get low attendance alerts.")
	fmt.Println("   - Student 3 (75.0% boundary) and Students 1, 2, 9 (>75%) do NOT get attendance alerts.")
	fmt.Println("   - Students 4, 5, 6, 7, 8, 9 get overdue fee alerts.")
	fmt.Println("   - Student 5 has 2 months overdue (Sep, Oct) combined into ONE daily fee alert.")
	fmt.Println("   - Student 6 email is 'skipped' (missing email), SMS is sent.")
	fmt.Println("   - Student 7 SMS is 'skipped' (invalid phone), email is sent.")
	fmt.Println("   - Student 8 both email & SMS are 'skipped' (missing contacts).")
	fmt.Println("2. Click 'Run Check Now' a second time:")
	fmt.Println("   - Exactly 0 new alerts created (dedup prevents all duplicates).")
	fmt.Println("==================================================")
}
