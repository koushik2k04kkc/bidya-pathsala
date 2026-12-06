package models

import (
	"time"

	"github.com/user/vidya-pathsala/internal/database"
)

func init() {
	database.RegisterModel(
		&StudyExamGoal{},
		&StudyTopic{},
		&StudyLog{},
	)
}

// StudyExamGoal stores the student's target exam and date for countdown calculation
type StudyExamGoal struct {
	ID        uint      `gorm:"primaryKey"`
	UserID    uint      `gorm:"not null;index"`
	ExamName  string    `gorm:"size:120;not null"`
	ExamDate  time.Time `gorm:"not null"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

// StudyTopic tracks syllabus chapters/topics, completion status, and difficulty/weakness
type StudyTopic struct {
	ID          uint      `gorm:"primaryKey"`
	UserID      uint      `gorm:"not null;index"`
	Subject     string    `gorm:"size:80;not null;index"`
	ChapterName string    `gorm:"size:160;not null"`
	Status      string    `gorm:"size:30;default:'Not Started'"` // Not Started, In Progress, Revised
	Difficulty  string    `gorm:"size:30;default:'Medium'"`      // Easy, Medium, Weak
	Notes       string    `gorm:"type:text"`
	LastRevised *time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// StudyLog records daily study sessions per subject
type StudyLog struct {
	ID           uint      `gorm:"primaryKey"`
	UserID       uint      `gorm:"not null;index"`
	Subject      string    `gorm:"size:80;not null"`
	DurationMins int       `gorm:"not null"`
	FocusNote    string    `gorm:"size:255"`
	StudiedAt    time.Time `gorm:"not null;index"`
	CreatedAt    time.Time
}