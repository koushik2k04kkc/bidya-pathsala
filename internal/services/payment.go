package services

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/user/vidya-pathsala/internal/models"
)

var (
	ErrPaymentNotFound           = errors.New("payment not found")
	ErrReceiptNotFound           = errors.New("receipt not found")
	ErrPaymentInvalidMethod      = errors.New("invalid payment method: must be bkash, nagad, or card")
	ErrPaymentNoFeesSelected     = errors.New("at least one due fee_id must be selected")
	ErrPaymentFeeAlreadyPaid     = errors.New("one or more selected fees are already settled")
	ErrPaymentForeignFee         = errors.New("forbidden: selected fee belongs to another student")
	ErrPaymentOverpayRejected    = errors.New("payment amount exceeds remaining outstanding balance")
	ErrPartialPaymentDisabled    = errors.New("partial payments are disabled by school configuration")
	ErrPaymentExpired            = errors.New("payment session has expired")
	ErrPaymentAlreadyTerminal    = errors.New("payment is already closed")
	ErrPaymentRateLimited        = errors.New("too many payment initiations; please wait a minute before retrying")
	ErrReceiptAlreadyVoid        = errors.New("receipt is already voided")
	ErrReceiptVoidReasonRequired = errors.New("void reason is required")
)

const payRefAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

// PaymentRateLimiter limits payment initiations per user per minute.
type PaymentRateLimiter struct {
	mu      sync.Mutex
	max     int
	window  time.Duration
	entries map[uint][]time.Time
}

func NewPaymentRateLimiter(maxPerWindow int, window time.Duration) *PaymentRateLimiter {
	if maxPerWindow <= 0 {
		maxPerWindow = DefaultPaymentRatePerMin
	}
	if window <= 0 {
		window = time.Minute
	}
	return &PaymentRateLimiter{
		max:     maxPerWindow,
		window:  window,
		entries: make(map[uint][]time.Time),
	}
}

