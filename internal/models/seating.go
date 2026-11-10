package models

import (
	"time"

	"github.com/user/vidya-pathsala/internal/database"
	"gorm.io/gorm"
)

// ExamHall represents an examination venue with defined grid layout.
type ExamHall struct {
	ID        uint           `gorm:"primaryKey" json:"id"`
	Name      string         `gorm:"size:255;not null;uniqueIndex" json:"name"`
	Rows      int            `gorm:"not null" json:"rows"`
	Columns   int            `gorm:"not null" json:"columns"`
	Capacity  int            `gorm:"not null" json:"capacity"`
	IsActive  bool           `gorm:"not null;default:true" json:"is_active"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`
}

// BeforeSave calculates capacity before saving to database.
func (h *ExamHall) BeforeSave(tx *gorm.DB) error {
	h.Capacity = h.Rows * h.Columns
	return nil
}

// SeatingPlan represents an allocated examination seating arrangement.
type SeatingPlan struct {
	ID          uint             `gorm:"primaryKey" json:"id"`
	ExamID      uint             `gorm:"not null;index" json:"exam_id"`
	Exam        *Exam            `gorm:"foreignKey:ExamID" json:"exam,omitempty"`
	Seed        int64            `gorm:"not null" json:"seed"`
	Strategy    string           `gorm:"size:50;not null;default:'balanced'" json:"strategy"`
	Status      string           `gorm:"size:50;not null;default:'generated'" json:"status"` // generated | published
	CreatedBy   uint             `gorm:"not null" json:"created_by"`
	Creator     *User            `gorm:"foreignKey:CreatedBy" json:"creator,omitempty"`
	Assignments []SeatAssignment `gorm:"foreignKey:PlanID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE;" json:"assignments,omitempty"`
	CreatedAt   time.Time        `json:"created_at"`
	UpdatedAt   time.Time        `json:"updated_at"`
}

// SeatAssignment represents an individual student's allocated seat in a hall.
type SeatAssignment struct {
	ID        uint         `gorm:"primaryKey" json:"id"`
	PlanID    uint         `gorm:"not null;uniqueIndex:idx_plan_student;uniqueIndex:idx_plan_hall_row_col" json:"plan_id"`
	Plan      *SeatingPlan `gorm:"foreignKey:PlanID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE;" json:"-"`
	HallID    uint         `gorm:"not null;uniqueIndex:idx_plan_hall_row_col;index" json:"hall_id"`
	Hall      *ExamHall    `gorm:"foreignKey:HallID" json:"hall,omitempty"`
	StudentID uint         `gorm:"not null;uniqueIndex:idx_plan_student;index" json:"student_id"`
	Student   *Student     `gorm:"foreignKey:StudentID" json:"student,omitempty"`
	RowNo     int          `gorm:"not null;uniqueIndex:idx_plan_hall_row_col" json:"row_no"`
	ColNo     int          `gorm:"not null;uniqueIndex:idx_plan_hall_row_col" json:"col_no"`
	SeatLabel string       `gorm:"size:20;not null" json:"seat_label"`
	CreatedAt time.Time    `json:"created_at"`
	UpdatedAt time.Time    `json:"updated_at"`
}

func init() {
	database.RegisterModel(&ExamHall{}, &SeatingPlan{}, &SeatAssignment{})
}
