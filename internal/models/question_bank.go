package models

import (
	"time"

	"github.com/user/vidya-pathsala/internal/database"
)

type QuestionEntry struct {
	ID           uint      `gorm:"primaryKey" json:"id"`
	EntryType    string    `gorm:"size:30;not null;default:'question'" json:"entry_type"`
	Subject      string    `gorm:"size:120;not null" json:"subject"`
	ExamType     string    `gorm:"size:80;not null" json:"exam_type"`
	AcademicYear string    `gorm:"size:20;not null" json:"academic_year"`
	Title        string    `gorm:"size:200;not null" json:"title"`
	Details      string    `gorm:"type:text" json:"details"`
	ResourceURL  string    `gorm:"size:300" json:"resource_url"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

func init() {
	database.RegisterModel(&QuestionEntry{})
}