func (rl *PaymentRateLimiter) Allow(userID uint, now time.Time) bool {
	if rl == nil {
		return true
	}
	rl.mu.Lock()
	defer rl.mu.Unlock()

	cutoff := now.Add(-rl.window)
	prev := rl.entries[userID]
	kept := make([]time.Time, 0, len(prev))
	for _, ts := range prev {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	if len(kept) >= rl.max {
		rl.entries[userID] = kept
		return false
	}
	kept = append(kept, now)
	rl.entries[userID] = kept
	return true
}

// InitiatePaymentInput holds student request fields (server computes exact amount from fee_ids).
type InitiatePaymentInput struct {
	FeeIDs []uint `json:"fee_ids"`
	Method string `json:"method"` // bkash|nagad|card
}

// InitiatePaymentResult returns checkout reference and URL.
type InitiatePaymentResult struct {
	PaymentRef  string     `json:"payment_ref"`
	Amount      float64    `json:"amount"`
	Method      string     `json:"method"`
	Mode        string     `json:"mode"`
	Status      string     `json:"status"`
	CheckoutURL string     `json:"checkout_url"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty"`
}

// CashPaymentInput specifies manual admin cash fee payment details.
type CashPaymentInput struct {
	StudentID uint    `json:"student_id"`
	FeeIDs    []uint  `json:"fee_ids"`
	Amount    float64 `json:"amount"`
	Note      string  `json:"note"`
}

// ReceiptSnapshot stores canonical point-in-time receipt lines inside Receipt.Snapshot.
type ReceiptSnapshot struct {
	ReceiptNumber string              `json:"receipt_number"`
	PaymentRef    string              `json:"payment_ref"`
	StudentName   string              `json:"student_name"`
	RollNumber    string              `json:"roll_number"`
	ClassName     string              `json:"class_name"`
	SectionName   string              `json:"section_name"`
	Method        string              `json:"method"`
	Mode          string              `json:"mode"`
	ProviderTxnID string              `json:"provider_txn_id,omitempty"`
	Amount        float64             `json:"amount"`
	IssuedAt      time.Time           `json:"issued_at"`
	Items         []ReceiptItemLine   `json:"items"`
}

type ReceiptItemLine struct {
	FeeID  uint    `json:"fee_id"`
	Period string  `json:"period"`
	Amount float64 `json:"amount"`
}

// PublicReceiptVerifyResponse exposes ONLY strictly minimal non-PII status for /api/receipts/verify/:number.
type PublicReceiptVerifyResponse struct {
	Status          string  `json:"status"` // valid | void | not_found
	ReceiptNumber   string  `json:"receipt_number"`
	Amount          float64 `json:"amount,omitempty"`
	Date            string  `json:"date,omitempty"`
	Mode            string  `json:"mode,omitempty"`
	StudentInitials string  `json:"student_initials,omitempty"`
}

// PaymentDetailsResponse bundles a payment with optional linked receipt and audit timeline.
type PaymentDetailsResponse struct {
	Payment       *models.Payment       `json:"payment"`
	Receipt       *models.Receipt       `json:"receipt,omitempty"`
	ReceiptNumber string                `json:"receipt_number,omitempty"`
	Events        []models.PaymentEvent `json:"events,omitempty"`
}

// PaymentService orchestrates online initiation, atomic completion, manual cash, voiding, and verification.
type PaymentService struct {
	repo    FeePaymentRepository
	gateway PaymentGateway
	cfg     FeePaymentConfig
	limiter *PaymentRateLimiter
	replay  *ReplayProtector
	nowFn   func() time.Time
}

func NewPaymentService(repo FeePaymentRepository, gw PaymentGateway, cfg FeePaymentConfig) *PaymentService {
	if cfg.PaymentMode == "" {
		cfg.PaymentMode = DefaultPaymentMode
	}
	if cfg.SessionDuration <= 0 {
		cfg.SessionDuration = DefaultPaymentSessionMinutes * time.Minute
	}
	return &PaymentService{
		repo:    repo,
		gateway: gw,
		cfg:     cfg,
		limiter: NewPaymentRateLimiter(cfg.MaxInitiationsPerMin, time.Minute),
		replay:  NewReplayProtector(),
		nowFn:   time.Now,
	}
}

func generateRandomCode(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	out := make([]byte, n)
	for i := range b {
		out[i] = payRefAlphabet[int(b[i])%len(payRefAlphabet)]
	}
	return string(out), nil
}

func generatePaymentRef() (string, error) {
	code, err := generateRandomCode(12)
	if err != nil {
		return "", err
	}
	return "PAY-" + code, nil
}

func computeFeeSetHash(feeIDs []uint) string {
	sorted := append([]uint(nil), feeIDs...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	parts := make([]string, len(sorted))
	for i, id := range sorted {
		parts[i] = strconv.FormatUint(uint64(id), 10)
	}
	sum := sha256.Sum256([]byte(strings.Join(parts, ",")))
	return hex.EncodeToString(sum[:])
}

func normalizeSortedUniqueIDs(ids []uint) []uint {
	seen := make(map[uint]bool, len(ids))
	out := make([]uint, 0, len(ids))
	for _, id := range ids {
		if id > 0 && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// InitiateOnlinePayment calculates total due strictly server-side, closes stale open sessions, and returns simulator checkout.
func (s *PaymentService) InitiateOnlinePayment(ctx context.Context, userID uint, in InitiatePaymentInput) (*InitiatePaymentResult, error) {
	now := s.nowFn().UTC()
	if s.cfg.PaymentMode != models.PaymentModeSimulated {
		return nil, fmt.Errorf("%w: %s", ErrGatewayUnsupportedMode, s.cfg.PaymentMode)
	}
	method := strings.ToLower(strings.TrimSpace(in.Method))
	if method != models.PaymentMethodBkash && method != models.PaymentMethodNagad && method != models.PaymentMethodCard {
		return nil, ErrPaymentInvalidMethod
	}

	cleanIDs := normalizeSortedUniqueIDs(in.FeeIDs)
	if len(cleanIDs) == 0 {
		return nil, ErrPaymentNoFeesSelected
	}

	if !s.limiter.Allow(userID, now) {
		return nil, ErrPaymentRateLimited
	}

	st, err := s.repo.GetStudentByUserID(userID)
	if err != nil {
		return nil, err
	}

	_, _ = s.repo.ExpireOverduePayments(now)

	fees, err := s.repo.GetFeesByIDs(cleanIDs)
	if err != nil {
		return nil, err
	}
	if len(fees) != len(cleanIDs) {
		return nil, ErrFeeNotFound
	}

	var items []models.PaymentItem
	totalAmount := 0.0
	for _, f := range fees {
		if f.StudentID != st.ID {
			return nil, ErrPaymentForeignFee
		}
		if f.Status == models.FeeStatusPaid {
			return nil, ErrPaymentFeeAlreadyPaid
		}
		outstanding := RoundTo2(f.Amount - f.PaidAmount)
		if outstanding <= 0.009 {
			return nil, ErrPaymentFeeAlreadyPaid
		}
		totalAmount += outstanding
		items = append(items, models.PaymentItem{
			FeeID:  f.ID,
			Amount: outstanding,
		})
	}
	totalAmount = RoundTo2(totalAmount)

	feeHash := computeFeeSetHash(cleanIDs)
	_ = s.repo.CancelOpenPaymentsForFeeSet(st.ID, feeHash, now)

	ref, err := generatePaymentRef()
	if err != nil {
		return nil, err
	}
	exp := now.Add(s.cfg.SessionDuration)

	checkoutURL := fmt.Sprintf("/pay/sim/%s", ref)
	providerTxn := ""
	if s.gateway != nil {
		gwRes, gwErr := s.gateway.Initiate(ctx, GatewayInitiateRequest{
			PaymentRef:  ref,
			Amount:      totalAmount,
			Method:      method,
			ExpiresAt:   exp,
			Description: fmt.Sprintf("Tuition payment (%d fee item(s))", len(items)),
		})
		if gwErr != nil {
			return nil, gwErr
		}
		if gwRes.CheckoutURL != "" {
			checkoutURL = gwRes.CheckoutURL
		}
		providerTxn = gwRes.ProviderTxnID
	}

	p := &models.Payment{
		PaymentRef:    ref,
		StudentID:     st.ID,
		Amount:        totalAmount,
		Method:        method,
		Mode:          models.PaymentModeSimulated,
		Status:        models.PaymentStatusInitiated,
		ProviderTxnID: providerTxn,
		InitiatedBy:   userID,
		FeeSetHash:    feeHash,
		ExpiresAt:     &exp,
		Items:         items,
	}
	if err := s.repo.CreatePayment(p); err != nil {
		return nil, err
	}
	_ = s.repo.CreatePaymentEvent(&models.PaymentEvent{
		PaymentID: p.ID,
		Event:     "initiated",
		Detail:    fmt.Sprintf("Initiated %s (%s) payment for %.2f BDT", method, models.PaymentModeSimulated, totalAmount),
		At:        now,
	})

	return &InitiatePaymentResult{
		PaymentRef:  p.PaymentRef,
		Amount:      p.Amount,
		Method:      p.Method,
		Mode:        p.Mode,
		Status:      p.Status,
		CheckoutURL: checkoutURL,
		ExpiresAt:   p.ExpiresAt,
	}, nil
}

// CompletePaymentByRef settles fee rows atomically with FOR UPDATE locking, generates a unique receipt,
// and guarantees idempotency across retries & concurrent completions.
func (s *PaymentService) CompletePaymentByRef(ref, providerTxnID, maskedPhone string) (*models.Receipt, bool, error) {
	now := s.nowFn().UTC()
	var resultReceipt *models.Receipt
	var alreadyCompleted bool
	var businessErr error

	err := s.repo.RunInTransaction(func(tx FeeTxRepository) error {
		p, err := tx.LockPaymentByRef(ref)
		if err != nil {
			return err
		}

		// Idempotent path: already succeeded -> return same receipt without modifying fees
		if p.Status == models.PaymentStatusSuccess {
			existingRec, recErr := tx.GetReceiptByPaymentID(p.ID)
			if recErr != nil {
				return recErr
			}
			resultReceipt = existingRec
			alreadyCompleted = true
			return nil
		}

		if p.Status != models.PaymentStatusInitiated && p.Status != models.PaymentStatusPending {
			businessErr = ErrPaymentAlreadyTerminal
			return nil
		}

		if p.ExpiresAt != nil && now.After(*p.ExpiresAt) {
			p.Status = models.PaymentStatusExpired
			p.FailureReason = "payment session expired"
			_ = tx.SavePayment(p)
			_ = tx.CreatePaymentEvent(&models.PaymentEvent{
				PaymentID: p.ID,
				Event:     "expired",
				Detail:    "Session expired before completion",
				At:        now,
			})
			businessErr = ErrPaymentExpired
			return nil
		}

		feeIDs := make([]uint, 0, len(p.Items))
		for _, it := range p.Items {
			feeIDs = append(feeIDs, it.FeeID)
		}
		fees, err := tx.LockFeesByIDs(feeIDs)
		if err != nil {
			return err
		}
		feeMap := make(map[uint]*models.Fee, len(fees))
		for i := range fees {
			feeMap[fees[i].ID] = &fees[i]
		}

		// Re-check every fee line to prevent race overpayment
		for _, it := range p.Items {
			f, ok := feeMap[it.FeeID]
			if !ok {
				businessErr = ErrFeeNotFound
				return nil
			}
			remaining := RoundTo2(f.Amount - f.PaidAmount)
			if f.Status == models.FeeStatusPaid || remaining < it.Amount-0.009 {
				p.Status = models.PaymentStatusFailed
				p.FailureReason = "one or more fees already paid by another transaction"
				_ = tx.SavePayment(p)
				_ = tx.CreatePaymentEvent(&models.PaymentEvent{
					PaymentID: p.ID,
					Event:     "failed",
					Detail:    "Prevented fee overpayment during concurrent settlement",
					At:        now,
				})
				businessErr = ErrPaymentFeeAlreadyPaid
				return nil
			}
		}

		// Apply updates consistently for dashboard + parent-alert engine
		var snapLines []ReceiptItemLine
		for _, it := range p.Items {
			f := feeMap[it.FeeID]
			f.PaidAmount = RoundTo2(f.PaidAmount + it.Amount)
			if f.PaidAmount >= f.Amount-0.009 {
				f.PaidAmount = RoundTo2(f.Amount)
				f.Status = models.FeeStatusPaid
				paidCopy := now
				f.PaidAt = &paidCopy
			} else if f.PaidAmount > 0.009 {
				f.Status = models.FeeStatusPartial
				f.PaidAt = nil
			}
			if err := tx.SaveFee(f); err != nil {
				return err
			}
			snapLines = append(snapLines, ReceiptItemLine{
				FeeID:  f.ID,
				Period: fmt.Sprintf("%s %d", monthShortLabel(f.Month), f.Year),
				Amount: RoundTo2(it.Amount),
			})
		}

		if providerTxnID != "" {
			p.ProviderTxnID = providerTxnID
		} else if p.ProviderTxnID == "" {
			code, _ := generateRandomCode(10)
			p.ProviderTxnID = "TXN-" + code
		}
		if maskedPhone != "" {
			p.PayerPhoneMasked = maskedPhone
		}
		p.Status = models.PaymentStatusSuccess
		p.FailureReason = ""
		compCopy := now
		p.CompletedAt = &compCopy
		if err := tx.SavePayment(p); err != nil {
			return err
		}

		recNum, err := tx.NextReceiptNumber(now.Year())
		if err != nil {
			return err
		}
		snapObj := ReceiptSnapshot{
			ReceiptNumber: recNum,
			PaymentRef:    p.PaymentRef,
			Method:        p.Method,
			Mode:          p.Mode,
			ProviderTxnID: p.ProviderTxnID,
			Amount:        p.Amount,
			IssuedAt:      now,
			Items:         snapLines,
		}
		if p.Student != nil {
			snapObj.RollNumber = p.Student.RollNumber
			if p.Student.User != nil {
				snapObj.StudentName = p.Student.User.Name
			}
			if p.Student.Class != nil {
				snapObj.ClassName = p.Student.Class.Name
			}
			if p.Student.Section != nil {
				snapObj.SectionName = p.Student.Section.Name
			}
		}
		snapBytes, _ := json.Marshal(snapObj)
		sum := sha256.Sum256(snapBytes)

		rec := &models.Receipt{
			ReceiptNumber: recNum,
			PaymentID:     p.ID,
			Payment:       p,
			StudentID:     p.StudentID,
			Student:       p.Student,
			Amount:        p.Amount,
			IssuedAt:      now,
			Status:        models.ReceiptStatusValid,
			DataHash:      hex.EncodeToString(sum[:]),
			Snapshot:      string(snapBytes),
		}
		if err := tx.CreateReceipt(rec); err != nil {
			return err
		}
		_ = tx.CreatePaymentEvent(&models.PaymentEvent{
			PaymentID: p.ID,
			Event:     "success",
			Detail:    fmt.Sprintf("Settled %.2f BDT; issued receipt %s", p.Amount, recNum),
			At:        now,
		})
		resultReceipt = rec
		return nil
	})
	if err != nil {
		return nil, false, err
	}
	if businessErr != nil {
		return nil, false, businessErr
	}
	return resultReceipt, alreadyCompleted, nil
}

// TransitionPaymentStatus atomically marks an open payment failed, cancelled, pending, or expired without touching fees.
func (s *PaymentService) TransitionPaymentStatus(ref, newStatus, reason, maskedPhone string) (*models.Payment, error) {
	now := s.nowFn().UTC()
	var updated *models.Payment
	var businessErr error

	err := s.repo.RunInTransaction(func(tx FeeTxRepository) error {
		p, err := tx.LockPaymentByRef(ref)
		if err != nil {
			return err
		}
		if p.Status == models.PaymentStatusSuccess {
			businessErr = ErrPaymentAlreadyTerminal
			return nil
		}
		if p.Status == models.PaymentStatusCancelled || p.Status == models.PaymentStatusExpired || p.Status == models.PaymentStatusFailed {
			updated = p
			return nil
		}
		if maskedPhone != "" {
			p.PayerPhoneMasked = maskedPhone
		}
		p.Status = newStatus
		if reason != "" {
			p.FailureReason = reason
		}
		if err := tx.SavePayment(p); err != nil {
			return err
		}
		_ = tx.CreatePaymentEvent(&models.PaymentEvent{
			PaymentID: p.ID,
			Event:     newStatus,
			Detail:    sanitizePaymentDetail(reason, p.PayerPhoneMasked),
			At:        now,
		})
		updated = p
		return nil
	})
	if err != nil {
		return nil, err
	}
	if businessErr != nil {
		return nil, businessErr
	}
	return updated, nil
}

// ProcessGatewayCallback verifies HMAC signature in constant time, enforces timestamp & replay rules, and settles or fails payment.
func (s *PaymentService) ProcessGatewayCallback(payload SignedCallbackPayload) (*models.Receipt, error) {
	now := s.nowFn().UTC()
	if err := VerifyGatewayCallback(payload, s.cfg.WebhookSecret, now, s.replay); err != nil {
		return nil, err
	}
	switch strings.ToLower(strings.TrimSpace(payload.Status)) {
	case models.PaymentStatusSuccess:
		rec, _, err := s.CompletePaymentByRef(payload.PaymentRef, payload.ProviderTxnID, payload.MaskedPhone)
		return rec, err
	case models.PaymentStatusFailed, models.PaymentStatusCancelled, models.PaymentStatusExpired:
		_, err := s.TransitionPaymentStatus(payload.PaymentRef, strings.ToLower(payload.Status), payload.FailureReason, payload.MaskedPhone)
		return nil, err
	default:
		return nil, fmt.Errorf("unsupported callback status %q", payload.Status)
	}
}

// RecordCashPayment records an admin-entered manual cash settlement in one DB transaction and issues a normal receipt.
func (s *PaymentService) RecordCashPayment(adminUserID uint, in CashPaymentInput) (*models.Receipt, error) {
	if in.StudentID == 0 {
		return nil, ErrStudentNotFound
	}
	cleanIDs := normalizeSortedUniqueIDs(in.FeeIDs)
	if len(cleanIDs) == 0 {
		return nil, ErrPaymentNoFeesSelected
	}
	if in.Amount < 0 || math.IsNaN(in.Amount) || math.IsInf(in.Amount, 0) {
		return nil, ErrFeeInvalidAmount
	}

	st, err := s.repo.GetStudentByID(in.StudentID)
	if err != nil {
		return nil, err
	}

	now := s.nowFn().UTC()
	var createdRec *models.Receipt
	var businessErr error

	err = s.repo.RunInTransaction(func(tx FeeTxRepository) error {
		fees, err := tx.LockFeesByIDs(cleanIDs)
		if err != nil {
			return err
		}
		if len(fees) != len(cleanIDs) {
			businessErr = ErrFeeNotFound
			return nil
		}

		totalOutstanding := 0.0
		for _, f := range fees {
			if f.StudentID != st.ID {
				businessErr = ErrPaymentForeignFee
				return nil
			}
			if f.Status == models.FeeStatusPaid {
				businessErr = ErrPaymentFeeAlreadyPaid
				return nil
			}
			rem := RoundTo2(f.Amount - f.PaidAmount)
			if rem <= 0.009 {
				businessErr = ErrPaymentFeeAlreadyPaid
				return nil
			}
			totalOutstanding += rem
		}
		totalOutstanding = RoundTo2(totalOutstanding)

		targetAmount := totalOutstanding
		if in.Amount > 0.009 {
			if in.Amount > totalOutstanding+0.009 {
				businessErr = ErrPaymentOverpayRejected
				return nil
			}
			if in.Amount < totalOutstanding-0.009 && !s.cfg.AllowPartialPayment {
				businessErr = ErrPartialPaymentDisabled
				return nil
			}
			targetAmount = RoundTo2(in.Amount)
		}

		// Allocate targetAmount sequentially across locked fees
		left := targetAmount
		var items []models.PaymentItem
		var snapLines []ReceiptItemLine
		for i := range fees {
			if left <= 0.009 {
				break
			}
			f := &fees[i]
			rem := RoundTo2(f.Amount - f.PaidAmount)
			apply := math.Min(rem, left)
			apply = RoundTo2(apply)
			left = RoundTo2(left - apply)

			f.PaidAmount = RoundTo2(f.PaidAmount + apply)
			if f.PaidAmount >= f.Amount-0.009 {
				f.PaidAmount = RoundTo2(f.Amount)
				f.Status = models.FeeStatusPaid
				paidCopy := now
				f.PaidAt = &paidCopy
			} else if f.PaidAmount > 0.009 {
				f.Status = models.FeeStatusPartial
				f.PaidAt = nil
			}
			if err := tx.SaveFee(f); err != nil {
				return err
			}
			items = append(items, models.PaymentItem{FeeID: f.ID, Amount: apply})
			snapLines = append(snapLines, ReceiptItemLine{
				FeeID:  f.ID,
				Period: fmt.Sprintf("%s %d", monthShortLabel(f.Month), f.Year),
				Amount: apply,
			})
		}

		ref, genErr := generatePaymentRef()
		if genErr != nil {
			return genErr
		}
		txnCode, _ := generateRandomCode(8)
		compCopy := now
		p := &models.Payment{
			PaymentRef:    ref,
			StudentID:     st.ID,
			Student:       st,
			Amount:        targetAmount,
			Method:        models.PaymentMethodCash,
			Mode:          models.PaymentModeManual,
			Status:        models.PaymentStatusSuccess,
			ProviderTxnID: "CASH-" + txnCode,
			Note:          strings.TrimSpace(in.Note),
			InitiatedBy:   adminUserID,
			FeeSetHash:    computeFeeSetHash(cleanIDs),
			CompletedAt:   &compCopy,
			Items:         items,
		}
		if err := tx.SavePayment(p); err != nil {
			return err
		}

		recNum, err := tx.NextReceiptNumber(now.Year())
		if err != nil {
			return err
		}
		snapObj := ReceiptSnapshot{
			ReceiptNumber: recNum,
			PaymentRef:    p.PaymentRef,
			RollNumber:    st.RollNumber,
			Method:        p.Method,
			Mode:          p.Mode,
			ProviderTxnID: p.ProviderTxnID,
			Amount:        p.Amount,
			IssuedAt:      now,
			Items:         snapLines,
		}
		if st.User != nil {
			snapObj.StudentName = st.User.Name
		}
		if st.Class != nil {
			snapObj.ClassName = st.Class.Name
		}
		if st.Section != nil {
			snapObj.SectionName = st.Section.Name
		}
		snapBytes, _ := json.Marshal(snapObj)
		sum := sha256.Sum256(snapBytes)

		rec := &models.Receipt{
			ReceiptNumber: recNum,
			PaymentID:     p.ID,
			Payment:       p,
			StudentID:     st.ID,
			Student:       st,
			Amount:        p.Amount,
			IssuedAt:      now,
			Status:        models.ReceiptStatusValid,
			DataHash:      hex.EncodeToString(sum[:]),
			Snapshot:      string(snapBytes),
		}
		if err := tx.CreateReceipt(rec); err != nil {
			return err
		}
		_ = tx.CreatePaymentEvent(&models.PaymentEvent{
			PaymentID: p.ID,
			Event:     "cash_recorded",
			Detail:    fmt.Sprintf("Admin #%d recorded %.2f BDT cash payment (%s)", adminUserID, targetAmount, recNum),
			At:        now,
		})
		createdRec = rec
		return nil
	})
	if err != nil {
		return nil, err
	}
	if businessErr != nil {
		return nil, businessErr
	}
	return createdRec, nil
}

// VoidReceipt voids a valid receipt and atomically reverses paid amounts back onto the underlying fees.
func (s *PaymentService) VoidReceipt(adminUserID uint, receiptNumber, reason string) (*models.Receipt, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return nil, ErrReceiptVoidReasonRequired
	}
	receiptNumber = strings.TrimSpace(receiptNumber)
	if receiptNumber == "" {
		return nil, ErrReceiptNotFound
	}

	now := s.nowFn().UTC()
	var voided *models.Receipt
	var businessErr error

	err := s.repo.RunInTransaction(func(tx FeeTxRepository) error {
		rec, err := tx.LockReceiptByNumber(receiptNumber)
		if err != nil {
			return err
		}
		if rec.Status == models.ReceiptStatusVoid {
			businessErr = ErrReceiptAlreadyVoid
			return nil
		}

		p, err := tx.LockPaymentByID(rec.PaymentID)
		if err != nil {
			return err
		}

		feeIDs := make([]uint, 0, len(p.Items))
		for _, it := range p.Items {
			feeIDs = append(feeIDs, it.FeeID)
		}
		fees, err := tx.LockFeesByIDs(feeIDs)
		if err != nil {
			return err
		}
		feeMap := make(map[uint]*models.Fee, len(fees))
		for i := range fees {
			feeMap[fees[i].ID] = &fees[i]
		}

		for _, it := range p.Items {
			f, ok := feeMap[it.FeeID]
			if !ok {
				continue
			}
			f.PaidAmount = RoundTo2(f.PaidAmount - it.Amount)
			if f.PaidAmount < 0.009 {
				f.PaidAmount = 0
			}
			if f.PaidAmount >= f.Amount-0.009 {
				f.Status = models.FeeStatusPaid
			} else if f.PaidAmount > 0.009 {
				f.Status = models.FeeStatusPartial
				f.PaidAt = nil
			} else {
				f.Status = models.FeeStatusDue
				f.PaidAt = nil
			}
			if err := tx.SaveFee(f); err != nil {
				return err
			}
		}

		voidAt := now
		uidCopy := adminUserID
		rec.Status = models.ReceiptStatusVoid
		rec.VoidReason = reason
		rec.VoidedBy = &uidCopy
		rec.VoidedAt = &voidAt
		if err := tx.SaveReceipt(rec); err != nil {
			return err
		}

		_ = tx.CreatePaymentEvent(&models.PaymentEvent{
			PaymentID: p.ID,
			Event:     "receipt_voided",
			Detail:    fmt.Sprintf("Receipt %s voided by admin #%d: %s", rec.ReceiptNumber, adminUserID, sanitizePaymentDetail(reason, "")),
			At:        now,
		})
		voided = rec
		return nil
	})
	if err != nil {
		return nil, err
	}
	if businessErr != nil {
		return nil, businessErr
	}
	return voided, nil
}

func (s *PaymentService) GetPaymentStatus(ref, role string, userID uint) (*PaymentDetailsResponse, error) {
	now := s.nowFn().UTC()
	_, _ = s.repo.ExpireOverduePayments(now)

	p, err := s.repo.GetPaymentByRef(strings.TrimSpace(ref))
	if err != nil {
		return nil, err
	}
	if role != models.RoleAdmin {
		st, err := s.repo.GetStudentByUserID(userID)
		if err != nil || st.ID != p.StudentID {
			return nil, ErrFeeForbidden
		}
	}

	events, _ := s.repo.ListPaymentEvents(p.ID)
	res := &PaymentDetailsResponse{
		Payment: p,
		Events:  events,
	}
	if p.Status == models.PaymentStatusSuccess {
		if rec, _ := s.repo.GetReceiptByPaymentID(p.ID); rec != nil {
			res.Receipt = rec
			res.ReceiptNumber = rec.ReceiptNumber
		}
	}
	return res, nil
}

func (s *PaymentService) ListMyPayments(userID uint) ([]models.Payment, error) {
	now := s.nowFn().UTC()
	_, _ = s.repo.ExpireOverduePayments(now)
	st, err := s.repo.GetStudentByUserID(userID)
	if err != nil {
		return nil, err
	}
	return s.repo.ListPaymentsByStudent(st.ID, 50)
}

func (s *PaymentService) ListMyReceipts(userID uint) ([]models.Receipt, error) {
	st, err := s.repo.GetStudentByUserID(userID)
	if err != nil {
		return nil, err
	}
	return s.repo.ListReceiptsByStudent(st.ID)
}

func (s *PaymentService) ListAdminPayments(status, method, query string, page, limit int) ([]models.Payment, int64, error) {
	now := s.nowFn().UTC()
	_, _ = s.repo.ExpireOverduePayments(now)
	return s.repo.ListPaymentsAdmin(status, method, query, page, limit)
}

func (s *PaymentService) GetReceiptAuthorized(number, role string, userID uint) (*models.Receipt, error) {
	rec, err := s.repo.GetReceiptByNumber(strings.TrimSpace(number))
	if err != nil {
		return nil, err
	}
	if role != models.RoleAdmin {
		st, err := s.repo.GetStudentByUserID(userID)
		if err != nil || st.ID != rec.StudentID {
			return nil, ErrFeeForbidden
		}
	}
	return rec, nil
}

// VerifyReceiptPublic exposes non-identifying verification metadata only (status, receipt_number, amount, date, mode, initials).
func (s *PaymentService) VerifyReceiptPublic(number string) PublicReceiptVerifyResponse {
	cleanNum := strings.TrimSpace(number)
	if cleanNum == "" {
		return PublicReceiptVerifyResponse{Status: "not_found", ReceiptNumber: cleanNum}
	}
	rec, err := s.repo.GetReceiptByNumber(cleanNum)
	if err != nil || rec == nil {
		return PublicReceiptVerifyResponse{Status: "not_found", ReceiptNumber: cleanNum}
	}

	mode := models.PaymentModeSimulated
	if rec.Payment != nil && rec.Payment.Mode != "" {
		mode = rec.Payment.Mode
	} else if rec.Snapshot != "" {
		var snap ReceiptSnapshot
		if json.Unmarshal([]byte(rec.Snapshot), &snap) == nil && snap.Mode != "" {
			mode = snap.Mode
		}
	}

	initials := ""
	if rec.Student != nil && rec.Student.User != nil {
		initials = StudentInitials(rec.Student.User.Name)
	} else if rec.Snapshot != "" {
		var snap ReceiptSnapshot
		if json.Unmarshal([]byte(rec.Snapshot), &snap) == nil {
			initials = StudentInitials(snap.StudentName)
		}
	}

	return PublicReceiptVerifyResponse{
		Status:          rec.Status,
		ReceiptNumber:   rec.ReceiptNumber,
		Amount:          RoundTo2(rec.Amount),
		Date:            rec.IssuedAt.Format("2006-01-02"),
		Mode:            mode,
		StudentInitials: initials,
	}
}

func sanitizePaymentDetail(reason, maskedPhone string) string {
	clean := strings.TrimSpace(reason)
	if len(clean) > 250 {
		clean = clean[:250]
	}
	if maskedPhone != "" && clean == "" {
		return "Phone " + maskedPhone
	}
	return clean
}
