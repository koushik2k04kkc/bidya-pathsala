package handlers

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/services"
)

// VisitorHandler handles HTTP endpoints for Visitor Gate Pass management.
type VisitorHandler struct {
	svc         *services.VisitorService
	rateLimiter *GateRateLimiter
}

// NewVisitorHandler builds a VisitorHandler with 20 req/sec scan rate limiter per user.
func NewVisitorHandler(svc *services.VisitorService) *VisitorHandler {
	return &VisitorHandler{
		svc:         svc,
		rateLimiter: NewGateRateLimiter(20.0, 20.0),
	}
}

func parseVisitorPassID(c *gin.Context) (uint, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid pass id"})
		return 0, false
	}
	return uint(id), true
}

func handleVisitorError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, services.ErrVisitorPassNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	case errors.Is(err, services.ErrVisitorInvalidInput),
		errors.Is(err, services.ErrVisitorPassCannotCancel),
		errors.Is(err, services.ErrVisitorPassCannotRegen):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
	}
}

// IssuePass handles POST /api/visitors/passes (admin, gate_staff).
func (h *VisitorHandler) IssuePass(c *gin.Context) {
	var input services.IssueVisitorPassInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body: " + err.Error()})
		return
	}
	userIDVal, _ := c.Get("user_id")
	userID, _ := userIDVal.(uint)
	input.IssuedBy = userID

	dto, err := h.svc.IssuePass(input, time.Now())
	if err != nil {
		handleVisitorError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"pass": dto})
}

// ListPasses handles GET /api/visitors/passes (admin, gate_staff).
func (h *VisitorHandler) ListPasses(c *gin.Context) {
	filter := services.VisitorPassFilter{
		Status: strings.TrimSpace(c.Query("status")),
		Search: strings.TrimSpace(c.Query("search")),
	}
	if p, err := strconv.Atoi(c.Query("page")); err == nil && p > 0 {
		filter.Page = p
	}
	if l, err := strconv.Atoi(c.Query("limit")); err == nil && l > 0 && l <= 100 {
		filter.Limit = l
	}
	if fromStr := strings.TrimSpace(c.Query("from")); fromStr != "" {
		if t, err := time.Parse("2006-01-02", fromStr); err == nil {
			filter.From = &t
		}
	}
	if toStr := strings.TrimSpace(c.Query("to")); toStr != "" {
		if t, err := time.Parse("2006-01-02", toStr); err == nil {
			end := time.Date(t.Year(), t.Month(), t.Day(), 23, 59, 59, 999999999, t.Location())
			filter.To = &end
		}
	}

	passes, total, err := h.svc.ListPasses(filter, time.Now())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"passes": passes,
		"total":  total,
	})
}

// GetPass handles GET /api/visitors/passes/:id (admin, gate_staff).
func (h *VisitorHandler) GetPass(c *gin.Context) {
	id, ok := parseVisitorPassID(c)
	if !ok {
		return
	}
	pass, logs, err := h.svc.GetPassDetails(id, time.Now())
	if err != nil {
		handleVisitorError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"pass": pass,
		"logs": logs,
	})
}

// CancelPass handles POST /api/visitors/passes/:id/cancel (admin, gate_staff).
func (h *VisitorHandler) CancelPass(c *gin.Context) {
	id, ok := parseVisitorPassID(c)
	if !ok {
		return
	}
	pass, err := h.svc.CancelPass(id, time.Now())
	if err != nil {
		handleVisitorError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"pass": pass})
}

// RegeneratePass handles POST /api/visitors/passes/:id/regenerate (admin, gate_staff).
func (h *VisitorHandler) RegeneratePass(c *gin.Context) {
	id, ok := parseVisitorPassID(c)
	if !ok {
		return
	}
	pass, err := h.svc.RegeneratePass(id, time.Now())
	if err != nil {
		handleVisitorError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"pass": pass})
}

// GetPassQR handles GET /api/visitors/passes/:id/qr?format=png (admin, gate_staff).
func (h *VisitorHandler) GetPassQR(c *gin.Context) {
	id, ok := parseVisitorPassID(c)
	if !ok {
		return
	}
	tok, png, err := h.svc.GetPassTokenAndQR(id)
	if err != nil {
		handleVisitorError(c, err)
		return
	}
	if strings.EqualFold(c.Query("format"), "png") {
		c.Header("Content-Type", "image/png")
		c.Data(http.StatusOK, "image/png", png)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"pass_id": id,
		"token":   tok,
	})
}

// GetPassPDF handles GET /api/visitors/passes/:id/pdf (admin, gate_staff).
func (h *VisitorHandler) GetPassPDF(c *gin.Context) {
	id, ok := parseVisitorPassID(c)
	if !ok {
		return
	}
	pdfBytes, filename, err := h.svc.GetPassPDF(id, time.Now())
	if err != nil {
		handleVisitorError(c, err)
		return
	}
	c.Header("Content-Type", "application/pdf")
	c.Header("Content-Disposition", fmt.Sprintf("inline; filename=\"%s\"", filename))
	c.Data(http.StatusOK, "application/pdf", pdfBytes)
}

// Scan handles POST /api/visitors/scan (admin, gate_staff; rate limited 20/s per user).
func (h *VisitorHandler) Scan(c *gin.Context) {
	userIDVal, _ := c.Get("user_id")
	userID, _ := userIDVal.(uint)
	if userID == 0 {
		userID = 1
	}

	if h.rateLimiter != nil && !h.rateLimiter.Allow(userID) {
		c.JSON(http.StatusTooManyRequests, gin.H{"error": "rate limit exceeded (max 20 scans/sec)"})
		return
	}

	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
	var req ScanRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}
	tok := strings.TrimSpace(req.Token)
	if tok == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "token is required"})
		return
	}

	resp, err := h.svc.ScanPass(tok, userID, time.Now())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if resp.Action == "denied" {
		c.JSON(http.StatusUnprocessableEntity, resp)
		return
	}
	c.JSON(http.StatusOK, resp)
}

// GetToday handles GET /api/visitors/today (admin, gate_staff).
func (h *VisitorHandler) GetToday(c *gin.Context) {
	summary, err := h.svc.GetTodaySummary(time.Now())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, summary)
}

// GetInside handles GET /api/visitors/inside (admin, gate_staff).
func (h *VisitorHandler) GetInside(c *gin.Context) {
	passes, err := h.svc.ListInside(time.Now())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"inside": passes,
		"count":  len(passes),
	})
}

// GetLookups handles GET /api/visitors/lookups (admin, gate_staff).
func (h *VisitorHandler) GetLookups(c *gin.Context) {
	res, err := h.svc.GetLookups()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, res)
}

// ExportCSV handles GET /api/visitors/export.csv (admin only).
func (h *VisitorHandler) ExportCSV(c *gin.Context) {
	filter := services.VisitorPassFilter{
		Status: strings.TrimSpace(c.Query("status")),
		Search: strings.TrimSpace(c.Query("search")),
	}
	csvBytes, filename, err := h.svc.ExportCSV(filter, time.Now())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.Header("Content-Type", "text/csv; charset=utf-8")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", filename))
	c.Data(http.StatusOK, "text/csv; charset=utf-8", csvBytes)
}

// ServeVisitorsPage renders GET /visitors.
func (h *VisitorHandler) ServeVisitorsPage(c *gin.Context) {
	c.HTML(http.StatusOK, "visitors.html", gin.H{
		"title": "Visitor Gate Pass - Bidya Pathsala",
	})
}
