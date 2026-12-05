package models

import (
	"time"

	"github.com/user/vidya-pathsala/internal/database"
	"gorm.io/gorm"
)

const (
	AttendanceStatusPresent = "present"
	AttendanceStatusAbsent  = "absent"
	AttendanceStatusLate    = "late"

	AttendanceSourceManual = "manual"
	AttendanceSourceQR     = "qr"
	AttendanceSourceFace   = "face"
)

type Attendance struct {
	ID          uint           `gorm:"primaryKey" json:"id"`
	StudentID   uint           `gorm:"not null;uniqueIndex:idx_student_date" json:"student_id"`
	Student     *Student       `gorm:"foreignKey:StudentID" json:"student,omitempty"`
	Date        time.Time      `gorm:"type:date;not null;uniqueIndex:idx_student_date" json:"date"`
	Status      string         `gorm:"size:20;not null;default:'present'" json:"status"` // present|absent|late
	CheckInTime *time.Time     `json:"check_in_time,omitempty"`
	Source      string         `gorm:"size:20;not null;default:'manual'" json:"source"` // manual|qr|face
	CreatedAt   time.Time      `json:"created_at"`
	UpdatedAt   time.Time      `json:"updated_at"`
	DeletedAt   gorm.DeletedAt `gorm:"index" json:"-"`
}

type StudentFace struct {
	ID         uint      `gorm:"primaryKey" json:"id"`
	StudentID  uint      `gorm:"not null;uniqueIndex" json:"student_id"`
	Descriptor string    `gorm:"type:text;not null" json:"descriptor"` // 128-d float array JSON
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

func init() {
	database.RegisterModel(&Attendance{})
	database.RegisterModel(&StudentFace{})
}