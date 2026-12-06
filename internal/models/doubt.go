package models

import "time"

const (
	DoubtStatusOpen     = "open"
	DoubtStatusAnswered = "answered"
	DoubtStatusResolved = "resolved"

	DoubtUrgencyExam     = "Exam Doubt"
	DoubtUrgencyHomework = "Homework"
	DoubtUrgencyConcept  = "Concept"
)

// DoubtPost represents a student's question on the Smart Doubt Board.
type DoubtPost struct {
	ID             uint         `gorm:"primaryKey" json:"id"`
	StudentID      uint         `gorm:"index;not null" json:"student_id"`
	StudentName    string       `gorm:"size:120;not null" json:"student_name"`
	RollNumber     string       `gorm:"size:50;not null" json:"roll_number"`
	ClassName      string       `gorm:"size:60;not null" json:"class_name"`
	IsAnonymous    bool         `gorm:"not null;default:false" json:"is_anonymous"`
	Subject        string       `gorm:"size:80;index;not null" json:"subject"`
	Chapter        string       `gorm:"size:120;index;not null" json:"chapter"`
	Urgency        string       `gorm:"size:40;index;not null;default:'Concept'" json:"urgency"`
	Title          string       `gorm:"size:200;not null" json:"title"`
	Body           string       `gorm:"type:text;not null" json:"body"`
	Status         string       `gorm:"size:24;index;not null;default:'open'" json:"status"` // open | answered | resolved
	SameDoubtCount int          `gorm:"not null;default:1" json:"same_doubt_count"`
	Replies        []DoubtReply `gorm:"foreignKey:DoubtID;constraint:OnDelete:CASCADE" json:"replies"`
	CreatedAt      time.Time    `json:"created_at"`
	UpdatedAt      time.Time    `json:"updated_at"`
}

// DoubtReply represents a teacher or student response to a DoubtPost.
type DoubtReply struct {
	ID         uint      `gorm:"primaryKey" json:"id"`
	DoubtID    uint      `gorm:"index;not null" json:"doubt_id"`
	AuthorRole string    `gorm:"size:24;not null;default:'student'" json:"author_role"` // teacher | student
	AuthorName string    `gorm:"size:120;not null" json:"author_name"`
	Body       string    `gorm:"type:text;not null" json:"body"`
	IsAccepted bool      `gorm:"not null;default:false" json:"is_accepted"`
	CreatedAt  time.Time `json:"created_at"`
}