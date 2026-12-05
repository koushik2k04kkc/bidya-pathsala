package services

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/user/vidya-pathsala/internal/models"
)

const SimGatewayDisclaimer = "SIMULATION: no real money moves, never enter a real PIN or OTP"

var (
	ErrSimSessionNotFound    = errors.New("simulated checkout session not found")
	ErrSimInvalidOTP         = errors.New("invalid demo OTP")
	ErrSimWrongOTPLockout    = errors.New("maximum OTP attempts exceeded (3/3); payment failed")
	ErrSimSessionNotOpen     = errors.New("payment session is no longer open for checkout")
	ErrSimWalletNotSubmitted = errors.New("please submit a demo wallet number before verifying OTP")
)

type simCheckoutSession struct {
	PaymentRef  string
	Step        string // wallet | otp | done
	Behavior    string // normal | insufficient | cancel | pending_expire
	OTPAttempts int
	MaskedPhone string
}

// SimSessionInfo returns safe public metadata for rendering /pay/sim/:ref without exposing PII or OTPs.
type SimSessionInfo struct {
	PaymentRef       string     `json:"payment_ref"`
	Amount           float64    `json:"amount"`
	MethodLabel      string     `json:"method_label"`
	Status           string     `json:"status"`
	Step             string     `json:"step"`
	PayerPhoneMasked string     `json:"payer_phone_masked,omitempty"`
	OTPAttempts      int        `json:"otp_attempts"`
	ExpiresAt        *time.Time `json:"expires_at,omitempty"`
	FailureReason    string     `json:"failure_reason,omitempty"`
	RedirectURL      string     `json:"redirect_url"`
	Disclaimer       string     `json:"disclaimer"`
}

// SimStepResult represents outcomes from /wallet, /otp, and /cancel steps.
type SimStepResult struct {
	Status           string `json:"status"`
	Step             string `json:"step"`
	PayerPhoneMasked string `json:"payer_phone_masked,omitempty"`
	ReceiptNumber    string `json:"receipt_number,omitempty"`
	Message          string `json:"message"`
	RedirectURL      string `json:"redirect_url,omitempty"`
	RemainingTries   int    `json:"remaining_tries,omitempty"`
}

// SimulatedGateway implements PaymentGateway strictly as an isolated demo checkout engine.
type SimulatedGateway struct {
	cfg     FeePaymentConfig
	repo    FeePaymentRepository
	paySvc  *PaymentService
	mu      sync.Mutex
	sessions map[string]*simCheckoutSession
	nowFn   func() time.Time
}

func NewSimulatedGateway(cfg FeePaymentConfig, repo FeePaymentRepository) *SimulatedGateway {
	return &SimulatedGateway{
		cfg:      cfg,
		repo:     repo,
		sessions: make(map[string]*simCheckoutSession),
		nowFn:    time.Now,
	}
}

// AttachPaymentService binds callback settlement onto the same PaymentService instance.
func (g *SimulatedGateway) AttachPaymentService(ps *PaymentService) {
	g.paySvc = ps
}

func (g *SimulatedGateway) Name() string {
	return models.PaymentModeSimulated
}

func (g *SimulatedGateway) Initiate(_ context.Context, req GatewayInitiateRequest) (*GatewayInitiateResponse, error) {
	g.mu.Lock()
	defer g.mu.Unlock()

	code, err := generateRandomCode(8)
	if err != nil {
		return nil, err
	}
	g.sessions[req.PaymentRef] = &simCheckoutSession{
		PaymentRef: req.PaymentRef,
		Step:       "wallet",
		Behavior:   "normal",
	}
	return &GatewayInitiateResponse{
		CheckoutURL:   fmt.Sprintf("/pay/sim/%s", req.PaymentRef),
		ProviderTxnID: "SIMINIT-" + code,
	}, nil
}

func (g *SimulatedGateway) Verify(_ context.Context, ref string, _ map[string]string) (*GatewayVerifyResponse, error) {
	p, err := g.repo.GetPaymentByRef(ref)
	if err != nil {
		return nil, err
	}
	return &GatewayVerifyResponse{
		Status:        p.Status,
		ProviderTxnID: p.ProviderTxnID,
		MaskedPhone:   p.PayerPhoneMasked,
		FailureReason: p.FailureReason,
	}, nil
}

