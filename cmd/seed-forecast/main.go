package main

import (
	"fmt"
	"log"

	"github.com/user/vidya-pathsala/internal/config"
	"github.com/user/vidya-pathsala/internal/database"
	"github.com/user/vidya-pathsala/internal/models"
	_ "github.com/user/vidya-pathsala/internal/models"
	"github.com/user/vidya-pathsala/internal/utils"
	"gorm.io/gorm"
)

func main() {
	fmt.Println("==================================================")
	fmt.Println("🌱 Seeding Demo Data for Grade Forecaster Feature")
	fmt.Println("==================================================")

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("Configuration error: %v", err)
	}

	db, err := database.Connect(cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("Database connection error: %v", err)
	}

	// Ensure tables exist
	if err := database.Migrate(db); err != nil {
		log.Fatalf("Migration error: %v", err)
	}

	// 1. Create Class: Class 10
	var class models.Class
	if err := db.Where("name = ?", "Class 10").FirstOrCreate(&class, models.Class{
		Name: "Class 10",
	}).Error; err != nil {
		log.Fatalf("Failed to create class: %v", err)
	}

	// 2. Create Section: Section A
	var section models.Section
	if err := db.Where("name = ? AND class_id = ?", "Section A", class.ID).FirstOrCreate(&section, models.Section{
		Name:    "Section A",
		ClassID: class.ID,
	}).Error; err != nil {
		log.Fatalf("Failed to create section: %v", err)
	}

	// 3. Create 5 Subjects
	subjectDefs := []struct {
		Name string
		Code string
	}{
		{"Mathematics", "MATH101"},
		{"English", "ENG101"},
		{"Physics", "PHY101"},
		{"Chemistry", "CHEM101"},
		{"Biology", "BIO101"},
	}

	var subjects []models.Subject
	for _, sd := range subjectDefs {
		var sub models.Subject
		if err := db.Where("code = ? AND class_id = ?", sd.Code, class.ID).FirstOrCreate(&sub, models.Subject{
			Name:    sd.Name,
			Code:    sd.Code,
			ClassID: class.ID,
		}).Error; err != nil {
			log.Fatalf("Failed to create subject %s: %v", sd.Name, err)
		}
		subjects = append(subjects, sub)
	}

	// 4. Create 1 Teacher User & Profile
	teacherEmail := "teacher.rahim@bidyapathsala.com"
	teacherPass := "Teacher123456!"
	teacherHash, _ := utils.HashPassword(teacherPass)

	var teacherUser models.User
	if err := db.Where("email = ?", teacherEmail).FirstOrCreate(&teacherUser, models.User{
		Name:         "Mr. Rahim Ahmed",
		Email:        teacherEmail,
		PasswordHash: teacherHash,
		Role:         models.RoleTeacher,
		IsActive:     true,
	}).Error; err != nil {
		log.Fatalf("Failed to create teacher user: %v", err)
	}

	var teacher models.Teacher
	db.Where("user_id = ?", teacherUser.ID).FirstOrCreate(&teacher, models.Teacher{
		UserID:        teacherUser.ID,
		Phone:         "+8801700000001",
		Qualification: "M.Sc in Mathematics",
	})

	// 5. Create 3 Students
	studentDefs := []struct {
		Name     string
		Email    string
		Password string
		Roll     string
	}{
		{"Karim Uddin", "student.karim@bidyapathsala.com", "Student123456!", "1001"},
		{"Nusrat Jahan", "student.nusrat@bidyapathsala.com", "Student123456!", "1002"},
		{"Tanvir Hasan", "student.tanvir@bidyapathsala.com", "Student123456!", "1003"},
	}

	var students []models.Student
	for _, sd := range studentDefs {
		hash, _ := utils.HashPassword(sd.Password)
		var user models.User
		if err := db.Where("email = ?", sd.Email).FirstOrCreate(&user, models.User{
			Name:         sd.Name,
			Email:        sd.Email,
			PasswordHash: hash,
			Role:         models.RoleStudent,
			IsActive:     true,
		}).Error; err != nil {
			log.Fatalf("Failed to create student user %s: %v", sd.Email, err)
		}

		var st models.Student
		if err := db.Where("user_id = ?", user.ID).FirstOrCreate(&st, models.Student{
			UserID:     user.ID,
			RollNumber: sd.Roll,
			ClassID:    class.ID,
			SectionID:  section.ID,
		}).Error; err != nil {
			log.Fatalf("Failed to create student profile: %v", err)
		}
		students = append(students, st)
	}

	// 6. Create Exams for Session 2026: Class Test (20%) and Term (30%)
	session := "2026"

	var examCT models.Exam
	if err := db.Where("type = ? AND session = ? AND class_id = ?", models.ExamTypeClassTest, session, class.ID).FirstOrCreate(&examCT, models.Exam{
		Name:    "First Class Test 2026",
		Type:    models.ExamTypeClassTest,
		ClassID: class.ID,
		Session: session,
	}).Error; err != nil {
		log.Fatalf("Failed to create class test exam: %v", err)
	}

	var examTerm models.Exam
	if err := db.Where("type = ? AND session = ? AND class_id = ?", models.ExamTypeTerm, session, class.ID).FirstOrCreate(&examTerm, models.Exam{
		Name:    "Mid-Term Examination 2026",
		Type:    models.ExamTypeTerm,
		ClassID: class.ID,
		Session: session,
	}).Error; err != nil {
		log.Fatalf("Failed to create term exam: %v", err)
	}

	// 7. Seed Results for each student across the 5 subjects
	// Marks matrices for CT and Term out of 100
	marksData := [][]struct{ ct, term float64 }{
		// Student 1: Karim (Strong student: 75% - 85%)
		{{80, 85}, {75, 80}, {82, 88}, {78, 80}, {85, 90}},
		// Student 2: Nusrat (Good student: 60% - 75%)
		{{65, 70}, {70, 72}, {60, 68}, {72, 75}, {68, 70}},
		// Student 3: Tanvir (Developing student: 40% - 55%)
		{{45, 50}, {50, 52}, {40, 48}, {48, 55}, {42, 45}},
	}

	for sIdx, st := range students {
		for subIdx, sub := range subjects {
			pair := marksData[sIdx][subIdx]

			// Class Test Result
			ctGrade, ctGP := utils.CalculateGrade(pair.ct)
			seedResult(db, st.ID, examCT.ID, sub.ID, pair.ct, 100, ctGrade, ctGP)

			// Term Exam Result
			termGrade, termGP := utils.CalculateGrade(pair.term)
			seedResult(db, st.ID, examTerm.ID, sub.ID, pair.term, 100, termGrade, termGP)
		}
	}

	fmt.Println("\n✅ Seeding completed successfully!")
	fmt.Println("\n📋 Credentials for Testing Grade Forecaster:")
	fmt.Println("--------------------------------------------------------------------------------")
	fmt.Printf("👨‍🏫 Teacher: %s\n   Password: %s\n   Role:     teacher (Can search/simulate any student)\n", teacherEmail, teacherPass)
	fmt.Println("--------------------------------------------------------------------------------")
	for i, sd := range studentDefs {
		fmt.Printf("👨‍🎓 Student %d: %s\n   Password:  %s\n   Name:      %s (Roll: %s)\n   Role:      student (Direct access to own forecast)\n",
			i+1, sd.Email, sd.Password, sd.Name, sd.Roll)
		fmt.Println("--------------------------------------------------------------------------------")
	}
	fmt.Println("ℹ️  Note: Final Exam (50% weight) is intentionally unassigned so you can simulate it!")
	fmt.Println("==================================================")
}

func seedResult(db *gorm.DB, studentID, examID, subjectID uint, marks, full float64, grade string, gp float64) {
	var res models.Result
	db.Where("student_id = ? AND exam_id = ? AND subject_id = ?", studentID, examID, subjectID).
		FirstOrCreate(&res, models.Result{
			StudentID:     studentID,
			ExamID:        examID,
			SubjectID:     subjectID,
			MarksObtained: marks,
			FullMarks:     full,
			Grade:         grade,
			GradePoint:    gp,
		})
}
