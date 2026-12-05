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
	"gorm.io/gorm/clause"
)

func main() {
	fmt.Println("================================================================")
	fmt.Println("🔥 Seeding Data for Study Streaks & Badges (60-Day Patterns)")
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
	if err := db.Where("name = ?", "Class 8 Streaks").First(&cls).Error; err != nil {
		cls = models.Class{Name: "Class 8 Streaks"}
		db.Create(&cls)
	}
	var secA models.Section
	if err := db.Where("name = ? AND class_id = ?", "Section A", cls.ID).First(&secA).Error; err != nil {
		secA = models.Section{Name: "Section A", ClassID: cls.ID}
		db.Create(&secA)
	}
	var subj models.Subject
	if err := db.Where("name = ? AND class_id = ?", "Mathematics", cls.ID).First(&subj).Error; err != nil {
		subj = models.Subject{Name: "Mathematics", Code: "MAT-S8", ClassID: cls.ID}
		db.Create(&subj)
	}

	passHash, _ := utils.HashPassword("Student123!")
	fx := []struct {
		Email string
		Name  string
		Roll  string
	}{
		{"streak.early@bidyapathsala.com", "FarhanEarlyBird", "S801"},
		{"streak.comeback@bidyapathsala.com", "NabilaComeback", "S802"},
		{"streak.steady@bidyapathsala.com", "TahmidSteady", "S803"},
		{"streak.broken@bidyapathsala.com", "RafiBroken", "S804"},
	}

	var students []models.Student
	for _, f := range fx {
		var u models.User
		if err := db.Where("email = ?", f.Email).First(&u).Error; err != nil {
			u = models.User{
				Name: f.Name, Email: f.Email, PasswordHash: passHash, Role: models.RoleStudent, IsActive: true,
			}
			db.Create(&u)
		}
		var st models.Student
		if err := db.Where("user_id = ?", u.ID).First(&st).Error; err != nil {
			adm := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)
			st = models.Student{
				UserID: u.ID, RollNumber: f.Roll, ClassID: cls.ID, SectionID: secA.ID, Gender: "male", AdmissionDate: &adm,
			}
			db.Create(&st)
		}
		students = append(students, st)
	}

	// Ensure 2 opted-in board entries
	for i := 0; i < 2; i++ {
		db.Clauses(clause.OnConflict{DoNothing: true}).Create(&models.StreakBoardOptIn{
			StudentID: students[i].ID,
			OptedIn:   true,
			UpdatedAt: time.Now().UTC(),
		})
	}

	// Seed 60 calendar days of Sun-Thu school attendance in Asia/Dhaka up to yesterday
	dhakaLoc, _ := time.LoadLocation("Asia/Dhaka")
	nowDhaka := time.Now().In(dhakaLoc)
	todayDate := time.Date(nowDhaka.Year(), nowDhaka.Month(), nowDhaka.Day(), 0, 0, 0, 0, time.UTC)

	attCreated := 0
	for back := 60; back >= 1; back-- {
		day := todayDate.AddDate(0, 0, -back)
		wd := day.Weekday()
		// Skip Friday/Saturday school holidays naturally
		if wd == time.Friday || wd == time.Saturday {
			continue
		}
		for sIdx, st := range students {
			var existing models.Attendance
			if db.Where("student_id = ? AND date = ?", st.ID, day).First(&existing).Error == nil {
				continue
			}
			status := models.AttendanceStatusPresent
			source := models.AttendanceSourceManual
			var checkIn *time.Time

			switch sIdx {
			case 0: // Early bird + 30+ streak + perfect month
				status = models.AttendanceStatusPresent
				source = models.AttendanceSourceQR
				ci := time.Date(day.Year(), day.Month(), day.Day(), 7, 42, 0, 0, dhakaLoc).UTC()
				checkIn = &ci
			case 1: // Comeback: <75% in days 60..31 ago, >=90% in recent 30..1 days ago
				if back >= 31 && back%2 == 0 {
					status = models.AttendanceStatusAbsent
				}
			case 2: // Steady with occasional late
				if back%5 == 0 {
					status = models.AttendanceStatusLate
				}
			case 3: // Streak broken recently (absent 2 days ago after attending prior week)
				if back == 2 {
					status = models.AttendanceStatusAbsent
				}
			}

			rec := models.Attendance{
				StudentID:   st.ID,
				Date:        day,
				Status:      status,
				Source:      source,
				CheckInTime: checkIn,
			}
			if err := db.Create(&rec).Error; err == nil {
				attCreated++
			}
		}
	}

	// Seed 2 completed exams + results for Top Improver badge
	var ex1, ex2 models.Exam
	if db.Where("class_id = ? AND name = ?", cls.ID, "Term 1 Streaks").First(&ex1).Error != nil {
		st1 := todayDate.AddDate(0, 0, -45)
		en1 := todayDate.AddDate(0, 0, -40)
		ex1 = models.Exam{Name: "Term 1 Streaks", Type: models.ExamTypeTerm, ClassID: cls.ID, Session: "2026", StartDate: &st1, EndDate: &en1}
		db.Create(&ex1)
	}
	if db.Where("class_id = ? AND name = ?", cls.ID, "Term 2 Streaks").First(&ex2).Error != nil {
		st2 := todayDate.AddDate(0, 0, -10)
		en2 := todayDate.AddDate(0, 0, -5)
		ex2 = models.Exam{Name: "Term 2 Streaks", Type: models.ExamTypeFinal, ClassID: cls.ID, Session: "2026", StartDate: &st2, EndDate: &en2}
		db.Create(&ex2)
	}

	scores := [][2]float64{
		{72, 91}, // +19 (Top Improver)
		{60, 84}, // +24 (Top Improver)
		{75, 85}, // +10 (Top Improver)
		{80, 78}, // -2  (Not improver)
	}
	for idx, st := range students {
		for eIdx, ex := range []models.Exam{ex1, ex2} {
			marks := scores[idx][eIdx]
			gr, gp := utils.CalculateGradeFromScore(marks, 100)
			db.Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "student_id"}, {Name: "exam_id"}, {Name: "subject_id"}},
				DoNothing: true,
			}).Create(&models.Result{
				StudentID: st.ID, ExamID: ex.ID, SubjectID: subj.ID, MarksObtained: marks, FullMarks: 100, Grade: gr, GradePoint: gp,
			})
		}
	}

	engageSvc := services.NewEngageService(services.NewGORGEngageRepository(db), services.LoadEngageConfig())
	evaluated, awarded, err := engageSvc.RecalculateAll()
	if err != nil {
		log.Fatalf("Badge evaluation failed: %v", err)
	}

	fmt.Printf("✅ Created %d new 60-day attendance row(s); evaluated %d student(s), awarded %d new badge(s).\n",
		attCreated, evaluated, awarded)
	fmt.Println("🔑 Demo Student Logins (password: Student123!):")
	for _, f := range fx {
		fmt.Printf("   - %s (%s)\n", f.Email, f.Roll)
	}
}
