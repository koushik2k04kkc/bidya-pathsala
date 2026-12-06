package models

import (
	"time"

	"github.com/user/vidya-pathsala/internal/database"
	"gorm.io/gorm"
)

const (
	NoticePriorityNormal = "Normal"
	NoticePriorityHigh   = "High"
	NoticePriorityUrgent = "Urgent"

	NoticeAudienceAll      = "All"
	NoticeAudienceStudents = "Students"
	NoticeAudienceTeachers = "Teachers"
)

type Notice struct {
	gorm.Model
	Title          string       `gorm:"size:180;not null" json:"title"`
	Content        string       `gorm:"type:text;not null" json:"content"`
	Category       string       `gorm:"size:60;default:'Academic';not null;index" json:"category"`
	Priority       string       `gorm:"size:20;default:'Normal';not null;index" json:"priority"`
	TargetAudience string       `gorm:"size:30;default:'All';not null;index" json:"target_audience"`
	IsPinned       bool         `gorm:"default:false;index" json:"is_pinned"`
	ExpiresAt      *time.Time   `gorm:"index" json:"expires_at"`
	PostedBy       string       `gorm:"size:120;default:'Administration'" json:"posted_by"`
	Reads          []NoticeRead `gorm:"foreignKey:NoticeID" json:"reads,omitempty"`
}

type NoticeRead struct {
	gorm.Model
	NoticeID uint      `gorm:"not null;uniqueIndex:idx_notice_user" json:"notice_id"`
	UserID   uint      `gorm:"not null;uniqueIndex:idx_notice_user" json:"user_id"`
	ReadAt   time.Time `gorm:"not null" json:"read_at"`
}

func init() {
	database.RegisterModel(&Notice{}, &NoticeRead{})
}