package models

import (
	"time"

	"github.com/user/vidya-pathsala/internal/database"
	"gorm.io/gorm"
)

const (
	ClubMemberRoleMember = "member"
	ClubMemberRoleLead   = "lead"

	ClubEventStatusUpcoming  = "upcoming"
	ClubEventStatusCompleted = "completed"
	ClubEventStatusCancelled = "cancelled"
)

type Club struct {
	gorm.Model
	Name          string       `gorm:"size:120;not null;uniqueIndex" json:"name"`
	Category      string       `gorm:"size:60;not null;index" json:"category"`
	Description   string       `gorm:"type:text" json:"description"`
	CoordinatorID *uint        `gorm:"index" json:"coordinator_id"`
	Coordinator   *Teacher     `gorm:"foreignKey:CoordinatorID" json:"coordinator,omitempty"`
	IsActive      bool         `gorm:"default:true;index" json:"is_active"`
	Members       []ClubMember `gorm:"foreignKey:ClubID" json:"members,omitempty"`
	Events        []ClubEvent  `gorm:"foreignKey:ClubID" json:"events,omitempty"`
}

type ClubMember struct {
	gorm.Model
	ClubID   uint      `gorm:"not null;uniqueIndex:idx_club_user" json:"club_id"`
	Club     *Club     `gorm:"foreignKey:ClubID" json:"club,omitempty"`
	UserID   uint      `gorm:"not null;uniqueIndex:idx_club_user" json:"user_id"`
	User     *User     `gorm:"foreignKey:UserID" json:"user,omitempty"`
	Role     string    `gorm:"size:30;default:'member';not null" json:"role"`
	JoinedAt time.Time `gorm:"not null" json:"joined_at"`
}

type ClubEvent struct {
	gorm.Model
	ClubID      uint      `gorm:"not null;index" json:"club_id"`
	Club        *Club     `gorm:"foreignKey:ClubID" json:"club,omitempty"`
	Title       string    `gorm:"size:160;not null" json:"title"`
	Description string    `gorm:"type:text" json:"description"`
	Location    string    `gorm:"size:140" json:"location"`
	EventDate   time.Time `gorm:"not null;index" json:"event_date"`
	Status      string    `gorm:"size:30;default:'upcoming';not null;index" json:"status"`
	CreatedBy   uint      `gorm:"index" json:"created_by"`
}

func init() {
	database.RegisterModel(&Club{}, &ClubMember{}, &ClubEvent{})
}