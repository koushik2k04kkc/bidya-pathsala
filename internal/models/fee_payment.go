package models

import (
	"fmt"
	"time"

	"github.com/user/vidya-pathsala/internal/database"
)

const (
	PaymentMethodCash  = "cash"
	PaymentMethodBkash = "bkash"
	PaymentMethodNagad = "nagad"
	PaymentMethodCard  = "card"

	PaymentModeSimulated = "simulated"
	PaymentModeManual    = "manual"

	PaymentStatusInitiated = "initiated"
	PaymentStatusPending   = "pending"
	PaymentStatusSuccess   = "success"
	PaymentStatusFailed    = "failed"
	PaymentStatusCancelled = "cancelled"
	PaymentStatusExpired   = "expired"

	ReceiptStatusValid = "valid"
	ReceiptStatusVoid  = "void"
)

// FeeStructure configures monthly tuition fee amounts and due dates per class.
type FeeStructure struct {
	ID            uint      `gorm:"primaryKey" json:"id"`
	ClassID       uint      `gorm:"uniqueIndex;not null" json:"class_id"`
	Class         *Class    `gorm:"foreignKey:ClassID" json:"class,omitempty"`
	MonthlyAmount float64   `gorm:"not null;default:0" json:"monthly_amount"`
	DueDay        int       `gorm:"not null;default:10" json:"due_day"` // 1..28
	IsActive      bool      `gorm:"not null;default:true" json:"is_active"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// Payment tracks an online (simulated) or manual cash fee payment attempt.
type Payment struct {
	ID               uint          `gorm:"primaryKey" json:"id"`
	PaymentRef       string        `gorm:"size:32;uniqueIndex;not null" json:"payment_ref"` // PAY-<12 random chars>
	StudentID        uint          `gorm:"not null;index" json:"student_id"`
	Student          *Student      `gorm:"foreignKey:StudentID" json:"student,omitempty"`
	Amount           float64       `gorm:"not null" json:"amount"`
	Method           string        `gorm:"size:20;not null" json:"method"`                     // cash|bkash|nagad|card
	Mode             string        `gorm:"size:20;not null;default:'simulated'" json:"mode"`   // simulated|manual
	Status           string        `gorm:"size:20;not null;default:'initiated';index" json:"status"`
	ProviderTxnID    string        `gorm:"size:64;index" json:"provider_txn_id,omitempty"`
	PayerPhoneMasked string        `gorm:"size:32" json:"payer_phone_masked,omitempty"`
	Note             string        `gorm:"size:300" json:"note,omitempty"`
	InitiatedBy      uint          `gorm:"not null" json:"initiated_by"`
	FeeSetHash       string        `gorm:"size:64;index" json:"-"`
	ExpiresAt        *time.Time    `gorm:"index" json:"expires_at,omitempty"`
	CompletedAt      *time.Time    `json:"completed_at,omitempty"`
	FailureReason    string        `gorm:"size:300" json:"failure_reason,omitempty"`
	Items            []PaymentItem `gorm:"foreignKey:PaymentID" json:"items,omitempty"`
	CreatedAt        time.Time     `json:"created_at"`
	UpdatedAt        time.Time     `json:"updated_at"`
}

// PaymentItem links a Payment to each Fee ledger row it settles and the exact applied amount.
type PaymentItem struct {
	ID        uint    `gorm:"primaryKey" json:"id"`
	PaymentID uint    `gorm:"not null;index" json:"payment_id"`
	FeeID     uint    `gorm:"not null;index" json:"fee_id"`
	Fee       *Fee    `gorm:"foreignKey:FeeID" json:"fee,omitempty"`
	Amount    float64 `gorm:"not null" json:"amount"`
}

// Receipt is an official verifiable payment receipt generated strictly upon payment success.
type Receipt struct {
	ID            uint       `gorm:"primaryKey" json:"id"`
	ReceiptNumber string     `gorm:"size:40;uniqueIndex;not null" json:"receipt_number"` // VP-RC-<YYYY>-<6 digits>
	PaymentID     uint       `gorm:"uniqueIndex;not null" json:"payment_id"`
	Payment       *Payment   `gorm:"foreignKey:PaymentID" json:"payment,omitempty"`
	StudentID     uint       `gorm:"not null;index" json:"student_id"`
	Student       *Student   `gorm:"foreignKey:StudentID" json:"student,omitempty"`
	Amount        float64    `gorm:"not null" json:"amount"`
	IssuedAt      time.Time  `gorm:"not null;index" json:"issued_at"`
	Status        string     `gorm:"size:20;not null;default:'valid';index" json:"status"` // valid|void
	VoidReason    string     `gorm:"size:300" json:"void_reason,omitempty"`
	VoidedBy      *uint      `json:"voided_by,omitempty"`
	VoidedAt      *time.Time `json:"voided_at,omitempty"`
	DataHash      string     `gorm:"size:64;not null" json:"data_hash"`
	Snapshot      string     `gorm:"type:text;not null" json:"snapshot,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

// PaymentEvent records a sanitised chronological audit log entry for a payment lifecycle event.
type PaymentEvent struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	PaymentID uint      `gorm:"not null;index" json:"payment_id"`
	Event     string    `gorm:"size:60;not null" json:"event"`
	Detail    string    `gorm:"size:500" json:"detail"`
	At        time.Time `gorm:"not null;index" json:"at"`
}

// FormatReceiptNumber produces a canonical receipt number: VP-RC-<YYYY>-<6 digits>.
func FormatReceiptNumber(year int, seq uint) string {
	return fmt.Sprintf("VP-RC-%d-%06d", year, seq)
}

func init() {
	database.RegisterModel(&FeeStructure{}, &Payment{}, &PaymentItem{}, &Receipt{}, &PaymentEvent{})
}
