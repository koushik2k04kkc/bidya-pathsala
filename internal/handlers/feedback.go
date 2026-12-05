package handlers

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/models"
	"github.com/user/vidya-pathsala/internal/services"
)

// FeedbackHandler serves Anonymous Feedback Box endpoints.
// IMPORTANT: Never log request bodies, feedback text, or JWTs inside these handlers.
type FeedbackHandler struct {
	svc *services.FeedbackService
}

func NewFeedbackHandler(svc *services.FeedbackService) *FeedbackHandler {
	return &FeedbackHandler{svc: svc}
}

func handleFeedbackServiceError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, services.ErrStudentNotFound), errors.Is(err, services.ErrFeedbackNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	case errors.Is(err, services.ErrFeedbackForbidden):
		c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
	case errors.Is(err, services.ErrFeedbackThrottledWeekly), errors.Is(err, services.ErrFeedbackThrottledDaily):
		c.JSON(http.StatusTooManyRequests, gin.H{"error": err.Error()})
	case errors.Is(err, services.ErrFeedbackInvalidCategory),
		errors.Is(err, services.ErrFeedbackTargetRequired),
		errors.Is(err, services.ErrFeedbackInvalidTarget),
		errors.Is(err, services.ErrFeedbackInvalidRating),
		errors.Is(err, services.ErrFeedbackTextOrRating),
		errors.Is(err, services.ErrFeedbackTextTooLong),
		errors.Is(err, services.ErrFeedbackInvalidStatus):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
	}
}

// GetLookups handles GET /api/feedback/lookups (student: class teachers and subjects).
func (h *FeedbackHandler) GetLookups(c *gin.Context) {
	userIDVal, _ := c.Get("user_id")
	userID, _ := userIDVal.(uint)

	res, err := h.svc.GetStudentLookups(userID)
	if err != nil {
		handleFeedbackServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

// Submit handles POST /api/feedback (student only).
func (h *FeedbackHandler) Submit(c *gin.Context) {
	userIDVal, _ := c.Get("user_id")
	userID, _ := userIDVal.(uint)

	var body services.SubmitFeedbackInput
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid feedback payload"})
		return
	}

	res, err := h.svc.SubmitAnonymous(userID, body)
	if err != nil {
		handleFeedbackServiceError(c, err)
		return
	}
	c.JSON(http.StatusCreated, res)
}

// ListResponses handles GET /api/feedback/responses ("You said, we did", student/teacher/admin).
func (h *FeedbackHandler) ListResponses(c *gin.Context) {
	list, err := h.svc.ListPublishedResponses()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"responses": list})
}

// GetTeacherSummary handles GET /api/feedback/teacher/summary (teacher only).
func (h *FeedbackHandler) GetTeacherSummary(c *gin.Context) {
	userIDVal, _ := c.Get("user_id")
	userID, _ := userIDVal.(uint)

	res, err := h.svc.GetTeacherSummary(userID)
	if err != nil {
		handleFeedbackServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

// GetTeacherComments handles GET /api/feedback/teacher/comments (teacher only, min threshold enforced).
func (h *FeedbackHandler) GetTeacherComments(c *gin.Context) {
	userIDVal, _ := c.Get("user_id")
	userID, _ := userIDVal.(uint)

	res, err := h.svc.GetTeacherComments(userID)
	if err != nil {
		handleFeedbackServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

func parseAdminFeedbackFilter(c *gin.Context) services.AdminFeedbackFilter {
	f := services.AdminFeedbackFilter{
		Category: strings.ToLower(strings.TrimSpace(c.Query("category"))),
		Status:   strings.ToLower(strings.TrimSpace(c.Query("status"))),
		Flagged:  strings.ToLower(strings.TrimSpace(c.Query("flagged"))),
		Urgent:   strings.ToLower(strings.TrimSpace(c.Query("urgent"))),
		Month:    strings.TrimSpace(c.Query("month")),
	}
	if v, err := strconv.ParseUint(c.Query("teacher_id"), 10, 32); err == nil {
		f.TeacherID = uint(v)
	}
	if v, err := strconv.Atoi(c.Query("page")); err == nil {
		f.Page = v
	}
	if v, err := strconv.Atoi(c.Query("limit")); err == nil {
		f.Limit = v
	}
	return f
}

// ListAdmin handles GET /api/feedback (admin only).
func (h *FeedbackHandler) ListAdmin(c *gin.Context) {
	filter := parseAdminFeedbackFilter(c)
	items, total, err := h.svc.ListAdminFeedback(filter)
	if err != nil {
		handleFeedbackServiceError(c, err)
		return
	}
	if filter.Page <= 0 {
		filter.Page = 1
	}
	if filter.Limit <= 0 || filter.Limit > 200 {
		filter.Limit = 25
	}
	c.JSON(http.StatusOK, gin.H{
		"items": items,
		"total": total,
		"page":  filter.Page,
		"limit": filter.Limit,
	})
}

// Moderate handles PATCH /api/feedback/:id (admin only).
func (h *FeedbackHandler) Moderate(c *gin.Context) {
	idVal, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil || idVal == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid feedback id"})
		return
	}
	var body services.AdminModerateInput
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid moderation payload"})
		return
	}
	fb, err := h.svc.ModerateFeedback(uint(idVal), body)
	if err != nil {
		handleFeedbackServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"feedback": fb})
}

// GetStats handles GET /api/feedback/stats (admin only).
func (h *FeedbackHandler) GetStats(c *gin.Context) {
	stats, err := h.svc.GetAdminStats()
	if err != nil {
		handleFeedbackServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, stats)
}

// ExportCSV handles GET /api/feedback/export.csv (admin only).
func (h *FeedbackHandler) ExportCSV(c *gin.Context) {
	csvBytes, filename, err := h.svc.ExportAdminCSV(parseAdminFeedbackFilter(c))
	if err != nil {
		handleFeedbackServiceError(c, err)
		return
	}
	c.Header("Content-Type", "text/csv; charset=utf-8")
	c.Header("Content-Disposition", "attachment; filename=\""+filename+"\"")
	c.Header("Cache-Control", "no-store")
	c.Data(http.StatusOK, "text/csv; charset=utf-8", csvBytes)
}

// ServeFeedbackPage renders GET /feedback (web UI).
func (h *FeedbackHandler) ServeFeedbackPage(c *gin.Context) {
	_ = models.FeedbackCategoryGeneral
	c.HTML(http.StatusOK, "feedback.html", gin.H{
		"title": "Anonymous Feedback Box - Bidya Pathsala",
	})
}
