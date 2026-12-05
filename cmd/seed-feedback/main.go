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
	fmt.Println("================================================================")
	fmt.Println("💬 Seeding Data for Anonymous Feedback Box")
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
	if db.Where("name = ?", "Class 8 Feedback").First(&cls).Error != nil {
		cls = models.Class{Name: "Class 8 Feedback"}
		db.Create(&cls)
	}
	var secA models.Section
	if db.Where("name = ? AND class_id = ?", "Section A", cls.ID).First(&secA).Error != nil {
		secA = models.Section{Name: "Section A", ClassID: cls.ID}
		db.Create(&secA)
	}
	var subj models.Subject
	if db.Where("name = ? AND class_id = ?", "English", cls.ID).First(&subj).Error != nil {
		subj = models.Subject{Name: "English", Code: "ENG-F8", ClassID: cls.ID}
		db.Create(&subj)
	}

	tPassHash, _ := utils.HashPassword("Teacher123!")
	var tu models.User
	if db.Where("email = ?", "feedback.teacher@bidyapathsala.com").First(&tu).Error != nil {
		tu = models.User{
			Name: "Sadia Karim (Demo Faculty)", Email: "feedback.teacher@bidyapathsala.com", PasswordHash: tPassHash, Role: models.RoleTeacher, IsActive: true,
		}
		db.Create(&tu)
	}
	var teacher models.Teacher
	if db.Where("user_id = ?", tu.ID).First(&teacher).Error != nil {
		teacher = models.Teacher{UserID: tu.ID, Phone: "01712000999", Qualification: "MA in English"}
		db.Create(&teacher)
	}
	var ts models.TeacherSubject
	if db.Where("teacher_id = ? AND class_id = ? AND subject_id = ?", teacher.ID, cls.ID, subj.ID).First(&ts).Error != nil {
		db.Create(&models.TeacherSubject{TeacherID: teacher.ID, ClassID: cls.ID, SubjectID: subj.ID})
	}

	stPassHash, _ := utils.HashPassword("Student123!")
	var su models.User
	if db.Where("email = ?", "feedback.student@bidyapathsala.com").First(&su).Error != nil {
		su = models.User{
			Name: "NafisStudent", Email: "feedback.student@bidyapathsala.com", PasswordHash: stPassHash, Role: models.RoleStudent, IsActive: true,
		}
		db.Create(&su)
	}
	var st models.Student
	if db.Where("user_id = ?", su.ID).First(&st).Error != nil {
		adm := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)
		st = models.Student{UserID: su.ID, RollNumber: "FB801", ClassID: cls.ID, SectionID: secA.ID, Gender: "male", AdmissionDate: &adm}
		db.Create(&st)
	}

	// Idempotent feedback fixtures (never stores user/student IDs; CreatedDay is date-only)
	var existingCnt int64
	db.Model(&models.Feedback{}).Count(&existingCnt)
	if existingCnt == 0 {
		todayDay := time.Date(time.Now().Year(), time.Now().Month(), time.Now().Day(), 0, 0, 0, 0, time.UTC)
		tid := teacher.ID
		sid := subj.ID
		r5, r4, r3 := 5, 4, 3

		samples := []models.Feedback{
			{Category: models.FeedbackCategoryTeacher, TargetTeacherID: &tid, Rating: &r5, Text: "Explains grammar concepts clearly with helpful classroom examples.", Status: models.FeedbackStatusReviewed, CreatedDay: todayDay.AddDate(0, 0, -10)},
			{Category: models.FeedbackCategoryTeacher, TargetTeacherID: &tid, Rating: &r5, Text: "Very approachable after lectures and gives constructive essay notes.", Status: models.FeedbackStatusReviewed, CreatedDay: todayDay.AddDate(0, 0, -8)},
			{Category: models.FeedbackCategoryTeacher, TargetTeacherID: &tid, Rating: &r4, Text: "Would appreciate slightly more timed practice before term quizzes.", Status: models.FeedbackStatusReviewed, CreatedDay: todayDay.AddDate(0, 0, -6)},
			{Category: models.FeedbackCategoryTeacher, TargetTeacherID: &tid, Rating: &r5, Text: "Group reading discussions keep everyone engaged.", Status: models.FeedbackStatusActioned, CreatedDay: todayDay.AddDate(0, 0, -4)},
			{Category: models.FeedbackCategoryTeacher, TargetTeacherID: &tid, Rating: &r4, Text: "Slides and revision handouts are well organized.", Status: models.FeedbackStatusReviewed, CreatedDay: todayDay.AddDate(0, 0, -2)},
			{Category: models.FeedbackCategoryTeacher, TargetTeacherID: &tid, Rating: &r3, Text: "Pending moderation item not yet visible to teacher.", Status: models.FeedbackStatusNew, CreatedDay: todayDay},
			{Category: models.FeedbackCategoryFacility, Text: "Second-floor library ceiling fan makes loud noise during study hour.", Status: models.FeedbackStatusActioned, AdminNote: "Maintenance ticket closed", AdminResponse: "Replaced the ceiling fan regulator and balanced blades on Nov 28.", ResponsePublished: true, CreatedDay: todayDay.AddDate(0, 0, -12)},
			{Category: models.FeedbackCategorySubject, TargetSubjectID: &sid, Rating: &r4, Text: "Listening comprehension lab audio could use extra speakers.", Status: models.FeedbackStatusActioned, AdminResponse: "Added two desk speakers to the Class 8 language lab.", ResponsePublished: true, CreatedDay: todayDay.AddDate(0, 0, -5)},
			{Category: models.FeedbackCategorySafety, Text: "Corridor stairwell light near Room 204 flickers in the late afternoon (urgent safety check requested).", Status: models.FeedbackStatusNew, Urgent: true, CreatedDay: todayDay},
		}
		if err := db.Create(&samples).Error; err != nil {
			log.Fatalf("Failed creating feedback fixtures: %v", err)
		}
		fmt.Printf("✅ Seeded %d anonymous feedback record(s) (5 reviewed for teacher threshold=5, 2 published responses, 1 urgent safety).\n", len(samples))
	} else {
		fmt.Printf("ℹ️  Anonymous feedback entries already present (%d row(s)). Skipping creation.\n", existingCnt)
	}

	fmt.Println("🔑 Demo Logins:")
	fmt.Println("   Teacher: feedback.teacher@bidyapathsala.com / Teacher123!")
	fmt.Println("   Student: feedback.student@bidyapathsala.com / Student123!")
}
