package services

/*
Package services provides parent alert integrations.

Integration Guide for Day 7 (Smart Gate QR Check-In):
When a student successfully scans their QR code at the campus gate, invoke:

    services.SendArrivalAlert(db, student.ID, time.Now())

This function checks for existing arrival alerts on the current calendar day
(dedup: one per student per day in Asia/Dhaka timezone). If not already dispatched,
it creates the arrival records and delivers notifications to guardians asynchronously
in a safe goroutine with panic recovery. This guarantees the gate scanner API response
is never delayed or interrupted by SMTP or SMS gateway latencies.
*/

import (
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/user/vidya-pathsala/internal/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// SendArrivalAlert dispatches an immediate check-in alert to the student's parents.
// Execution of email and SMS delivery runs in a non-blocking background goroutine with recovery.
func SendArrivalAlert(db *gorm.DB, studentID uint, arrivedAt time.Time) error {
	if db == nil {
		return fmt.Errorf("database handle cannot be nil")
	}

	var student models.Student
	if err := db.Preload("User").Preload("Class").First(&student, studentID).Error; err != nil {
		return fmt.Errorf("student with id %d not found: %w", studentID, err)
	}

	cfg := LoadAlertConfig()
	loc := DhakaLocation()
	dhakaArrival := arrivedAt.In(loc)
	dateKey := dhakaArrival.Format("2006-01-02")
	dedupBase := fmt.Sprintf("arrival:%d:%s", studentID, dateKey)

	studentName := ""
	if student.User != nil {
		studentName = student.User.Name
	}
	className := ""
	if student.Class != nil {
		className = student.Class.Name
	}

	content := RenderArrivalAlert(cfg, studentName, className, student.RollNumber, dhakaArrival)

	var toDeliver []*models.Alert

	// 1. Prepare Email Arrival Alert
	emailRecipient := strings.TrimSpace(student.GuardianEmail)
	emailStatus := models.AlertStatusPending
	emailErrorMsg := ""
	if valEmail, err := ValidateEmail(emailRecipient); err != nil {
		emailStatus = models.AlertStatusSkipped
		emailErrorMsg = err.Error()
	} else {
		emailRecipient = valEmail
	}

	emailAlert := &models.Alert{
		StudentID: studentID,
		Type:      models.AlertTypeArrival,
		Channel:   models.AlertChannelEmail,
		Recipient: emailRecipient,
		Subject:   content.Subject,
		Message:   content.EmailBody,
		Status:    emailStatus,
		ErrorMsg:  emailErrorMsg,
		Attempts:  0,
		DedupKey:  dedupBase,
		CreatedAt: arrivedAt,
		UpdatedAt: arrivedAt,
	}

	resEmail := db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "dedup_key"}, {Name: "channel"}},
		DoNothing: true,
	}).Create(emailAlert)

	if resEmail.Error == nil && resEmail.RowsAffected > 0 && emailAlert.Status == models.AlertStatusPending {
		toDeliver = append(toDeliver, emailAlert)
	}

	// 2. Prepare SMS Arrival Alert
	phoneRecipient := strings.TrimSpace(student.GuardianPhone)
	smsStatus := models.AlertStatusPending
	smsErrorMsg := ""
	if valPhone, err := NormalizeAndValidateBDPhone(phoneRecipient); err != nil {
		smsStatus = models.AlertStatusSkipped
		smsErrorMsg = err.Error()
	} else {
		phoneRecipient = valPhone
	}

	smsAlert := &models.Alert{
		StudentID: studentID,
		Type:      models.AlertTypeArrival,
		Channel:   models.AlertChannelSMS,
		Recipient: phoneRecipient,
		Subject:   content.Subject,
		Message:   content.SMSBody,
		Status:    smsStatus,
		ErrorMsg:  smsErrorMsg,
		Attempts:  0,
		DedupKey:  dedupBase,
		CreatedAt: arrivedAt,
		UpdatedAt: arrivedAt,
	}

	resSMS := db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "dedup_key"}, {Name: "channel"}},
		DoNothing: true,
	}).Create(smsAlert)

	if resSMS.Error == nil && resSMS.RowsAffected > 0 && smsAlert.Status == models.AlertStatusPending {
		toDeliver = append(toDeliver, smsAlert)
	}

	// 3. Dispatch deliveries asynchronously in a safe goroutine with recover
	if len(toDeliver) > 0 {
		go func(alerts []*models.Alert, c AlertConfig) {
			defer func() {
				if r := recover(); r != nil {
					log.Printf("[ArrivalAlert:panic] recovered: %v\n", r)
				}
			}()

			emailNotif, smsNotif := BuildNotifiers(c)
			for _, a := range alerts {
				var notif Notifier
				if a.Channel == models.AlertChannelEmail {
					notif = emailNotif
				} else if a.Channel == models.AlertChannelSMS {
					notif = smsNotif
				}
				if notif == nil {
					continue
				}

				sendErr := notif.Send(a.Recipient, a.Subject, a.Message)
				now := time.Now()
				a.Attempts++
				a.UpdatedAt = now
				if sendErr != nil {
					a.Status = models.AlertStatusFailed
					a.ErrorMsg = sendErr.Error()
				} else {
					a.Status = models.AlertStatusSent
					a.SentAt = &now
					a.ErrorMsg = ""
				}

				_ = db.Model(a).Select("status", "error_msg", "attempts", "sent_at", "updated_at").Updates(a)
			}
		}(toDeliver, cfg)
	}

	return nil
}
