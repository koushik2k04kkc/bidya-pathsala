package services

import (
	"os"
	"strconv"
)

const (
	DefaultPeerStrongPercent           = 80.0
	DefaultPeerWeakPercent             = 50.0
	DefaultPeerMinResultsForEligibility = 2
	DefaultPeerMaxPendingRequests      = 3
	DefaultPeerMaxActiveTutorSessions  = 3
	PeerSameClassOnly                  = true
)

// PeerConfig holds runtime configuration for Peer Tutor Matching.
type PeerConfig struct {
	StrongPercent             float64 `json:"strong_percent"`
	WeakPercent               float64 `json:"weak_percent"`
	MinResultsForEligibility  int     `json:"min_results_for_eligibility"`
	MaxPendingRequests        int     `json:"max_pending_requests"`
	MaxActiveSessionsPerTutor int     `json:"max_active_sessions_per_tutor"`
	SameClassOnly             bool    `json:"same_class_only"`
}

// LoadPeerConfig loads peer tutor matching rules from environment variables with safe defaults.
func LoadPeerConfig() PeerConfig {
	cfg := PeerConfig{
		StrongPercent:             DefaultPeerStrongPercent,
		WeakPercent:               DefaultPeerWeakPercent,
		MinResultsForEligibility:  DefaultPeerMinResultsForEligibility,
		MaxPendingRequests:        DefaultPeerMaxPendingRequests,
		MaxActiveSessionsPerTutor: DefaultPeerMaxActiveTutorSessions,
		SameClassOnly:             PeerSameClassOnly,
	}

	if v := getEnvWithFallback("PEER_STRONG_PERCENT", "STRONG_PERCENT", ""); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil && f > 0 && f <= 100 {
			cfg.StrongPercent = f
		}
	}
	if v := getEnvWithFallback("PEER_WEAK_PERCENT", "WEAK_PERCENT", ""); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil && f >= 0 && f < 100 {
			cfg.WeakPercent = f
		}
	}
	if v := getEnvWithFallback("PEER_MIN_RESULTS_FOR_ELIGIBILITY", "MIN_RESULTS_FOR_ELIGIBILITY", ""); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			cfg.MinResultsForEligibility = n
		}
	}
	if v := getEnvWithFallback("PEER_MAX_PENDING_REQUESTS", "MAX_PENDING_REQUESTS", ""); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			cfg.MaxPendingRequests = n
		}
	}
	if v := os.Getenv("PEER_MAX_ACTIVE_SESSIONS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			cfg.MaxActiveSessionsPerTutor = n
		}
	}
	return cfg
}
