package main

import (
	"flag"
	"fmt"
	"log"
	"math"
	"time"

	"github.com/user/vidya-pathsala/internal/config"
	"github.com/user/vidya-pathsala/internal/database"
	"github.com/user/vidya-pathsala/internal/models"
	_ "github.com/user/vidya-pathsala/internal/models"
	"github.com/user/vidya-pathsala/internal/utils"
	"gorm.io/gorm"
)

var firstNamesMale = []string{
	"Rahim", "Karim", "Tanvir", "Rakibul", "Mahmudul", "Naimur", "Mehedi", "Sakib", "Zubair", "Tahmid",
	"Ariful", "Ashfaq", "Farhan", "Sajid", "Faisal", "Rashed", "Imran", "Touhid", "Nafis", "Sabbir",
	"Hasan", "Shafiq", "Maruf", "Tariqul", "Rezaul",
}

var firstNamesFemale = []string{
	"Sumaiya", "Farhana", "Sadia", "Afsana", "Fariha", "Nusrat", "Tasnim", "Maliha", "Samira", "Nadia",
	"Fabiha", "Raisa", "Sanjida", "Humaira", "Tanjila", "Anika", "Mehjabin", "Sabrina", "Jannatul", "Lamia",
	"Mim", "Nabila", "Muntaha", "Sharmin", "Rifat",
}

var lastNames = []string{
	"Ahmed", "Rahman", "Chowdhury", "Hossain", "Islam", "Khan", "Uddin", "Karim", "Alam", "Talukder",
	"Miah", "Sarker", "Siddiqui", "Bhuiyan", "Mahmud", "Haque", "Akter", "Sultana", "Begum", "Jahan",
}

var sylhetAreas = []string{
	"Zindabazar, Sylhet",
	"Amberkhana, Sylhet",
	"Shahjalal Upashahar, Sylhet",
	"Kumarpara, Sylhet",
	"Shibgonj, Sylhet",
	"Mirabazar, Sylhet",
	"Tilagarh, Sylhet",
	"Subidbazar, Sylhet",
	"Lamabazar, Sylhet",
	"Modina Market, Sylhet",
}

func main() {
	reset := flag.Bool("reset", false, "Clean existing school data (including old Demo classes) before seeding Class 1-10")
	flag.Parse()

	fmt.Println("========================================================================")
	fmt.Println("🌱 Bidya Pathsala (Sylhet) — Complete School Data Seeder")
	fmt.Println("========================================================================")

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

	if *reset {
		fmt.Println("🧹 Resetting database to remove Demo classes and old inconsistent records...")
		if err := resetDatabase(db); err != nil {
			log.Fatalf("Failed to reset database: %v", err)
		}
		fmt.Println("✅ Database cleaned cleanly.")
	} else {
		// Even without -reset, remove any *Demo* classes so UI stays clean
		cleanDemoClasses(db)
	}

	// 1. Seed Core Accounts (Admins & Gate Staff)
	seedAdminsAndGateStaff(db, cfg)

	// 2. Seed Classes 1..10, Sections A & B, and 6 Subjects per Class
	classes, secMap, subjMap := seedAcademicStructure(db)

	// 3. Seed 8 Faculty Members + Subject Assignments
	teachers := seedTeachers(db, classes, subjMap)

	// 4. Seed 500 Students (50 per class across Class 1..10) + QR Passes
	studentsByClass := seedStudents(db, classes, secMap)

	// 5. Seed Exams, Results, Attendance, Fees, Exam Halls, Calendar, Clubs & Question Bank
	seedExamsAndResults(db, classes, subjMap, studentsByClass)
	seedAttendanceAndFees(db, classes, studentsByClass)
	seedCampusModules(db, teachers, studentsByClass)

	fmt.Println()
	fmt.Println("========================================================================")
	fmt.Println("✅ SEEDING COMPLETE — BIDYA PATHSALA, SYLHET, BANGLADESH")
	fmt.Println("========================================================================")
	fmt.Println("• Classes:       Class 1 to Class 10 (10 classes, Section A & B each)")
	fmt.Println("• Students:      50 students per class (500 total)")
	fmt.Println("• Faculty:       8 teachers with assigned subjects")
	fmt.Println("• Admin Login:   admin@bidyapathsala.com / Admin123456!")
	fmt.Println("• Gate Login:    gate1@vidyapathsala.edu.bd / Gate@123")
	fmt.Println("• Student Login: student1001@bidyapathsala.com / Student@123 (Class 10, Roll 1001)")
	fmt.Println("• Teacher Login: teacher1@bidyapathsala.com / Teacher@123")
	fmt.Println("========================================================================")
}

