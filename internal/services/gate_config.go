package services

import (
	"errors"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultGateTZ              = "Asia/Dhaka"
	DefaultGateLateAfter       = "08:30"
	DefaultScanCooldownSeconds = 5
	DefaultGateHoursEnforced   = false
	DefaultGateOpenFrom        = "05:00"
	DefaultGateOpenUntil       = "16:00"
	DefaultQRPrefix            = "VPQR1:"
	DefaultGateSchoolName      = "Bidya Pathsala"
	DefaultGateSchoolAddress   = "Sylhet, Bangladesh"
	DefaultGateSchoolLogoPath  = "web/static/img/logo.png"
)

// GateConfig holds runtime configurations for Smart Gate Check-In.
type GateConfig struct {
	AppEnv              string         `json:"app_env"`
	QRSecret            string         `json:"-"`
	GateTZ              string         `json:"gate_tz"`
	Location            *time.Location `json:"-"`
	GateLateAfter       string         `json:"gate_late_after"`
	LateHour            int            `json:"late_hour"`
	LateMinute          int            `json:"late_minute"`
	ScanCooldownSeconds int            `json:"scan_cooldown_seconds"`
	GateHoursEnforced   bool           `json:"gate_hours_enforced"`
	GateOpenFrom        string         `json:"gate_open_from"`
	OpenHour            int            `json:"open_hour"`
	OpenMinute          int            `json:"open_minute"`
	GateOpenUntil       string         `json:"gate_open_until"`
	CloseHour           int            `json:"close_hour"`
	CloseMinute         int            `json:"close_minute"`
	QRPrefix            string         `json:"qr_prefix"`
	SchoolName          string         `json:"school_name"`
	SchoolAddress       string         `json:"school_address"`
	SchoolLogoPath      string         `json:"school_logo_path"`
}

// LoadGateConfig loads gate check-in configuration from environment variables.
func LoadGateConfig() (GateConfig, error) {
	appEnv := os.Getenv("APP_ENV")
	if appEnv == "" {
		appEnv = "development"
	}

	qrSecret := os.Getenv("QR_SECRET")
	if qrSecret == "" {
		jwtSecret := os.Getenv("JWT_SECRET")
		if jwtSecret != "" {
			log.Println("[Gate] WARNING: QR_SECRET is not set; falling back to JWT_SECRET")
			qrSecret = jwtSecret
		} else {
			if strings.EqualFold(appEnv, "production") {
				return GateConfig{}, errors.New("QR_SECRET or JWT_SECRET must be configured in production")
			}
			log.Println("[Gate] WARNING: QR_SECRET and JWT_SECRET are empty; using fallback development secret")
			qrSecret = "bidya-pathsala-dev-gate-qr-secret-key-32chars!"
		}
	}

	tzName := os.Getenv("GATE_TZ")
	if tzName == "" {
		tzName = DefaultGateTZ
	}
	loc, err := time.LoadLocation(tzName)
	if err != nil {
		log.Printf("[Gate] WARNING: Failed to load timezone %s (%v); falling back to Asia/Dhaka +06\n", tzName, err)
		loc = time.FixedZone("Asia/Dhaka", 6*3600)
	}

	lateAfter := os.Getenv("GATE_LATE_AFTER")
	if lateAfter == "" {
		lateAfter = DefaultGateLateAfter
	}
	lHour, lMin := parseTimeHM(lateAfter, 8, 30)

	cooldown := DefaultScanCooldownSeconds
	if val := os.Getenv("SCAN_COOLDOWN_SECONDS"); val != "" {
		if c, err := strconv.Atoi(val); err == nil && c >= 0 {
			cooldown = c
		}
	}

	hoursEnforced := DefaultGateHoursEnforced
	if val := os.Getenv("GATE_HOURS_ENFORCED"); val != "" {
		if b, err := strconv.ParseBool(val); err == nil {
			hoursEnforced = b
		}
	}

	openFrom := os.Getenv("GATE_OPEN_FROM")
	if openFrom == "" {
		openFrom = DefaultGateOpenFrom
	}
	oHour, oMin := parseTimeHM(openFrom, 5, 0)

	openUntil := os.Getenv("GATE_OPEN_UNTIL")
	if openUntil == "" {
		openUntil = DefaultGateOpenUntil
	}
	cHour, cMin := parseTimeHM(openUntil, 16, 0)

	prefix := os.Getenv("QR_PREFIX")
	if prefix == "" {
		prefix = DefaultQRPrefix
	}

	schoolName := os.Getenv("SCHOOL_NAME")
	if schoolName == "" {
		schoolName = os.Getenv("TRANSCRIPT_SCHOOL_NAME")
	}
	if schoolName == "" {
		schoolName = DefaultGateSchoolName
	}

	schoolAddress := os.Getenv("SCHOOL_ADDRESS")
	if schoolAddress == "" {
		schoolAddress = os.Getenv("TRANSCRIPT_SCHOOL_ADDRESS")
	}
	if schoolAddress == "" {
		schoolAddress = DefaultGateSchoolAddress
	}

	schoolLogoPath := os.Getenv("SCHOOL_LOGO_PATH")
	if schoolLogoPath == "" {
		schoolLogoPath = os.Getenv("TRANSCRIPT_SCHOOL_LOGO_PATH")
	}
	if schoolLogoPath == "" {
		schoolLogoPath = DefaultGateSchoolLogoPath
	}

	return GateConfig{
		AppEnv:              appEnv,
		QRSecret:            qrSecret,
		GateTZ:              tzName,
		Location:            loc,
		GateLateAfter:       fmt.Sprintf("%02d:%02d", lHour, lMin),
		LateHour:            lHour,
		LateMinute:          lMin,
		ScanCooldownSeconds: cooldown,
		GateHoursEnforced:   hoursEnforced,
		GateOpenFrom:        fmt.Sprintf("%02d:%02d", oHour, oMin),
		OpenHour:            oHour,
		OpenMinute:          oMin,
		GateOpenUntil:       fmt.Sprintf("%02d:%02d", cHour, cMin),
		CloseHour:           cHour,
		CloseMinute:         cMin,
		QRPrefix:            prefix,
		SchoolName:          schoolName,
		SchoolAddress:       schoolAddress,
		SchoolLogoPath:      schoolLogoPath,
	}, nil
}

