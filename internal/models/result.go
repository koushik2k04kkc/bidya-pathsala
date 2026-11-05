package models

import (
	"time"

	"github.com/user/vidya-pathsala/internal/database"
	"gorm.io/gorm"
)

type Result struct {
	ID            uint           `gorm:"primaryKey" json:"id"`
	StudentID     uint           `gorm:"not null;uniqueIndex:idx_student_exam_subject" json:"student_id"`
	Student       *Student       `gorm:"foreignKey:StudentID" json:"student,omitempty"`
	ExamID        uint           `gorm:"not null;uniqueIndex:idx_student_exam_subject" json:"exam_id"`
	Exam          *Exam          `gorm:"foreignKey:ExamID" json:"exam,omitempty"`
	SubjectID     uint           `gorm:"not null;uniqueIndex:idx_student_exam_subject" json:"subject_id"`
	Subject       *Subject       `gorm:"foreignKey:SubjectID" json:"subject,omitempty"`
	MarksObtained float64        `gorm:"not null;default:0" json:"marks_obtained"`
	FullMarks     float64        `gorm:"not null;default:100" json:"full_marks"`
	Grade         string         `gorm:"size:10" json:"grade"`
	GradePoint    float64        `gorm:"not null;default:0" json:"grade_point"`
	CreatedAt     time.Time      `json:"created_at"`
	UpdatedAt     time.Time      `json:"updated_at"`
	DeletedAt     gorm.DeletedAt `gorm:"index" json:"-"`
}

func init() {
	database.RegisterModel(&Result{})
}