func resetDatabase(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		tables := []string{
			"gate_scan_logs",
			"student_qrs",
			"seat_assignments",
			"seating_plans",
			"exam_halls",
			"issued_documents",
			"alerts",
			"results",
			"exams",
			"attendances",
			"fees",
			"teacher_subjects",
			"proxy_notifications",
			"proxy_assignments",
			"club_events",
			"club_members",
			"clubs",
			"calendar_events",
			"question_entries",
			"students",
			"teachers",
			"subjects",
			"sections",
			"classes",
			"users",
		}
		for _, tbl := range tables {
			if tx.Migrator().HasTable(tbl) {
				if err := tx.Exec(fmt.Sprintf("TRUNCATE TABLE %s RESTART IDENTITY CASCADE", tbl)).Error; err != nil {
					return fmt.Errorf("truncate %s: %w", tbl, err)
				}
			}
		}
		return nil
	})
}

func cleanDemoClasses(db *gorm.DB) {
	var demoClasses []models.Class
	db.Unscoped().Where("name ILIKE ?", "%Demo%").Find(&demoClasses)
	for _, dc := range demoClasses {
		var stIDs []uint
		var userIDs []uint
		db.Unscoped().Model(&models.Student{}).Where("class_id = ?", dc.ID).Pluck("id", &stIDs)
		db.Unscoped().Model(&models.Student{}).Where("class_id = ?", dc.ID).Pluck("user_id", &userIDs)

		if len(stIDs) > 0 {
			db.Unscoped().Where("student_id IN ?", stIDs).Delete(&models.Alert{})
			db.Unscoped().Where("student_id IN ?", stIDs).Delete(&models.IssuedDocument{})
			db.Unscoped().Where("student_id IN ?", stIDs).Delete(&models.Result{})
			db.Unscoped().Where("student_id IN ?", stIDs).Delete(&models.Attendance{})
			db.Unscoped().Where("student_id IN ?", stIDs).Delete(&models.Fee{})
			db.Unscoped().Where("student_id IN ?", stIDs).Delete(&models.StudentQR{})
			db.Unscoped().Where("student_id IN ?", stIDs).Delete(&models.GateScanLog{})
			db.Unscoped().Where("student_id IN ?", stIDs).Delete(&models.SeatAssignment{})
			db.Unscoped().Where("id IN ?", stIDs).Delete(&models.Student{})
		}
		if len(userIDs) > 0 {
			db.Unscoped().Where("id IN ?", userIDs).Delete(&models.User{})
		}
		db.Unscoped().Where("class_id = ?", dc.ID).Delete(&models.Exam{})
		db.Unscoped().Where("class_id = ?", dc.ID).Delete(&models.Subject{})
		db.Unscoped().Where("class_id = ?", dc.ID).Delete(&models.Section{})
		db.Unscoped().Delete(&dc)
		fmt.Printf("🗑️  Removed Demo class: %s\n", dc.Name)
	}
}

