package models

import (
	"time"

	"github.com/user/vidya-pathsala/internal/database"
)

// MeritPublication records when an admin publishes a merit list for students to view.
type MeritPublication struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	ClassID     uint      `gorm:"not null;uniqueIndex:idx_merit_pub_scope" json:"class_id"`
	Class       *Class    `gorm:"foreignKey:ClassID" json:"class,omitempty"`
	Session     string    `gorm:"size:50;not null;uniqueIndex:idx_merit_pub_scope" json:"session"`
	ExamType    string    `gorm:"size:50;not null;uniqueIndex:idx_merit_pub_scope" json:"exam_type"` // class_test | term | final | all
	PublishedBy uint      `gorm:"not null" json:"published_by"`
	Publisher   *User     `gorm:"foreignKey:PublishedBy" json:"publisher,omitempty"`
	PublishedAt time.Time `gorm:"not null" json:"published_at"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func init() {
	database.RegisterModel(&MeritPublication{})
}
