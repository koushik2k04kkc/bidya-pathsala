package handlers

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/models"
	"github.com/user/vidya-pathsala/internal/services"
)

// YearlyReportHandler handles admin-only Yearly School Report endpoints and web UI.
type YearlyReportHandler struct {
	svc *services.YearlyReportService
}

// NewYearlyReportHandler constructs a YearlyReportHandler.
func NewYearlyReportHandler(svc *services.YearlyReportService) *YearlyReportHandler {
	return &YearlyReportHandler{svc: svc}
}

func (h *YearlyReportHandler) authorizeAdmin(c *gin.Context) (uint, bool) {
	roleVal, _ := c.Get("role")
	role, _ := roleVal.(string)
	if role != models.RoleAdmin {
		c.JSON(http.StatusForbidden, gin.H{"error": services.ErrYearlyForbidden.Error()})
		return 0, false
	}
	userIDVal, _ := c.Get("user_id")
	userID, _ := userIDVal.(uint)
	return userID, true
}

func handleYearlyServiceError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, services.ErrYearlySessionRequired), errors.Is(err, services.ErrYearlyInvalidSession):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.Is(err, services.ErrYearlyReportNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	case errors.Is(err, services.ErrYearlyForbidden):
		c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
	}
}

// GetLookups handles GET /api/yearly-report/lookups (admin only).
func (h *YearlyReportHandler) GetLookups(c *gin.Context) {
	if _, ok := h.authorizeAdmin(c); !ok {
		return
	}
	res, err := h.svc.GetLookups()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, res)
}

// GetHistory handles GET /api/yearly-report/history (admin only).
func (h *YearlyReportHandler) GetHistory(c *gin.Context) {
	if _, ok := h.authorizeAdmin(c); !ok {
		return
	}
	limit := 30
	if raw := strings.TrimSpace(c.Query("limit")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 100 {
			limit = n
		}
	}
	items, err := h.svc.GetHistory(limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"history": items})
}

// GetReport handles GET /api/yearly-report?session=&force=&report_id= (admin only).
func (h *YearlyReportHandler) GetReport(c *gin.Context) {
	userID, ok := h.authorizeAdmin(c)
	if !ok {
		return
	}

	if rawID := strings.TrimSpace(c.Query("report_id")); rawID != "" {
		id, err := strconv.ParseUint(rawID, 10, 32)
		if err != nil || id == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid report_id"})
			return
		}
		snap, err := h.svc.GetSnapshotByID(uint(id))
		if err != nil {
			handleYearlyServiceError(c, err)
			return
		}
		c.JSON(http.StatusOK, snap)
		return
	}

	session := strings.TrimSpace(c.Query("session"))
	force := parseYearlyForceFlag(c.Query("force"))

	data, err := h.svc.GetReport(session, force, userID)
	if err != nil {
		handleYearlyServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, data)
}

// ExportPDF handles GET /api/yearly-report/pdf?session=&force=&report_id= (admin only).
func (h *YearlyReportHandler) ExportPDF(c *gin.Context) {
	userID, ok := h.authorizeAdmin(c)
	if !ok {
		return
	}

	var pdfBytes []byte
	var filename string

	if rawID := strings.TrimSpace(c.Query("report_id")); rawID != "" {
		id, err := strconv.ParseUint(rawID, 10, 32)
		if err != nil || id == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid report_id"})
			return
		}
		snap, err := h.svc.GetSnapshotByID(uint(id))
		if err != nil {
			handleYearlyServiceError(c, err)
			return
		}
		pdfBytes, err = services.RenderYearlyReportPDF(snap)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		safeSess := strings.NewReplacer(" ", "-", "/", "-").Replace(strings.ToLower(snap.Session))
		filename = fmt.Sprintf("yearly-school-report-%s-snap-%d.pdf", safeSess, snap.ReportID)
	} else {
		session := strings.TrimSpace(c.Query("session"))
		force := parseYearlyForceFlag(c.Query("force"))
		var err error
		pdfBytes, filename, _, err = h.svc.ExportYearlyReportPDF(session, force, userID)
		if err != nil {
			handleYearlyServiceError(c, err)
			return
		}
	}

	c.Header("Content-Type", "application/pdf")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", filename))
	c.Header("Cache-Control", "no-store")
	c.Data(http.StatusOK, "application/pdf", pdfBytes)
}

// ServeYearlyReportPage renders GET /yearly-report.
func (h *YearlyReportHandler) ServeYearlyReportPage(c *gin.Context) {
	c.HTML(http.StatusOK, "yearly_report.html", gin.H{
		"title": "Yearly School Report - Bidya Pathsala",
	})
}

func parseYearlyForceFlag(raw string) bool {
	val := strings.ToLower(strings.TrimSpace(raw))
	return val == "true" || val == "1" || val == "yes"
}
