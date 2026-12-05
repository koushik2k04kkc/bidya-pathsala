package services

import (
	"os"
	"strconv"
	"time"
)

const (
	DefaultVisitorValidHours         = 8
	DefaultVisitorMaxStayHours       = 4
	DefaultVisitorScanCooldownSec    = 5
	DefaultVisitorQRPrefix           = "VPVIS1:"
)

// VisitorConfig holds runtime configuration for Visitor Gate Pass operations.
type VisitorConfig struct {
	GateTZ            string
	Location          *time.Location
	QRSecret          string
	DefaultValidHours int
	MaxStayHours      int
	CooldownSeconds   int
	QRPrefix          string
	SchoolName        string
	SchoolAddress     string
	SchoolLogoPath    string
}

// LoadVisitorConfig loads visitor pass settings, reusing GATE_TZ and QR secret derivation inputs.
func LoadVisitorConfig() VisitorConfig {
	gCfg, _ := LoadGateConfig()

	loc := gCfg.Location
	if loc == nil {
		loc = DhakaLocation()
	}
	tzName := gCfg.GateTZ
	if tzName == "" {
		tzName = DefaultGateTZ
	}

	qrSecret := gCfg.QRSecret
	if qrSecret == "" {
		qrSecret = os.Getenv("JWT_SECRET")
	}
	if qrSecret == "" {
		qrSecret = "bidya-pathsala-dev-gate-qr-secret-key-32chars!"
	}

	validHrs := DefaultVisitorValidHours
	if v := os.Getenv("VISITOR_DEFAULT_VALID_HOURS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 168 {
			validHrs = n
		}
	}

	maxStay := DefaultVisitorMaxStayHours
	if v := os.Getenv("VISITOR_MAX_STAY_HOURS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 48 {
			maxStay = n
		}
	}

	cooldown := DefaultVisitorScanCooldownSec
	if v := getEnvWithFallback("VISITOR_SCAN_COOLDOWN_SECONDS", "SCAN_COOLDOWN_SECONDS", ""); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 && n <= 60 {
			cooldown = n
		}
	}

	return VisitorConfig{
		GateTZ:            tzName,
		Location:          loc,
		QRSecret:          qrSecret,
		DefaultValidHours: validHrs,
		MaxStayHours:      maxStay,
		CooldownSeconds:   cooldown,
		QRPrefix:          DefaultVisitorQRPrefix,
		SchoolName:        gCfg.SchoolName,
		SchoolAddress:     gCfg.SchoolAddress,
		SchoolLogoPath:    gCfg.SchoolLogoPath,
	}
}
