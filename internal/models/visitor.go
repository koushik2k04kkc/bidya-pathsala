package models

import (
	"fmt"
	"time"

	"github.com/user/vidya-pathsala/internal/database"
)

const (
	VisitorPassStatusIssued     = "issued"
	VisitorPassStatusCheckedIn  = "checked_in"
	VisitorPassStatusCheckedOut = "checked_out"
	VisitorPassStatusExpired    = "expired"
	VisitorPassStatusCancelled  = "cancelled"

	VisitorHostStudent = "student"
	VisitorHostTeacher = "teacher"
	VisitorHostOffice  = "office"

	VisitorLogCheckIn  = "check_in"
	VisitorLogCheckOut = "check_out"
	VisitorLogDenied   = "denied"
)

// Visitor stores reusable visitor contact info with strictly masked ID numbers (last 4 chars only).
type Visitor struct {
	ID             uint      `gorm:"primaryKey" json:"id"`
	Name           string    `gorm:"size:255;not null" json:"name"`
	Phone          string    `gorm:"size:40;not null;uniqueIndex" json:"phone"`
	IDType         string    `gorm:"size:40" json:"id_type"`
	IDNumberMasked string    `gorm:"size:20" json:"id_number_masked"`
	Organization   string    `gorm:"size:255" json:"organization"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// VisitorPass represents a time-bounded QR gate pass issued to a visitor.
type VisitorPass struct {
	ID            uint       `gorm:"primaryKey" json:"id"`
	PassNumber    string     `gorm:"size:40;uniqueIndex;not null" json:"pass_number"`
	VisitorID     uint       `gorm:"not null;index" json:"visitor_id"`
	Visitor       *Visitor   `gorm:"foreignKey:VisitorID" json:"visitor,omitempty"`
	Purpose       string     `gorm:"size:300;not null" json:"purpose"`
	HostType      string     `gorm:"size:20;not null;index" json:"host_type"` // student|teacher|office
	HostStudentID *uint      `gorm:"index" json:"host_student_id,omitempty"`
	HostStudent   *Student   `gorm:"foreignKey:HostStudentID" json:"host_student,omitempty"`
	HostTeacherID *uint      `gorm:"index" json:"host_teacher_id,omitempty"`
	HostTeacher   *Teacher   `gorm:"foreignKey:HostTeacherID" json:"host_teacher,omitempty"`
	HostNote      string     `gorm:"size:300" json:"host_note"`
	ValidFrom     time.Time  `gorm:"not null;index" json:"valid_from"`
	ValidUntil    time.Time  `gorm:"not null;index" json:"valid_until"`
	CheckedInAt   *time.Time `gorm:"index" json:"checked_in_at,omitempty"`
	CheckedOutAt  *time.Time `gorm:"index" json:"checked_out_at,omitempty"`
	Status        string     `gorm:"size:30;not null;default:'issued';index" json:"status"`
	Version       int        `gorm:"not null;default:1" json:"version"`
	IssuedBy      uint       `gorm:"not null" json:"issued_by"`
	Issuer        *User      `gorm:"foreignKey:IssuedBy" json:"issuer,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

// VisitorLog audits every gate scan attempt for visitor passes.
type VisitorLog struct {
	ID        uint         `gorm:"primaryKey" json:"id"`
	PassID    *uint        `gorm:"index" json:"pass_id,omitempty"`
	Pass      *VisitorPass `gorm:"foreignKey:PassID" json:"pass,omitempty"`
	Action    string       `gorm:"size:30;not null;index" json:"action"` // check_in|check_out|denied
	ScannedBy uint         `gorm:"not null" json:"scanned_by"`
	Scanner   *User        `gorm:"foreignKey:ScannedBy" json:"scanner,omitempty"`
	At        time.Time    `gorm:"not null;index" json:"at"`
	Note      string       `gorm:"size:300" json:"note"`
	CreatedAt time.Time    `json:"created_at"`
}

// FormatVisitorPassNumber returns a standardized visitor pass identifier: VP-V-<YYYY>-<6 digits>.
func FormatVisitorPassNumber(year int, seq uint) string {
	return fmt.Sprintf("VP-V-%d-%06d", year, seq)
}

func init() {
	database.RegisterModel(&Visitor{}, &VisitorPass{}, &VisitorLog{})
}
