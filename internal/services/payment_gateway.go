package services

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	ErrGatewayUnsupportedMode   = errors.New("unsupported payment mode")
	ErrCallbackInvalidSignature = errors.New("invalid callback signature")
	ErrCallbackExpiredTimestamp = errors.New("callback timestamp outside allowed window")
	ErrCallbackReplayDetected   = errors.New("replayed callback nonce rejected")
)

const callbackWindowSeconds = 120

// GatewayInitiateRequest carries only server-validated fields needed to create a checkout session.
type GatewayInitiateRequest struct {
	PaymentRef  string
	Amount      float64
	Method      string
	ExpiresAt   time.Time
	Description string
}

// GatewayInitiateResponse holds checkout redirect location and provider session reference.
type GatewayInitiateResponse struct {
	CheckoutURL   string
	ProviderTxnID string
}

// GatewayVerifyResponse represents normalized gateway verification outcome.
type GatewayVerifyResponse struct {
	Status        string
	ProviderTxnID string
	MaskedPhone   string
	FailureReason string
}

// PaymentGateway abstracts external or simulated payment provider integration.
type PaymentGateway interface {
	Name() string
	Initiate(ctx context.Context, req GatewayInitiateRequest) (*GatewayInitiateResponse, error)
	Verify(ctx context.Context, ref string, params map[string]string) (*GatewayVerifyResponse, error)
}

// SignedCallbackPayload carries internal or webhook completion data signed via HMAC-SHA256.
type SignedCallbackPayload struct {
	PaymentRef    string `json:"payment_ref"`
	Status        string `json:"status"`
	ProviderTxnID string `json:"provider_txn_id"`
	FailureReason string `json:"failure_reason"`
	MaskedPhone   string `json:"masked_phone"`
	Timestamp     int64  `json:"timestamp"`
	Nonce         string `json:"nonce"`
	Signature     string `json:"signature"`
}

func canonicalCallbackMessage(p SignedCallbackPayload) string {
	return fmt.Sprintf("%s|%s|%s|%s|%d|%s",
		strings.TrimSpace(p.PaymentRef),
		strings.TrimSpace(p.Status),
		strings.TrimSpace(p.ProviderTxnID),
		strings.TrimSpace(p.MaskedPhone),
		p.Timestamp,
		strings.TrimSpace(p.Nonce),
	)
}

// SignGatewayCallback attaches a cryptographic Timestamp, Nonce, and HMAC-SHA256 Signature.
func SignGatewayCallback(p SignedCallbackPayload, secret string, now time.Time) (SignedCallbackPayload, error) {
	if secret == "" {
		return p, errors.New("webhook secret is required")
	}
	if p.Timestamp == 0 {
		p.Timestamp = now.Unix()
	}
	if p.Nonce == "" {
		var rnd [8]byte
		if _, err := rand.Read(rnd[:]); err != nil {
			return p, err
		}
		p.Nonce = hex.EncodeToString(rnd[:])
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(canonicalCallbackMessage(p)))
	p.Signature = hex.EncodeToString(mac.Sum(nil))
	return p, nil
}

// ReplayProtector prevents duplicate processing of callback nonces within the replay window.
type ReplayProtector struct {
	mu   sync.Mutex
	used map[string]time.Time
}

// NewReplayProtector creates a replay detector for signed payment callbacks.
func NewReplayProtector() *ReplayProtector {
	return &ReplayProtector{
		used: make(map[string]time.Time),
	}
}

// CheckAndMark returns an error if key has already been seen, or records it safely.
func (rp *ReplayProtector) CheckAndMark(key string, now time.Time, ttl time.Duration) error {
	rp.mu.Lock()
	defer rp.mu.Unlock()

	for k, exp := range rp.used {
		if now.After(exp) {
			delete(rp.used, k)
		}
	}
	if _, exists := rp.used[key]; exists {
		return ErrCallbackReplayDetected
	}
	rp.used[key] = now.Add(ttl)
	return nil
}

// VerifyGatewayCallback validates signature in constant time, timestamp freshness, and replay resistance.
func VerifyGatewayCallback(p SignedCallbackPayload, secret string, now time.Time, rp *ReplayProtector) error {
	if secret == "" || p.Signature == "" || p.Nonce == "" || p.PaymentRef == "" {
		return ErrCallbackInvalidSignature
	}

	diff := now.Unix() - p.Timestamp
	if diff < 0 {
		diff = -diff
	}
	if diff > callbackWindowSeconds {
		return ErrCallbackExpiredTimestamp
	}

	sigBytes, err := hex.DecodeString(strings.TrimSpace(p.Signature))
	if err != nil {
		return ErrCallbackInvalidSignature
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(canonicalCallbackMessage(p)))
	expected := mac.Sum(nil)
	if !hmac.Equal(sigBytes, expected) {
		return ErrCallbackInvalidSignature
	}

	if rp != nil {
		replayKey := p.PaymentRef + ":" + p.Nonce + ":" + strconv.FormatInt(p.Timestamp, 10)
		if err := rp.CheckAndMark(replayKey, now, time.Duration(callbackWindowSeconds*2)*time.Second); err != nil {
			return err
		}
	}
	return nil
}
