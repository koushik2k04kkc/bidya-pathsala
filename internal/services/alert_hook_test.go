package services

import (
	"os"
	"testing"
	"time"

	"github.com/joho/godotenv"
	"github.com/user/vidya-pathsala/internal/database"
	"github.com/user/vidya-pathsala/internal/models"
)

func TestSendArrivalAlert(t *testing.T) {
	_ = godotenv.Load("../../.env", "../.env", ".env")
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgres://postgres:postgres@localhost:5432/bidya_pathsala?sslmode=disable"
	}

	db, err := database.Connect(dbURL)
	if err != nil {
		t.Skipf("skipping arrival hook DB test: database connection failed (%v)", err)
		return
	}

	// Run migration to ensure tables exist
	_ = database.Migrate(db)

	tx := db.Begin()
	defer tx.Rollback()

	// Create test user and class
	u := models.User{
		Name:     "Test Arrival Student",
		Email:    "test.arrival@example.com",
		Role:     models.RoleStudent,
		IsActive: true,
	}
	if err := tx.Create(&u).Error; err != nil {
		t.Fatalf("failed to create user: %v", err)
	}

	c := models.Class{Name: "Arrival Test Class"}
	if err := tx.Create(&c).Error; err != nil {
		t.Fatalf("failed to create class: %v", err)
	}

	sec := models.Section{Name: "Section A", ClassID: c.ID}
	_ = tx.Create(&sec)

	// Case 1: Student with missing email & invalid phone
	sNoContact := models.Student{
		UserID:        u.ID,
		RollNumber:    "ARR-001",
		ClassID:       c.ID,
		SectionID:     sec.ID,
		GuardianEmail: "",
		GuardianPhone: "invalid-phone",
	}
	if err := tx.Create(&sNoContact).Error; err != nil {
		t.Fatalf("failed to create student: %v", err)
	}

	now := time.Date(2026, 11, 12, 8, 15, 0, 0, DhakaLocation())

	// Missing contact should succeed without error (alerts marked skipped)
	err = SendArrivalAlert(tx, sNoContact.ID, now)
	if err != nil {
		t.Fatalf("expected missing contact to be skipped without error, got %v", err)
	}

	var skippedAlerts []models.Alert
	tx.Where("student_id = ? AND type = ?", sNoContact.ID, models.AlertTypeArrival).Find(&skippedAlerts)
	if len(skippedAlerts) != 2 {
		t.Fatalf("expected 2 skipped arrival alerts (email & sms), got %d", len(skippedAlerts))
	}
	for _, a := range skippedAlerts {
		if a.Status != models.AlertStatusSkipped {
			t.Errorf("expected status=skipped for invalid contact, got %s", a.Status)
		}
	}

	// Case 2: Student with valid contact
	uValid := models.User{
		Name:     "Valid Student",
		Email:    "valid.arrival@example.com",
		Role:     models.RoleStudent,
		IsActive: true,
	}
	_ = tx.Create(&uValid)

	sValid := models.Student{
		UserID:        uValid.ID,
		RollNumber:    "ARR-002",
		ClassID:       c.ID,
		SectionID:     sec.ID,
		GuardianEmail: "valid.parent@example.com",
		GuardianPhone: "01712345678",
	}
	_ = tx.Create(&sValid)

	// First scan of the day
	err = SendArrivalAlert(tx, sValid.ID, now)
	if err != nil {
		t.Fatalf("unexpected error on first arrival alert: %v", err)
	}

	var validAlerts []models.Alert
	tx.Where("student_id = ? AND type = ?", sValid.ID, models.AlertTypeArrival).Find(&validAlerts)
	if len(validAlerts) != 2 {
		t.Fatalf("expected 2 arrival alerts created, got %d", len(validAlerts))
	}

	// Case 3: Dedup - Second scan of the same day creates zero new alerts
	secondScan := now.Add(20 * time.Minute)
	err = SendArrivalAlert(tx, sValid.ID, secondScan)
	if err != nil {
		t.Fatalf("unexpected error on second scan: %v", err)
	}

	var afterSecondScan []models.Alert
	tx.Where("student_id = ? AND type = ?", sValid.ID, models.AlertTypeArrival).Find(&afterSecondScan)
	if len(afterSecondScan) != 2 {
		t.Errorf("dedup failed: expected still 2 arrival alerts, got %d", len(afterSecondScan))
	}

	// Allow background delivery goroutines to complete before rolling back transaction
	time.Sleep(60 * time.Millisecond)
}
