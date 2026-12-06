package services

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/user/vidya-pathsala/internal/models"
	"gorm.io/gorm"
)

type ClubService struct {
	db *gorm.DB
}

func NewClubService(db *gorm.DB) *ClubService {
	_ = db.AutoMigrate(
		&models.Club{},
		&models.ClubMember{},
		&models.ClubJoinRequest{},
		&models.ClubEvent{},
		&models.ClubEventRSVP{},
		&models.ClubAchievement{},
		&models.ClubPoll{},
		&models.ClubPollVote{},
	)
	return &ClubService{db: db}
}

type ClubRank struct {
	ClubName         string
	Category         string
	MemberCount      int
	EventCount       int
	AchievementCount int
	Score            int
}

type EventView struct {
	Event          models.ClubEvent
	SeatsTaken     int
	SeatsLeft      int
	FillPercent    int
	IsFull         bool
	UserPassCode   string
	DaysUntil      int
	CountdownLabel string
}

type PollView struct {
	Poll       models.ClubPoll
	TotalVotes int
	VotesA     int
	VotesB     int
	VotesC     int
	PctA       int
	PctB       int
	PctC       int
	UserChoice string
}

type ClubOverview struct {
	Clubs           []models.Club
	Events          []models.ClubEvent
	EventViews      []EventView
	NextMonthEvents []EventView
	Achievements    []models.ClubAchievement
	Teachers        []models.Teacher
	Users           []models.User
	JoinRequests    []models.ClubJoinRequest
	Polls           []PollView
	Leaderboard     []ClubRank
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
	EventType   string
	Description string
	Location    string
	EventDate   time.Time
	MaxSeats    int
	CreatedBy   uint
}

type CreateClubAchievementRequest struct {
	ClubID       uint
	Title        string
	Award        string
	EventName    string
	AchievedDate time.Time
}

