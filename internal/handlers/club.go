package handlers

import (
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/services"
	"gorm.io/gorm"
)

type ClubHandler struct {
	service *services.ClubService
}

func NewClubHandler(db *gorm.DB) *ClubHandler {
	return &ClubHandler{
		service: services.NewClubService(db),
	}
}

func clubCurrentUserID(c *gin.Context) uint {
	// 1. Check form submission user_id (sent from logged-in frontend user)
	if raw := c.PostForm("user_id"); raw != "" {
		if parsed, err := strconv.ParseUint(raw, 10, 64); err == nil && parsed > 0 {
			return uint(parsed)
		}
	}

	// 2. Check query parameter user_id if present
	if raw := c.Query("user_id"); raw != "" {
		if parsed, err := strconv.ParseUint(raw, 10, 64); err == nil && parsed > 0 {
			return uint(parsed)
		}
	}

	// 3. Check Gin context (if JWT middleware is attached)
	if val, exists := c.Get("user_id"); exists {
		if v, ok := val.(uint); ok && v > 0 {
			return v
		}
		if v, ok := val.(int); ok && v > 0 {
			return uint(v)
		}
		if v, ok := val.(float64); ok && v > 0 {
			return uint(v)
		}
	}

	return 1
}

func parseClubOptionalUintForm(c *gin.Context, field string) *uint {
	raw := c.PostForm(field)
	if raw == "" {
		return nil
	}

	parsed, err := strconv.ParseUint(raw, 10, 64)
	if err != nil || parsed == 0 {
		return nil
	}

	val := uint(parsed)
	return &val
}

// ClubsPage renders the Student View (/clubs)
func (h *ClubHandler) ClubsPage(c *gin.Context) {
	categoryFilter := c.Query("category")
	eventTypeFilter := c.Query("event_type")
	flashMsg := c.Query("msg")
	flashErr := c.Query("err")
	currentUID := clubCurrentUserID(c)

	overview, err := h.service.GetOverview(categoryFilter, eventTypeFilter, currentUID)
	if err != nil {
		c.HTML(http.StatusInternalServerError, "club.html", gin.H{
			"Title":           "Clubs & Events Hub",
			"CategoryFilter":  categoryFilter,
			"EventTypeFilter": eventTypeFilter,
			"Error":           err.Error(),
		})
		return
	}

	c.HTML(http.StatusOK, "club.html", gin.H{
		"Title":           "Clubs & Events Hub",
		"CategoryFilter":  categoryFilter,
		"EventTypeFilter": eventTypeFilter,
		"Clubs":           overview.Clubs,
		"EventViews":      overview.EventViews,
		"NextMonthEvents": overview.NextMonthEvents,
		"Achievements":    overview.Achievements,
		"Polls":           overview.Polls,
		"Leaderboard":     overview.Leaderboard,
		"Message":         flashMsg,
		"Error":           flashErr,
	})
}

// ClubsAdminPage renders the Admin / Moderator View (/clubs/admin)
func (h *ClubHandler) ClubsAdminPage(c *gin.Context) {
	flashMsg := c.Query("msg")
	flashErr := c.Query("err")
	currentUID := clubCurrentUserID(c)

	overview, err := h.service.GetOverview("", "", currentUID)
	if err != nil {
		c.HTML(http.StatusInternalServerError, "club_admin.html", gin.H{
			"Title": "Club Moderator & Admin Desk",
			"Error": err.Error(),
		})
		return
	}

	c.HTML(http.StatusOK, "club_admin.html", gin.H{
		"Title":        "Club Moderator & Admin Desk",
		"Clubs":        overview.Clubs,
		"EventViews":   overview.EventViews,
		"Achievements": overview.Achievements,
		"Teachers":     overview.Teachers,
		"Users":        overview.Users,
		"JoinRequests": overview.JoinRequests,
		"Message":      flashMsg,
		"Error":        flashErr,
	})
}

// --- Student Actions (Redirect to /clubs) ---

func (h *ClubHandler) RequestJoinForm(c *gin.Context) {
	clubID64, err := strconv.ParseUint(c.PostForm("club_id"), 10, 64)
	if err != nil || clubID64 == 0 {
		c.Redirect(http.StatusSeeOther, "/clubs?err="+url.QueryEscape("Invalid club"))
		return
	}
	userID := clubCurrentUserID(c)
	note := c.PostForm("note")

	if err := h.service.RequestJoin(uint(clubID64), userID, note); err != nil {
		c.Redirect(http.StatusSeeOther, "/clubs?err="+url.QueryEscape(err.Error()))
		return
	}
	c.Redirect(http.StatusSeeOther, "/clubs?msg="+url.QueryEscape("Join request sent for moderator approval"))
}

