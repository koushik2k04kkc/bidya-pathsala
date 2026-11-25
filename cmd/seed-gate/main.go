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
	fmt.Println("🌱 Seeding Demo Data for Smart Gate Check-In (QR Attendance)")
	fmt.Println("================================================================")

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("Configuration load error: %v", err)
	}

	db, err := database.Connect(cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("Database connection error: %v", err)
	}

	if err := database.Migrate(db); err != nil {
		log.Fatalf("Database migration error: %v", err)
	}

	// 1. Seed Admin User: admin@vidyapathsala.edu.bd / Admin@123
	adminEmail := "admin@vidyapathsala.edu.bd"
	adminPass := "Admin@123"
	adminHash, _ := utils.HashPassword(adminPass)

	var adminUser models.User
	if err := db.Where("email = ?", adminEmail).First(&adminUser).Error; err != nil {
		adminUser = models.User{
			Name:         "Campus Administrator",
			Email:        adminEmail,
			PasswordHash: adminHash,
			Role:         models.RoleAdmin,
			IsActive:     true,
		}
		if err := db.Create(&adminUser).Error; err != nil {
			log.Fatalf("Failed to seed admin: %v", err)
		}
		fmt.Printf("✅ Created Admin User: %s (Password: %s)\n", adminEmail, adminPass)
	} else {
		fmt.Printf("ℹ️  Admin User exists: %s\n", adminEmail)
	}

	// 2. Seed 2 Gate Staff Users: gate1@vidyapathsala.edu.bd and gate2@vidyapathsala.edu.bd / Gate@123
	gateStaffPass := "Gate@123"
	gateStaffHash, _ := utils.HashPassword(gateStaffPass)

	gateStaffAccounts := []struct {
		Name  string
		Email string
	}{
		{"Main Gate Scanner 1", "gate1@vidyapathsala.edu.bd"},
		{"East Gate Scanner 2", "gate2@vidyapathsala.edu.bd"},
	}

	for _, g := range gateStaffAccounts {
		var u models.User
		if err := db.Where("email = ?", g.Email).First(&u).Error; err != nil {
			u = models.User{
				Name:         g.Name,
				Email:        g.Email,
				PasswordHash: gateStaffHash,
				Role:         models.RoleGateStaff,
				IsActive:     true,
			}
			if err := db.Create(&u).Error; err != nil {
				log.Fatalf("Failed to seed gate staff %s: %v", g.Email, err)
			}
			fmt.Printf("✅ Created Gate Staff User: %s (Password: %s)\n", g.Email, gateStaffPass)
		} else {
			fmt.Printf("ℹ️  Gate Staff User exists: %s\n", g.Email)
		}
	}

	// 3. Class 10 with Section A and Section B
	var class models.Class
	if err := db.Where("name = ?", "Class 10").First(&class).Error; err != nil {
		class = models.Class{Name: "Class 10"}
		if err := db.Create(&class).Error; err != nil {
			log.Fatalf("Failed to create Class 10: %v", err)
		}
		fmt.Println("✅ Created Class: Class 10")
	} else {
		fmt.Println("ℹ️  Class exists: Class 10")
	}

	var secA, secB models.Section
	if err := db.Where("name = ? AND class_id = ?", "A", class.ID).First(&secA).Error; err != nil {
		secA = models.Section{Name: "A", ClassID: class.ID}
		if err := db.Create(&secA).Error; err != nil {
			log.Fatalf("Failed to create Section A: %v", err)
		}
		fmt.Println("✅ Created Section: A")
	}
	if err := db.Where("name = ? AND class_id = ?", "B", class.ID).First(&secB).Error; err != nil {
		secB = models.Section{Name: "B", ClassID: class.ID}
		if err := db.Create(&secB).Error; err != nil {
			log.Fatalf("Failed to create Section B: %v", err)
		}
		fmt.Println("✅ Created Section: B")
	}

	// 4. Seed 15 Students (Rolls 1001..1015)
	studentRawDefs := []struct {
		Roll          string
		Name          string
		Section       *models.Section
		GuardianPhone string
		IsInactive    bool
		MissingPhoto  bool
		LongName      bool
	}{
		{"1001", "Rahim Ahmed", &secA, "01711000001", false, false, false},
		{"1002", "Karim Hossain", &secA, "01711000002", false, false, false}, // Absent row seeded below
		{"1003", "Sumaiya Akter", &secA, "01811000003", false, false, false}, // Absent row seeded below
		{"1004", "Farhana Islam", &secA, "01911000004", false, false, false},
		{"1005", "Tanvir Hasan", &secA, "01711000005", false, true, false}, // Missing photo test
		{"1006", "Sadia Sultana", &secA, "01811000006", false, false, false},
		{"1007", "Naimur Rahman", &secA, "01911000007", false, false, false},
		{"1008", "Mohammad Shamsur Rahman Chowdhury Bin Abdul Karim", &secA, "01711000008", false, false, true}, // Very long name test
		{"1009", "Mehedi Hasan", &secB, "01811000009", false, false, false},
		{"1010", "Afsana Mimi", &secB, "01911000010", false, false, false},
		{"1011", "Zubair Al Mahmud", &secB, "01711000011", false, false, false},
		{"1012", "Fariha Tasnim", &secB, "01811000012", false, false, false},
		{"1013", "Sakib Al Hasan", &secB, "01911000013", false, false, false},
		{"1014", "Nusrat Jahan", &secB, "01711000014", false, false, false},
		{"1015", "Habibullah Khan", &secB, "01811000015", true, false, false}, // Inactive account test
	}

	gateCfg, _ := services.LoadGateConfig()
	todayDate := gateCfg.TodayDate(time.Now())
	studentDefaultPass := "Student@123"
	studentDefaultHash, _ := utils.HashPassword(studentDefaultPass)

	for _, s := range studentRawDefs {
		email := fmt.Sprintf("student%s@vidyapathsala.edu.bd", s.Roll)

		var u models.User
		if err := db.Where("email = ?", email).First(&u).Error; err != nil {
			u = models.User{
				Name:         s.Name,
				Email:        email,
				PasswordHash: studentDefaultHash,
				Role:         models.RoleStudent,
				IsActive:     !s.IsInactive,
			}
			if err := db.Create(&u).Error; err != nil {
				log.Fatalf("Failed to create user %s: %v", email, err)
			}
		} else {
			// Update active status if needed
			if u.IsActive != (!s.IsInactive) {
				u.IsActive = !s.IsInactive
				db.Save(&u)
			}
		}

		photoPath := ""
		if !s.MissingPhoto {
			photoPath = "web/static/img/student-placeholder.png"
		}

		var st models.Student
		if err := db.Where("user_id = ?", u.ID).First(&st).Error; err != nil {
			st = models.Student{
				UserID:        u.ID,
				RollNumber:    s.Roll,
				ClassID:       class.ID,
				SectionID:     s.Section.ID,
				Photo:         photoPath,
				GuardianName:  "Guardian of " + s.Name,
				GuardianPhone: s.GuardianPhone,
				GuardianEmail: fmt.Sprintf("parent%s@example.com", s.Roll),
			}
			if err := db.Create(&st).Error; err != nil {
				log.Fatalf("Failed to create student %s: %v", s.Roll, err)
			}
		} else {
			st.ClassID = class.ID
			st.SectionID = s.Section.ID
			st.RollNumber = s.Roll
			st.Photo = photoPath
			st.GuardianPhone = s.GuardianPhone
			db.Save(&st)
		}

		// Ensure QR record exists
		var sqr models.StudentQR
		if err := db.Where("student_id = ?", st.ID).First(&sqr).Error; err != nil {
			sqr = models.StudentQR{
				StudentID: st.ID,
				Version:   1,
			}
			db.Create(&sqr)
		}

		// Seed manual absent attendance for Roll 1002 and 1003
		if s.Roll == "1002" || s.Roll == "1003" {
			var att models.Attendance
			if err := db.Where("student_id = ? AND date = ?", st.ID, todayDate).First(&att).Error; err != nil {
				att = models.Attendance{
					StudentID: st.ID,
					Date:      todayDate,
					Status:    models.AttendanceStatusAbsent,
				}
				if err := db.Create(&att).Error; nil == err {
					fmt.Printf("   📌 Seeded morning absent attendance row for Roll %s (to test absent->present flip)\n", s.Roll)
				}
			}
		}
	}

	fmt.Println("✅ Successfully seeded 15 students across Sections A and B.")
	fmt.Println()
	fmt.Println("================================================================")
	fmt.Println("🔑 DEMO LOGIN CREDENTIALS")
	fmt.Println("================================================================")
	fmt.Println("1. Admin Account:")
	fmt.Printf("   Email:    %s\n", adminEmail)
	fmt.Printf("   Password: %s\n\n", adminPass)

	fmt.Println("2. Gate Staff Accounts:")
	for _, g := range gateStaffAccounts {
		fmt.Printf("   Email:    %s\n", g.Email)
		fmt.Printf("   Password: %s\n", gateStaffPass)
	}
	fmt.Println()

	fmt.Println("3. Student Accounts (Sample):")
	fmt.Println("   Email:    student1001@vidyapathsala.edu.bd (Active)")
	fmt.Println("   Email:    student1002@vidyapathsala.edu.bd (Marked Absent this morning)")
	fmt.Println("   Email:    student1005@vidyapathsala.edu.bd (No Photo)")
	fmt.Println("   Email:    student1008@vidyapathsala.edu.bd (Very Long Name)")
	fmt.Println("   Email:    student1015@vidyapathsala.edu.bd (Inactive Account)")
	fmt.Printf("   Password: %s (for all students)\n\n", studentDefaultPass)

	fmt.Println("4. Ready-to-Use QR Tokens (Copy & Paste directly into /gate Manual Input):")
	for _, roll := range []string{"1001", "1002", "1008", "1015"} {
		var st models.Student
		if err := db.Where("roll_number = ?", roll).First(&st).Error; err == nil {
			var sqr models.StudentQR
			db.Where("student_id = ?", st.ID).First(&sqr)
			ver := sqr.Version
			if ver == 0 {
				ver = 1
			}
			tok, _ := services.GenerateToken(st.ID, ver, gateCfg.QRSecret, gateCfg.QRPrefix)
			desc := "Normal check-in"
			if roll == "1002" {
				desc = "Seeded Absent this morning -> flips to Present"
			} else if roll == "1008" {
				desc = "Very long name layout test"
			} else if roll == "1015" {
				desc = "Inactive account -> 422 error test"
			}
			fmt.Printf("   👉 Roll %s [%s]:\n      %s\n\n", roll, desc, tok)
		}
	}

	fmt.Println("================================================================")
	fmt.Println("🚀 HOW TO TEST SMART GATE CHECK-IN")
	fmt.Println("================================================================")
	fmt.Println("Step 1: Start backend server: go run cmd/server/main.go")
	fmt.Println("Step 2: Log in as admin and visit http://localhost:8080/gate/cards")
	fmt.Println("Step 3: Select 'Class 10 (Section A)' and click 'Download Batch ID Cards (A4 PDF)'.")
	fmt.Println("Step 4: Log in as gate staff (gate1@vidyapathsala.edu.bd / Gate@123)")
	fmt.Println("Step 5: Visit http://localhost:8080/gate and start camera scanner, or paste tokens into manual input.")
	fmt.Println("Step 6: Observe instant attendance marking, green/amber/red result cards, and arrival alerts!")
	fmt.Println("================================================================")
}
