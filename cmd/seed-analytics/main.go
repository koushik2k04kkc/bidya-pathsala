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
	fmt.Println("📊 Seeding Multi-Exam & Multi-Session Data for Result Analytics")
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

	var cls models.Class
	if err := db.Where("name = ?", "Class 9 Analytics").First(&cls).Error; err != nil {
		cls = models.Class{Name: "Class 9 Analytics"}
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
		Base float64 // Controls relative difficulty: Physics lowest, Bangla highest
	}{
		{"Physics", "PHY9", 46},     // Hardest (~55-65% pass)
		{"Higher Math", "MAT9", 56}, // Challenging
		{"Chemistry", "CHE9", 64},
		{"English", "ENG9", 72},
		{"Bangla", "BAN9", 80}, // Easiest (~95%+ pass)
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

	// Link first teacher if present
	var teacher models.Teacher
	if err := db.Order("id ASC").First(&teacher).Error; err == nil {
		var ts models.TeacherSubject
		if err := db.Where("teacher_id = ? AND class_id = ?", teacher.ID, cls.ID).First(&ts).Error; err != nil {
			db.Create(&models.TeacherSubject{TeacherID: teacher.ID, SubjectID: subjects[0].ID, ClassID: cls.ID})
		}
	}

	examDefs := []struct {
		Name    string
		Type    string
		Session string
		Date    time.Time
		Boost   float64
	}{
		{"Annual Final 2025", models.ExamTypeFinal, "2025", time.Date(2025, 11, 20, 9, 0, 0, 0, time.UTC), -4},
		{"Class Test 1 (2026)", models.ExamTypeClassTest, "2026", time.Date(2026, 2, 15, 9, 0, 0, 0, time.UTC), -2},
		{"Mid-Term Exam 2026", models.ExamTypeTerm, "2026", time.Date(2026, 6, 15, 9, 0, 0, 0, time.UTC), 2},
		{"Annual Final 2026", models.ExamTypeFinal, "2026", time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC), 6},
	}

	exams := make([]models.Exam, 0, len(examDefs))
	for _, ed := range examDefs {
		var ex models.Exam
		if err := db.Where("name = ? AND class_id = ? AND session = ?", ed.Name, cls.ID, ed.Session).First(&ex).Error; err != nil {
			dt := ed.Date
			ex = models.Exam{
				Name:      ed.Name,
				Type:      ed.Type,
				ClassID:   cls.ID,
				Session:   ed.Session,
				StartDate: &dt,
				EndDate:   &dt,
			}
			db.Create(&ex)
		}
		exams = append(exams, ex)
	}

	passHash, _ := utils.HashPassword("Student@123")
	for i := 1; i <= 28; i++ {
		roll := fmt.Sprintf("A9%02d", i)
		email := fmt.Sprintf("analytics.student%02d@bidyapathsala.com", i)
		sec := secA
		secBonus := 4.0
		if i > 18 {
			sec = secB
			secBonus = -3.0
		}

		var u models.User
		if err := db.Where("email = ?", email).First(&u).Error; err != nil {
			u = models.User{
				Name:         fmt.Sprintf("Analytics Student %02d", i),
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

		// Create progressive scores across 2025 -> 2026 (class_test -> term -> final)
		// Variance across i produces A+..F distribution buckets
		aptitude := float64(((i * 13) % 52) - 24) // -24 .. +27
		for eIdx, ex := range exams {
			for sIdx, sub := range subjects {
				score := subDefs[sIdx].Base + aptitude + examDefs[eIdx].Boost + secBonus
				if score > 99 {
					score = 99
				}
				if score < 18 {
					score = 18
				}
				g, gp := utils.CalculateGrade(score)
				r := models.Result{
					StudentID:     st.ID,
					ExamID:        ex.ID,
					SubjectID:     sub.ID,
					MarksObtained: score,
					FullMarks:     100,
					Grade:         g,
					GradePoint:    gp,
				}
				db.Clauses(clause.OnConflict{
					Columns:   []clause.Column{{Name: "student_id"}, {Name: "exam_id"}, {Name: "subject_id"}},
					DoUpdates: clause.AssignmentColumns([]string{"marks_obtained", "full_marks", "grade", "grade_point", "updated_at"}),
				}).Create(&r)
			}
		}
	}

	fmt.Println("✅ Seeded 28 students in 'Class 9 Analytics' (Sec A: 18, Sec B: 10)")
	fmt.Println("   • Sessions: 2025 (Final) + 2026 (Class Test, Term, Final)")
	fmt.Println("   • Hardest subject: Physics | Easiest subject: Bangla")
}