func seedAdminsAndGateStaff(db *gorm.DB, cfg *config.Config) {
	adminEmail := cfg.AdminEmail
	if adminEmail == "" {
		adminEmail = "admin@bidyapathsala.com"
	}
	adminPass := cfg.AdminPassword
	if adminPass == "" {
		adminPass = "Admin123456!"
	}

	accounts := []struct {
		Name  string
		Email string
		Pass  string
		Role  string
	}{
		{"System Administrator", adminEmail, adminPass, models.RoleAdmin},
		{"Campus Administrator", "admin@vidyapathsala.edu.bd", "Admin@123", models.RoleAdmin},
		{"Main Gate Scanner 1", "gate1@vidyapathsala.edu.bd", "Gate@123", models.RoleGateStaff},
		{"East Gate Scanner 2", "gate2@vidyapathsala.edu.bd", "Gate@123", models.RoleGateStaff},
	}

	for _, acc := range accounts {
		var u models.User
		if err := db.Where("email = ?", acc.Email).First(&u).Error; err != nil {
			hash, _ := utils.HashPassword(acc.Pass)
			u = models.User{
				Name:         acc.Name,
				Email:        acc.Email,
				PasswordHash: hash,
				Role:         acc.Role,
				IsActive:     true,
			}
			db.Create(&u)
		}
	}
}

func seedAcademicStructure(db *gorm.DB) ([]models.Class, map[uint][2]models.Section, map[uint][]models.Subject) {
	classes := make([]models.Class, 0, 10)
	secMap := make(map[uint][2]models.Section)
	subjMap := make(map[uint][]models.Subject)

	subjectTemplates := []struct {
		Name string
		Code string
	}{
		{"Bangla", "BAN"},
		{"English", "ENG"},
		{"Mathematics", "MAT"},
		{"General Science", "SCI"},
		{"Bangladesh & Global Studies", "BGS"},
		{"Information & Communication Technology", "ICT"},
	}

	for lvl := 1; lvl <= 10; lvl++ {
		className := fmt.Sprintf("Class %d", lvl)
		var cls models.Class
		if err := db.Where("name = ?", className).First(&cls).Error; err != nil {
			cls = models.Class{Name: className}
			if err := db.Create(&cls).Error; err != nil {
				log.Fatalf("Failed creating %s: %v", className, err)
			}
		}
		classes = append(classes, cls)

		var secA, secB models.Section
		if err := db.Where("name = ? AND class_id = ?", "Section A", cls.ID).First(&secA).Error; err != nil {
			secA = models.Section{Name: "Section A", ClassID: cls.ID}
			db.Create(&secA)
		}
		if err := db.Where("name = ? AND class_id = ?", "Section B", cls.ID).First(&secB).Error; err != nil {
			secB = models.Section{Name: "Section B", ClassID: cls.ID}
			db.Create(&secB)
		}
		secMap[cls.ID] = [2]models.Section{secA, secB}

		var subs []models.Subject
		for _, st := range subjectTemplates {
			code := fmt.Sprintf("%s-%02d", st.Code, lvl)
			var sub models.Subject
			if err := db.Where("code = ? AND class_id = ?", code, cls.ID).First(&sub).Error; err != nil {
				sub = models.Subject{
					Name:    st.Name,
					Code:    code,
					ClassID: cls.ID,
				}
				db.Create(&sub)
			}
			subs = append(subs, sub)
		}
		subjMap[cls.ID] = subs
	}
	return classes, secMap, subjMap
}

