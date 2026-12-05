package services

import (
	"os"
	"strconv"
)

const (
	// FailedExcludedFromMerit determines whether students with any 'F' subject are excluded from the merit list by default.
	FailedExcludedFromMerit = true

	// DefaultMeritFailMakesGPAZero resets overall GPA to 0.00 when a student fails any subject.
	DefaultMeritFailMakesGPAZero = true

	// DefaultMeritToppersCount defines how many top ranks appear in toppers cards.
	DefaultMeritToppersCount = 3

	// MeritExamTypeAll represents all exam types combined in a session.
	MeritExamTypeAll = "all"
)

// MeritConfig holds runtime configuration for Merit List & Rank Generation.
type MeritConfig struct {
	FailedExcludedFromMerit bool   `json:"failed_excluded_from_merit"`
	FailMakesGPAZero        bool   `json:"fail_makes_gpa_zero"`
	ToppersCount            int    `json:"toppers_count"`
	SchoolName              string `json:"school_name"`
	SchoolAddress           string `json:"school_address"`
	SchoolLogoPath          string `json:"school_logo_path"`
	PrincipalName           string `json:"principal_name"`
}

// LoadMeritConfig loads Merit List configuration from environment variables with safe defaults.
func LoadMeritConfig() MeritConfig {
	tCfg := LoadTranscriptConfig()

	cfg := MeritConfig{
		FailedExcludedFromMerit: FailedExcludedFromMerit,
		FailMakesGPAZero:        tCfg.FailMakesGPAZero,
		ToppersCount:            DefaultMeritToppersCount,
		SchoolName:              tCfg.SchoolName,
		SchoolAddress:           tCfg.SchoolAddress,
		SchoolLogoPath:          tCfg.SchoolLogoPath,
		PrincipalName:           tCfg.PrincipalName,
	}

	if val := os.Getenv("MERIT_FAILED_EXCLUDED"); val != "" {
		if b, err := strconv.ParseBool(val); err == nil {
			cfg.FailedExcludedFromMerit = b
		}
	}

	if val := os.Getenv("MERIT_TOPPER_COUNT"); val != "" {
		if n, err := strconv.Atoi(val); err == nil && n > 0 && n <= 20 {
			cfg.ToppersCount = n
		}
	}

	return cfg
}
