package models

import (
	"time"

	"github.com/user/vidya-pathsala/internal/database"
	"gorm.io/gorm"
)

const (
	HomeworkTypeHomework   = "homework"
	HomeworkTypeAssignment = "assignment"

	SubmissionStatusSubmitted = "submitted"
	SubmissionStatusGraded    = "graded"
)

type HomeworkAssignment struct {
	ID            uint           `gorm:"primaryKey" json:"id"`
	Title         string         `gorm:"size:255;not null" json:"title"`
	Type          string         `gorm:"size:30;not null;default:'homework'" json:"type"` // homework | assignment
	ClassID       uint           `gorm:"not null;index" json:"class_id"`
	Class         *Class         `gorm:"foreignKey:ClassID" json:"class,omitempty"`
	SubjectID     uint           `gorm:"not null;index" json:"subject_id"`
	Subject       *Subject       `gorm:"foreignKey:SubjectID" json:"subject,omitempty"`
	TeacherUserID uint           `gorm:"not null;index" json:"teacher_user_id"`
	Description   string         `gorm:"type:text" json:"description"`
	AttachmentURL string         `gorm:"size:500" json:"attachment_url,omitempty"`
	DueDate       time.Time      `gorm:"type:date;not null;index" json:"due_date"`
	MaxMarks      float64        `gorm:"not null;default:20" json:"max_marks"`
	CreatedAt     time.Time      `json:"created_at"`
	UpdatedAt     time.Time      `json:"updated_at"`
	DeletedAt     gorm.DeletedAt `gorm:"index" json:"-"`
}

type HomeworkSubmission struct {
	ID              uint                `gorm:"primaryKey" json:"id"`
	AssignmentID    uint                `gorm:"not null;uniqueIndex:idx_hw_assign_student" json:"assignment_id"`
	Assignment      *HomeworkAssignment `gorm:"foreignKey:AssignmentID" json:"assignment,omitempty"`
	StudentID       uint                `gorm:"not null;uniqueIndex:idx_hw_assign_student" json:"student_id"`
	Student         *Student            `gorm:"foreignKey:StudentID" json:"student,omitempty"`
	SubmissionText  string              `gorm:"type:text;not null" json:"submission_text"`
	AttachmentURL   string              `gorm:"size:500" json:"attachment_url,omitempty"`
	SubmittedAt     time.Time           `gorm:"not null" json:"submitted_at"`
	Status          string              `gorm:"size:20;not null;default:'submitted'" json:"status"` // submitted | graded
	MarksAwarded    *float64            `json:"marks_awarded,omitempty"`
	TeacherFeedback string              `gorm:"type:text" json:"teacher_feedback,omitempty"`
	GradedAt        *time.Time          `json:"graded_at,omitempty"`
	CreatedAt       time.Time           `json:"created_at"`
	UpdatedAt       time.Time           `json:"updated_at"`
}

func init() {
	database.RegisterModel(&HomeworkAssignment{}, &HomeworkSubmission{})
}
