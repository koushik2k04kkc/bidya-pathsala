package services

import (
	"os"
	"strconv"
	"time"
)

const (
	// DefaultAnalyticsCacheTTLSeconds is the in-memory cache lifetime (60 seconds).
	DefaultAnalyticsCacheTTLSeconds = 60
)

// AnalyticsConfig holds runtime settings for Result Analytics.
type AnalyticsConfig struct {
	CacheTTL         time.Duration `json:"cache_ttl"`
	FailMakesGPAZero bool          `json:"fail_makes_gpa_zero"`
}

// LoadAnalyticsConfig reads analytics settings from environment variables with safe defaults.
func LoadAnalyticsConfig() AnalyticsConfig {
	tCfg := LoadTranscriptConfig()

	ttlSec := DefaultAnalyticsCacheTTLSeconds
	if val := os.Getenv("ANALYTICS_CACHE_TTL_SECONDS"); val != "" {
		if parsed, err := strconv.Atoi(val); err == nil && parsed > 0 {
			ttlSec = parsed
		}
	}

	return AnalyticsConfig{
		CacheTTL:         time.Duration(ttlSec) * time.Second,
		FailMakesGPAZero: tCfg.FailMakesGPAZero,
	}
}
