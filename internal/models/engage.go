package models

import (
	"time"

	"github.com/user/vidya-pathsala/internal/database"
)

// StudentBadge records an idempotently awarded achievement badge per student and period key.
type StudentBadge struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	StudentID uint      `gorm:"not null;uniqueIndex:idx_student_badge_period" json:"student_id"`
	Student   *Student  `gorm:"foreignKey:StudentID" json:"student,omitempty"`
	BadgeCode string    `gorm:"size:40;not null;uniqueIndex:idx_student_badge_period;index" json:"badge_code"`
	PeriodKey string    `gorm:"size:40;not null;uniqueIndex:idx_student_badge_period" json:"period_key"`
	AwardedAt time.Time `gorm:"not null;index" json:"awarded_at"`
}

// StreakBoardOptIn controls whether a student appears on the opt-in same-class streak board.
type StreakBoardOptIn struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	StudentID uint      `gorm:"uniqueIndex;not null" json:"student_id"`
	Student   *Student  `gorm:"foreignKey:StudentID" json:"student,omitempty"`
	OptedIn   bool      `gorm:"not null;default:false" json:"opted_in"`
	UpdatedAt time.Time `gorm:"not null" json:"updated_at"`
}

func init() {
	database.RegisterModel(&StudentBadge{}, &StreakBoardOptIn{})
}
