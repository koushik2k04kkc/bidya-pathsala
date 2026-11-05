package models

import (
	"time"

	"github.com/user/vidya-pathsala/internal/database"
	"gorm.io/gorm"
)

const (
	FeeStatusPaid    = "paid"
	FeeStatusPartial = "partial"
	FeeStatusDue     = "due"
)

type Fee struct {
	ID         uint           `gorm:"primaryKey" json:"id"`
	StudentID  uint           `gorm:"not null;index" json:"student_id"`
	Student    *Student       `gorm:"foreignKey:StudentID" json:"student,omitempty"`
	Month      int            `gorm:"not null" json:"month"` // 1-12
	Year       int            `gorm:"not null;index" json:"year"`
	Amount     float64        `gorm:"not null;default:0" json:"amount"`
	PaidAmount float64        `gorm:"not null;default:0" json:"paid_amount"`
	DueDate    *time.Time     `json:"due_date,omitempty"`
	Status     string         `gorm:"size:20;not null;default:'due'" json:"status"` // paid|partial|due
	PaidAt     *time.Time     `json:"paid_at,omitempty"`
	CreatedAt  time.Time      `json:"created_at"`
	UpdatedAt  time.Time      `json:"updated_at"`
	DeletedAt  gorm.DeletedAt `gorm:"index" json:"-"`
}

func init() {
	database.RegisterModel(&Fee{})
}
