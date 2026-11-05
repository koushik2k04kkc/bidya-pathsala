package models

import (
	"time"

	"github.com/user/vidya-pathsala/internal/database"
	"gorm.io/gorm"
)

const (
	ExamTypeClassTest = "class_test"
	ExamTypeTerm      = "term"
	ExamTypeFinal     = "final"
)

type Exam struct {
	ID        uint           `gorm:"primaryKey" json:"id"`
	Name      string         `gorm:"size:255;not null" json:"name"`
	Type      string         `gorm:"size:50;not null" json:"type"` // class_test|term|final
	ClassID   uint           `gorm:"not null;index" json:"class_id"`
	Class     *Class         `gorm:"foreignKey:ClassID" json:"class,omitempty"`
	Session   string         `gorm:"size:50;not null;index" json:"session"` // e.g. "2026"
	StartDate *time.Time     `json:"start_date,omitempty"`
	EndDate   *time.Time     `json:"end_date,omitempty"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`
}

func init() {
	database.RegisterModel(&Exam{})
}
