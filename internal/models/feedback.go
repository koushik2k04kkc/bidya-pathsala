package models

import (
	"time"

	"github.com/user/vidya-pathsala/internal/database"
)

const (
	FeedbackCategoryTeacher  = "teacher"
	FeedbackCategorySubject  = "subject"
	FeedbackCategoryFacility = "facility"
	FeedbackCategoryGeneral  = "general"
	FeedbackCategorySafety   = "safety"

	FeedbackStatusNew      = "new"
	FeedbackStatusReviewed = "reviewed"
	FeedbackStatusActioned = "actioned"
	FeedbackStatusHidden   = "hidden"
)

// Feedback stores truly anonymous feedback.
// INVARIANT: Must NEVER contain user_id, student_id, class_id, IP, user_agent, or exact timestamps.
type Feedback struct {
	ID                uint      `gorm:"primaryKey" json:"id"`
	Category          string    `gorm:"size:20;not null;index" json:"category"` // teacher|subject|facility|general|safety
	TargetTeacherID   *uint     `gorm:"index" json:"target_teacher_id,omitempty"`
	TargetSubjectID   *uint     `gorm:"index" json:"target_subject_id,omitempty"`
	Rating            *int      `json:"rating,omitempty"` // 1-5 when category is teacher|subject
	Text              string    `gorm:"type:text;not null" json:"text"`
	Status            string    `gorm:"size:20;not null;default:'new';index" json:"status"` // new|reviewed|actioned|hidden
	Flagged           bool      `gorm:"not null;default:false;index" json:"flagged"`
	Urgent            bool      `gorm:"not null;default:false;index" json:"urgent"`
	AdminNote         string    `gorm:"type:text" json:"admin_note,omitempty"`
	AdminResponse     string    `gorm:"type:text" json:"admin_response,omitempty"`
	ResponsePublished bool      `gorm:"not null;default:false;index" json:"response_published"`
	CreatedDay        time.Time `gorm:"type:date;not null;index" json:"created_day"` // date only, no time
}

// FeedbackThrottle stores unlinkable HMAC-SHA256 rate-limit tokens completely separate from Feedback rows.
type FeedbackThrottle struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Token     string    `gorm:"size:64;uniqueIndex;not null" json:"token"`
	ExpiresAt time.Time `gorm:"not null;index" json:"expires_at"`
}

func init() {
	database.RegisterModel(&Feedback{}, &FeedbackThrottle{})
}