func seedTeachers(db *gorm.DB, classes []models.Class, subjMap map[uint][]models.Subject) []models.Teacher {
	defs := []struct {
		Name          string
		Email         string
		Phone         string
		Qualification string
	}{
		{"Prof. Rahim Ahmed", "teacher1@bidyapathsala.com", "01711220001", "M.Sc. in Mathematics, SUST"},
		{"Ms. Farzana Yasmin", "teacher2@bidyapathsala.com", "01711220002", "M.A. in English Literature"},
		{"Mr. Kamal Hossain", "teacher3@bidyapathsala.com", "01711220003", "M.Sc. in Physics, SUST"},
		{"Mrs. Shirin Akter", "teacher4@bidyapathsala.com", "01711220004", "M.A. in Bangla, DU"},
		{"Mr. Tanvir Chowdhury", "teacher5@bidyapathsala.com", "01711220005", "B.Sc. in CSE, SUST"},
		{"Ms. Nasrin Sultana", "teacher6@bidyapathsala.com", "01711220006", "M.S.S. in Sociology"},
		{"Mr. Ashraful Islam", "teacher7@bidyapathsala.com", "01711220007", "M.Sc. in Chemistry"},
		{"Mrs. Tahmina Begum", "teacher8@bidyapathsala.com", "01711220008", "M.Ed. & B.Sc. (Hons)"},
	}

	passHash, _ := utils.HashPassword("Teacher@123")
	joinBase := time.Date(2022, 1, 15, 0, 0, 0, 0, time.UTC)
	var teachers []models.Teacher

	for idx, d := range defs {
		var u models.User
		if err := db.Where("email = ?", d.Email).First(&u).Error; err != nil {
			u = models.User{
				Name:         d.Name,
				Email:        d.Email,
				PasswordHash: passHash,
				Role:         models.RoleTeacher,
				IsActive:     true,
			}
			db.Create(&u)
		}

		var tc models.Teacher
		if err := db.Where("user_id = ?", u.ID).First(&tc).Error; err != nil {
			jd := joinBase.AddDate(0, idx*3, 0)
			tc = models.Teacher{
				UserID:        u.ID,
				Phone:         d.Phone,
				Qualification: d.Qualification,
				JoinDate:      &jd,
			}
			db.Create(&tc)
		}
		teachers = append(teachers, tc)
	}

	// Assign subjects across Class 1..10 cleanly
	for cIdx, cls := range classes {
		subs := subjMap[cls.ID]
		for sIdx, sub := range subs {
			tc := teachers[(cIdx+sIdx)%len(teachers)]
			var existing models.TeacherSubject
			if err := db.Where("teacher_id = ? AND subject_id = ? AND class_id = ?", tc.ID, sub.ID, cls.ID).First(&existing).Error; err != nil {
				db.Create(&models.TeacherSubject{
					TeacherID: tc.ID,
					SubjectID: sub.ID,
					ClassID:   cls.ID,
				})
			}
		}
	}

	return teachers
}

func seedStudents(db *gorm.DB, classes []models.Class, secMap map[uint][2]models.Section) map[uint][]models.Student {
	passHash, _ := utils.HashPassword("Student@123")
	studentsByClass := make(map[uint][]models.Student)

	for lvlIdx, cls := range classes {
		lvl := lvlIdx + 1 // Class 1..10
		sections := secMap[cls.ID]

		var existingCount int64
		db.Model(&models.Student{}).Where("class_id = ?", cls.ID).Count(&existingCount)

		// Build up to 50 students per class cleanly
		for num := 1; num <= 50; num++ {
			rollNum := fmt.Sprintf("%d%02d", lvl, num) // e.g. 101..150, 1001..1050
			email := fmt.Sprintf("student%s@bidyapathsala.com", rollNum)

			sec := sections[0] // Section A: 1..25
			if num > 25 {
				sec = sections[1] // Section B: 26..50
			}

			var st models.Student
			var existingUser models.User
			if err := db.Where("email = ?", email).First(&existingUser).Error; err == nil {
				if err := db.Where("user_id = ?", existingUser.ID).First(&st).Error; err == nil {
					studentsByClass[cls.ID] = append(studentsByClass[cls.ID], st)
					continue
				}
			}

			isFemale := (lvl+num)%2 == 0
			gender := "male"
			var fName string
			if isFemale {
				gender = "female"
				fName = firstNamesFemale[(lvl*7+num)%len(firstNamesFemale)]
			} else {
				fName = firstNamesMale[(lvl*5+num)%len(firstNamesMale)]
			}
			lName := lastNames[(lvl*11+num*3)%len(lastNames)]
			fullName := fName + " " + lName

			guardianPrefix := "Md. "
			if (lvl+num)%5 == 0 {
				guardianPrefix = "Mrs. "
			}
			guardianName := guardianPrefix + firstNamesMale[(lvl*3+num*2)%len(firstNamesMale)] + " " + lName
			guardianPhone := fmt.Sprintf("017%02d%06d", lvl+10, num*137+lvl*19)
			guardianEmail := fmt.Sprintf("parent.%s@example.com", rollNum)
			area := sylhetAreas[(lvl+num)%len(sylhetAreas)]
			dob := time.Date(2020-lvl, time.Month((num%12)+1), (num%27)+1, 0, 0, 0, 0, time.UTC)
			adm := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)

			u := models.User{
				Name:         fullName,
				Email:        email,
				PasswordHash: passHash,
				Role:         models.RoleStudent,
				IsActive:     true,
			}
			if err := db.Create(&u).Error; err != nil {
				log.Fatalf("Failed creating user %s: %v", email, err)
			}

			st = models.Student{
				UserID:        u.ID,
				RollNumber:    rollNum,
				ClassID:       cls.ID,
				SectionID:     sec.ID,
				DOB:           &dob,
				Gender:        gender,
				Address:       area + ", Bangladesh",
				GuardianName:  guardianName,
				GuardianPhone: guardianPhone,
				GuardianEmail: guardianEmail,
				AdmissionDate: &adm,
			}
			if err := db.Create(&st).Error; err != nil {
				log.Fatalf("Failed creating student %s: %v", rollNum, err)
			}

			db.Create(&models.StudentQR{
				StudentID: st.ID,
				Version:   1,
			})

			studentsByClass[cls.ID] = append(studentsByClass[cls.ID], st)
		}
		fmt.Printf("✅ %-8s ready with %d students (Rolls %d01 - %d50 across Section A & B)\n",
			cls.Name, len(studentsByClass[cls.ID]), lvl, lvl)
	}

	return studentsByClass
}

