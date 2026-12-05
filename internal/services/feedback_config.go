package services

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"strconv"
	"strings"
)

const (
	DefaultFeedbackMinResponses = 5
	DefaultFeedbackMaxPerDay    = 5
	DefaultFeedbackMaxChars     = 1000
	DefaultFeedbackCleanupCron  = "15 1 * * *"
)

// FeedbackConfig holds anonymity thresholds, throttling secrets, limits, and keyword screening terms.
type FeedbackConfig struct {
	MinResponses    int      `json:"feedback_min_responses"`
	MaxPerDay       int      `json:"max_per_day"`
	MaxTextChars    int      `json:"max_text_chars"`
	ThrottleSecret  string   `json:"-"`
	AbusiveKeywords []string `json:"-"`
	UrgentKeywords  []string `json:"-"`
	TimeZone        string   `json:"time_zone"`
}

// LoadFeedbackConfig reads Anonymous Feedback Box settings with safe defaults.
func LoadFeedbackConfig() FeedbackConfig {
	minResp := DefaultFeedbackMinResponses
	if raw := strings.TrimSpace(os.Getenv("FEEDBACK_MIN_RESPONSES")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n >= 1 && n <= 100 {
			minResp = n
		}
	}

	maxDay := DefaultFeedbackMaxPerDay
	if raw := strings.TrimSpace(os.Getenv("FEEDBACK_MAX_PER_DAY")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n >= 1 && n <= 50 {
			maxDay = n
		}
	}

	secret := strings.TrimSpace(os.Getenv("FEEDBACK_THROTTLE_SECRET"))
	if secret == "" {
		base := strings.TrimSpace(os.Getenv("JWT_SECRET"))
		if base == "" {
			base = "bidya_pathsala_dev_feedback_throttle_secret"
		}
		mac := hmac.New(sha256.New, []byte(base))
		mac.Write([]byte("feedback-throttle"))
		secret = hex.EncodeToString(mac.Sum(nil))
	}

	tz := strings.TrimSpace(os.Getenv("GATE_TZ"))
	if tz == "" {
		tz = "Asia/Dhaka"
	}

	// Default English & Bangla/Banglish moderation keyword stems (non-exhaustive screen)
	abusive := []string{
		"idiot", "stupid", "moron", "bastard", "bitch", "fuck", "shit", "asshole",
		"haramjada", "bokachoda", "chagol", "gadha", "pagol", "sala", "kuttar", "madarchod",
	}
	urgent := []string{
		"self-harm", "self harm", "suicide", "kill myself", "end my life", "want to die",
		"abuse", "assault", "harass", "harassment", "threat", "bully", "bullying", "unsafe",
		"weapon", "morbo", "marte chai", "atmahatya", "nirjaton", "humki",
	}

	if extra := strings.TrimSpace(os.Getenv("FEEDBACK_ABUSIVE_KEYWORDS")); extra != "" {
		for _, k := range strings.Split(extra, ",") {
			if t := strings.ToLower(strings.TrimSpace(k)); t != "" {
				abusive = append(abusive, t)
			}
		}
	}
	if extra := strings.TrimSpace(os.Getenv("FEEDBACK_URGENT_KEYWORDS")); extra != "" {
		for _, k := range strings.Split(extra, ",") {
			if t := strings.ToLower(strings.TrimSpace(k)); t != "" {
				urgent = append(urgent, t)
			}
		}
	}

	return FeedbackConfig{
		MinResponses:    minResp,
		MaxPerDay:       maxDay,
		MaxTextChars:    DefaultFeedbackMaxChars,
		ThrottleSecret:  secret,
		AbusiveKeywords: abusive,
		UrgentKeywords:  urgent,
		TimeZone:        tz,
	}
}
