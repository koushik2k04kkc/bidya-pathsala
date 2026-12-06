package models

import (
	"time"

	"github.com/user/vidya-pathsala/internal/database"
	"gorm.io/gorm"
)

const (
	LFTypeLost  = "Lost"
	LFTypeFound = "Found"

	LFStatusOpen     = "Open"
	LFStatusReturned = "Returned"

	LFClaimPending  = "Pending"
	LFClaimApproved = "Approved"
	LFClaimRejected = "Rejected"
)

type LostFoundItem struct {
	gorm.Model
	Type            string      `gorm:"size:20;not null;index" json:"type"`
	Title           string      `gorm:"size:160;not null" json:"title"`
	Category        string      `gorm:"size:60;not null;index" json:"category"`
	Location        string      `gorm:"size:140;not null;index" json:"location"`
	Description     string      `gorm:"type:text" json:"description"`
	ReporterName    string      `gorm:"size:120;not null" json:"reporter_name"`
	ReporterContact string      `gorm:"size:60" json:"reporter_contact"`
	Status          string      `gorm:"size:20;default:'Open';not null;index" json:"status"`
	ReportedAt      time.Time   `gorm:"not null" json:"reported_at"`
	Claims          []ItemClaim `gorm:"foreignKey:ItemID" json:"claims,omitempty"`
}

type ItemClaim struct {
	gorm.Model
	ItemID        uint           `gorm:"not null;index" json:"item_id"`
	Item          *LostFoundItem `gorm:"foreignKey:ItemID" json:"item,omitempty"`
	ClaimantName  string         `gorm:"size:120;not null" json:"claimant_name"`
	ClaimantPhone string         `gorm:"size:60" json:"claimant_phone"`
	ProofNote     string         `gorm:"type:text;not null" json:"proof_note"`
	Status        string         `gorm:"size:20;default:'Pending';not null;index" json:"status"`
}

func init() {
	database.RegisterModel(&LostFoundItem{}, &ItemClaim{})
}