func methodDemoLabel(method string) string {
	switch strings.ToLower(strings.TrimSpace(method)) {
	case models.PaymentMethodBkash:
		return "bKash (demo)"
	case models.PaymentMethodNagad:
		return "Nagad (demo)"
	case models.PaymentMethodCard:
		return "Card (demo)"
	default:
		return "Online Method (demo)"
	}
}

func (g *SimulatedGateway) ensureSessionLocked(p *models.Payment) *simCheckoutSession {
	sess, ok := g.sessions[p.PaymentRef]
	if !ok {
		step := "wallet"
		if p.PayerPhoneMasked != "" {
			step = "otp"
		}
		if p.Status == models.PaymentStatusSuccess || p.Status == models.PaymentStatusFailed ||
			p.Status == models.PaymentStatusCancelled || p.Status == models.PaymentStatusExpired {
			step = "done"
		}
		sess = &simCheckoutSession{
			PaymentRef:  p.PaymentRef,
			Step:        step,
			Behavior:    detectMagicBehaviorFromSuffix(p.PayerPhoneMasked),
			MaskedPhone: p.PayerPhoneMasked,
		}
		g.sessions[p.PaymentRef] = sess
	}
	return sess
}

func detectMagicBehaviorFromSuffix(phoneOrMasked string) string {
	switch {
	case strings.HasSuffix(phoneOrMasked, "0000"):
		return "insufficient"
	case strings.HasSuffix(phoneOrMasked, "1111"):
		return "cancel"
	case strings.HasSuffix(phoneOrMasked, "9999"):
		return "pending_expire"
	default:
		return "normal"
	}
}

func detectMagicSuffixBehavior(normalizedPhone string) string {
	switch {
	case strings.HasSuffix(normalizedPhone, "0000"):
		return "insufficient"
	case strings.HasSuffix(normalizedPhone, "1111"):
		return "cancel"
	case strings.HasSuffix(normalizedPhone, "9999"):
		return "pending_expire"
	default:
		return "normal"
	}
}

func (g *SimulatedGateway) GetSessionInfo(ref string) (*SimSessionInfo, error) {
	now := g.nowFn().UTC()
	_, _ = g.repo.ExpireOverduePayments(now)

	p, err := g.repo.GetPaymentByRef(strings.TrimSpace(ref))
	if err != nil {
		return nil, err
	}

	g.mu.Lock()
	defer g.mu.Unlock()
	sess := g.ensureSessionLocked(p)
	step := sess.Step
	if p.Status == models.PaymentStatusSuccess || p.Status == models.PaymentStatusFailed ||
		p.Status == models.PaymentStatusCancelled || p.Status == models.PaymentStatusExpired {
		step = "done"
	}

	return &SimSessionInfo{
		PaymentRef:       p.PaymentRef,
		Amount:           p.Amount,
		MethodLabel:      methodDemoLabel(p.Method),
		Status:           p.Status,
		Step:             step,
		PayerPhoneMasked: p.PayerPhoneMasked,
		OTPAttempts:      sess.OTPAttempts,
		ExpiresAt:        p.ExpiresAt,
		FailureReason:    p.FailureReason,
		RedirectURL:      fmt.Sprintf("/fees?payment=%s", p.PaymentRef),
		Disclaimer:       SimGatewayDisclaimer,
	}, nil
}

