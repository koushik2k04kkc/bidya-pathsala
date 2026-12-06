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

	ClubEventTypeWorkshop    = "Workshop"
	ClubEventTypeSeminar     = "Seminar"
	ClubEventTypeCompetition = "Competition"
	ClubEventTypeMeetup      = "Meetup"

	ClubJoinStatusPending  = "pending"
	ClubJoinStatusApproved = "approved"
	ClubJoinStatusRejected = "rejected"
)

type Club struct {
	gorm.Model
	Name          string            `gorm:"size:120;not null;uniqueIndex" json:"name"`
	Category      string            `gorm:"size:60;not null;index" json:"category"`
	Description   string            `gorm:"type:text" json:"description"`
	CoordinatorID *uint             `gorm:"index" json:"coordinator_id"`
	Coordinator   *Teacher          `gorm:"foreignKey:CoordinatorID" json:"coordinator,omitempty"`
	IsActive      bool              `gorm:"default:true;index" json:"is_active"`
	Members       []ClubMember      `gorm:"foreignKey:ClubID" json:"members,omitempty"`
	Events        []ClubEvent       `gorm:"foreignKey:ClubID" json:"events,omitempty"`
	Achievements  []ClubAchievement `gorm:"foreignKey:ClubID" json:"achievements,omitempty"`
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

type ClubJoinRequest struct {
	gorm.Model
	ClubID uint   `gorm:"not null;index" json:"club_id"`
	Club   *Club  `gorm:"foreignKey:ClubID" json:"club,omitempty"`
	UserID uint   `gorm:"not null;index" json:"user_id"`
	User   *User  `gorm:"foreignKey:UserID" json:"user,omitempty"`
	Note   string `gorm:"size:255" json:"note"`
	Status string `gorm:"size:20;default:'pending';not null;index" json:"status"`
}

type ClubEvent struct {
	gorm.Model
	ClubID      uint            `gorm:"not null;index" json:"club_id"`
	Club        *Club           `gorm:"foreignKey:ClubID" json:"club,omitempty"`
	Title       string          `gorm:"size:160;not null" json:"title"`
	EventType   string          `gorm:"size:40;default:'Workshop';not null;index" json:"event_type"`
	Description string          `gorm:"type:text" json:"description"`
	Location    string          `gorm:"size:140" json:"location"`
	EventDate   time.Time       `gorm:"not null;index" json:"event_date"`
	MaxSeats    int             `gorm:"default:50;not null" json:"max_seats"`
	Status      string          `gorm:"size:30;default:'upcoming';not null;index" json:"status"`
	CreatedBy   uint            `gorm:"index" json:"created_by"`
	RSVPs       []ClubEventRSVP `gorm:"foreignKey:EventID" json:"rsvps,omitempty"`
}

type ClubEventRSVP struct {
	gorm.Model
	EventID  uint       `gorm:"not null;uniqueIndex:idx_event_user" json:"event_id"`
	Event    *ClubEvent `gorm:"foreignKey:EventID" json:"event,omitempty"`
	UserID   uint       `gorm:"not null;uniqueIndex:idx_event_user" json:"user_id"`
	User     *User      `gorm:"foreignKey:UserID" json:"user,omitempty"`
	PassCode string     `gorm:"size:40;uniqueIndex;not null" json:"pass_code"`
}

type ClubAchievement struct {
	gorm.Model
	ClubID       uint      `gorm:"not null;index" json:"club_id"`
	Club         *Club     `gorm:"foreignKey:ClubID" json:"club,omitempty"`
	Title        string    `gorm:"size:160;not null" json:"title"`
	Award        string    `gorm:"size:80;not null" json:"award"` // Champion, 1st Runner-up, Best Project, Gold Medal
	EventName    string    `gorm:"size:160" json:"event_name"`
	AchievedDate time.Time `gorm:"not null" json:"achieved_date"`
}

type ClubPoll struct {
	gorm.Model
	ClubID   uint           `gorm:"not null;index" json:"club_id"`
	Club     *Club          `gorm:"foreignKey:ClubID" json:"club,omitempty"`
	Question string         `gorm:"size:240;not null" json:"question"`
	OptionA  string         `gorm:"size:120;not null" json:"option_a"`
	OptionB  string         `gorm:"size:120;not null" json:"option_b"`
	OptionC  string         `gorm:"size:120" json:"option_c"`
	IsOpen   bool           `gorm:"default:true;index" json:"is_open"`
	Votes    []ClubPollVote `gorm:"foreignKey:PollID" json:"votes,omitempty"`
}

type ClubPollVote struct {
	gorm.Model
	PollID uint   `gorm:"not null;uniqueIndex:idx_poll_user" json:"poll_id"`
	UserID uint   `gorm:"not null;uniqueIndex:idx_poll_user" json:"user_id"`
	Choice string `gorm:"size:5;not null" json:"choice"` // A, B, or C
}

func init() {
	database.RegisterModel(
		&Club{},
		&ClubMember{},
		&ClubJoinRequest{},
		&ClubEvent{},
		&ClubEventRSVP{},
		&ClubAchievement{},
		&ClubPoll{},
		&ClubPollVote{},
	)
}