func seedExamsAndResults(db *gorm.DB, classes []models.Class, subjMap map[uint][]models.Subject, studentsByClass map[uint][]models.Student) {
	midStart := time.Date(2026, 5, 10, 0, 0, 0, 0, time.UTC)
	midEnd := time.Date(2026, 5, 22, 0, 0, 0, 0, time.UTC)
	finalStart := time.Date(2026, 11, 15, 0, 0, 0, 0, time.UTC)
	finalEnd := time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC)

	for _, cls := range classes {
		var midExam, finalExam models.Exam
		if err := db.Where("class_id = ? AND type = ? AND session = ?", cls.ID, models.ExamTypeTerm, "2026").First(&midExam).Error; err != nil {
			midExam = models.Exam{
				Name:      "Mid-Term Examination 2026",
				Type:      models.ExamTypeTerm,
				ClassID:   cls.ID,
				Session:   "2026",
				StartDate: &midStart,
				EndDate:   &midEnd,
			}
			db.Create(&midExam)
		}
		if err := db.Where("class_id = ? AND type = ? AND session = ?", cls.ID, models.ExamTypeFinal, "2026").First(&finalExam).Error; err != nil {
			finalExam = models.Exam{
				Name:      "Annual Final Examination 2026",
				Type:      models.ExamTypeFinal,
				ClassID:   cls.ID,
				Session:   "2026",
				StartDate: &finalStart,
				EndDate:   &finalEnd,
			}
			db.Create(&finalExam)
		}

		subs := subjMap[cls.ID]
		students := studentsByClass[cls.ID]
		// Seed full Mid-Term & Final results for first 15 students per class,
		// plus Mid-Term-only results for next 10 students (great for Forecaster demo)
		limit := len(students)
		if limit > 25 {
			limit = 25
		}
		for idx := 0; idx < limit; idx++ {
			st := students[idx]
			for sIdx, sub := range subs {
				baseScore := 58 + ((idx*7 + sIdx*11 + int(cls.ID)*3) % 38) // 58..95
				if baseScore > 96 {
					baseScore = 96
				}
				m := float64(baseScore)
				g, gp := utils.CalculateGrade(m)
				var resMid models.Result
				if err := db.Where("student_id = ? AND exam_id = ? AND subject_id = ?", st.ID, midExam.ID, sub.ID).First(&resMid).Error; err != nil {
					db.Create(&models.Result{
						StudentID:     st.ID,
						ExamID:        midExam.ID,
						SubjectID:     sub.ID,
						MarksObtained: m,
						FullMarks:     100,
						Grade:         g,
						GradePoint:    gp,
					})
				}

				if idx < 15 {
					finalMarks := math.Min(99, m+float64((sIdx+idx)%6))
					fg, fgp := utils.CalculateGrade(finalMarks)
					var resFin models.Result
					if err := db.Where("student_id = ? AND exam_id = ? AND subject_id = ?", st.ID, finalExam.ID, sub.ID).First(&resFin).Error; err != nil {
						db.Create(&models.Result{
							StudentID:     st.ID,
							ExamID:        finalExam.ID,
							SubjectID:     sub.ID,
							MarksObtained: finalMarks,
							FullMarks:     100,
							Grade:         fg,
							GradePoint:    fgp,
						})
					}
				}
			}
		}
	}
}