// IsLate checks if arrival is after the GATE_LATE_AFTER cutoff.
func (cfg *GateConfig) IsLate(t time.Time) bool {
	tInLoc := t.In(cfg.Location)
	cutoff := time.Date(tInLoc.Year(), tInLoc.Month(), tInLoc.Day(), cfg.LateHour, cfg.LateMinute, 0, 0, cfg.Location)
	return tInLoc.After(cutoff)
}

// IsGateOpen checks if the gate is currently open according to gate hours.
func (cfg *GateConfig) IsGateOpen(t time.Time) bool {
	if !cfg.GateHoursEnforced {
		return true
	}
	tInLoc := t.In(cfg.Location)
	openTime := time.Date(tInLoc.Year(), tInLoc.Month(), tInLoc.Day(), cfg.OpenHour, cfg.OpenMinute, 0, 0, cfg.Location)
	closeTime := time.Date(tInLoc.Year(), tInLoc.Month(), tInLoc.Day(), cfg.CloseHour, cfg.CloseMinute, 0, 0, cfg.Location)
	return !tInLoc.Before(openTime) && !tInLoc.After(closeTime)
}

// TodayDate returns the date truncated to midnight (00:00:00) in the configured gate timezone.
func (cfg *GateConfig) TodayDate(t time.Time) time.Time {
	tInLoc := t.In(cfg.Location)
	return time.Date(tInLoc.Year(), tInLoc.Month(), tInLoc.Day(), 0, 0, 0, 0, time.UTC)
}

func parseTimeHM(s string, defH, defM int) (int, int) {
	parts := strings.Split(strings.TrimSpace(s), ":")
	if len(parts) == 2 {
		h, errH := strconv.Atoi(parts[0])
		m, errM := strconv.Atoi(parts[1])
		if errH == nil && errM == nil && h >= 0 && h <= 23 && m >= 0 && m <= 59 {
			return h, m
		}
	}
	return defH, defM
}
