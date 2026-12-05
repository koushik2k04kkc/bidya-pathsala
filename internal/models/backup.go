package models

import (
	"time"

	"github.com/user/vidya-pathsala/internal/database"
	"gorm.io/gorm"
)

const (
	BackupKindManual    = "manual"
	BackupKindScheduled = "scheduled"
	BackupKindUploads   = "uploads"

	BackupStatusRunning = "running"
	BackupStatusSuccess = "success"
	BackupStatusFailed  = "failed"
)

// BackupRecord tracks database and upload backup archives without storing sensitive connection strings.
type BackupRecord struct {
	ID         uint           `gorm:"primaryKey" json:"id"`
	FileName   string         `gorm:"size:255;not null" json:"file_name"`
	SizeBytes  int64          `gorm:"not null;default:0" json:"size_bytes"`
	SHA256     string         `gorm:"size:64" json:"sha256"`
	Kind       string         `gorm:"size:30;not null;index" json:"kind"`   // manual | scheduled | uploads
	Status     string         `gorm:"size:30;not null;index" json:"status"` // running | success | failed
	ErrorMsg   string         `gorm:"type:text" json:"error_msg"`
	CreatedBy  *uint          `gorm:"index" json:"created_by,omitempty"`
	Creator    *User          `gorm:"foreignKey:CreatedBy" json:"creator,omitempty"`
	StartedAt  time.Time      `gorm:"not null" json:"started_at"`
	FinishedAt *time.Time     `json:"finished_at,omitempty"`
	CreatedAt  time.Time      `json:"created_at"`
	UpdatedAt  time.Time      `json:"updated_at"`
	DeletedAt  gorm.DeletedAt `gorm:"index" json:"-"`
}

func init() {
	database.RegisterModel(&BackupRecord{})
}