func seedAttendanceAndFees(db *gorm.DB, classes []models.Class, studentsByClass map[uint][]models.Student) {
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)

	for _, cls := range classes {
		students := studentsByClass[cls.ID]
		// Seed 10 days of attendance for first 20 students per class + today's check-in for first 10
		limit := len(students)
		if limit > 20 {
			limit = 20
		}
		for idx := 0; idx < limit; idx++ {
			st := students[idx]
			for d := 0; d < 10; d++ {
				attDate := today.AddDate(0, 0, -d)
				var existing models.Attendance
				if err := db.Where("student_id = ? AND date = ?", st.ID, attDate).First(&existing).Error; err == nil {
					continue
				}

				status := models.AttendanceStatusPresent
				// Give a couple of students lower attendance to demonstrate Parent Alerts & Bunk Margin
				if idx%9 == 8 && d%2 == 0 {
					status = models.AttendanceStatusAbsent
				} else if d == 0 && idx > 14 {
					// Not arrived yet today for some
					continue
				} else if (idx+d)%7 == 0 {
					status = models.AttendanceStatusLate
				}

				var checkIn *time.Time
				if status != models.AttendanceStatusAbsent {
					ci := attDate.Add(8*time.Hour + time.Duration((idx%35))*time.Minute)
					checkIn = &ci
				}

				db.Create(&models.Attendance{
					StudentID:   st.ID,
					Date:        attDate,
					Status:      status,
					CheckInTime: checkIn,
					Source:      models.AttendanceSourceQR,
				})
			}

			// Seed sample fee records (some due, most paid)
			if idx < 10 {
				var existingFee models.Fee
				if err := db.Where("student_id = ? AND month = ? AND year = ?", st.ID, int(now.Month()), now.Year()).First(&existingFee).Error; err != nil {
					dueDate := today.AddDate(0, 0, -5)
					status := models.FeeStatusPaid
					paidAmt := 2500.0
					var paidAt *time.Time
					t := today.AddDate(0, 0, -2)
					paidAt = &t
					if idx%4 == 0 {
						status = models.FeeStatusDue
						paidAmt = 0
						paidAt = nil
					}
					db.Create(&models.Fee{
						StudentID:  st.ID,
						Month:      int(now.Month()),
						Year:       now.Year(),
						Amount:     2500,
						PaidAmount: paidAmt,
						DueDate:    &dueDate,
						Status:     status,
						PaidAt:     paidAt,
					})
				}
			}
		}
	}
}

