package models

import (
	"time"

	"github.com/user/vidya-pathsala/internal/database"
	"gorm.io/gorm"
)

type Teacher struct {
	ID              uint             `gorm:"primaryKey" json:"id"`
	UserID          uint             `gorm:"uniqueIndex;not null" json:"user_id"`
	User            *User            `gorm:"foreignKey:UserID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE;" json:"user,omitempty"`
	Phone           string           `gorm:"size:50" json:"phone"`
	Qualification   string           `gorm:"size:255" json:"qualification"`
	JoinDate        *time.Time       `json:"join_date,omitempty"`
	TeacherSubjects []TeacherSubject `gorm:"foreignKey:TeacherID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE;" json:"teacher_subjects,omitempty"`
	CreatedAt       time.Time        `json:"created_at"`
	UpdatedAt       time.Time        `json:"updated_at"`
	DeletedAt       gorm.DeletedAt   `gorm:"index" json:"-"`
}

type TeacherSubject struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	TeacherID uint      `gorm:"not null;index" json:"teacher_id"`
	Teacher   *Teacher  `gorm:"foreignKey:TeacherID" json:"teacher,omitempty"`
	SubjectID uint      `gorm:"not null;index" json:"subject_id"`
	Subject   *Subject  `gorm:"foreignKey:SubjectID" json:"subject,omitempty"`
	ClassID   uint      `gorm:"not null;index" json:"class_id"`
	Class     *Class    `gorm:"foreignKey:ClassID" json:"class,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func init() {
	database.RegisterModel(&Teacher{}, &TeacherSubject{})
}