func (h *ClubHandler) RSVPEventForm(c *gin.Context) {
	eventID64, err := strconv.ParseUint(c.Param("eventId"), 10, 64)
	if err != nil || eventID64 == 0 {
		c.Redirect(http.StatusSeeOther, "/clubs?err="+url.QueryEscape("Invalid event ID"))
		return
	}
	passCode, err := h.service.RSVPEvent(uint(eventID64), clubCurrentUserID(c))
	if err != nil {
		c.Redirect(http.StatusSeeOther, "/clubs?err="+url.QueryEscape(err.Error()))
		return
	}
	c.Redirect(http.StatusSeeOther, "/clubs?msg="+url.QueryEscape("Registration confirmed! Your Event Pass: "+passCode))
}

func (h *ClubHandler) VotePollForm(c *gin.Context) {
	pollID64, err := strconv.ParseUint(c.Param("pollId"), 10, 64)
	if err != nil || pollID64 == 0 {
		c.Redirect(http.StatusSeeOther, "/clubs?err="+url.QueryEscape("Invalid poll ID"))
		return
	}
	choice := c.PostForm("choice")
	if err := h.service.VotePoll(uint(pollID64), clubCurrentUserID(c), choice); err != nil {
		c.Redirect(http.StatusSeeOther, "/clubs?err="+url.QueryEscape(err.Error()))
		return
	}
	c.Redirect(http.StatusSeeOther, "/clubs?msg="+url.QueryEscape("Vote recorded!"))
}

// --- Admin / Moderator Actions (Redirect to /clubs/admin) ---

func (h *ClubHandler) CreateClubForm(c *gin.Context) {
	name := c.PostForm("name")
	category := c.PostForm("category")
	description := c.PostForm("description")
	coordinatorID := parseClubOptionalUintForm(c, "coordinator_id")

	club, err := h.service.CreateClub(services.CreateClubRequest{
		Name:          name,
		Category:      category,
		Description:   description,
		CoordinatorID: coordinatorID,
	})
	if err != nil {
		c.Redirect(http.StatusSeeOther, "/clubs/admin?err="+url.QueryEscape(err.Error()))
		return
	}

	c.Redirect(http.StatusSeeOther, "/clubs/admin?msg="+url.QueryEscape("Club created (ID "+strconv.FormatUint(uint64(club.ID), 10)+")"))
}

func (h *ClubHandler) AddMemberForm(c *gin.Context) {
	clubID64, err := strconv.ParseUint(c.PostForm("club_id"), 10, 64)
	if err != nil || clubID64 == 0 {
		c.Redirect(http.StatusSeeOther, "/clubs/admin?err="+url.QueryEscape("Invalid club"))
		return
	}

	userID64, err := strconv.ParseUint(c.PostForm("user_id"), 10, 64)
	if err != nil || userID64 == 0 {
		c.Redirect(http.StatusSeeOther, "/clubs/admin?err="+url.QueryEscape("Invalid member user"))
		return
	}

	role := c.PostForm("role")

	if _, err := h.service.AddMember(services.AddClubMemberRequest{
		ClubID: uint(clubID64),
		UserID: uint(userID64),
		Role:   role,
	}); err != nil {
		c.Redirect(http.StatusSeeOther, "/clubs/admin?err="+url.QueryEscape(err.Error()))
		return
	}

	c.Redirect(http.StatusSeeOther, "/clubs/admin?msg="+url.QueryEscape("Member added to club"))
}

func (h *ClubHandler) RemoveMemberForm(c *gin.Context) {
	memberID64, err := strconv.ParseUint(c.Param("memberId"), 10, 64)
	if err != nil || memberID64 == 0 {
		c.Redirect(http.StatusSeeOther, "/clubs/admin?err="+url.QueryEscape("Invalid member ID"))
		return
	}

	if err := h.service.RemoveMember(uint(memberID64)); err != nil {
		c.Redirect(http.StatusSeeOther, "/clubs/admin?err="+url.QueryEscape(err.Error()))
		return
	}

	c.Redirect(http.StatusSeeOther, "/clubs/admin?msg="+url.QueryEscape("Member removed"))
}

func (h *ClubHandler) ReviewJoinRequestForm(c *gin.Context) {
	reqID64, err := strconv.ParseUint(c.Param("reqId"), 10, 64)
	if err != nil || reqID64 == 0 {
		c.Redirect(http.StatusSeeOther, "/clubs/admin?err="+url.QueryEscape("Invalid request ID"))
		return
	}
	action := c.PostForm("action")
	if err := h.service.ReviewJoinRequest(uint(reqID64), action); err != nil {
		c.Redirect(http.StatusSeeOther, "/clubs/admin?err="+url.QueryEscape(err.Error()))
		return
	}
	c.Redirect(http.StatusSeeOther, "/clubs/admin?msg="+url.QueryEscape("Join request "+action+"d"))
}

