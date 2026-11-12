package services

import (
	"log"

	"github.com/user/vidya-pathsala/internal/models"
)

// Notifier defines the common dispatch interface for parent alert channels.
type Notifier interface {
	Channel() string
	Send(to, subject, body string) error
}

// NotifierFactory returns active Notifiers for Email and SMS based on environment configuration.
// If APP_ENV != "production" OR DryRun is true, LogNotifiers are used for both channels to avoid
// accidental real message dispatches during development or testing.
func BuildNotifiers(cfg AlertConfig) (emailNotif Notifier, smsNotif Notifier) {
	if cfg.EffectiveDryRun {
		log.Println("[Alerts] Running in DRY-RUN/DEV mode: using LogNotifier for Email and SMS.")
		return NewLogNotifier(models.AlertChannelEmail), NewLogNotifier(models.AlertChannelSMS)
	}

	// Real production notifiers
	emailNotif = NewSMTPNotifier(cfg)

	var smsProvider SMSProvider
	if cfg.SMSProvider == "http" && cfg.SMSAPIURL != "" {
		smsProvider = NewHTTPSMSProvider(cfg.SMSAPIURL, cfg.SMSAPIKey, cfg.SMSSenderID)
	} else {
		smsProvider = NewLogSMSProvider()
	}
	smsNotif = NewSMSNotifier(smsProvider)

	return emailNotif, smsNotif
}
