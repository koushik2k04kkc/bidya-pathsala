package models

import "time"

const (
	CanteenOrderUnpaid = "unpaid"
	CanteenOrderPaid   = "paid"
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

// CanteenAccount stores per-student monthly credit limit settings.
type CanteenAccount struct {
	ID           uint      `gorm:"primaryKey" json:"id"`
	StudentID    uint      `gorm:"uniqueIndex;not null" json:"student_id"`
	MonthlyLimit float64   `gorm:"not null;default:2000" json:"monthly_limit"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// CanteenOrder records a single cashless purchase at the canteen.
type CanteenOrder struct {
	ID           uint       `gorm:"primaryKey" json:"id"`
	StudentID    uint       `gorm:"index;not null" json:"student_id"`
	ItemsSummary string     `gorm:"type:text;not null" json:"items_summary"`
	TotalAmount  float64    `gorm:"not null" json:"total_amount"`
	Status       string     `gorm:"size:20;not null;default:'unpaid';index" json:"status"` // unpaid | paid
	PaidAt       *time.Time `json:"paid_at,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}