func seedCampusModules(db *gorm.DB, teachers []models.Teacher, studentsByClass map[uint][]models.Student) {
	// 1. Exam Halls
	halls := []models.ExamHall{
		{Name: "Academic Hall 101", Rows: 6, Columns: 5, IsActive: true},
		{Name: "Academic Hall 102", Rows: 6, Columns: 5, IsActive: true},
		{Name: "Sylhet Central Auditorium", Rows: 8, Columns: 6, IsActive: true},
		{Name: "Science Wing 204", Rows: 5, Columns: 6, IsActive: true},
	}
	for _, h := range halls {
		var existing models.ExamHall
		if err := db.Where("name = ?", h.Name).First(&existing).Error; err != nil {
			db.Create(&h)
		}
	}

	// 2. Calendar Events
	now := time.Now()
	events := []models.CalendarEvent{
		{
			Title:       "Victory Day Holiday",
			Description: "National public holiday — Campus closed.",
			Category:    models.CalendarCategoryVacation,
			EventDate:   now.AddDate(0, 0, 12),
		},
		{
			Title:       "Annual Science & Robotics Fair (Sylhet)",
			Description: "Inter-class project showcase at Central Auditorium.",
			Category:    models.CalendarCategoryEvent,
			EventDate:   now.AddDate(0, 0, 5),
		},
		{
			Title:       "Mathematics Chapter 5 Assignment",
			Description: "Submit solved problem sets to respective class teachers.",
			Category:    models.CalendarCategoryAssignment,
			EventDate:   now.AddDate(0, 0, 3),
		},
		{
			Title:       "Annual Final Examination Prep Week",
			Description: "Revision schedule across Classes 1 to 10.",
			Category:    models.CalendarCategoryFinalExam,
			EventDate:   now.AddDate(0, 0, 18),
		},
	}
	for _, ev := range events {
		var existing models.CalendarEvent
		if err := db.Where("title = ?", ev.Title).First(&existing).Error; err != nil {
			db.Create(&ev)
		}
	}

	// 3. Student Clubs
	var coordID *uint
	if len(teachers) > 0 {
		id := teachers[0].ID
		coordID = &id
	}
	clubDefs := []struct {
		Name     string
		Category string
		Desc     string
	}{
		{"Sylhet Science & Robotics Club", "Science", "Hands-on STEM experiments, robotics workshops, and olympiad prep."},
		{"Bidya Pathsala Debating Society", "Literary", "Bangla and English parliamentary debating & public speaking."},
		{"Programming & ICT Club", "Technology", "Algorithmic problem solving, coding contests, and web design."},
		{"Cultural & Heritage Club", "Arts", "Music, recitation, and annual cultural celebration organizer."},
	}
	for _, cd := range clubDefs {
		var club models.Club
		if err := db.Where("name = ?", cd.Name).First(&club).Error; err != nil {
			club = models.Club{
				Name:          cd.Name,
				Category:      cd.Category,
				Description:   cd.Desc,
				CoordinatorID: coordID,
				IsActive:      true,
			}
			db.Create(&club)
			db.Create(&models.ClubEvent{
				ClubID:      club.ID,
				Title:       cd.Name + " Orientation",
				Description: "Welcome session for new members from Classes 6 to 10.",
				Location:    "Sylhet Campus Auditorium",
				EventDate:   now.AddDate(0, 0, 7),
				Status:      models.ClubEventStatusUpcoming,
			})
		}
	}

	// 4. Question Bank Entries
	qEntries := []models.QuestionEntry{
		{
			EntryType:    "question",
			Subject:      "Mathematics",
			ExamType:     "Annual Final Exam",
			AcademicYear: "2025",
			Title:        "Class 10 Higher Geometry & Trigonometry Question Paper",
			Details:      "Complete board-standard question set covering Chapters 8 and 9.",
		},
		{
			EntryType:    "suggestion",
			Subject:      "General Science",
			ExamType:     "Mid-Term Exam",
			AcademicYear: "2026",
			Title:        "Class 8 Science Quick Revision Topics",
			Details:      "Focus on Cell Biology, Chemical Reactions, and Light Refraction.",
		},
		{
			EntryType:    "question",
			Subject:      "English",
			ExamType:     "Mid-Term Exam",
			AcademicYear: "2025",
			Title:        "Class 9 Grammar & Composition Past Paper",
			Details:      "Includes unseen comprehension, narration, and formal letter prompts.",
		},
	}
	for _, qe := range qEntries {
		var existing models.QuestionEntry
		if err := db.Where("title = ?", qe.Title).First(&existing).Error; err != nil {
			db.Create(&qe)
		}
	}
}
