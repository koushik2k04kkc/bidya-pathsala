package models

import (
	"time"

	"github.com/user/vidya-pathsala/internal/database"
)

const (
	YearlyReportStatusGenerated = "generated"
)

// YearlyReport stores persisted point-in-time snapshots of generated Annual School Reports.
type YearlyReport struct {
	ID           uint      `gorm:"primaryKey" json:"id"`
	Session      string    `gorm:"size:30;not null;index" json:"session"`
	GeneratedBy  uint      `gorm:"not null" json:"generated_by"`
	Generator    *User     `gorm:"foreignKey:GeneratedBy" json:"generator,omitempty"`
	GeneratedAt  time.Time `gorm:"not null;index" json:"generated_at"`
	DataHash     string    `gorm:"size:64;not null" json:"data_hash"`
	SnapshotJSON string    `gorm:"type:text;not null" json:"snapshot_json,omitempty"`
	Status       string    `gorm:"size:30;not null;default:'generated';index" json:"status"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

func init() {
	database.RegisterModel(&YearlyReport{})
}
