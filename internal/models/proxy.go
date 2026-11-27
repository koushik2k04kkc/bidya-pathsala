package models

import (
	"time"

	"github.com/user/vidya-pathsala/internal/database"
	"gorm.io/gorm"
)

const (
	ProxyStatusAssigned  = "assigned"
	ProxyStatusNotified  = "notified"
	ProxyStatusCancelled = "cancelled"
)

type ProxyAssignment struct {
	ID              uint           `gorm:"primaryKey" json:"id"`
	AbsentTeacherID uint           `gorm:"not null;index" json:"absent_teacher_id"`
	ProxyTeacherID  uint           `gorm:"not null;index" json:"proxy_teacher_id"`
	ClassID         *uint          `gorm:"index" json:"class_id,omitempty"`
	SubjectID       *uint          `gorm:"index" json:"subject_id,omitempty"`
	ProxyDate       time.Time      `gorm:"type:date;not null;index" json:"proxy_date"`
	PeriodNumber    int            `gorm:"not null;index" json:"period_number"`
	Reason          string         `gorm:"size:255" json:"reason"`
	Status          string         `gorm:"size:30;not null;default:assigned;index" json:"status"`
	NotifiedAt      *time.Time     `json:"notified_at,omitempty"`
	CreatedBy       uint           `json:"created_by"`
	CreatedAt       time.Time      `json:"created_at"`
	UpdatedAt       time.Time      `json:"updated_at"`
	DeletedAt       gorm.DeletedAt `gorm:"index" json:"-"`
}

type ProxyNotification struct {
	ID                uint           `gorm:"primaryKey" json:"id"`
	ProxyAssignmentID uint           `gorm:"not null;index" json:"proxy_assignment_id"`
	RecipientID       uint           `gorm:"not null;index" json:"recipient_id"`
	RecipientRole     string         `gorm:"size:30;not null" json:"recipient_role"` // proxy_teacher|absent_teacher|admin
	Channel           string         `gorm:"size:20;not null;default:in_app" json:"channel"`
	Message           string         `gorm:"type:text;not null" json:"message"`
	IsRead            bool           `gorm:"not null;default:false" json:"is_read"`
	CreatedAt         time.Time      `json:"created_at"`
	UpdatedAt         time.Time      `json:"updated_at"`
	DeletedAt         gorm.DeletedAt `gorm:"index" json:"-"`
}

func init() {
	database.RegisterModel(&ProxyAssignment{}, &ProxyNotification{})
}