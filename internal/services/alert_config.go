package services

import (
	"errors"
	"net/mail"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultAttendanceThresholdPercent = 75.0
	DefaultAttendanceWindowDays       = 30
	DefaultMinSchoolDaysForAlert      = 5
	DefaultFeeOverdueGraceDays        = 0
	DefaultAlertMaxAttempts           = 3
	DefaultAlertCron                  = "0 9 * * *"
	DefaultAlertTimezone              = "Asia/Dhaka"
	DefaultAlertsEnabled              = true
	DefaultAlertLang                  = "en"
	DefaultSchoolName                 = "Bidya Pathsala"
)

var bdPhoneLocalRegex = regexp.MustCompile(`^01\d{9}$`)

// AlertConfig holds all runtime-configurable tunables for the Parent Alert Engine.
type AlertConfig struct {
	AppEnv                     string  `json:"app_env"`
	DryRun                     bool    `json:"dry_run"`
	EffectiveDryRun            bool    `json:"effective_dry_run"`
	AlertsEnabled              bool    `json:"alerts_enabled"`
	AttendanceThresholdPercent float64 `json:"attendance_threshold_percent"`
	AttendanceWindowDays       int     `json:"attendance_window_days"`
	MinSchoolDaysForAlert      int     `json:"min_school_days_for_alert"`
	FeeOverdueGraceDays        int     `json:"fee_overdue_grace_days"`
	AlertMaxAttempts           int     `json:"alert_max_attempts"`
	AlertCron                  string  `json:"alert_cron"`
	Timezone                   string  `json:"timezone"`
	AlertLang                  string  `json:"alert_lang"`
	SchoolName                 string  `json:"school_name"`

	// SMTP settings (never exposed via API)
	SMTPHost     string `json:"-"`
	SMTPPort     string `json:"-"`
	SMTPUser     string `json:"-"`
	SMTPPassword string `json:"-"`
	SMTPFrom     string `json:"-"`

	// SMS settings (secrets never exposed via API)
	SMSProvider string `json:"sms_provider"`
	SMSAPIURL   string `json:"-"`
	SMSAPIKey   string `json:"-"`
	SMSSenderID string `json:"-"`
}

// LoadAlertConfig reads alert settings from environment variables with safe defaults.
func LoadAlertConfig() AlertConfig {
	appEnv := getEnvOrDefault("APP_ENV", "development")
	dryRun := getEnvBool("ALERTS_DRY_RUN", false)

	smsProvider := strings.ToLower(strings.TrimSpace(getEnvOrDefault("SMS_PROVIDER", "log")))
	if smsProvider != "http" {
		smsProvider = "log"
	}

	lang := strings.ToLower(strings.TrimSpace(getEnvOrDefault("ALERT_LANG", DefaultAlertLang)))
	if lang != "bn" {
		lang = "en"
	}

	cfg := AlertConfig{
		AppEnv:                     appEnv,
		DryRun:                     dryRun,
		EffectiveDryRun:            appEnv != "production" || dryRun,
		AlertsEnabled:              getEnvBool("ALERTS_ENABLED", DefaultAlertsEnabled),
		AttendanceThresholdPercent: getEnvFloat("ATTENDANCE_THRESHOLD_PERCENT", DefaultAttendanceThresholdPercent),
		AttendanceWindowDays:       getEnvInt("ATTENDANCE_WINDOW_DAYS", DefaultAttendanceWindowDays),
		MinSchoolDaysForAlert:      getEnvInt("MIN_SCHOOL_DAYS_FOR_ALERT", DefaultMinSchoolDaysForAlert),
		FeeOverdueGraceDays:        getEnvInt("FEE_OVERDUE_GRACE_DAYS", DefaultFeeOverdueGraceDays),
		AlertMaxAttempts:           getEnvInt("ALERT_MAX_ATTEMPTS", DefaultAlertMaxAttempts),
		AlertCron:                  getEnvOrDefault("ALERT_CRON", DefaultAlertCron),
		Timezone:                   DefaultAlertTimezone,
		AlertLang:                  lang,
		SchoolName:                 getEnvOrDefault("SCHOOL_NAME", DefaultSchoolName),

		SMTPHost:     strings.TrimSpace(os.Getenv("SMTP_HOST")),
		SMTPPort:     getEnvOrDefault("SMTP_PORT", "587"),
		SMTPUser:     strings.TrimSpace(os.Getenv("SMTP_USER")),
		SMTPPassword: os.Getenv("SMTP_PASSWORD"),
		SMTPFrom:     strings.TrimSpace(os.Getenv("SMTP_FROM")),

		SMSProvider: smsProvider,
		SMSAPIURL:   strings.TrimSpace(os.Getenv("SMS_API_URL")),
		SMSAPIKey:   strings.TrimSpace(os.Getenv("SMS_API_KEY")),
		SMSSenderID: strings.TrimSpace(os.Getenv("SMS_SENDER_ID")),
	}
	if cfg.SMTPFrom == "" {
		cfg.SMTPFrom = cfg.SMTPUser
	}
	if cfg.AlertMaxAttempts < 1 {
		cfg.AlertMaxAttempts = DefaultAlertMaxAttempts
	}
	if cfg.AttendanceWindowDays < 1 {
		cfg.AttendanceWindowDays = DefaultAttendanceWindowDays
	}
	if cfg.MinSchoolDaysForAlert < 1 {
		cfg.MinSchoolDaysForAlert = DefaultMinSchoolDaysForAlert
	}
	return cfg
}

