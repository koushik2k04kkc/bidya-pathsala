package handlers

import (
	"net/http"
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
	val, exists := c.Get("user_id")
	if !exists {
		return 0
	}

	if v, ok := val.(uint); ok {
		return v
	}

	if v, ok := val.(int); ok {
		if v > 0 {
			return uint(v)
		}
		return 0
	}

	if v, ok := val.(float64); ok {
		if v > 0 {
			return uint(v)
		}
		return 0
	}

	return 0
}

func parseClubOptionalUintForm(c *gin.Context, field string) *uint {
	raw := c.PostForm(field)
	if raw == "" {
		return nil
	}

	parsed, err := strconv.ParseUint(raw, 10, 64)
	if err != nil {
		return nil
	}
	if parsed == 0 {
		return nil
	}

	val := uint(parsed)
	return &val
}

func (h *ClubHandler) ClubsPage(c *gin.Context) {
	categoryFilter := c.Query("category")
	flashMsg := c.Query("msg")
	flashErr := c.Query("err")

	overview, err := h.service.GetOverview(categoryFilter)
	if err != nil {
		c.HTML(http.StatusInternalServerError, "clubs.html", gin.H{
			"Title":          "Clubs & Events Hub",
			"CategoryFilter": categoryFilter,
			"Error":          err.Error(),
		})
		return
	}

	c.HTML(http.StatusOK, "clubs.html", gin.H{
		"Title":          "Clubs & Events Hub",
		"CategoryFilter": categoryFilter,
		"Clubs":          overview.Clubs,
		"Events":         overview.Events,
		"Teachers":       overview.Teachers,
		"Users":          overview.Users,
		"Message":        flashMsg,
		"Error":          flashErr,
	})
}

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
		c.Redirect(http.StatusSeeOther, "/clubs?err="+err.Error())
		return
	}

	c.Redirect(http.StatusSeeOther, "/clubs?msg=Club+created+(ID+"+strconv.FormatUint(uint64(club.ID), 10)+")")
}

func (h *ClubHandler) AddMemberForm(c *gin.Context) {
	clubID64, err := strconv.ParseUint(c.PostForm("club_id"), 10, 64)
	if err != nil {
		c.Redirect(http.StatusSeeOther, "/clubs?err=Invalid+club")
		return
	}
	if clubID64 == 0 {
		c.Redirect(http.StatusSeeOther, "/clubs?err=Invalid+club")
		return
	}

	userID64, err := strconv.ParseUint(c.PostForm("user_id"), 10, 64)
	if err != nil {
		c.Redirect(http.StatusSeeOther, "/clubs?err=Invalid+member+user")
		return
	}
	if userID64 == 0 {
		c.Redirect(http.StatusSeeOther, "/clubs?err=Invalid+member+user")
		return
	}

	role := c.PostForm("role")

	if _, err := h.service.AddMember(services.AddClubMemberRequest{
		ClubID: uint(clubID64),
		UserID: uint(userID64),
		Role:   role,
	}); err != nil {
		c.Redirect(http.StatusSeeOther, "/clubs?err="+err.Error())
		return
	}

	c.Redirect(http.StatusSeeOther, "/clubs?msg=Member+added+to+club")
}

func (h *ClubHandler) RemoveMemberForm(c *gin.Context) {
	memberID64, err := strconv.ParseUint(c.Param("memberId"), 10, 64)
	if err != nil {
		c.Redirect(http.StatusSeeOther, "/clubs?err=Invalid+member+ID")
		return
	}
	if memberID64 == 0 {
		c.Redirect(http.StatusSeeOther, "/clubs?err=Invalid+member+ID")
		return
	}

	if err := h.service.RemoveMember(uint(memberID64)); err != nil {
		c.Redirect(http.StatusSeeOther, "/clubs?err="+err.Error())
		return
	}

	c.Redirect(http.StatusSeeOther, "/clubs?msg=Member+removed")
}

func (h *ClubHandler) CreateEventForm(c *gin.Context) {
	clubID64, err := strconv.ParseUint(c.PostForm("club_id"), 10, 64)
	if err != nil {
		c.Redirect(http.StatusSeeOther, "/clubs?err=Invalid+club")
		return
	}
	if clubID64 == 0 {
		c.Redirect(http.StatusSeeOther, "/clubs?err=Invalid+club")
		return
	}

	title := c.PostForm("title")
	description := c.PostForm("description")
	location := c.PostForm("location")
	dateRaw := c.PostForm("event_date")

	parsedDate, err := time.Parse("2006-01-02T15:04", dateRaw)
	if err != nil {
		parsedDate, err = time.Parse("2006-01-02", dateRaw)
		if err != nil {
			c.Redirect(http.StatusSeeOther, "/clubs?err=Invalid+event+date")
			return
		}
	}

	if _, err := h.service.CreateEvent(services.CreateClubEventRequest{
		ClubID:      uint(clubID64),
		Title:       title,
		Description: description,
		Location:    location,
		EventDate:   parsedDate,
		CreatedBy:   clubCurrentUserID(c),
	}); err != nil {
		c.Redirect(http.StatusSeeOther, "/clubs?err="+err.Error())
		return
	}

	c.Redirect(http.StatusSeeOther, "/clubs?msg=Club+event+created")
}

func (h *ClubHandler) UpdateEventStatusForm(c *gin.Context) {
	eventID64, err := strconv.ParseUint(c.Param("eventId"), 10, 64)
	if err != nil {
		c.Redirect(http.StatusSeeOther, "/clubs?err=Invalid+event+ID")
		return
	}
	if eventID64 == 0 {
		c.Redirect(http.StatusSeeOther, "/clubs?err=Invalid+event+ID")
		return
	}

	status := c.PostForm("status")
	if err := h.service.UpdateEventStatus(uint(eventID64), status); err != nil {
		c.Redirect(http.StatusSeeOther, "/clubs?err="+err.Error())
		return
	}

	c.Redirect(http.StatusSeeOther, "/clubs?msg=Event+status+updated")
}