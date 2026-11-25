package models

import (
	"time"

	"github.com/user/vidya-pathsala/internal/database"
	"gorm.io/gorm"
)

const (
	ScanResultCheckedIn         = "checked_in"
	ScanResultAlreadyCheckedIn  = "already_checked_in"
	ScanResultUpdatedFromAbsent = "updated_from_absent"
	ScanResultInvalidToken      = "invalid_token"
	ScanResultRevokedCard       = "revoked_card"
	ScanResultStudentNotFound   = "student_not_found"
	ScanResultInactiveStudent   = "inactive_student"
	ScanResultGateClosed        = "gate_closed"
)

// StudentQR tracks the active QR code generation version for a student.
// Bumping Version invalidates all previously printed physical cards for that student.
type StudentQR struct {
	ID            uint           `gorm:"primaryKey" json:"id"`
	StudentID     uint           `gorm:"uniqueIndex;not null" json:"student_id"`
	Student       *Student       `gorm:"foreignKey:StudentID" json:"student,omitempty"`
	Version       int            `gorm:"not null;default:1" json:"version"`
	RegeneratedAt *time.Time     `json:"regenerated_at,omitempty"`
	RegeneratedBy *uint          `json:"regenerated_by,omitempty"`
	Regenerator   *User          `gorm:"foreignKey:RegeneratedBy" json:"regenerator,omitempty"`
	CreatedAt     time.Time      `json:"created_at"`
	UpdatedAt     time.Time      `json:"updated_at"`
	DeletedAt     gorm.DeletedAt `gorm:"index" json:"-"`
}

// GateScanLog logs every scan attempt at the gate for security auditing and diagnostics.
type GateScanLog struct {
	ID        uint           `gorm:"primaryKey" json:"id"`
	StudentID *uint          `gorm:"index" json:"student_id,omitempty"`
	Student   *Student       `gorm:"foreignKey:StudentID" json:"student,omitempty"`
	ScannedBy uint           `gorm:"not null" json:"scanned_by"`
	Scanner   *User          `gorm:"foreignKey:ScannedBy" json:"scanner,omitempty"`
	Result    string         `gorm:"size:40;not null;index" json:"result"`
	TokenHint string         `gorm:"size:16" json:"token_hint"` // first 8 chars only
	ScannedAt time.Time      `gorm:"not null;index" json:"scanned_at"`
	UserAgent string         `gorm:"size:255" json:"user_agent"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`
}

func init() {
	database.RegisterModel(&StudentQR{}, &GateScanLog{})
}
