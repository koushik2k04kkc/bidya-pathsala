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

// PaymentHandler handles student online checkout, admin manual cash, voiding, receipt PDFs,
// public receipt verification, and the isolated demo payment simulator.
type PaymentHandler struct {
	svc *services.PaymentService
	sim *services.SimulatedGateway
	cfg services.FeePaymentConfig
}

func NewPaymentHandler(svc *services.PaymentService, sim *services.SimulatedGateway, cfg services.FeePaymentConfig) *PaymentHandler {
	return &PaymentHandler{svc: svc, sim: sim, cfg: cfg}
}

// Initiate handles POST /api/payments {fee_ids, method} (student only).
func (h *PaymentHandler) Initiate(c *gin.Context) {
	userIDVal, _ := c.Get("user_id")
	userID, _ := userIDVal.(uint)

	var body services.InitiatePaymentInput
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid payment initiation payload"})
		return
	}

	res, err := h.svc.InitiateOnlinePayment(c.Request.Context(), userID, body)
	if err != nil {
		handleFeeServiceError(c, err)
		return
	}
	c.JSON(http.StatusCreated, res)
}

// GetByRef handles GET /api/payments/:ref (owner student or admin).
func (h *PaymentHandler) GetByRef(c *gin.Context) {
	ref := strings.TrimSpace(c.Param("ref"))
	roleVal, _ := c.Get("role")
	role, _ := roleVal.(string)
	userIDVal, _ := c.Get("user_id")
	userID, _ := userIDVal.(uint)

	res, err := h.svc.GetPaymentStatus(ref, role, userID)
	if err != nil {
		handleFeeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

// ListMine handles GET /api/payments/mine (student only).
func (h *PaymentHandler) ListMine(c *gin.Context) {
	userIDVal, _ := c.Get("user_id")
	userID, _ := userIDVal.(uint)

	list, err := h.svc.ListMyPayments(userID)
	if err != nil {
		handleFeeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"payments": list})
}

// ListMyReceipts handles GET /api/receipts/mine (student only).
func (h *PaymentHandler) ListMyReceipts(c *gin.Context) {
	userIDVal, _ := c.Get("user_id")
	userID, _ := userIDVal.(uint)

	list, err := h.svc.ListMyReceipts(userID)
	if err != nil {
		handleFeeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"receipts": list})
}

// GetReceiptPDF handles GET /api/receipts/:number/pdf (owner student or admin).
func (h *PaymentHandler) GetReceiptPDF(c *gin.Context) {
	number := strings.TrimSpace(c.Param("number"))
	roleVal, _ := c.Get("role")
	role, _ := roleVal.(string)
	userIDVal, _ := c.Get("user_id")
	userID, _ := userIDVal.(uint)

	rec, err := h.svc.GetReceiptAuthorized(number, role, userID)
	if err != nil {
		handleFeeServiceError(c, err)
		return
	}

	pdfBytes, err := services.RenderReceiptPDF(rec, h.cfg)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	safeNum := strings.NewReplacer("/", "-", "\\", "-", " ", "-").Replace(rec.ReceiptNumber)
	c.Header("Content-Type", "application/pdf")
	c.Header("Content-Disposition", fmt.Sprintf("inline; filename=\"receipt-%s.pdf\"", safeNum))
	c.Header("Cache-Control", "no-store")
	c.Data(http.StatusOK, "application/pdf", pdfBytes)
}

// RecordCash handles POST /api/payments/cash (admin only).
func (h *PaymentHandler) RecordCash(c *gin.Context) {
	userIDVal, _ := c.Get("user_id")
	userID, _ := userIDVal.(uint)

	var body services.CashPaymentInput
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid cash payment payload"})
		return
	}

	rec, err := h.svc.RecordCashPayment(userID, body)
	if err != nil {
		handleFeeServiceError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"receipt": rec})
}

type voidReceiptPayload struct {
	Reason string `json:"reason"`
}

// VoidReceipt handles POST /api/receipts/:number/void (admin only, reason required, 409 if already void).
func (h *PaymentHandler) VoidReceipt(c *gin.Context) {
	number := strings.TrimSpace(c.Param("number"))
	userIDVal, _ := c.Get("user_id")
	userID, _ := userIDVal.(uint)

	var body voidReceiptPayload
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	rec, err := h.svc.VoidReceipt(userID, number, body.Reason)
	if err != nil {
		handleFeeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"receipt": rec,
		"message": "receipt voided and fee ledger balances reversed",
	})
}

