package handlers

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/models"
	"github.com/user/vidya-pathsala/internal/services"
	"gorm.io/gorm"
)

// FeedbackHandler serves Anonymous Feedback Box endpoints.
// IMPORTANT: Never log request bodies, feedback text, or JWTs inside these handlers.
type FeedbackHandler struct {
	svc *services.FeedbackService
	db  *gorm.DB
}

func NewFeedbackHandler(svc *services.FeedbackService) *FeedbackHandler {
	return &FeedbackHandler{svc: svc}
}

func NewFeedbackHandlerWithDB(svc *services.FeedbackService, db *gorm.DB) *FeedbackHandler {
	return &FeedbackHandler{svc: svc, db: db}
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

// GetLookups handles GET /api/feedback/lookups (student: class teachers/subjects; staff demo: all active teachers/subjects).
func (h *FeedbackHandler) GetLookups(c *gin.Context) {
	role := c.GetString("role")
	if (role == models.RoleAdmin || role == models.RoleTeacher) && h.db != nil {
		var teachers []services.FeedbackTeacherOption
		if err := h.db.Table("teachers t").
			Select("t.id, u.name").
			Joins("JOIN users u ON u.id = t.user_id AND u.deleted_at IS NULL AND u.is_active = TRUE").
			Where("t.deleted_at IS NULL").
			Order("u.name ASC").
			Scan(&teachers).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		var subjects []services.FeedbackSubjectOption
		if err := h.db.Model(&models.Subject{}).
			Select("id, name, code").
			Where("deleted_at IS NULL").
			Order("name ASC").
			Scan(&subjects).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, services.FeedbackLookupsResponse{Teachers: teachers, Subjects: subjects})
		return
	}

	userIDVal, _ := c.Get("user_id")
	userID, _ := userIDVal.(uint)

	res, err := h.svc.GetStudentLookups(userID)
	if err != nil {
		handleFeedbackServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

// Submit handles POST /api/feedback (student, or staff in dual-view demo mode).
func (h *FeedbackHandler) Submit(c *gin.Context) {
	userIDVal, _ := c.Get("user_id")
	userID, _ := userIDVal.(uint)

	var body services.SubmitFeedbackInput
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid feedback payload"})
		return
	}

	role := c.GetString("role")
	if (role == models.RoleAdmin || role == models.RoleTeacher) && h.db != nil {
		cat := strings.ToLower(strings.TrimSpace(body.Category))
		switch cat {
		case models.FeedbackCategoryTeacher, models.FeedbackCategorySubject,
			models.FeedbackCategoryFacility, models.FeedbackCategoryGeneral, models.FeedbackCategorySafety:
		default:
			c.JSON(http.StatusBadRequest, gin.H{"error": services.ErrFeedbackInvalidCategory.Error()})
			return
		}
		text := strings.TrimSpace(body.Text)
		if cat == models.FeedbackCategoryTeacher && (body.TargetTeacherID == nil || *body.TargetTeacherID == 0) {
			c.JSON(http.StatusBadRequest, gin.H{"error": services.ErrFeedbackTargetRequired.Error()})
			return
		}
		if cat == models.FeedbackCategorySubject && (body.TargetSubjectID == nil || *body.TargetSubjectID == 0) {
			c.JSON(http.StatusBadRequest, gin.H{"error": services.ErrFeedbackTargetRequired.Error()})
			return
		}
		if (cat == models.FeedbackCategoryTeacher || cat == models.FeedbackCategorySubject) &&
			(body.Rating == nil || *body.Rating < 1 || *body.Rating > 5) {
			c.JSON(http.StatusBadRequest, gin.H{"error": services.ErrFeedbackInvalidRating.Error()})
			return
		}
		if cat != models.FeedbackCategoryTeacher && cat != models.FeedbackCategorySubject && text == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": services.ErrFeedbackTextOrRating.Error()})
			return
		}
		now := time.Now()
		fb := models.Feedback{
			Category:   cat,
			Text:       text,
			Status:     models.FeedbackStatusNew,
			Urgent:     cat == models.FeedbackCategorySafety,
			CreatedDay: time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC),
		}
		if cat == models.FeedbackCategoryTeacher {
			fb.TargetTeacherID = body.TargetTeacherID
			fb.Rating = body.Rating
		} else if cat == models.FeedbackCategorySubject {
			fb.TargetSubjectID = body.TargetSubjectID
			fb.Rating = body.Rating
		}
		if err := h.db.Create(&fb).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusCreated, services.SubmitFeedbackResult{
			Submitted: true,
			Category:  cat,
			Message:   "Submitted anonymously.",
		})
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
		"title": "Anonymous Feedback Box - বিদ্যা পাঠশালা",
	})
}
