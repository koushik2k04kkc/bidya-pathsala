package services

import (
	"os"
	"strconv"
	"strings"
)

const (
	DefaultSchoolDayMinCoverage = 0.30
	DefaultStreakCountsLate     = true
	DefaultEarlyBirdBefore      = "08:00"
	DefaultEngageCron           = "30 0 * * *"
	DefaultEngageEnabled        = true
)

// EngageConfig configures school-day detection, streaks, early-bird cutoffs, and scheduler settings.
type EngageConfig struct {
	SchoolDayMinCoverage float64 `json:"school_day_min_coverage"`
	StreakCountsLate     bool    `json:"streak_counts_late"`
	EarlyBirdBefore      string  `json:"early_bird_before"`
	EarlyBirdMinutes     int     `json:"-"`
	TimeZone             string  `json:"time_zone"`
	CronSchedule         string  `json:"engage_cron"`
	Enabled              bool    `json:"engage_enabled"`
}

// LoadEngageConfig loads Study Streaks & Badges configuration with safe defaults.
func LoadEngageConfig() EngageConfig {
	cov := DefaultSchoolDayMinCoverage
	if raw := strings.TrimSpace(os.Getenv("SCHOOL_DAY_MIN_COVERAGE")); raw != "" {
		if f, err := strconv.ParseFloat(raw, 64); err == nil && f > 0 && f <= 1.0 {
			cov = f
		}
	}

	countsLate := DefaultStreakCountsLate
	if raw := strings.TrimSpace(os.Getenv("STREAK_COUNTS_LATE")); raw != "" {
		if b, err := strconv.ParseBool(raw); err == nil {
			countsLate = b
		}
	}

	earlyStr := strings.TrimSpace(os.Getenv("EARLY_BIRD_BEFORE"))
	if earlyStr == "" {
		earlyStr = DefaultEarlyBirdBefore
	}
	earlyMins := parseHHMMMinutes(earlyStr, 8*60)

	tz := strings.TrimSpace(os.Getenv("GATE_TZ"))
	if tz == "" {
		tz = "Asia/Dhaka"
	}

	cronExpr := strings.TrimSpace(os.Getenv("ENGAGE_CRON"))
	if cronExpr == "" {
		cronExpr = DefaultEngageCron
	}

	enabled := DefaultEngageEnabled
	if raw := strings.TrimSpace(os.Getenv("ENGAGE_ENABLED")); raw != "" {
		if b, err := strconv.ParseBool(raw); err == nil {
			enabled = b
		}
	}

	return EngageConfig{
		SchoolDayMinCoverage: cov,
		StreakCountsLate:     countsLate,
		EarlyBirdBefore:      earlyStr,
		EarlyBirdMinutes:     earlyMins,
		TimeZone:             tz,
		CronSchedule:         cronExpr,
		Enabled:              enabled,
	}
}

func parseHHMMMinutes(hhmm string, fallback int) int {
	parts := strings.Split(strings.TrimSpace(hhmm), ":")
	if len(parts) != 2 {
		return fallback
	}
	h, err1 := strconv.Atoi(parts[0])
	m, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return fallback
	}
	return h*60 + m
}
