package services

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"log"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultPaymentMode           = "simulated"
	DefaultPaymentSimOTP         = "123456"
	DefaultPaymentSessionMinutes = 15
	DefaultAllowPartialPayment   = false
	DefaultLateFinePerDay        = 0.0
	DefaultPaymentRatePerMin     = 5
)

// FeePaymentConfig holds runtime configuration for fee billing, simulated payments, and receipts.
type FeePaymentConfig struct {
	PaymentMode           string  `json:"payment_mode"`
	SimOTP                string  `json:"-"`
	SessionDuration       time.Duration
	SessionMinutes        int     `json:"payment_session_minutes"`
	AllowPartialPayment   bool    `json:"allow_partial_payment"`
	WebhookSecret         string  `json:"-"`
	LateFinePerDay        float64 `json:"late_fine_per_day"`
	PublicBaseURL         string  `json:"public_base_url"`
	SchoolName            string  `json:"school_name"`
	SchoolAddress         string  `json:"school_address"`
	SchoolPhone           string  `json:"school_phone"`
	SchoolLogoPath        string  `json:"school_logo_path"`
	PrincipalName         string  `json:"principal_name"`
	TimeZone              string  `json:"time_zone"`
	MaxInitiationsPerMin  int     `json:"max_initiations_per_min"`
}

// LoadFeeConfig loads Fee Receipts & Online Payment settings from environment variables with safe defaults.
func LoadFeeConfig() FeePaymentConfig {
	tCfg := LoadTranscriptConfig()

	mode := strings.ToLower(strings.TrimSpace(os.Getenv("PAYMENT_MODE")))
	if mode == "" {
		mode = DefaultPaymentMode
	}

	simOTP := strings.TrimSpace(os.Getenv("PAYMENT_SIM_OTP"))
	if simOTP == "" {
		simOTP = DefaultPaymentSimOTP
	}

	sessionMins := DefaultPaymentSessionMinutes
	if raw := strings.TrimSpace(os.Getenv("PAYMENT_SESSION_MINUTES")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n >= 1 && n <= 120 {
			sessionMins = n
		}
	}

	allowPartial := DefaultAllowPartialPayment
	if raw := strings.TrimSpace(os.Getenv("ALLOW_PARTIAL_PAYMENT")); raw != "" {
		if b, err := strconv.ParseBool(raw); err == nil {
			allowPartial = b
		}
	}

	lateFine := DefaultLateFinePerDay
	if raw := strings.TrimSpace(os.Getenv("LATE_FINE_PER_DAY")); raw != "" {
		if f, err := strconv.ParseFloat(raw, 64); err == nil && f >= 0 {
			lateFine = f
		}
	}

	webhookSecret := strings.TrimSpace(os.Getenv("PAYMENT_WEBHOOK_SECRET"))
	if webhookSecret == "" {
		baseSecret := strings.TrimSpace(os.Getenv("JWT_SECRET"))
		if baseSecret == "" {
			baseSecret = "bidya_pathsala_dev_payment_fallback_secret"
			log.Println("[Payments] WARNING: PAYMENT_WEBHOOK_SECRET and JWT_SECRET are empty; using development fallback secret")
		} else {
			log.Println("[Payments] WARNING: PAYMENT_WEBHOOK_SECRET is not set; deriving key from JWT_SECRET")
		}
		h := hmac.New(sha256.New, []byte(baseSecret))
		h.Write([]byte("payment-webhook"))
		webhookSecret = hex.EncodeToString(h.Sum(nil))
	}

	tz := strings.TrimSpace(os.Getenv("GATE_TZ"))
	if tz == "" {
		tz = "Asia/Dhaka"
	}

	return FeePaymentConfig{
		PaymentMode:          mode,
		SimOTP:               simOTP,
		SessionDuration:      time.Duration(sessionMins) * time.Minute,
		SessionMinutes:       sessionMins,
		AllowPartialPayment:  allowPartial,
		WebhookSecret:        webhookSecret,
		LateFinePerDay:       lateFine,
		PublicBaseURL:        tCfg.PublicBaseURL,
		SchoolName:           tCfg.SchoolName,
		SchoolAddress:        tCfg.SchoolAddress,
		SchoolPhone:          tCfg.SchoolPhone,
		SchoolLogoPath:       tCfg.SchoolLogoPath,
		PrincipalName:        tCfg.PrincipalName,
		TimeZone:             tz,
		MaxInitiationsPerMin: DefaultPaymentRatePerMin,
	}
}
