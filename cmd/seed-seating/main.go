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
)

func main() {
	fmt.Println("==================================================")
	fmt.Println("🌱 Seeding Demo Data for Exam Seating Plan Generator")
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
			log.Printf("Admin account creation warning: %v\n", err)
		}
	}

	// 2. Create 3 Classes and 1 Section each
	classNames := []string{"Class 8", "Class 9", "Class 10"}
	classPrefixes := []int{8, 9, 10}
	var createdClasses []models.Class
	var createdSections []models.Section

	for _, cName := range classNames {
		var c models.Class
		if err := db.Where("name = ?", cName).FirstOrCreate(&c, models.Class{
			Name: cName,
		}).Error; err != nil {
			log.Fatalf("Failed to create class %s: %v", cName, err)
		}

		var sec models.Section
		if err := db.Where("name = ? AND class_id = ?", "Section A", c.ID).FirstOrCreate(&sec, models.Section{
			Name:    "Section A",
			ClassID: c.ID,
		}).Error; err != nil {
			log.Fatalf("Failed to create section: %v", err)
		}

		createdClasses = append(createdClasses, c)
		createdSections = append(createdSections, sec)
	}

	// 3. Create 25 Students per class (75 total)
	firstNames := []string{
		"Karim", "Rahim", "Nusrat", "Sadia", "Tanvir",
		"Farhan", "Ayesha", "Tahmid", "Mehedi", "Tasnim",
		"Arif", "Jannat", "Sabbir", "Rifat", "Zubaer",
		"Fahim", "Nadia", "Sohan", "Ishrat", "Arman",
		"Mithun", "Sumaiya", "Rakib", "Fatima", "Shakil",
	}

	studentDefaultPass := "Student123456!"
	studentPassHash, _ := utils.HashPassword(studentDefaultPass)

	for idx, c := range createdClasses {
		prefix := classPrefixes[idx]
		sec := createdSections[idx]
		for i := 1; i <= 25; i++ {
			roll := fmt.Sprintf("%d%03d", prefix, i)
			name := fmt.Sprintf("%s %s (C%d)", firstNames[i-1], "Ahmed", prefix)
			email := fmt.Sprintf("student.%d.%03d@bidyapathsala.com", prefix, i)

			var user models.User
			if err := db.Where("email = ?", email).First(&user).Error; err != nil {
				user = models.User{
					Name:         name,
					Email:        email,
					PasswordHash: studentPassHash,
					Role:         models.RoleStudent,
					IsActive:     true,
				}
				if err := db.Create(&user).Error; err != nil {
					log.Fatalf("Failed to create user %s: %v", email, err)
				}
			}

			var student models.Student
			if err := db.Where("user_id = ?", user.ID).First(&student).Error; err != nil {
				student = models.Student{
					UserID:     user.ID,
					RollNumber: roll,
					ClassID:    c.ID,
					SectionID:  sec.ID,
				}
				if err := db.Create(&student).Error; err != nil {
					log.Fatalf("Failed to create student %s: %v", roll, err)
				}
			}
		}
	}
	fmt.Println("✅ Created 75 active students across Class 8, Class 9, and Class 10 (25 per class).")

	// 4. Create 3 Exams (one per class, same dates, session "2026")
	now := time.Now()
	startDate := now.AddDate(0, 0, 7)
	endDate := now.AddDate(0, 0, 14)

	var createdExams []models.Exam
	for _, c := range createdClasses {
		var exam models.Exam
		examName := fmt.Sprintf("Mid-Term Examination 2026 (%s)", c.Name)
		if err := db.Where("name = ? AND class_id = ?", examName, c.ID).First(&exam).Error; err != nil {
			exam = models.Exam{
				Name:      examName,
				Type:      models.ExamTypeTerm,
				ClassID:   c.ID,
				Session:   "2026",
				StartDate: &startDate,
				EndDate:   &endDate,
			}
			if err := db.Create(&exam).Error; err != nil {
				log.Fatalf("Failed to create exam for %s: %v", c.Name, err)
			}
		}
		createdExams = append(createdExams, exam)
	}
	fmt.Println("✅ Created 3 midterm examinations for session 2026.")

	// 5. Create 4 Exam Halls
	hallsDefs := []struct {
		Name    string
		Rows    int
		Columns int
	}{
		{"Main Auditorium", 5, 6},          // 30
		{"Science Hall", 6, 6},             // 36
		{"Old Building Room 201", 5, 5},    // 25
		{"Library Examination Room", 4, 5}, // 20
	}

	for _, hd := range hallsDefs {
		var hall models.ExamHall
		cap := hd.Rows * hd.Columns
		if err := db.Where("name = ?", hd.Name).First(&hall).Error; err != nil {
			hall = models.ExamHall{
				Name:     hd.Name,
				Rows:     hd.Rows,
				Columns:  hd.Columns,
				Capacity: cap,
				IsActive: true,
			}
			if err := db.Create(&hall).Error; err != nil {
				log.Fatalf("Failed to create hall %s: %v", hd.Name, err)
			}
		}
	}
	fmt.Println("✅ Created 4 exam halls with a combined capacity of 111 seats.")

	fmt.Println("\n==================================================")
	fmt.Println("📋 Seeding Complete! Credentials for Testing:")
	fmt.Println("--------------------------------------------------")
	fmt.Printf("👨‍💼 Administrator:\n   Email:    %s\n   Password: %s\n", adminEmail, adminPassword)
	fmt.Println("--------------------------------------------------")
	fmt.Println("👨‍🎓 Sample Students (Password for all: Student123456!):")
	fmt.Println("   Class 8:  student.8.001@bidyapathsala.com  (Roll: 8001)")
	fmt.Println("   Class 9:  student.9.001@bidyapathsala.com  (Roll: 9001)")
	fmt.Println("   Class 10: student.10.001@bidyapathsala.com (Roll: 10001)")
	fmt.Println("--------------------------------------------------")
	fmt.Println("🚀 Instructions:")
	fmt.Println("1. Start server: go run cmd/server/main.go")
	fmt.Println("2. Visit: http://localhost:8080/seating")
	fmt.Println("3. Log in as admin to generate, view visual grids, and print.")
	fmt.Println("4. Publish plan and log in as student to verify their individual seat.")
	fmt.Println("==================================================")
}
