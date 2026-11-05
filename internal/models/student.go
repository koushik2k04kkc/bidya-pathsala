package models

import (
	"time"

	"github.com/user/vidya-pathsala/internal/database"
	"gorm.io/gorm"
)

type Student struct {
	ID            uint           `gorm:"primaryKey" json:"id"`
	UserID        uint           `gorm:"uniqueIndex;not null" json:"user_id"`
	User          *User          `gorm:"foreignKey:UserID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE;" json:"user,omitempty"`
	RollNumber    string         `gorm:"size:50;not null;index" json:"roll_number"`
	ClassID       uint           `gorm:"not null;index" json:"class_id"`
	Class         *Class         `gorm:"foreignKey:ClassID" json:"class,omitempty"`
	SectionID     uint           `gorm:"not null;index" json:"section_id"`
	Section       *Section       `gorm:"foreignKey:SectionID" json:"section,omitempty"`
	DOB           *time.Time     `json:"dob,omitempty"`
	Gender        string         `gorm:"size:20" json:"gender"`
	Address       string         `gorm:"size:500" json:"address"`
	Photo         string         `gorm:"size:255" json:"photo"`
	GuardianName  string         `gorm:"size:255" json:"guardian_name"`
	GuardianPhone string         `gorm:"size:50;index" json:"guardian_phone"`
	GuardianEmail string         `gorm:"size:255;index" json:"guardian_email"`
	AdmissionDate *time.Time     `json:"admission_date,omitempty"`
	CreatedAt     time.Time      `json:"created_at"`
	UpdatedAt     time.Time      `json:"updated_at"`
	DeletedAt     gorm.DeletedAt `gorm:"index" json:"-"`
}

func init() {
	database.RegisterModel(&Student{})
}
