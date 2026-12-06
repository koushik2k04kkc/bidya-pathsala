package handlers

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/models"
	"github.com/user/vidya-pathsala/internal/services"
)

// AnalyticsHandler handles HTTP requests for Result Analytics endpoints.
type AnalyticsHandler struct {
	svc *services.AnalyticsService
}

// NewAnalyticsHandler creates an AnalyticsHandler.
func NewAnalyticsHandler(svc *services.AnalyticsService) *AnalyticsHandler {
	return &AnalyticsHandler{svc: svc}
}

func (h *AnalyticsHandler) authorizeStaffClass(c *gin.Context, classID uint) bool {
	roleVal, _ := c.Get("role")
	role, _ := roleVal.(string)
	userIDVal, _ := c.Get("user_id")
	userID, _ := userIDVal.(uint)

	switch role {
	case models.RoleAdmin:
		return true
	case models.RoleTeacher:
		if err := h.svc.CheckTeacherClassAccess(userID, classID); err != nil {
			if errors.Is(err, services.ErrMeritForbidden) {
				c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
				return false
			}
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return false
		}
		return true
	default:
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: analytics is restricted to administrators and teachers"})
		return false
	}
}

// GetLookups handles GET /api/analytics/lookups (admin/teacher only).
func (h *AnalyticsHandler) GetLookups(c *gin.Context) {
	roleVal, _ := c.Get("role")
	role, _ := roleVal.(string)
	userIDVal, _ := c.Get("user_id")
	userID, _ := userIDVal.(uint)

	if role != models.RoleAdmin && role != models.RoleTeacher {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: analytics is restricted to administrators and teachers"})
		return
	}

	lookups, err := h.svc.GetLookups(role, userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, lookups)
}

// GetOverview handles GET /api/analytics/overview.
func (h *AnalyticsHandler) GetOverview(c *gin.Context) {
	params, ok := parseMeritQueryParams(c)
	if !ok {
		return
	}
	if !h.authorizeStaffClass(c, params.ClassID) {
		return
	}
	res, err := h.svc.GetOverview(params.ClassID, params.Session, params.ExamType, params.SectionID)
	if err != nil {
		handleMeritServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

// GetSubjects handles GET /api/analytics/subjects.
func (h *AnalyticsHandler) GetSubjects(c *gin.Context) {
	params, ok := parseMeritQueryParams(c)
	if !ok {
		return
	}
	if !h.authorizeStaffClass(c, params.ClassID) {
		return
	}
	res, err := h.svc.GetSubjects(params.ClassID, params.Session, params.ExamType, params.SectionID)
	if err != nil {
		handleMeritServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

// GetDistribution handles GET /api/analytics/distribution.
func (h *AnalyticsHandler) GetDistribution(c *gin.Context) {
	params, ok := parseMeritQueryParams(c)
	if !ok {
		return
	}
	if !h.authorizeStaffClass(c, params.ClassID) {
		return
	}
	res, err := h.svc.GetDistribution(params.ClassID, params.Session, params.ExamType, params.SectionID)
	if err != nil {
		handleMeritServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

// GetSections handles GET /api/analytics/sections.
func (h *AnalyticsHandler) GetSections(c *gin.Context) {
	params, ok := parseMeritQueryParams(c)
	if !ok {
		return
	}
	if !h.authorizeStaffClass(c, params.ClassID) {
		return
	}
	res, err := h.svc.GetSections(params.ClassID, params.Session, params.ExamType)
	if err != nil {
		handleMeritServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

// GetTrend handles GET /api/analytics/trend.
func (h *AnalyticsHandler) GetTrend(c *gin.Context) {
	params, ok := parseMeritQueryParams(c)
	if !ok {
		return
	}
	if !h.authorizeStaffClass(c, params.ClassID) {
		return
	}
	res, err := h.svc.GetTrend(params.ClassID, params.Session, params.SectionID)
	if err != nil {
		handleMeritServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

// ExportCSV handles GET /api/analytics/export.csv.
func (h *AnalyticsHandler) ExportCSV(c *gin.Context) {
	params, ok := parseMeritQueryParams(c)
	if !ok {
		return
	}
	if !h.authorizeStaffClass(c, params.ClassID) {
		return
	}
	csvBytes, filename, err := h.svc.ExportAnalyticsCSV(params.ClassID, params.Session, params.ExamType, params.SectionID)
	if err != nil {
		handleMeritServiceError(c, err)
		return
	}
	c.Header("Content-Type", "text/csv; charset=utf-8")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", filename))
	c.Data(http.StatusOK, "text/csv; charset=utf-8", csvBytes)
}

// ServeAnalyticsPage renders GET /analytics.
func (h *AnalyticsHandler) ServeAnalyticsPage(c *gin.Context) {
	c.HTML(http.StatusOK, "analytics.html", gin.H{
		"title": "Result Analytics - বিদ্যা পাঠশালা",
	})
}
