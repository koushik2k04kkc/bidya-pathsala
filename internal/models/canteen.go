package models

import "time"

const (
	CanteenOrderUnpaid = "unpaid"
	CanteenOrderPaid   = "paid"

	CanteenNotifInfo    = "info"
	CanteenNotifWarning = "warning"
	CanteenNotifAlert   = "alert"
)

// CanteenItem represents a food/drink item available in the school canteen.
type CanteenItem struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Name      string    `gorm:"size:120;not null" json:"name"`
	Category  string    `gorm:"size:60;default:'Snacks'" json:"category"`
	Price     float64   `gorm:"not null" json:"price"`
	Available bool      `gorm:"default:true" json:"available"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// CanteenAccount stores per-student monthly credit limit and 4-digit security PIN.
type CanteenAccount struct {
	ID           uint      `gorm:"primaryKey" json:"id"`
	StudentID    uint      `gorm:"uniqueIndex;not null" json:"student_id"`
	MonthlyLimit float64   `gorm:"not null;default:2000" json:"monthly_limit"`
	Pin          string    `gorm:"size:10;not null;default:'1234'" json:"pin"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// CanteenOrder records a single cashless purchase and its payment receipt details.
type CanteenOrder struct {
	ID            uint       `gorm:"primaryKey" json:"id"`
	StudentID     uint       `gorm:"index;not null" json:"student_id"`
	ItemsSummary  string     `gorm:"type:text;not null" json:"items_summary"`
	TotalAmount   float64    `gorm:"not null" json:"total_amount"`
	Status        string     `gorm:"size:20;not null;default:'unpaid';index" json:"status"` // unpaid | paid
	PaymentMethod string     `gorm:"size:50" json:"payment_method,omitempty"`
	ReceiptNo     string     `gorm:"size:80" json:"receipt_no,omitempty"`
	PaidAt        *time.Time `json:"paid_at,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

// CanteenNotification stores automatic parent alerts for purchases, limit warnings, and payments.
type CanteenNotification struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	StudentID uint      `gorm:"index;not null" json:"student_id"`
	Type      string    `gorm:"size:20;not null;default:'info'" json:"type"` // info | warning | alert
	Message   string    `gorm:"type:text;not null" json:"message"`
	CreatedAt time.Time `json:"created_at"`
}