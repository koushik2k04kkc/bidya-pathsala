package services

import (
	"errors"
	"strings"
	"time"

	"github.com/user/vidya-pathsala/internal/models"
	"gorm.io/gorm"
)

type ClubService struct {
	db *gorm.DB
}

func NewClubService(db *gorm.DB) *ClubService {
	return &ClubService{db: db}
}

type ClubOverview struct {
	Clubs    []models.Club
	Events   []models.ClubEvent
	Teachers []models.Teacher
	Users    []models.User
}

type CreateClubRequest struct {
	Name          string
	Category      string
	Description   string
	CoordinatorID *uint
}

type AddClubMemberRequest struct {
	ClubID uint
	UserID uint
	Role   string
}

type CreateClubEventRequest struct {
	ClubID      uint
	Title       string
	Description string
	Location    string
	EventDate   time.Time
	CreatedBy   uint
}

func (s *ClubService) GetOverview(categoryFilter string) (*ClubOverview, error) {
	var clubs []models.Club
	clubQuery := s.db.Preload("Coordinator.User").
		Preload("Members.User").
		Preload("Events").
		Order("created_at DESC")

	trimmedCategory := strings.TrimSpace(categoryFilter)
	if trimmedCategory != "" {
		clubQuery = clubQuery.Where("category = ?", trimmedCategory)
	}

	if err := clubQuery.Find(&clubs).Error; err != nil {
		return nil, err
	}

	var events []models.ClubEvent
	if err := s.db.Preload("Club").
		Order("event_date ASC").
		Find(&events).Error; err != nil {
		return nil, err
	}

	var teachers []models.Teacher
	if err := s.db.Preload("User").Order("id ASC").Find(&teachers).Error; err != nil {
		return nil, err
	}

	var users []models.User
	if err := s.db.Order("id ASC").Find(&users).Error; err != nil {
		return nil, err
	}

	return &ClubOverview{
		Clubs:    clubs,
		Events:   events,
		Teachers: teachers,
		Users:    users,
	}, nil
}

func (s *ClubService) CreateClub(req CreateClubRequest) (*models.Club, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, errors.New("club name is required")
	}

	category := strings.TrimSpace(req.Category)
	if category == "" {
		category = "General"
	}

	var existingCount int64
	if err := s.db.Model(&models.Club{}).Where("LOWER(name) = ?", strings.ToLower(name)).Count(&existingCount).Error; err != nil {
		return nil, err
	}
	if existingCount > 0 {
		return nil, errors.New("a club with this name already exists")
	}

	club := &models.Club{
		Name:          name,
		Category:      category,
		Description:   strings.TrimSpace(req.Description),
		CoordinatorID: req.CoordinatorID,
		IsActive:      true,
	}

	if err := s.db.Create(club).Error; err != nil {
		return nil, err
	}
	return club, nil
}

func (s *ClubService) AddMember(req AddClubMemberRequest) (*models.ClubMember, error) {
	if req.ClubID == 0 || req.UserID == 0 {
		return nil, errors.New("club and user are required")
	}

	var club models.Club
	if err := s.db.First(&club, req.ClubID).Error; err != nil {
		return nil, errors.New("selected club not found")
	}

	var user models.User
	if err := s.db.First(&user, req.UserID).Error; err != nil {
		return nil, errors.New("selected user not found")
	}

	var existingCount int64
	if err := s.db.Model(&models.ClubMember{}).
		Where("club_id = ? AND user_id = ?", req.ClubID, req.UserID).
		Count(&existingCount).Error; err != nil {
		return nil, err
	}
	if existingCount > 0 {
		return nil, errors.New("user is already a member of this club")
	}

	role := strings.TrimSpace(req.Role)
	if role != models.ClubMemberRoleLead {
		role = models.ClubMemberRoleMember
	}

	member := &models.ClubMember{
		ClubID:   req.ClubID,
		UserID:   req.UserID,
		Role:     role,
		JoinedAt: time.Now(),
	}

	if err := s.db.Create(member).Error; err != nil {
		return nil, err
	}
	return member, nil
}

func (s *ClubService) RemoveMember(memberID uint) error {
	if memberID == 0 {
		return errors.New("invalid member ID")
	}
	res := s.db.Delete(&models.ClubMember{}, memberID)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return errors.New("club member not found")
	}
	return nil
}

func (s *ClubService) CreateEvent(req CreateClubEventRequest) (*models.ClubEvent, error) {
	if req.ClubID == 0 {
		return nil, errors.New("please select a club")
	}

	title := strings.TrimSpace(req.Title)
	if title == "" {
		return nil, errors.New("event title is required")
	}

	if req.EventDate.IsZero() {
		return nil, errors.New("valid event date is required")
	}

	var club models.Club
	if err := s.db.First(&club, req.ClubID).Error; err != nil {
		return nil, errors.New("selected club not found")
	}

	event := &models.ClubEvent{
		ClubID:      req.ClubID,
		Title:       title,
		Description: strings.TrimSpace(req.Description),
		Location:    strings.TrimSpace(req.Location),
		EventDate:   req.EventDate,
		Status:      models.ClubEventStatusUpcoming,
		CreatedBy:   req.CreatedBy,
	}

	if err := s.db.Create(event).Error; err != nil {
		return nil, err
	}
	return event, nil
}

func (s *ClubService) UpdateEventStatus(eventID uint, status string) error {
	if eventID == 0 {
		return errors.New("invalid event ID")
	}

	if status != models.ClubEventStatusUpcoming &&
		status != models.ClubEventStatusCompleted &&
		status != models.ClubEventStatusCancelled {
		return errors.New("invalid event status")
	}

	res := s.db.Model(&models.ClubEvent{}).Where("id = ?", eventID).Update("status", status)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return errors.New("event not found")
	}
	return nil
}