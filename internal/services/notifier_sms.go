package services

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"

	"github.com/user/vidya-pathsala/internal/models"
)

const smsHTTPTimeout = 10 * time.Second

// SMSProvider abstracts the underlying SMS gateway transport.
type SMSProvider interface {
	Name() string
	SendSMS(to, body string) error
}

// LogSMSProvider writes SMS notifications to the console log (default development provider).
type LogSMSProvider struct{}

// NewLogSMSProvider returns a console-logging SMSProvider.
func NewLogSMSProvider() *LogSMSProvider {
	return &LogSMSProvider{}
}

// Name returns "log".
func (p *LogSMSProvider) Name() string {
	return "log"
}

// SendSMS prints the SMS payload to the application log.
func (p *LogSMSProvider) SendSMS(to, body string) error {
	log.Printf("[SMS:log] To: %s | Message: %s\n", to, body)
	return nil
}

// HTTPSMSProvider sends SMS alerts via a generic JSON HTTP POST gateway.
// Easily adaptable to Bangladeshi SMS providers (e.g., SSL Wireless, BulkSMSBD, GreenWeb).
type HTTPSMSProvider struct {
	apiURL   string
	apiKey   string
	senderID string
	client   *http.Client
}

// NewHTTPSMSProvider constructs a generic HTTP POST SMS gateway client.
func NewHTTPSMSProvider(apiURL, apiKey, senderID string) *HTTPSMSProvider {
	return &HTTPSMSProvider{
		apiURL:   apiURL,
		apiKey:   apiKey,
		senderID: senderID,
		client: &http.Client{
			Timeout: smsHTTPTimeout,
		},
	}
}

// Name returns "http".
func (p *HTTPSMSProvider) Name() string {
	return "http"
}

// SendSMS posts the message payload as JSON to the configured SMS_API_URL.
func (p *HTTPSMSProvider) SendSMS(to, body string) error {
	if p.apiURL == "" {
		return errors.New("SMS_API_URL is not configured")
	}

	payload := map[string]string{
		"api_key":   p.apiKey,
		"sender_id": p.senderID,
		"to":        to,
		"message":   body,
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed to marshal SMS payload: %w", err)
	}

	req, err := http.NewRequest(http.MethodPost, p.apiURL, bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("failed to build SMS request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if p.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+p.apiKey)
	}

	resp, err := p.client.Do(req)
	if err != nil {
		return fmt.Errorf("sms gateway request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("sms gateway returned HTTP %d: %s", resp.StatusCode, string(respBody))
	}

	return nil
}

// SMSNotifier adapts an SMSProvider to the common Notifier interface.
type SMSNotifier struct {
	provider SMSProvider
}

// NewSMSNotifier wraps the given SMSProvider as a Notifier.
func NewSMSNotifier(provider SMSProvider) *SMSNotifier {
	if provider == nil {
		provider = NewLogSMSProvider()
	}
	return &SMSNotifier{provider: provider}
}

// Channel returns "sms".
func (n *SMSNotifier) Channel() string {
	return models.AlertChannelSMS
}

// Send dispatches the SMS body to the target phone number (subject is ignored for SMS).
func (n *SMSNotifier) Send(to, subject, body string) error {
	return n.provider.SendSMS(to, body)
}
