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

// FeeHandler handles student/admin tuition fee billing, structures, generation, and reporting endpoints.
type FeeHandler struct {
	svc *services.FeeService
	cfg services.FeePaymentConfig
}

func NewFeeHandler(svc *services.FeeService, cfg services.FeePaymentConfig) *FeeHandler {
	return &FeeHandler{svc: svc, cfg: cfg}
}

func handleFeeServiceError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, services.ErrStudentNotFound),
		errors.Is(err, services.ErrFeeNotFound),
		errors.Is(err, services.ErrFeeStructureNotFound),
		errors.Is(err, services.ErrPaymentNotFound),
		errors.Is(err, services.ErrReceiptNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	case errors.Is(err, services.ErrFeeForbidden), errors.Is(err, services.ErrPaymentForeignFee):
		c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
	case errors.Is(err, services.ErrPaymentRateLimited):
		c.JSON(http.StatusTooManyRequests, gin.H{"error": err.Error()})
	case errors.Is(err, services.ErrPaymentFeeAlreadyPaid),
		errors.Is(err, services.ErrPaymentAlreadyTerminal),
		errors.Is(err, services.ErrReceiptAlreadyVoid):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case errors.Is(err, services.ErrFeeInvalidDueDay),
		errors.Is(err, services.ErrFeeInvalidAmount),
		errors.Is(err, services.ErrFeeInvalidPeriod),
		errors.Is(err, services.ErrFeeClassRequired),
		errors.Is(err, services.ErrInvalidBDPhone),
		errors.Is(err, services.ErrPaymentInvalidMethod),
		errors.Is(err, services.ErrPaymentNoFeesSelected),
		errors.Is(err, services.ErrPaymentOverpayRejected),
		errors.Is(err, services.ErrPartialPaymentDisabled),
		errors.Is(err, services.ErrPaymentExpired),
		errors.Is(err, services.ErrReceiptVoidReasonRequired),
		errors.Is(err, services.ErrSimInvalidOTP),
		errors.Is(err, services.ErrSimSessionNotOpen),
		errors.Is(err, services.ErrSimWalletNotSubmitted):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
	}
}

// GetMine handles GET /api/fees/mine (student only).
func (h *FeeHandler) GetMine(c *gin.Context) {
	roleVal, _ := c.Get("role")
	if role, _ := roleVal.(string); role != models.RoleStudent {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: endpoint is for students only"})
		return
	}
	userIDVal, _ := c.Get("user_id")
	userID, _ := userIDVal.(uint)

	st, fees, totalDue, err := h.svc.GetMyFees(userID)
	if err != nil {
		handleFeeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"student":               st,
		"fees":                  fees,
		"total_due":             totalDue,
		"payment_mode":          h.cfg.PaymentMode,
		"allow_partial_payment": h.cfg.AllowPartialPayment,
		"late_fine_per_day":     h.cfg.LateFinePerDay,
	})
}

// ListStructures handles GET /api/fee-structures (admin only).
func (h *FeeHandler) ListStructures(c *gin.Context) {
	structures, classes, err := h.svc.ListFeeStructures()
	if err != nil {
		handleFeeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"structures": structures,
		"classes":    classes,
	})
}

// UpsertStructure handles PUT /api/fee-structures (admin only).
func (h *FeeHandler) UpsertStructure(c *gin.Context) {
	var body services.FeeStructureInput
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}
	fs, err := h.svc.UpsertFeeStructure(body)
	if err != nil {
		handleFeeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"structure": fs})
}

// GenerateFees handles POST /api/fees/generate (admin only).
func (h *FeeHandler) GenerateFees(c *gin.Context) {
	var body services.GenerateFeesInput
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}
	res, err := h.svc.GenerateMonthlyFees(body)
	if err != nil {
		handleFeeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

func parseFeeFilterQuery(c *gin.Context) services.FeeFilter {
	f := services.FeeFilter{
		Status: strings.TrimSpace(c.Query("status")),
		Query:  strings.TrimSpace(c.Query("q")),
	}
	if v, err := strconv.ParseUint(c.Query("class_id"), 10, 32); err == nil {
		f.ClassID = uint(v)
	}
	if v, err := strconv.ParseUint(c.Query("section_id"), 10, 32); err == nil {
		f.SectionID = uint(v)
	}
	if v, err := strconv.ParseUint(c.Query("student_id"), 10, 32); err == nil {
		f.StudentID = uint(v)
	}
	if v, err := strconv.Atoi(c.Query("month")); err == nil {
		f.Month = v
	}
	if v, err := strconv.Atoi(c.Query("year")); err == nil {
		f.Year = v
	}
	if v, err := strconv.Atoi(c.Query("page")); err == nil {
		f.Page = v
	}
	if v, err := strconv.Atoi(c.Query("limit")); err == nil {
		f.Limit = v
	}
	return f
}

// ListFees handles GET /api/fees (admin only).
func (h *FeeHandler) ListFees(c *gin.Context) {
	res, err := h.svc.ListFees(parseFeeFilterQuery(c))
	if err != nil {
		handleFeeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

// GetSummary handles GET /api/fees/summary?year= (admin only).
func (h *FeeHandler) GetSummary(c *gin.Context) {
	year := 0
	if raw := strings.TrimSpace(c.Query("year")); raw != "" {
		if y, err := strconv.Atoi(raw); err == nil {
			year = y
		}
	}
	sum, err := h.svc.GetSummary(year)
	if err != nil {
		handleFeeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, sum)
}

// ExportCSV handles GET /api/fees/export.csv (admin only).
func (h *FeeHandler) ExportCSV(c *gin.Context) {
	csvBytes, filename, err := h.svc.ExportFeesCSV(parseFeeFilterQuery(c))
	if err != nil {
		handleFeeServiceError(c, err)
		return
	}
	c.Header("Content-Type", "text/csv; charset=utf-8")
	c.Header("Content-Disposition", "attachment; filename=\""+filename+"\"")
	c.Header("Cache-Control", "no-store")
	c.Data(http.StatusOK, "text/csv; charset=utf-8", csvBytes)
}

// ServeFeesPage renders GET /fees.
func (h *FeeHandler) ServeFeesPage(c *gin.Context) {
	c.HTML(http.StatusOK, "fees.html", gin.H{
		"title":        "Fee Management & Receipts - বিদ্যা পাঠশালা",
		"payment_mode": h.cfg.PaymentMode,
	})
}
