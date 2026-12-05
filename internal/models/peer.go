package models

import (
	"time"

	"github.com/user/vidya-pathsala/internal/database"
)

const (
	PeerStatusPending   = "pending"
	PeerStatusAccepted  = "accepted"
	PeerStatusDeclined  = "declined"
	PeerStatusCompleted = "completed"
	PeerStatusCancelled = "cancelled"
)

// TutorProfile represents a student's opt-in preference to peer tutor a specific subject.
type TutorProfile struct {
	ID            uint      `gorm:"primaryKey" json:"id"`
	StudentID     uint      `gorm:"not null;uniqueIndex:idx_tutor_student_subject" json:"student_id"`
	Student       *Student  `gorm:"foreignKey:StudentID" json:"student,omitempty"`
	SubjectID     uint      `gorm:"not null;uniqueIndex:idx_tutor_student_subject" json:"subject_id"`
	Subject       *Subject  `gorm:"foreignKey:SubjectID" json:"subject,omitempty"`
	OptedIn       bool      `gorm:"not null;default:false;index" json:"opted_in"`
	Note          string    `gorm:"size:300" json:"note"`
	AvailableDays string    `gorm:"size:120" json:"available_days"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// TutorRequest tracks a peer tutoring request between two same-class students.
type TutorRequest struct {
	ID             uint       `gorm:"primaryKey" json:"id"`
	RequesterID    uint       `gorm:"not null;index:idx_tutor_req_requester" json:"requester_id"`
	Requester      *Student   `gorm:"foreignKey:RequesterID" json:"requester,omitempty"`
	TutorStudentID uint       `gorm:"not null;index:idx_tutor_req_tutor" json:"tutor_student_id"`
	TutorStudent   *Student   `gorm:"foreignKey:TutorStudentID" json:"tutor_student,omitempty"`
	SubjectID      uint       `gorm:"not null;index:idx_tutor_req_subject" json:"subject_id"`
	Subject        *Subject   `gorm:"foreignKey:SubjectID" json:"subject,omitempty"`
	Message        string     `gorm:"size:300" json:"message"`
	Status         string     `gorm:"size:30;not null;default:'pending';index:idx_tutor_req_status" json:"status"`
	RespondedAt    *time.Time `json:"responded_at,omitempty"`
	CompletedAt    *time.Time `json:"completed_at,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

func init() {
	database.RegisterModel(&TutorProfile{}, &TutorRequest{})
}
