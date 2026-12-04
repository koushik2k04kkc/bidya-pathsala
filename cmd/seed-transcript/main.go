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
	fmt.Println("🌱 Seeding Demo Data for Auto Transcript & Certificate Generator")
	fmt.Println("================================================================")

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
			log.Printf("Admin creation: %v\n", err)
		} else {
			fmt.Printf("✅ Created Admin User: %s\n", adminEmail)
		}
	} else {
		fmt.Printf("ℹ️  Existing Admin User: %s\n", adminEmail)
	}

	// 2. Class and Section
	var class models.Class
	if err := db.Where("name = ?", "Class 10 - Transcript Demo").First(&class).Error; err != nil {
		class = models.Class{Name: "Class 10 - Transcript Demo"}
		if err := db.Create(&class).Error; err != nil {
			log.Fatalf("Failed to create class: %v", err)
		}
		fmt.Println("✅ Created Class: Class 10 - Transcript Demo")
	}

	var section models.Section
	if err := db.Where("name = ? AND class_id = ?", "Section Padma", class.ID).First(&section).Error; err != nil {
		section = models.Section{Name: "Section Padma", ClassID: class.ID}
		if err := db.Create(&section).Error; err != nil {
			log.Fatalf("Failed to create section: %v", err)
		}
		fmt.Println("✅ Created Section: Section Padma")
	}

	// 3. 6 Core Academic Subjects
	subjectDefs := []struct {
		Name string
		Code string
	}{
		{"Bangla 1st Paper", "BAN101"},
		{"English 1st Paper", "ENG101"},
		{"General Mathematics", "MAT101"},
		{"General Science", "SCI101"},
		{"Social Studies", "SOC101"},
		{"Information & Communication Technology", "ICT101"},
	}

	var subjects []models.Subject
	for _, sd := range subjectDefs {
		var sub models.Subject
		if err := db.Where("code = ? AND class_id = ?", sd.Code, class.ID).First(&sub).Error; err != nil {
			sub = models.Subject{Name: sd.Name, Code: sd.Code, ClassID: class.ID}
			if err := db.Create(&sub).Error; err != nil {
				log.Fatalf("Failed to create subject %s: %v", sd.Code, err)
			}
		}
		subjects = append(subjects, sub)
	}
	fmt.Printf("✅ Ensured %d academic subjects\n", len(subjects))

	// 4. Exams for Session 2026
	startTerm := time.Date(2026, 4, 10, 9, 0, 0, 0, time.UTC)
	endTerm := time.Date(2026, 4, 25, 12, 0, 0, 0, time.UTC)
	var examTerm models.Exam
	if err := db.Where("name = ? AND session = ? AND class_id = ?", "Mid Term Examination 2026", "2026", class.ID).First(&examTerm).Error; err != nil {
		examTerm = models.Exam{
			Name:      "Mid Term Examination 2026",
			Type:      models.ExamTypeTerm,
			ClassID:   class.ID,
			Session:   "2026",
			StartDate: &startTerm,
			EndDate:   &endTerm,
		}
		if err := db.Create(&examTerm).Error; err != nil {
			log.Fatalf("Failed to create examTerm: %v", err)
		}
		fmt.Println("✅ Created Mid Term Examination 2026")
	}

	startFinal := time.Date(2026, 11, 15, 9, 0, 0, 0, time.UTC)
	endFinal := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	var examFinal models.Exam
	if err := db.Where("name = ? AND session = ? AND class_id = ?", "Annual Final Examination 2026", "2026", class.ID).First(&examFinal).Error; err != nil {
		examFinal = models.Exam{
			Name:      "Annual Final Examination 2026",
			Type:      models.ExamTypeFinal,
			ClassID:   class.ID,
			Session:   "2026",
			StartDate: &startFinal,
			EndDate:   &endFinal,
		}
		if err := db.Create(&examFinal).Error; err != nil {
			log.Fatalf("Failed to create examFinal: %v", err)
		}
		fmt.Println("✅ Created Annual Final Examination 2026")
	}

	// 5. 4 Students with Varied Profiles
	type studentSeed struct {
		Name          string
		Email         string
		RollNumber    string
		Gender        string
		DOB           time.Time
		AdmissionDate time.Time
		GuardianName  string
		GuardianPhone string
		GuardianEmail string
		ScoresTerm    []float64 // 6 scores
		ScoresFinal   []float64 // 6 scores
	}

	seeds := []studentSeed{
		{
			Name:          "Tanvir Ahmed",
			Email:         "tanvir.transcript@bidyapathsala.com",
			RollNumber:    "TR-101",
			Gender:        "male",
			DOB:           time.Date(2008, 4, 12, 0, 0, 0, 0, time.UTC),
			AdmissionDate: time.Date(2022, 1, 15, 0, 0, 0, 0, time.UTC),
			GuardianName:  "Rafiqul Islam",
			GuardianPhone: "01711223344",
			GuardianEmail: "rafiq@example.com",
			ScoresTerm:    []float64{82, 78, 88, 85, 76, 92}, // High passed marks
			ScoresFinal:   []float64{86, 80, 92, 88, 82, 95},
		},
		{
			Name:          "Sumaiya Akter",
			Email:         "sumaiya.transcript@bidyapathsala.com",
			RollNumber:    "TR-102",
			Gender:        "female",
			DOB:           time.Date(2008, 9, 25, 0, 0, 0, 0, time.UTC),
			AdmissionDate: time.Date(2022, 1, 15, 0, 0, 0, 0, time.UTC),
			GuardianName:  "Kamal Hossain",
			GuardianPhone: "01811223344",
			GuardianEmail: "kamal@example.com",
			ScoresTerm:    []float64{94, 91, 98, 95, 89, 97}, // Top GPA 5.0 candidate
			ScoresFinal:   []float64{96, 92, 100, 98, 92, 99},
		},
		{
			Name:          "Rakibul Hasan",
			Email:         "rakibul.transcript@bidyapathsala.com",
			RollNumber:    "TR-103",
			Gender:        "male",
			DOB:           time.Date(2008, 11, 5, 0, 0, 0, 0, time.UTC),
			AdmissionDate: time.Date(2022, 1, 15, 0, 0, 0, 0, time.UTC),
			GuardianName:  "Anisur Rahman",
			GuardianPhone: "01911223344",
			GuardianEmail: "anis@example.com",
			ScoresTerm:    []float64{70, 65, 22, 60, 55, 75}, // 22 in Math (F grade, triggers GPA 0.00)
			ScoresFinal:   []float64{72, 68, 25, 62, 58, 78}, // Fails in final as well
		},
		{
			Name:          "Shahzada Mohammad Mustafizur Rahman Chowdhury Al-Kaderi",
			Email:         "mustafiz.transcript@bidyapathsala.com",
			RollNumber:    "TR-104",
			Gender:        "male",
			DOB:           time.Date(2008, 6, 18, 0, 0, 0, 0, time.UTC),
			AdmissionDate: time.Date(2024, 1, 10, 0, 0, 0, 0, time.UTC),
			GuardianName:  "Mohammad Shamsul Huda Chowdhury",
			GuardianPhone: "01611223344",
			GuardianEmail: "shamsul@example.com",
			ScoresTerm:    nil, // No exam records (empty records test)
			ScoresFinal:   nil,
		},
	}

	defaultPasswordHash, _ := utils.HashPassword("Student123456!")

	for _, s := range seeds {
		var u models.User
		if err := db.Where("email = ?", s.Email).First(&u).Error; err != nil {
			u = models.User{
				Name:         s.Name,
				Email:        s.Email,
				PasswordHash: defaultPasswordHash,
				Role:         models.RoleStudent,
				IsActive:     true,
			}
			if err := db.Create(&u).Error; err != nil {
				log.Fatalf("Failed to create user %s: %v", s.Email, err)
			}
		}

		var student models.Student
		if err := db.Where("user_id = ?", u.ID).First(&student).Error; err != nil {
			dobCopy := s.DOB
			admCopy := s.AdmissionDate
			student = models.Student{
				UserID:        u.ID,
				RollNumber:    s.RollNumber,
				ClassID:       class.ID,
				SectionID:     section.ID,
				DOB:           &dobCopy,
				Gender:        s.Gender,
				Address:       "Zindabazar, Sylhet, Bangladesh",
				GuardianName:  s.GuardianName,
				GuardianPhone: s.GuardianPhone,
				GuardianEmail: s.GuardianEmail,
				AdmissionDate: &admCopy,
			}
			if err := db.Create(&student).Error; err != nil {
				log.Fatalf("Failed to create student %s: %v", s.RollNumber, err)
			}
			fmt.Printf("✅ Created Student [%s]: %s\n", s.RollNumber, s.Name)
		}

		// Seed Results for Term Exam
		if len(s.ScoresTerm) == len(subjects) {
			for idx, sub := range subjects {
				score := s.ScoresTerm[idx]
				grade, gp := utils.CalculateGradeFromScore(score, 100)
				var res models.Result
				if err := db.Where("student_id = ? AND exam_id = ? AND subject_id = ?", student.ID, examTerm.ID, sub.ID).First(&res).Error; err != nil {
					res = models.Result{
						StudentID:     student.ID,
						ExamID:        examTerm.ID,
						SubjectID:     sub.ID,
						MarksObtained: score,
						FullMarks:     100,
						Grade:         grade,
						GradePoint:    gp,
					}
					_ = db.Create(&res)
				}
			}
		}

		// Seed Results for Final Exam
		if len(s.ScoresFinal) == len(subjects) {
			for idx, sub := range subjects {
				score := s.ScoresFinal[idx]
				grade, gp := utils.CalculateGradeFromScore(score, 100)
				var res models.Result
				if err := db.Where("student_id = ? AND exam_id = ? AND subject_id = ?", student.ID, examFinal.ID, sub.ID).First(&res).Error; err != nil {
					res = models.Result{
						StudentID:     student.ID,
						ExamID:        examFinal.ID,
						SubjectID:     sub.ID,
						MarksObtained: score,
						FullMarks:     100,
						Grade:         grade,
						GradePoint:    gp,
					}
					_ = db.Create(&res)
				}
			}
		}
	}

	// 6. Pre-issue sample document to demonstrate digital audit logging
	cfgDoc := services.LoadTranscriptConfig()
	repo := services.NewGORMTranscriptRepository(db)
	svc := services.NewTranscriptService(repo, cfgDoc)

	var student1 models.Student
	if err := db.Where("roll_number = ?", "TR-101").First(&student1).Error; err == nil {
		doc, _, err := svc.IssueDocument(models.DocTypeTranscript, student1.ID, adminUser.ID, "2026")
		if err == nil && doc != nil {
			fmt.Printf("✅ Pre-issued sample transcript: %s (Status: %s)\n", doc.CertNumber, doc.Status)
		}
	}

	fmt.Println("================================================================")
	fmt.Println("🎉 Transcript & Certificate demo seeding completed successfully!")
	fmt.Println("================================================================")
}
