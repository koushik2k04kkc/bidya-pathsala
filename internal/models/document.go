package models

import (
	"fmt"
	"time"

	"github.com/user/vidya-pathsala/internal/database"
	"gorm.io/gorm"
)

const (
	DocTypeTranscript  = "transcript"
	DocTypeTestimonial = "testimonial"
	DocTypeBonafide    = "bonafide"

	DocStatusValid   = "valid"
	DocStatusRevoked = "revoked"
)

// IssuedDocument represents an official academic transcript or certificate issued to a student.
type IssuedDocument struct {
	ID           uint           `gorm:"primaryKey" json:"id"`
	CertNumber   string         `gorm:"size:64;uniqueIndex;not null" json:"cert_number"`
	Type         string         `gorm:"size:30;not null;index" json:"type"` // transcript | testimonial | bonafide
	StudentID    uint           `gorm:"not null;index" json:"student_id"`
	Student      *Student       `gorm:"foreignKey:StudentID" json:"student,omitempty"`
	IssuedBy     uint           `gorm:"not null" json:"issued_by"` // User ID
	Issuer       *User          `gorm:"foreignKey:IssuedBy" json:"issuer,omitempty"`
	IssuedAt     time.Time      `json:"issued_at"`
	Status       string         `gorm:"size:20;not null;default:'valid';index" json:"status"` // valid | revoked
	RevokedAt    *time.Time     `json:"revoked_at,omitempty"`
	RevokeReason string         `gorm:"type:text" json:"revoke_reason"`
	DataHash     string         `gorm:"size:64;not null;index" json:"data_hash"`
	Snapshot     string         `gorm:"type:text;not null" json:"snapshot"`
	CreatedAt    time.Time      `json:"created_at"`
	UpdatedAt    time.Time      `json:"updated_at"`
	DeletedAt    gorm.DeletedAt `gorm:"index" json:"-"`
}

// FormatCertNumber generates a standardized certificate identifier.
// Format: "VP-<TYPE2>-<YEAR>-<6-digit zero-padded ID>" (e.g., VP-TR-2026-000123).
func FormatCertNumber(docType string, year int, seqID uint) string {
	typeCode := "OT"
	switch docType {
	case DocTypeTranscript:
		typeCode = "TR"
	case DocTypeTestimonial:
		typeCode = "TS"
	case DocTypeBonafide:
		typeCode = "BF"
	}
	return fmt.Sprintf("VP-%s-%d-%06d", typeCode, year, seqID)
}

func init() {
	database.RegisterModel(&IssuedDocument{})
}