// SubmitWallet validates BD mobile number (01XXXXXXXXX / +8801XXXXXXXXX), masks to last 3 digits,
// discards the full number immediately, and advances session to OTP step.
func (g *SimulatedGateway) SubmitWallet(ref, rawPhone string) (*SimStepResult, error) {
	now := g.nowFn().UTC()
	_, _ = g.repo.ExpireOverduePayments(now)

	p, err := g.repo.GetPaymentByRef(strings.TrimSpace(ref))
	if err != nil {
		return nil, err
	}
	if p.Status == models.PaymentStatusExpired {
		return nil, ErrPaymentExpired
	}
	if p.Status != models.PaymentStatusInitiated && p.Status != models.PaymentStatusPending {
		return nil, ErrSimSessionNotOpen
	}

	norm, err := NormalizeBDPhone(rawPhone)
	if err != nil {
		return nil, err
	}
	behavior := detectMagicSuffixBehavior(norm)
	masked := MaskBDPhone(norm)
	// Never retain raw or full normalized phone past this line

	if g.paySvc != nil {
		if _, err := g.paySvc.TransitionPaymentStatus(p.PaymentRef, models.PaymentStatusPending, "Demo wallet submitted", masked); err != nil {
			return nil, err
		}
	}

	g.mu.Lock()
	sess := g.ensureSessionLocked(p)
	sess.MaskedPhone = masked
	sess.Behavior = behavior
	sess.Step = "otp"
	g.mu.Unlock()

	return &SimStepResult{
		Status:           models.PaymentStatusPending,
		Step:             "otp",
		PayerPhoneMasked: masked,
		Message:          fmt.Sprintf("Wallet %s verified in demo mode. Enter demo OTP to continue.", masked),
	}, nil
}

// SubmitOTP verifies the demo OTP in constant time without ever storing or logging the OTP.
// Wrong OTP 3 times -> signed failed callback. Magic endings 0000/1111/9999 branch accordingly.
func (g *SimulatedGateway) SubmitOTP(ref, otp string) (*SimStepResult, error) {
	now := g.nowFn().UTC()
	_, _ = g.repo.ExpireOverduePayments(now)

	p, err := g.repo.GetPaymentByRef(strings.TrimSpace(ref))
	if err != nil {
		return nil, err
	}
	if p.Status == models.PaymentStatusExpired {
		return nil, ErrPaymentExpired
	}
	if p.Status == models.PaymentStatusSuccess {
		return &SimStepResult{
			Status:      models.PaymentStatusSuccess,
			Step:        "done",
			Message:     "Payment already completed",
			RedirectURL: fmt.Sprintf("/fees?payment=%s", p.PaymentRef),
		}, nil
	}
	if p.Status != models.PaymentStatusInitiated && p.Status != models.PaymentStatusPending {
		return nil, ErrSimSessionNotOpen
	}

	g.mu.Lock()
	sess := g.ensureSessionLocked(p)
	if sess.Step == "wallet" && sess.MaskedPhone == "" {
		g.mu.Unlock()
		return nil, ErrSimWalletNotSubmitted
	}

	cleanOTP := strings.TrimSpace(otp)
	otpMatch := len(cleanOTP) == len(g.cfg.SimOTP) &&
		subtle.ConstantTimeCompare([]byte(cleanOTP), []byte(g.cfg.SimOTP)) == 1
	if !otpMatch {
		sess.OTPAttempts++
		attempts := sess.OTPAttempts
		masked := sess.MaskedPhone
		if attempts >= 3 {
			sess.Step = "done"
			g.mu.Unlock()
			if err := g.dispatchSignedCallback(p.PaymentRef, models.PaymentStatusFailed, "", "maximum OTP attempts exceeded (3/3)", masked); err != nil {
				return nil, err
			}
			return &SimStepResult{
				Status:         models.PaymentStatusFailed,
				Step:           "done",
				Message:        ErrSimWrongOTPLockout.Error(),
				RedirectURL:    fmt.Sprintf("/fees?payment=%s", p.PaymentRef),
				RemainingTries: 0,
			}, nil
		}
		g.mu.Unlock()
		return &SimStepResult{
			Status:         models.PaymentStatusPending,
			Step:           "otp",
			Message:        fmt.Sprintf("Invalid demo OTP (%d attempt(s) remaining)", 3-attempts),
			RemainingTries: 3 - attempts,
		}, ErrSimInvalidOTP
	}

	behavior := sess.Behavior
	masked := sess.MaskedPhone
	if behavior != "pending_expire" {
		sess.Step = "done"
	}
	g.mu.Unlock()

	redirect := fmt.Sprintf("/fees?payment=%s", p.PaymentRef)
	switch behavior {
	case "insufficient":
		if err := g.dispatchSignedCallback(p.PaymentRef, models.PaymentStatusFailed, "", "insufficient demo wallet balance", masked); err != nil {
			return nil, err
		}
		return &SimStepResult{
			Status:      models.PaymentStatusFailed,
			Step:        "done",
			Message:     "Demo transaction declined: insufficient balance (wallet ending 0000).",
			RedirectURL: redirect,
		}, nil

	case "cancel":
		if err := g.dispatchSignedCallback(p.PaymentRef, models.PaymentStatusCancelled, "", "user cancelled demo transaction", masked); err != nil {
			return nil, err
		}
		return &SimStepResult{
			Status:      models.PaymentStatusCancelled,
			Step:        "done",
			Message:     "Demo transaction cancelled by user (wallet ending 1111).",
			RedirectURL: redirect,
		}, nil

	case "pending_expire":
		return &SimStepResult{
			Status:      models.PaymentStatusPending,
			Step:        "otp",
			Message:     "Transaction remains pending confirmation (wallet ending 9999) and will expire when session ends.",
			RedirectURL: redirect,
		}, nil

	default:
		txnSuffix, _ := generateRandomCode(10)
		providerTxn := "SIMTXN-" + txnSuffix
		payload, signErr := SignGatewayCallback(SignedCallbackPayload{
			PaymentRef:    p.PaymentRef,
			Status:        models.PaymentStatusSuccess,
			ProviderTxnID: providerTxn,
			MaskedPhone:   masked,
		}, g.cfg.WebhookSecret, now)
		if signErr != nil {
			return nil, signErr
		}
		rec, cbErr := g.paySvc.ProcessGatewayCallback(payload)
		if cbErr != nil {
			return nil, cbErr
		}
		recNum := ""
		if rec != nil {
			recNum = rec.ReceiptNumber
		}
		return &SimStepResult{
			Status:           models.PaymentStatusSuccess,
			Step:             "done",
			PayerPhoneMasked: masked,
			ReceiptNumber:    recNum,
			Message:          "Simulated payment completed successfully.",
			RedirectURL:      redirect,
		}, nil
	}
}

