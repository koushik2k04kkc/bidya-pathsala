package models

import "time"

const (
	LoanStatusIssued        = "issued"
	LoanStatusReturnPending = "return_pending"
	LoanStatusReturned      = "returned"
	LoanStatusLost          = "lost"

	FineStatusNone   = "none"
	FineStatusUnpaid = "unpaid"
	FineStatusPaid   = "paid"

	ReservationWaiting   = "waiting"
	ReservationFulfilled = "fulfilled"
)

// LibraryAccount stores per-student 4-digit security PIN for issuing books.
type LibraryAccount struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	StudentID uint      `gorm:"uniqueIndex;not null" json:"student_id"`
	Pin       string    `gorm:"size:10;not null;default:'1234'" json:"pin"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// LibraryBook represents a book in the school library catalog.
type LibraryBook struct {
	ID              uint      `gorm:"primaryKey" json:"id"`
	BookCode        string    `gorm:"size:40;uniqueIndex;not null" json:"book_code"`
	Title           string    `gorm:"size:180;not null" json:"title"`
	Author          string    `gorm:"size:120;not null" json:"author"`
	Category        string    `gorm:"size:60;index;not null" json:"category"`
	TotalCopies     int       `gorm:"not null;default:3" json:"total_copies"`
	AvailableCopies int       `gorm:"not null;default:3" json:"available_copies"`
	ReplacementCost float64   `gorm:"not null;default:350" json:"replacement_cost"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

// LibraryLoan tracks an issued, return-requested, returned, or lost book for a student.
type LibraryLoan struct {
	ID            uint        `gorm:"primaryKey" json:"id"`
	StudentID     uint        `gorm:"index;not null" json:"student_id"`
	BookID        uint        `gorm:"index;not null" json:"book_id"`
	Book          LibraryBook `gorm:"foreignKey:BookID" json:"book"`
	IssuedAt      time.Time   `gorm:"not null" json:"issued_at"`
	DueDate       time.Time   `gorm:"not null" json:"due_date"`
	ReturnedAt    *time.Time  `json:"returned_at,omitempty"`
	Status        string      `gorm:"size:24;not null;default:'issued';index" json:"status"` // issued | return_pending | returned | lost
	FineAmount    float64     `gorm:"not null;default:0" json:"fine_amount"`
	FineStatus    string      `gorm:"size:20;not null;default:'none';index" json:"fine_status"` // none | unpaid | paid
	PaymentMethod string      `gorm:"size:50" json:"payment_method,omitempty"`
	ReceiptNo     string      `gorm:"size:80" json:"receipt_no,omitempty"`
	CreatedAt     time.Time   `json:"created_at"`
	UpdatedAt     time.Time   `json:"updated_at"`
}

// LibraryReservation tracks waitlist requests when a book is out of stock.
type LibraryReservation struct {
	ID        uint        `gorm:"primaryKey" json:"id"`
	StudentID uint        `gorm:"index;not null" json:"student_id"`
	BookID    uint        `gorm:"index;not null" json:"book_id"`
	Book      LibraryBook `gorm:"foreignKey:BookID" json:"book"`
	Status    string      `gorm:"size:20;not null;default:'waiting';index" json:"status"` // waiting | fulfilled
	CreatedAt time.Time   `json:"created_at"`
}