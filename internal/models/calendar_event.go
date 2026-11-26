package models

import (
	"time"

	"github.com/user/vidya-pathsala/internal/database"
	"gorm.io/gorm"
)

const (
	CalendarCategoryVacation   = "vacation"
	CalendarCategoryFinalExam  = "final_exam"
	CalendarCategoryClassTest  = "class_test"
	CalendarCategoryQuiz       = "quiz"
	CalendarCategoryAssignment = "assignment"
	CalendarCategoryEvent      = "event"
)

type CalendarEvent struct {
	ID          uint           `gorm:"primaryKey" json:"id"`
	Title       string         `gorm:"size:255;not null" json:"title"`
	Description string         `gorm:"type:text" json:"description"`
	Category    string         `gorm:"size:40;not null;index" json:"category"` // vacation|final_exam|class_test|quiz|assignment|event
	EventDate   time.Time      `gorm:"type:date;not null;index" json:"event_date"`
	EndDate     *time.Time     `gorm:"type:date" json:"end_date,omitempty"`
	ClassID     *uint          `gorm:"index" json:"class_id,omitempty"`
	CreatedBy   uint           `json:"created_by"`
	CreatedAt   time.Time      `json:"created_at"`
	UpdatedAt   time.Time      `json:"updated_at"`
	DeletedAt   gorm.DeletedAt `gorm:"index" json:"-"`
}

func init() {
	database.RegisterModel(&CalendarEvent{})
}