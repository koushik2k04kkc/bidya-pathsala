package handlers

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/models"
	"github.com/user/vidya-pathsala/internal/services"
	"gorm.io/gorm"
)

type CalendarHandler struct {
	db *gorm.DB
}

func NewCalendarHandler(db *gorm.DB) *CalendarHandler {
	return &CalendarHandler{db: db}
}

type calendarEventRequest struct {
	Title       string `json:"title" binding:"required"`
	Description string `json:"description"`
	Category    string `json:"category" binding:"required"`
	Date        string `json:"date" binding:"required"` // YYYY-MM-DD
	EndDate     string `json:"end_date"`                // optional YYYY-MM-DD
	ClassID     *uint  `json:"class_id"`
}

// GetEvents handles GET /api/calendar/events?year=2026&month=11&category=all
func (h *CalendarHandler) GetEvents(c *gin.Context) {
	year, _ := strconv.Atoi(c.Query("year"))
	month, _ := strconv.Atoi(c.Query("month"))
	category := c.Query("category")

	res, err := services.GetUnifiedCalendar(h.db, year, month, category)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load calendar events"})
		return
	}
	c.JSON(http.StatusOK, res)
}

// ExportICS handles GET /api/calendar/export.ics?year=2026&month=0&category=all
func (h *CalendarHandler) ExportICS(c *gin.Context) {
	year, _ := strconv.Atoi(c.Query("year"))
	month, _ := strconv.Atoi(c.Query("month"))
	category := c.Query("category")

	res, err := services.GetUnifiedCalendar(h.db, year, month, category)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to export calendar"})
		return
	}

	icsContent := services.BuildICSExport(res.Events)
	c.Header("Content-Type", "text/calendar; charset=utf-8")
	c.Header("Content-Disposition", `attachment; filename="bidya-pathsala-calendar.ics"`)
	c.String(http.StatusOK, icsContent)
}

// CreateEvent handles POST /api/calendar/events (admin & teacher)
func (h *CalendarHandler) CreateEvent(c *gin.Context) {
	var req calendarEventRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "title, category, and date (YYYY-MM-DD) are required"})
		return
	}

	parsedDate, err := time.Parse("2006-01-02", req.Date)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid date format, use YYYY-MM-DD"})
		return
	}

	var parsedEnd *time.Time
	if req.EndDate != "" {
		t, err := time.Parse("2006-01-02", req.EndDate)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid end_date format, use YYYY-MM-DD"})
			return
		}
		parsedEnd = &t
	}

	var createdBy uint
	if uid, exists := c.Get("user_id"); exists {
		switch v := uid.(type) {
		case uint:
			createdBy = v
		case float64:
			createdBy = uint(v)
		case int:
			createdBy = uint(v)
		}
	}

	ev := &models.CalendarEvent{
		Title:       req.Title,
		Description: req.Description,
		Category:    req.Category,
		EventDate:   parsedDate,
		EndDate:     parsedEnd,
		ClassID:     req.ClassID,
		CreatedBy:   createdBy,
	}

	if err := services.CreateCalendarEvent(h.db, ev); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"message": "event created",
		"event":   ev,
	})
}

// UpdateEvent handles PUT /api/calendar/events/:id (admin & teacher)
func (h *CalendarHandler) UpdateEvent(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid event id"})
		return
	}

	var req calendarEventRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "title, category, and date (YYYY-MM-DD) are required"})
		return
	}

	parsedDate, err := time.Parse("2006-01-02", req.Date)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid date format, use YYYY-MM-DD"})
		return
	}

	var parsedEnd *time.Time
	if req.EndDate != "" {
		t, err := time.Parse("2006-01-02", req.EndDate)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid end_date format, use YYYY-MM-DD"})
			return
		}
		parsedEnd = &t
	}

	ev, err := services.UpdateCalendarEvent(h.db, uint(id), req.Title, req.Description, req.Category, parsedDate, parsedEnd)
	if err != nil {
		status := http.StatusBadRequest
		if err.Error() == "event not found" {
			status = http.StatusNotFound
		}
		c.JSON(status, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "event updated",
		"event":   ev,
	})
}

// DeleteEvent handles DELETE /api/calendar/events/:id (admin & teacher)
func (h *CalendarHandler) DeleteEvent(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid event id"})
		return
	}

	if err := services.DeleteCalendarEvent(h.db, uint(id)); err != nil {
		status := http.StatusInternalServerError
		if err.Error() == "event not found" {
			status = http.StatusNotFound
		}
		c.JSON(status, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "event deleted"})
}

// ServeCalendarPage renders GET /calendar
func (h *CalendarHandler) ServeCalendarPage(c *gin.Context) {
	c.HTML(http.StatusOK, "calendar.html", gin.H{
		"Title": "Unified Academic Calendar - Bidya Pathsala",
	})
}