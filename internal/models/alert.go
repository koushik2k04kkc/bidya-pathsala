package models

import (
	"time"

	"github.com/user/vidya-pathsala/internal/database"
)

const (
	AlertTypeLowAttendance = "low_attendance"
	AlertTypeOverdueFee    = "overdue_fee"
	AlertTypeArrival       = "arrival"

	AlertChannelEmail = "email"
	AlertChannelSMS   = "sms"

	AlertStatusPending = "pending"
	AlertStatusSent    = "sent"
	AlertStatusFailed  = "failed"
	AlertStatusSkipped = "skipped"
)

// Alert represents a parent notification dispatched via email or SMS.
type Alert struct {
	ID        uint       `gorm:"primaryKey" json:"id"`
	StudentID uint       `gorm:"not null;index" json:"student_id"`
	Student   *Student   `gorm:"foreignKey:StudentID" json:"student,omitempty"`
	Type      string     `gorm:"size:30;not null;index" json:"type"`                       // low_attendance | overdue_fee | arrival
	Channel   string     `gorm:"size:20;not null;uniqueIndex:idx_alert_dedup" json:"channel"` // email | sms
	Recipient string     `gorm:"size:255" json:"recipient"`
	Subject   string     `gorm:"size:255" json:"subject"`
	Message   string     `gorm:"type:text;not null" json:"message"`
	Status    string     `gorm:"size:20;not null;default:'pending';index" json:"status"` // pending | sent | failed | skipped
	ErrorMsg  string     `gorm:"type:text" json:"error_msg"`
	Attempts  int        `gorm:"not null;default:0" json:"attempts"`
	DedupKey  string     `gorm:"size:128;not null;uniqueIndex:idx_alert_dedup" json:"dedup_key"`
	SentAt    *time.Time `json:"sent_at,omitempty"`
	CreatedAt time.Time  `gorm:"index" json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}

func init() {
	database.RegisterModel(&Alert{})
}