func (g *SimulatedGateway) CancelSession(ref string) (*SimStepResult, error) {
	now := g.nowFn().UTC()
	_, _ = g.repo.ExpireOverduePayments(now)

	p, err := g.repo.GetPaymentByRef(strings.TrimSpace(ref))
	if err != nil {
		return nil, err
	}
	if p.Status == models.PaymentStatusSuccess {
		return nil, ErrPaymentAlreadyTerminal
	}
	if p.Status == models.PaymentStatusCancelled || p.Status == models.PaymentStatusExpired || p.Status == models.PaymentStatusFailed {
		return &SimStepResult{
			Status:      p.Status,
			Step:        "done",
			Message:     "Session already closed",
			RedirectURL: fmt.Sprintf("/fees?payment=%s", p.PaymentRef),
		}, nil
	}

	g.mu.Lock()
	sess := g.ensureSessionLocked(p)
	sess.Step = "done"
	masked := sess.MaskedPhone
	g.mu.Unlock()

	if err := g.dispatchSignedCallback(p.PaymentRef, models.PaymentStatusCancelled, "", "cancelled by user on demo payment page", masked); err != nil {
		return nil, err
	}
	return &SimStepResult{
		Status:      models.PaymentStatusCancelled,
		Step:        "done",
		Message:     "Demo payment cancelled.",
		RedirectURL: fmt.Sprintf("/fees?payment=%s", p.PaymentRef),
	}, nil
}

func (g *SimulatedGateway) dispatchSignedCallback(ref, status, txnID, reason, masked string) error {
	if g.paySvc == nil {
		return errors.New("payment service not attached to simulated gateway")
	}
	payload, err := SignGatewayCallback(SignedCallbackPayload{
		PaymentRef:    ref,
		Status:        status,
		ProviderTxnID: txnID,
		FailureReason: reason,
		MaskedPhone:   masked,
	}, g.cfg.WebhookSecret, g.nowFn().UTC())
	if err != nil {
		return err
	}
	_, cbErr := g.paySvc.ProcessGatewayCallback(payload)
	return cbErr
}