// ListAdmin handles GET /api/payments (admin only).
func (h *PaymentHandler) ListAdmin(c *gin.Context) {
	page, _ := strconv.Atoi(c.Query("page"))
	limit, _ := strconv.Atoi(c.Query("limit"))
	status := strings.TrimSpace(c.Query("status"))
	method := strings.TrimSpace(c.Query("method"))
	q := strings.TrimSpace(c.Query("q"))

	list, total, err := h.svc.ListAdminPayments(status, method, q, page, limit)
	if err != nil {
		handleFeeServiceError(c, err)
		return
	}
	if page <= 0 {
		page = 1
	}
	if limit <= 0 || limit > 100 {
		limit = 25
	}
	c.JSON(http.StatusOK, gin.H{
		"items": list,
		"total": total,
		"page":  page,
		"limit": limit,
	})
}

// --- Public Receipt Verification (No Auth) ---

// VerifyReceiptJSON handles public GET /api/receipts/verify/:number exposing strictly minimal status metadata.
func (h *PaymentHandler) VerifyReceiptJSON(c *gin.Context) {
	number := strings.TrimSpace(c.Param("number"))
	res := h.svc.VerifyReceiptPublic(number)
	if res.Status == "not_found" {
		c.JSON(http.StatusNotFound, res)
		return
	}
	c.JSON(http.StatusOK, res)
}

// ServeVerifyReceiptPage handles public GET /verify-receipt/:number (no auth.js redirect).
func (h *PaymentHandler) ServeVerifyReceiptPage(c *gin.Context) {
	number := strings.TrimSpace(c.Param("number"))
	res := h.svc.VerifyReceiptPublic(number)
	c.HTML(http.StatusOK, "verify_receipt.html", gin.H{
		"title":          "Verify Fee Receipt - বিদ্যা পাঠশালা",
		"receipt_number": number,
		"result":         res,
		"found":          res.Status != "not_found",
	})
}

// --- Public Isolated Demo Simulator Gateway Pages/API ---

// ServeSimPage handles GET /pay/sim/:ref (standalone demo payment gateway checkout page).
func (h *PaymentHandler) ServeSimPage(c *gin.Context) {
	if h.cfg.PaymentMode != models.PaymentModeSimulated {
		c.HTML(http.StatusServiceUnavailable, "pay_sim.html", gin.H{
			"title":   "Demo Payment Gateway Unavailable",
			"missing": true,
			"error":   "Simulated gateway is disabled in current PAYMENT_MODE configuration.",
		})
		return
	}
	ref := strings.TrimSpace(c.Param("ref"))
	info, err := h.sim.GetSessionInfo(ref)
	if err != nil {
		c.HTML(http.StatusNotFound, "pay_sim.html", gin.H{
			"title":   "Demo Payment Gateway - Not Found",
			"ref":     ref,
			"missing": true,
			"error":   "Payment session reference not found.",
		})
		return
	}
	c.HTML(http.StatusOK, "pay_sim.html", gin.H{
		"title":   "Demo Payment Gateway - বিদ্যা পাঠশালা",
		"ref":     ref,
		"info":    info,
		"missing": false,
	})
}

type simWalletPayload struct {
	Phone string `json:"phone"`
}

type simOTPPayload struct {
	OTP string `json:"otp"`
}

// SimSubmitWallet handles POST /api/pay-sim/:ref/wallet.
func (h *PaymentHandler) SimSubmitWallet(c *gin.Context) {
	if h.cfg.PaymentMode != models.PaymentModeSimulated {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "simulated gateway is disabled"})
		return
	}
	ref := strings.TrimSpace(c.Param("ref"))
	var body simWalletPayload
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid wallet submission body"})
		return
	}
	res, err := h.sim.SubmitWallet(ref, body.Phone)
	if err != nil {
		handleFeeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

// SimSubmitOTP handles POST /api/pay-sim/:ref/otp without logging or storing the submitted OTP.
func (h *PaymentHandler) SimSubmitOTP(c *gin.Context) {
	if h.cfg.PaymentMode != models.PaymentModeSimulated {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "simulated gateway is disabled"})
		return
	}
	ref := strings.TrimSpace(c.Param("ref"))
	var body simOTPPayload
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid OTP submission body"})
		return
	}
	res, err := h.sim.SubmitOTP(ref, body.OTP)
	if err != nil {
		if errors.Is(err, services.ErrSimInvalidOTP) && res != nil {
			c.JSON(http.StatusBadRequest, gin.H{
				"error":           res.Message,
				"remaining_tries": res.RemainingTries,
			})
			return
		}
		handleFeeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

// SimCancel handles POST /api/pay-sim/:ref/cancel.
func (h *PaymentHandler) SimCancel(c *gin.Context) {
	if h.cfg.PaymentMode != models.PaymentModeSimulated {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "simulated gateway is disabled"})
		return
	}
	ref := strings.TrimSpace(c.Param("ref"))
	res, err := h.sim.CancelSession(ref)
	if err != nil {
		handleFeeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}