func (s *ClubService) GetOverview(categoryFilter, eventTypeFilter string, currentUserID uint) (*ClubOverview, error) {
	var clubs []models.Club
	clubQuery := s.db.Preload("Coordinator.User").
		Preload("Members.User").
		Preload("Events").
		Preload("Achievements").
		Order("created_at DESC")

	trimmedCategory := strings.TrimSpace(categoryFilter)
	if trimmedCategory != "" {
		clubQuery = clubQuery.Where("category = ?", trimmedCategory)
	}

	if err := clubQuery.Find(&clubs).Error; err != nil {
		return nil, err
	}

	// Active Club Leaderboard (+2 per member, +5 per event, +10 per achievement)
	var leaderboard []ClubRank
	for _, cl := range clubs {
		mCount := len(cl.Members)
		eCount := len(cl.Events)
		aCount := len(cl.Achievements)
		leaderboard = append(leaderboard, ClubRank{
			ClubName:         cl.Name,
			Category:         cl.Category,
			MemberCount:      mCount,
			EventCount:       eCount,
			AchievementCount: aCount,
			Score:            (mCount * 2) + (eCount * 5) + (aCount * 10),
		})
	}
	sort.Slice(leaderboard, func(i, j int) bool {
		return leaderboard[i].Score > leaderboard[j].Score
	})
	if len(leaderboard) > 5 {
		leaderboard = leaderboard[:5]
	}

	var events []models.ClubEvent
	eventQuery := s.db.Preload("Club").
		Preload("RSVPs.User").
		Order("event_date ASC")
	trimmedType := strings.TrimSpace(eventTypeFilter)
	if trimmedType != "" {
		eventQuery = eventQuery.Where("LOWER(event_type) = ?", strings.ToLower(trimmedType))
	}
	if err := eventQuery.Find(&events).Error; err != nil {
		return nil, err
	}

	now := time.Now()
	next30Days := now.AddDate(0, 0, 30)

	var eventViews []EventView
	var nextMonthEvents []EventView
	for _, ev := range events {
		if ev.EventType == "" {
			ev.EventType = models.ClubEventTypeWorkshop
		}
		maxSeats := ev.MaxSeats
		if maxSeats <= 0 {
			maxSeats = 50
		}
		taken := len(ev.RSVPs)
		left := maxSeats - taken
		if left < 0 {
			left = 0
		}
		pct := int(math.Round((float64(taken) / float64(maxSeats)) * 100))
		if pct > 100 {
			pct = 100
		}
		passCode := ""
		for _, r := range ev.RSVPs {
			if r.UserID == currentUserID {
				passCode = r.PassCode
				break
			}
		}

		hoursUntil := time.Until(ev.EventDate).Hours()
		daysUntil := int(math.Ceil(hoursUntil / 24.0))
		countdownLabel := ""
		if hoursUntil < 0 {
			countdownLabel = "Past"
		} else if daysUntil <= 0 {
			countdownLabel = "Today"
		} else if daysUntil == 1 {
			countdownLabel = "Tomorrow"
		} else {
			countdownLabel = fmt.Sprintf("In %d days", daysUntil)
		}

		evView := EventView{
			Event:          ev,
			SeatsTaken:     taken,
			SeatsLeft:      left,
			FillPercent:    pct,
			IsFull:         taken >= maxSeats,
			UserPassCode:   passCode,
			DaysUntil:      daysUntil,
			CountdownLabel: countdownLabel,
		}
		eventViews = append(eventViews, evView)

		if ev.Status == models.ClubEventStatusUpcoming && !ev.EventDate.Before(now.Add(-12*time.Hour)) && !ev.EventDate.After(next30Days) {
			nextMonthEvents = append(nextMonthEvents, evView)
		}
	}

	var achievements []models.ClubAchievement
	_ = s.db.Preload("Club").
		Order("achieved_date DESC, id DESC").
		Limit(20).
		Find(&achievements).Error

	var joinRequests []models.ClubJoinRequest
	_ = s.db.Preload("Club").Preload("User").
		Where("status = ?", models.ClubJoinStatusPending).
		Order("created_at DESC").
		Find(&joinRequests).Error

	var rawPolls []models.ClubPoll
	_ = s.db.Preload("Club").Preload("Votes").
		Where("is_open = ?", true).
		Order("created_at DESC").
		Limit(6).
		Find(&rawPolls).Error

	var pollViews []PollView
	for _, p := range rawPolls {
		pv := PollView{Poll: p, TotalVotes: len(p.Votes)}
		for _, v := range p.Votes {
			switch v.Choice {
			case "A":
				pv.VotesA++
			case "B":
				pv.VotesB++
			case "C":
				pv.VotesC++
			}
			if v.UserID == currentUserID {
				pv.UserChoice = v.Choice
			}
		}
		if pv.TotalVotes > 0 {
			pv.PctA = int(math.Round((float64(pv.VotesA) / float64(pv.TotalVotes)) * 100))
			pv.PctB = int(math.Round((float64(pv.VotesB) / float64(pv.TotalVotes)) * 100))
			pv.PctC = int(math.Round((float64(pv.VotesC) / float64(pv.TotalVotes)) * 100))
		}
		pollViews = append(pollViews, pv)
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
		Clubs:           clubs,
		Events:          events,
		EventViews:      eventViews,
		NextMonthEvents: nextMonthEvents,
		Achievements:    achievements,
		Teachers:        teachers,
		Users:           users,
		JoinRequests:    joinRequests,
		Polls:           pollViews,
		Leaderboard:     leaderboard,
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

func (s *ClubService) RequestJoin(clubID, userID uint, note string) error {
	if clubID == 0 || userID == 0 {
		return errors.New("invalid club or user")
	}
	var memberCount int64
	s.db.Model(&models.ClubMember{}).Where("club_id = ? AND user_id = ?", clubID, userID).Count(&memberCount)
	if memberCount > 0 {
		return errors.New("you are already a member of this club")
	}

	var pendingCount int64
	s.db.Model(&models.ClubJoinRequest{}).
		Where("club_id = ? AND user_id = ? AND status = ?", clubID, userID, models.ClubJoinStatusPending).
		Count(&pendingCount)
	if pendingCount > 0 {
		return errors.New("join request already pending approval")
	}

	req := models.ClubJoinRequest{
		ClubID: clubID,
		UserID: userID,
		Note:   strings.TrimSpace(note),
		Status: models.ClubJoinStatusPending,
	}
	return s.db.Create(&req).Error
}

func (s *ClubService) ReviewJoinRequest(reqID uint, action string) error {
	var jr models.ClubJoinRequest
	if err := s.db.First(&jr, reqID).Error; err != nil {
		return errors.New("join request not found")
	}
	if action == "approve" {
		jr.Status = models.ClubJoinStatusApproved
		if err := s.db.Save(&jr).Error; err != nil {
			return err
		}
		_, _ = s.AddMember(AddClubMemberRequest{
			ClubID: jr.ClubID,
			UserID: jr.UserID,
			Role:   models.ClubMemberRoleMember,
		})
		return nil
	}
	jr.Status = models.ClubJoinStatusRejected
	return s.db.Save(&jr).Error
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

	eventType := strings.TrimSpace(req.EventType)
	if eventType == "" {
		eventType = models.ClubEventTypeWorkshop
	}

	maxSeats := req.MaxSeats
	if maxSeats <= 0 {
		maxSeats = 50
	}

	event := &models.ClubEvent{
		ClubID:      req.ClubID,
		Title:       title,
		EventType:   eventType,
		Description: strings.TrimSpace(req.Description),
		Location:    strings.TrimSpace(req.Location),
		EventDate:   req.EventDate,
		MaxSeats:    maxSeats,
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

func (s *ClubService) RSVPEvent(eventID, userID uint) (string, error) {
	if eventID == 0 || userID == 0 {
		return "", errors.New("invalid event or user")
	}
	var ev models.ClubEvent
	if err := s.db.First(&ev, eventID).Error; err != nil {
		return "", errors.New("event not found")
	}
	if ev.Status != models.ClubEventStatusUpcoming {
		return "", errors.New("RSVP is only open for upcoming events")
	}

	var existing models.ClubEventRSVP
	if err := s.db.Where("event_id = ? AND user_id = ?", eventID, userID).First(&existing).Error; err == nil {
		return existing.PassCode, nil
	}

	var count int64
	s.db.Model(&models.ClubEventRSVP{}).Where("event_id = ?", eventID).Count(&count)
	maxSeats := ev.MaxSeats
	if maxSeats <= 0 {
		maxSeats = 50
	}
	if int(count) >= maxSeats {
		return "", errors.New("event is housefull — no seats remaining")
	}

	passCode := fmt.Sprintf("BP-EVT-%d-%04d", eventID, time.Now().UnixNano()%10000)
	rsvp := models.ClubEventRSVP{
		EventID:  eventID,
		UserID:   userID,
		PassCode: passCode,
	}
	if err := s.db.Create(&rsvp).Error; err != nil {
		return "", err
	}
	return passCode, nil
}

func (s *ClubService) CreateAchievement(req CreateClubAchievementRequest) error {
	if req.ClubID == 0 || strings.TrimSpace(req.Title) == "" || strings.TrimSpace(req.Award) == "" {
		return errors.New("club, title, and award are required")
	}
	achievedDate := req.AchievedDate
	if achievedDate.IsZero() {
		achievedDate = time.Now()
	}
	ach := models.ClubAchievement{
		ClubID:       req.ClubID,
		Title:        strings.TrimSpace(req.Title),
		Award:        strings.TrimSpace(req.Award),
		EventName:    strings.TrimSpace(req.EventName),
		AchievedDate: achievedDate,
	}
	return s.db.Create(&ach).Error
}

func (s *ClubService) DeleteAchievement(achID uint) error {
	if achID == 0 {
		return errors.New("invalid achievement ID")
	}
	return s.db.Delete(&models.ClubAchievement{}, achID).Error
}

func (s *ClubService) CreatePoll(clubID uint, question, optA, optB, optC string) error {
	if clubID == 0 || strings.TrimSpace(question) == "" || strings.TrimSpace(optA) == "" || strings.TrimSpace(optB) == "" {
		return errors.New("club, question, and at least two options are required")
	}
	poll := models.ClubPoll{
		ClubID:   clubID,
		Question: strings.TrimSpace(question),
		OptionA:  strings.TrimSpace(optA),
		OptionB:  strings.TrimSpace(optB),
		OptionC:  strings.TrimSpace(optC),
		IsOpen:   true,
	}
	return s.db.Create(&poll).Error
}

func (s *ClubService) VotePoll(pollID, userID uint, choice string) error {
	if pollID == 0 || userID == 0 {
		return errors.New("invalid poll or user")
	}
	choice = strings.ToUpper(strings.TrimSpace(choice))
	if choice != "A" && choice != "B" && choice != "C" {
		return errors.New("invalid vote option")
	}

	var existing models.ClubPollVote
	if err := s.db.Where("poll_id = ? AND user_id = ?", pollID, userID).First(&existing).Error; err == nil {
		existing.Choice = choice
		return s.db.Save(&existing).Error
	}

	vote := models.ClubPollVote{
		PollID: pollID,
		UserID: userID,
		Choice: choice,
	}
	return s.db.Create(&vote).Error
}