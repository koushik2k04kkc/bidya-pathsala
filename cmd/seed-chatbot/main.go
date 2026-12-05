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
	fmt.Println("🤖 Seeding Data for AI Chatbot Assistant")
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
	if db.Where("name = ?", "Class 8 Assistant").First(&cls).Error != nil {
		cls = models.Class{Name: "Class 8 Assistant"}
		db.Create(&cls)
	}
	var secA models.Section
	if db.Where("name = ? AND class_id = ?", "Section A", cls.ID).First(&secA).Error != nil {
		secA = models.Section{Name: "Section A", ClassID: cls.ID}
		db.Create(&secA)
	}

	passHash, _ := utils.HashPassword("Student123!")
	var su models.User
	if db.Where("email = ?", "chat.student@bidyapathsala.com").First(&su).Error != nil {
		su = models.User{
			Name:         "Tanvir Assistant Demo",
			Email:        "chat.student@bidyapathsala.com",
			PasswordHash: passHash,
			Role:         models.RoleStudent,
			IsActive:     true,
		}
		db.Create(&su)
	}
	var st models.Student
	if db.Where("user_id = ?", su.ID).First(&st).Error != nil {
		adm := time.Date(2026, 1, 10, 0, 0, 0, 0, time.UTC)
		st = models.Student{
			UserID:        su.ID,
			RollNumber:    "CHAT801",
			ClassID:       cls.ID,
			SectionID:     secA.ID,
			Gender:        "male",
			AdmissionDate: &adm,
		}
		db.Create(&st)
	}

	today := time.Date(time.Now().Year(), time.Now().Month(), time.Now().Day(), 0, 0, 0, 0, time.UTC)
	var att models.Attendance
	if db.Where("student_id = ? AND date = ?", st.ID, today).First(&att).Error != nil {
		now := time.Now()
		db.Create(&models.Attendance{
			StudentID:   st.ID,
			Date:        today,
			Status:      models.AttendanceStatusPresent,
			CheckInTime: &now,
			Source:      models.AttendanceSourceManual,
		})
	}

	var fee models.Fee
	if db.Where("student_id = ? AND month = ? AND year = ?", st.ID, int(today.Month()), today.Year()).First(&fee).Error != nil {
		due := today.AddDate(0, 0, 7)
		db.Create(&models.Fee{
			StudentID: st.ID,
			Month:     int(today.Month()),
			Year:      today.Year(),
			Amount:    2500,
			DueDate:   &due,
			Status:    models.FeeStatusDue,
		})
	}

	chatCfg := services.LoadChatbotConfig()
	repo := services.NewGORMChatbotRepository(db)
	var llm services.LLMClient
	if chatCfg.APIKey != "" {
		llm = services.NewHTTPAnthropicClient(chatCfg.APIKey, chatCfg.Timeout)
	}
	svc := services.NewChatbotService(repo, llm, chatCfg)
	status, err := svc.GetStatus(models.RoleStudent, su.ID)
	if err != nil {
		log.Fatalf("Chatbot status check failed: %v", err)
	}

	fmt.Printf("✅ Chatbot Assistant ready (mode=%s, enabled=%v, model=%s, daily_limit=%d, remaining_today=%d).\n",
		status.Mode, status.Enabled, status.Model, status.DailyLimit, status.RemainingToday)
	fmt.Println("ℹ️  Zero chat messages are stored in PostgreSQL; only daily per-user usage counts live in chat_usages.")
	fmt.Println("🔑 Demo Student Login: chat.student@bidyapathsala.com / Student123!")
}
