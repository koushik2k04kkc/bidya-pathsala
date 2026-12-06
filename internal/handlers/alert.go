package handlers

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/models"
	"github.com/user/vidya-pathsala/internal/services"
	"gorm.io/gorm"
)

// AlertHandler manages HTTP requests for the Parent Alert Engine.
type AlertHandler struct {
	svc          *services.AlertService
	runMu        sync.Mutex
	lastRunTime  time.Time
	rateLimitDur time.Duration
}

// NewAlertHandler constructs an AlertHandler.
func NewAlertHandler(svc *services.AlertService) *AlertHandler {
	return &AlertHandler{
		svc:          svc,
		rateLimitDur: 30 * time.Second,
	}
}

// AlertItemDTO formats an alert with student and class information for JSON APIs.
type AlertItemDTO struct {
	ID          uint       `json:"id"`
	StudentID   uint       `json:"student_id"`
	StudentName string     `json:"student_name"`
	RollNumber  string     `json:"roll_number"`
	ClassID     uint       `json:"class_id"`
	ClassName   string     `json:"class_name"`
	Type        string     `json:"type"`
	Channel     string     `json:"channel"`
	Recipient   string     `json:"recipient"`
	Subject     string     `json:"subject"`
	Message     string     `json:"message"`
	Status      string     `json:"status"`
	ErrorMsg    string     `json:"error_msg"`
	Attempts    int        `json:"attempts"`
	DedupKey    string     `json:"dedup_key"`
	SentAt      *time.Time `json:"sent_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

// GetAlerts handles GET /api/alerts with query parameters for filtering and pagination.
func (h *AlertHandler) GetAlerts(c *gin.Context) {
	filter := services.AlertFilter{
		Type:    strings.TrimSpace(c.Query("type")),
		Status:  strings.TrimSpace(c.Query("status")),
		Channel: strings.TrimSpace(c.Query("channel")),
	}

	if sIDStr := c.Query("student_id"); sIDStr != "" {
		if id, err := strconv.ParseUint(sIDStr, 10, 32); err == nil {
			filter.StudentID = uint(id)
		}
	}

	if fromStr := c.Query("from"); fromStr != "" {
		if t, err := time.Parse("2006-01-02", fromStr); err == nil {
			filter.From = &t
		} else if t, err := time.Parse(time.RFC3339, fromStr); err == nil {
			filter.From = &t
		}
	}

	if toStr := c.Query("to"); toStr != "" {
		if t, err := time.Parse("2006-01-02", toStr); err == nil {
			// end of the day
			tEnd := time.Date(t.Year(), t.Month(), t.Day(), 23, 59, 59, 999999999, t.Location())
			filter.To = &tEnd
		} else if t, err := time.Parse(time.RFC3339, toStr); err == nil {
			filter.To = &t
		}
	}

	page := 1
	if pStr := c.Query("page"); pStr != "" {
		if p, err := strconv.Atoi(pStr); err == nil && p > 0 {
			page = p
		}
	}
	filter.Page = page

	limit := 20
	if lStr := c.Query("limit"); lStr != "" {
		if l, err := strconv.Atoi(lStr); err == nil && l > 0 && l <= 100 {
			limit = l
		}
	}
	filter.Limit = limit

	items, total, err := h.svc.Repository().ListAlerts(filter)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to list alerts: " + err.Error()})
		return
	}

	dtos := make([]AlertItemDTO, 0, len(items))
	for _, a := range items {
		dto := AlertItemDTO{
			ID:        a.ID,
			StudentID: a.StudentID,
			Type:      a.Type,
			Channel:   a.Channel,
			Recipient: a.Recipient,
			Subject:   a.Subject,
			Message:   a.Message,
			Status:    a.Status,
			ErrorMsg:  a.ErrorMsg,
			Attempts:  a.Attempts,
			DedupKey:  a.DedupKey,
			SentAt:    a.SentAt,
			CreatedAt: a.CreatedAt,
			UpdatedAt: a.UpdatedAt,
		}
		if a.Student != nil {
			dto.RollNumber = a.Student.RollNumber
			dto.ClassID = a.Student.ClassID
			if a.Student.User != nil {
				dto.StudentName = a.Student.User.Name
			}
			if a.Student.Class != nil {
				dto.ClassName = a.Student.Class.Name
			}
		}
		dtos = append(dtos, dto)
	}

	c.JSON(http.StatusOK, gin.H{
		"alerts": dtos,
		"total":  total,
		"page":   page,
		"limit":  limit,
	})
}

// GetStats handles GET /api/alerts/stats.
func (h *AlertHandler) GetStats(c *gin.Context) {
	loc := services.DhakaLocation()
	now := time.Now().In(loc)
	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	thirtyDaysAgo := todayStart.AddDate(0, 0, -30)

	stats, err := h.svc.Repository().GetStats(todayStart, thirtyDaysAgo)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch alert stats: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, stats)
}

// RunNow handles POST /api/alerts/run with rate limiting (1 execution per 30 seconds).
func (h *AlertHandler) RunNow(c *gin.Context) {
	h.runMu.Lock()
	now := time.Now()
	if !h.lastRunTime.IsZero() && now.Sub(h.lastRunTime) < h.rateLimitDur {
		remaining := int(h.rateLimitDur.Seconds() - now.Sub(h.lastRunTime).Seconds())
		h.runMu.Unlock()
		c.JSON(http.StatusTooManyRequests, gin.H{
			"error":     "Rate limit exceeded: please wait before triggering another alert run",
			"retry_sec": remaining,
		})
		return
	}
	h.lastRunTime = now
	h.runMu.Unlock()

	summary, err := h.svc.RunAll(now)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "alert run failed: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Parent alerts check and delivery completed",
		"summary": summary,
	})
}

// ResendPayload defines optional body parameters for resending an alert.
type ResendPayload struct {
	Force bool `json:"force"`
}

// Resend handles POST /api/alerts/resend/:id.
func (h *AlertHandler) Resend(c *gin.Context) {
	idParam := c.Param("id")
	id, err := strconv.ParseUint(idParam, 10, 32)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid alert id"})
		return
	}

	var payload ResendPayload
	_ = c.ShouldBindJSON(&payload)
	force := payload.Force || c.Query("force") == "true"

	alert, err := h.svc.Repository().GetAlert(uint(id))
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) || strings.Contains(err.Error(), "not found") {
			c.JSON(http.StatusNotFound, gin.H{"error": "alert not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "database error: " + err.Error()})
		return
	}

	if alert.Status == models.AlertStatusSent && !force {
		c.JSON(http.StatusConflict, gin.H{
			"error": "alert has already been sent successfully; pass force=true to resend",
		})
		return
	}

	updated, resendErr := h.svc.ResendAlert(uint(id), force)
	if resendErr != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to resend alert: " + resendErr.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Alert re-queued and processed",
		"alert":   updated,
	})
}

// GetSettings handles GET /api/alerts/settings (read-only view without secrets).
func (h *AlertHandler) GetSettings(c *gin.Context) {
	cfg := h.svc.Config()

	c.JSON(http.StatusOK, gin.H{
		"app_env":                      cfg.AppEnv,
		"dry_run":                      cfg.DryRun,
		"effective_dry_run":            cfg.EffectiveDryRun,
		"alerts_enabled":               cfg.AlertsEnabled,
		"attendance_threshold_percent": cfg.AttendanceThresholdPercent,
		"attendance_window_days":       cfg.AttendanceWindowDays,
		"min_school_days_for_alert":    cfg.MinSchoolDaysForAlert,
		"fee_overdue_grace_days":       cfg.FeeOverdueGraceDays,
		"alert_max_attempts":           cfg.AlertMaxAttempts,
		"alert_cron":                   cfg.AlertCron,
		"timezone":                     cfg.Timezone,
		"alert_lang":                   cfg.AlertLang,
		"school_name":                  cfg.SchoolName,
		"sms_provider":                 cfg.SMSProvider,
	})
}

// ServeAlertsPage handles GET /alerts (admin HTML page).
func (h *AlertHandler) ServeAlertsPage(c *gin.Context) {
	c.HTML(http.StatusOK, "alerts.html", gin.H{
		"title": "Parent Alert Engine - বিদ্যা পাঠশালা",
	})
}
