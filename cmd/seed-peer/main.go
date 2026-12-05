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
	fmt.Println("🤝 Seeding Demo Data for Peer Tutor Matching")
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
	if err := db.Where("name = ?", "Class 7 Peer").First(&cls).Error; err != nil {
		cls = models.Class{Name: "Class 7 Peer"}
		db.Create(&cls)
	}
	var secA models.Section
	if err := db.Where("name = ? AND class_id = ?", "Section A", cls.ID).First(&secA).Error; err != nil {
		secA = models.Section{Name: "Section A", ClassID: cls.ID}
		db.Create(&secA)
	}

	subDefs := []struct {
		Name string
		Code string
	}{
		{"Mathematics", "MAT7P"},
		{"English", "ENG7P"},
		{"Science", "SCI7P"},
	}
	var subjects []models.Subject
	for _, sd := range subDefs {
		var sub models.Subject
		if err := db.Where("code = ? AND class_id = ?", sd.Code, cls.ID).First(&sub).Error; err != nil {
			sub = models.Subject{Name: sd.Name, Code: sd.Code, ClassID: cls.ID}
			db.Create(&sub)
		}
		subjects = append(subjects, sub)
	}

	var ex1, ex2 models.Exam
	d1 := time.Date(2026, 4, 5, 9, 0, 0, 0, time.UTC)
	d2 := time.Date(2026, 7, 5, 9, 0, 0, 0, time.UTC)
	if err := db.Where("name = ? AND class_id = ?", "Mid-Term 2026 (Peer)", cls.ID).First(&ex1).Error; err != nil {
		ex1 = models.Exam{Name: "Mid-Term 2026 (Peer)", Type: models.ExamTypeTerm, ClassID: cls.ID, Session: "2026", StartDate: &d1}
		db.Create(&ex1)
	}
	if err := db.Where("name = ? AND class_id = ?", "Final 2026 (Peer)", cls.ID).First(&ex2).Error; err != nil {
		ex2 = models.Exam{Name: "Final 2026 (Peer)", Type: models.ExamTypeFinal, ClassID: cls.ID, Session: "2026", StartDate: &d2}
		db.Create(&ex2)
	}

	passHash, _ := utils.HashPassword("Student@123")
	defs := []struct {
		Name       string
		Email      string
		Roll       string
		Scores     [][]float64 // [examIdx][subjectIdx]
		OptInMath  bool
		OptInSci   bool
		Days       string
		Note       string
	}{
		{"Peer Learner Nadia", "peer.learner@bidyapathsala.com", "P701", [][]float64{{38, 72, 42}, {44, 76, 46}}, false, false, "", ""},
		{"Peer Mentor Tasnim", "peer.mentor1@bidyapathsala.com", "P702", [][]float64{{92, 85, 88}, {95, 89, 91}}, true, true, "Sun, Tue, Thu", "Happy to revise algebra, geometry, and physics concepts."},
		{"Peer Mentor Nafis", "peer.mentor2@bidyapathsala.com", "P703", [][]float64{{84, 82, 76}, {86, 88, 79}}, true, false, "Mon, Wed", "Available after school in study room."},
		{"Peer OptOut Raisa", "peer.optout@bidyapathsala.com", "P704", [][]float64{{91, 90, 89}, {93, 92, 90}}, false, false, "", ""},
		{"Peer Newcomer Sabbir", "peer.new@bidyapathsala.com", "P705", [][]float64{{94, 88, 86}}, false, false, "", ""}, // only 1 result
	}

	var students []models.Student
	for _, d := range defs {
		var u models.User
		if err := db.Where("email = ?", d.Email).First(&u).Error; err != nil {
			u = models.User{Name: d.Name, Email: d.Email, PasswordHash: passHash, Role: models.RoleStudent, IsActive: true}
			db.Create(&u)
		}
		var st models.Student
		if err := db.Where("user_id = ?", u.ID).First(&st).Error; err != nil {
			st = models.Student{UserID: u.ID, RollNumber: d.Roll, ClassID: cls.ID, SectionID: secA.ID, Address: "Sylhet, Bangladesh"}
			db.Create(&st)
		}
		students = append(students, st)

		exams := []models.Exam{ex1, ex2}
		for eIdx, row := range d.Scores {
			for sIdx, mark := range row {
				g, gp := utils.CalculateGrade(mark)
				r := models.Result{StudentID: st.ID, ExamID: exams[eIdx].ID, SubjectID: subjects[sIdx].ID, MarksObtained: mark, FullMarks: 100, Grade: g, GradePoint: gp}
				db.Clauses(clause.OnConflict{
					Columns:   []clause.Column{{Name: "student_id"}, {Name: "exam_id"}, {Name: "subject_id"}},
					DoUpdates: clause.AssignmentColumns([]string{"marks_obtained", "grade", "grade_point", "updated_at"}),
				}).Create(&r)
			}
		}

		if d.OptInMath {
			db.Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "student_id"}, {Name: "subject_id"}},
				DoUpdates: clause.AssignmentColumns([]string{"opted_in", "note", "available_days", "updated_at"}),
			}).Create(&models.TutorProfile{StudentID: st.ID, SubjectID: subjects[0].ID, OptedIn: true, Note: d.Note, AvailableDays: d.Days})
		}
		if d.OptInSci {
			db.Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "student_id"}, {Name: "subject_id"}},
				DoUpdates: clause.AssignmentColumns([]string{"opted_in", "note", "available_days", "updated_at"}),
			}).Create(&models.TutorProfile{StudentID: st.ID, SubjectID: subjects[2].ID, OptedIn: true, Note: d.Note, AvailableDays: d.Days})
		}
	}

	// Idempotent sample pending and accepted tutoring requests
	if len(students) >= 3 && len(subjects) >= 3 {
		var cnt int64
		db.Model(&models.TutorRequest{}).Where("requester_id = ? AND tutor_student_id = ? AND subject_id = ?", students[0].ID, students[1].ID, subjects[0].ID).Count(&cnt)
		if cnt == 0 {
			db.Create(&models.TutorRequest{
				RequesterID:    students[0].ID,
				TutorStudentID: students[1].ID,
				SubjectID:      subjects[0].ID,
				Message:        "Could you help me understand quadratic equations before the next quiz?",
				Status:         models.PeerStatusPending,
			})
		}
		var cntAcc int64
		db.Model(&models.TutorRequest{}).Where("requester_id = ? AND tutor_student_id = ? AND subject_id = ?", students[0].ID, students[1].ID, subjects[2].ID).Count(&cntAcc)
		if cntAcc == 0 {
			now := time.Now().UTC()
			db.Create(&models.TutorRequest{
				RequesterID:    students[0].ID,
				TutorStudentID: students[1].ID,
				SubjectID:      subjects[2].ID,
				Message:        "Looking for help with Newton's laws numericals.",
				Status:         models.PeerStatusAccepted,
				RespondedAt:    &now,
			})
		}
	}

	fmt.Println("✅ Seeded Peer Tutor demo in 'Class 7 Peer':")
	fmt.Println("   • Learner login: peer.learner@bidyapathsala.com / Student@123 (Weak in Math & Science)")
	fmt.Println("   • Mentor login:  peer.mentor1@bidyapathsala.com / Student@123 (Opted-In Math & Science)")
}