func (h *ClubHandler) CreateEventForm(c *gin.Context) {
	clubID64, err := strconv.ParseUint(c.PostForm("club_id"), 10, 64)
	if err != nil || clubID64 == 0 {
		c.Redirect(http.StatusSeeOther, "/clubs/admin?err="+url.QueryEscape("Invalid club"))
		return
	}

	title := c.PostForm("title")
	eventType := c.PostForm("event_type")
	description := c.PostForm("description")
	location := c.PostForm("location")
	dateRaw := c.PostForm("event_date")
	maxSeats, _ := strconv.Atoi(c.PostForm("max_seats"))

	parsedDate, err := time.Parse("2006-01-02T15:04", dateRaw)
	if err != nil {
		parsedDate, err = time.Parse("2006-01-02", dateRaw)
		if err != nil {
			c.Redirect(http.StatusSeeOther, "/clubs/admin?err="+url.QueryEscape("Invalid event date"))
			return
		}
	}

	if _, err := h.service.CreateEvent(services.CreateClubEventRequest{
		ClubID:      uint(clubID64),
		Title:       title,
		EventType:   eventType,
		Description: description,
		Location:    location,
		EventDate:   parsedDate,
		MaxSeats:    maxSeats,
		CreatedBy:   clubCurrentUserID(c),
	}); err != nil {
		c.Redirect(http.StatusSeeOther, "/clubs/admin?err="+url.QueryEscape(err.Error()))
		return
	}

	c.Redirect(http.StatusSeeOther, "/clubs/admin?msg="+url.QueryEscape("Club event scheduled"))
}

func (h *ClubHandler) UpdateEventStatusForm(c *gin.Context) {
	eventID64, err := strconv.ParseUint(c.Param("eventId"), 10, 64)
	if err != nil || eventID64 == 0 {
		c.Redirect(http.StatusSeeOther, "/clubs/admin?err="+url.QueryEscape("Invalid event ID"))
		return
	}

	status := c.PostForm("status")
	if err := h.service.UpdateEventStatus(uint(eventID64), status); err != nil {
		c.Redirect(http.StatusSeeOther, "/clubs/admin?err="+url.QueryEscape(err.Error()))
		return
	}

	c.Redirect(http.StatusSeeOther, "/clubs/admin?msg="+url.QueryEscape("Event status updated"))
}

func (h *ClubHandler) CreateAchievementForm(c *gin.Context) {
	clubID64, err := strconv.ParseUint(c.PostForm("club_id"), 10, 64)
	if err != nil || clubID64 == 0 {
		c.Redirect(http.StatusSeeOther, "/clubs/admin?err="+url.QueryEscape("Invalid club"))
		return
	}
	dateRaw := c.PostForm("achieved_date")
	parsedDate, err := time.Parse("2006-01-02", dateRaw)
	if err != nil {
		parsedDate = time.Now()
	}

	if err := h.service.CreateAchievement(services.CreateClubAchievementRequest{
		ClubID:       uint(clubID64),
		Title:        c.PostForm("title"),
		Award:        c.PostForm("award"),
		EventName:    c.PostForm("event_name"),
		AchievedDate: parsedDate,
	}); err != nil {
		c.Redirect(http.StatusSeeOther, "/clubs/admin?err="+url.QueryEscape(err.Error()))
		return
	}
	c.Redirect(http.StatusSeeOther, "/clubs/admin?msg="+url.QueryEscape("Club achievement added (+10 leaderboard pts!)"))
}

func (h *ClubHandler) DeleteAchievementForm(c *gin.Context) {
	achID64, err := strconv.ParseUint(c.Param("achId"), 10, 64)
	if err != nil || achID64 == 0 {
		c.Redirect(http.StatusSeeOther, "/clubs/admin?err="+url.QueryEscape("Invalid achievement ID"))
		return
	}
	if err := h.service.DeleteAchievement(uint(achID64)); err != nil {
		c.Redirect(http.StatusSeeOther, "/clubs/admin?err="+url.QueryEscape(err.Error()))
		return
	}
	c.Redirect(http.StatusSeeOther, "/clubs/admin?msg="+url.QueryEscape("Achievement removed"))
}

func (h *ClubHandler) CreatePollForm(c *gin.Context) {
	clubID64, err := strconv.ParseUint(c.PostForm("club_id"), 10, 64)
	if err != nil || clubID64 == 0 {
		c.Redirect(http.StatusSeeOther, "/clubs/admin?err="+url.QueryEscape("Invalid club"))
		return
	}
	if err := h.service.CreatePoll(
		uint(clubID64),
		c.PostForm("question"),
		c.PostForm("option_a"),
		c.PostForm("option_b"),
		c.PostForm("option_c"),
	); err != nil {
		c.Redirect(http.StatusSeeOther, "/clubs/admin?err="+url.QueryEscape(err.Error()))
		return
	}
	c.Redirect(http.StatusSeeOther, "/clubs/admin?msg="+url.QueryEscape("Live club poll published"))
}