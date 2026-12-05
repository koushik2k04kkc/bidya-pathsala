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
	fmt.Println("🏆 Seeding Data for Merit List & Rank Generator (30 Students)")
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

	// Ensure admin exists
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

	// Dedicated class so seed-merit does not clash with other class data
	var cls models.Class
	if err := db.Where("name = ?", "Class 8 Merit").First(&cls).Error; err != nil {
		cls = models.Class{Name: "Class 8 Merit"}
		if err := db.Create(&cls).Error; err != nil {
			log.Fatalf("Failed creating class: %v", err)
		}
	}

	var secA, secB models.Section
	if err := db.Where("name = ? AND class_id = ?", "Section A", cls.ID).First(&secA).Error; err != nil {
		secA = models.Section{Name: "Section A", ClassID: cls.ID}
		db.Create(&secA)
	}
	if err := db.Where("name = ? AND class_id = ?", "Section B", cls.ID).First(&secB).Error; err != nil {
		secB = models.Section{Name: "Section B", ClassID: cls.ID}
		db.Create(&secB)
	}

	subDefs := []struct {
		Name string
		Code string
	}{
		{"Bangla", "BAN8"},
		{"English", "ENG8"},
		{"Mathematics", "MAT8"},
		{"General Science", "SCI8"},
		{"ICT", "ICT8"},
	}
	subjects := make([]models.Subject, 0, len(subDefs))
	for _, sd := range subDefs {
		var sub models.Subject
		if err := db.Where("code = ? AND class_id = ?", sd.Code, cls.ID).First(&sub).Error; err != nil {
			sub = models.Subject{Name: sd.Name, Code: sd.Code, ClassID: cls.ID}
			db.Create(&sub)
		}
		subjects = append(subjects, sub)
	}

	// Assign first active teacher (if any) so teacher login can view Class 8 Merit
	var teacher models.Teacher
	if err := db.Order("id ASC").First(&teacher).Error; err == nil {
		var ts models.TeacherSubject
		if err := db.Where("teacher_id = ? AND class_id = ?", teacher.ID, cls.ID).First(&ts).Error; err != nil {
			db.Create(&models.TeacherSubject{TeacherID: teacher.ID, SubjectID: subjects[0].ID, ClassID: cls.ID})
		}
	}

	finalStart := time.Date(2026, 11, 10, 9, 0, 0, 0, time.UTC)
	finalEnd := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)
	var finalExam models.Exam
	if err := db.Where("class_id = ? AND type = ? AND session = ?", cls.ID, models.ExamTypeFinal, "2026").First(&finalExam).Error; err != nil {
		finalExam = models.Exam{
			Name:      "Annual Final Exam 2026",
			Type:      models.ExamTypeFinal,
			ClassID:   cls.ID,
			Session:   "2026",
			StartDate: &finalStart,
			EndDate:   &finalEnd,
		}
		db.Create(&finalExam)
	}

	passHash, _ := utils.HashPassword("Student@123")
	firstNames := []string{
		"Tasnim", "Nafis", "Raisa", "Sabbir", "Fabiha", "Touhid", "Maliha", "Sajid", "Fariha", "Ashfaq",
		"Humaira", "Zubair", "Sadia", "Tahmid", "Sumaiya", "Ariful", "Nusrat", "Imran", "Farhana", "Mehedi",
		"Samira", "Mahmudul", "Tanjila", "Rakibul", "Anika", "Faisal", "Sabrina", "Maruf", "Nadia", "Hasan",
	}
	lastNames := []string{"Ahmed", "Rahman", "Chowdhury", "Khan", "Siddiqui", "Hossain", "Islam", "Bhuiyan", "Talukder", "Uddin"}

	for i := 1; i <= 30; i++ {
		roll := fmt.Sprintf("M8%02d", i)
		email := fmt.Sprintf("merit.student%02d@bidyapathsala.com", i)
		name := fmt.Sprintf("%s %s", firstNames[i-1], lastNames[(i-1)%len(lastNames)])

		sec := secA
		if i > 15 {
			sec = secB
		}

		var u models.User
		if err := db.Where("email = ?", email).First(&u).Error; err != nil {
			u = models.User{
				Name:         name,
				Email:        email,
				PasswordHash: passHash,
				Role:         models.RoleStudent,
				IsActive:     true,
			}
			db.Create(&u)
		}

		var st models.Student
		if err := db.Where("user_id = ?", u.ID).First(&st).Error; err != nil {
			st = models.Student{
				UserID:     u.ID,
				RollNumber: roll,
				ClassID:    cls.ID,
				SectionID:  sec.ID,
				Address:    "Sylhet, Bangladesh",
			}
			db.Create(&st)
		}

		// Subject marks profiles:
		// 1: Rank 1 topper
		// 2 & 3: Exact GPA + Total tie (4.60, total 399)
		// 4: Tie on Math highest (98)
		// 29: Failed in Mathematics (24)
		// 30: Incomplete (missing ICT)
		var marks []float64
		switch i {
		case 1:
			marks = []float64{96, 94, 98, 95, 97}
		case 2:
			// GP: 5, 5, 5, 4, 4 => 4.60, Total = 399
			marks = []float64{82, 85, 80, 74, 78}
		case 3:
			// GP: 5, 5, 5, 4, 5 => Wait: make 72 & 80? Check 80+86+81+72+80 = 399?
			// Wait: 80(5), 86(5), 81(5), 72(4), 80(5) => 4.80! Use 78 instead of 80 for 4.60:
			// 82+85+80+74+78 = 399 -> sumGP = 5+5+5+4+4 = 23/5 = 4.60!
			// For tie: 81+86+82+73+77 = 399 -> sumGP = 5+5+5+4+4 = 23/5 = 4.60!
			marks = []float64{81, 86, 82, 73, 77}
		case 4:
			marks = []float64{88, 84, 98, 86, 89}
		case 29:
			marks = []float64{72, 68, 24, 70, 74} // Failed in Math
		case 30:
			marks = []float64{82, 79, 85, 81} // Missing 5th subject (ICT) => Incomplete
		default:
			base := 55 + ((30 - i) % 32)
			marks = []float64{
				float64(base),
				float64(base + 2),
				float64(base + 4),
				float64(base + 1),
				float64(base + 3),
			}
		}

		for sIdx, m := range marks {
			sub := subjects[sIdx]
			g, gp := utils.CalculateGrade(m)
			res := models.Result{
				StudentID:     st.ID,
				ExamID:        finalExam.ID,
				SubjectID:     sub.ID,
				MarksObtained: m,
				FullMarks:     100,
				Grade:         g,
				GradePoint:    gp,
			}
			db.Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "student_id"}, {Name: "exam_id"}, {Name: "subject_id"}},
				DoUpdates: clause.AssignmentColumns([]string{"marks_obtained", "full_marks", "grade", "grade_point", "updated_at"}),
			}).Create(&res)
		}
	}

	// Publish merit list for 2026 final so students can test /api/merit/mine immediately
	pub := models.MeritPublication{
		ClassID:     cls.ID,
		Session:     "2026",
		ExamType:    models.ExamTypeFinal,
		PublishedBy: admin.ID,
		PublishedAt: time.Now().UTC(),
	}
	db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "class_id"}, {Name: "session"}, {Name: "exam_type"}},
		DoUpdates: clause.AssignmentColumns([]string{"published_by", "published_at", "updated_at"}),
	}).Create(&pub)

	fmt.Println("✅ Seeded 30 students in 'Class 8 Merit' (Session 2026, Final Exam):")
	fmt.Println("   • Tie Pair: M802 & M803 (GPA 4.60, Total 399)")
	fmt.Println("   • Subject Highest Math Tie: M801 & M804 (98/100)")
	fmt.Println("   • Failed Student: M829 (24 in Mathematics)")
	fmt.Println("   • Incomplete Student: M830 (missing ICT)")
	fmt.Println("   • Student login example: merit.student01@bidyapathsala.com / Student@123")
}