// DhakaLocation returns the Asia/Dhaka *time.Location, falling back to UTC+6 if tzdata is unavailable.
func DhakaLocation() *time.Location {
	loc, err := time.LoadLocation(DefaultAlertTimezone)
	if err != nil {
		return time.FixedZone(DefaultAlertTimezone, 6*3600)
	}
	return loc
}

// ValidateEmail checks that an email address is non-empty and syntactically valid with a domain.
func ValidateEmail(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", errors.New("missing guardian email")
	}
	addr, err := mail.ParseAddress(trimmed)
	if err != nil || addr.Address != trimmed {
		return "", errors.New("invalid email format")
	}
	parts := strings.Split(addr.Address, "@")
	if len(parts) != 2 || parts[0] == "" || !strings.Contains(parts[1], ".") || strings.HasPrefix(parts[1], ".") || strings.HasSuffix(parts[1], ".") {
		return "", errors.New("invalid email domain")
	}
	return strings.ToLower(addr.Address), nil
}

// NormalizeAndValidateBDPhone validates Bangladeshi mobile numbers (01XXXXXXXXX or +8801XXXXXXXXX)
// and normalises valid numbers to +8801XXXXXXXXX.
func NormalizeAndValidateBDPhone(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", errors.New("missing guardian phone")
	}

	// Strip common formatting characters: spaces, hyphens, parentheses
	replacer := strings.NewReplacer(" ", "", "-", "", "(", "", ")", "")
	cleaned := replacer.Replace(trimmed)

	if strings.HasPrefix(cleaned, "+88") {
		cleaned = strings.TrimPrefix(cleaned, "+88")
	} else if strings.HasPrefix(cleaned, "88") && len(cleaned) == 13 {
		cleaned = strings.TrimPrefix(cleaned, "88")
	}

	if !bdPhoneLocalRegex.MatchString(cleaned) {
		return "", errors.New("invalid Bangladesh phone number (expected 01XXXXXXXXX or +8801XXXXXXXXX)")
	}

	return "+88" + cleaned, nil
}

func getEnvOrDefault(key, def string) string {
	val := strings.TrimSpace(os.Getenv(key))
	if val == "" {
		return def
	}
	return val
}

func getEnvBool(key string, def bool) bool {
	val := strings.TrimSpace(strings.ToLower(os.Getenv(key)))
	if val == "" {
		return def
	}
	parsed, err := strconv.ParseBool(val)
	if err != nil {
		return def
	}
	return parsed
}

func getEnvInt(key string, def int) int {
	val := strings.TrimSpace(os.Getenv(key))
	if val == "" {
		return def
	}
	parsed, err := strconv.Atoi(val)
	if err != nil {
		return def
	}
	return parsed
}

func getEnvFloat(key string, def float64) float64 {
	val := strings.TrimSpace(os.Getenv(key))
	if val == "" {
		return def
	}
	parsed, err := strconv.ParseFloat(val, 64)
	if err != nil {
		return def
	}
	return parsed
}
