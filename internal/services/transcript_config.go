package services

import (
	"os"
	"strconv"
)

const (
	DefaultTranscriptSchoolName     = "Bidya Pathsala"
	DefaultTranscriptSchoolAddress  = "Zindabazar, Sylhet-3100, Bangladesh"
	DefaultTranscriptSchoolPhone    = "+880 1700-000000"
	DefaultTranscriptSchoolLogoPath = "web/static/img/logo.png"
	DefaultTranscriptPrincipalName  = "Headmaster / Principal"
	DefaultTranscriptPublicBaseURL  = "https://bidya-pathsala-1.onrender.com"
	DefaultFailMakesGPAZero         = true
)

// TranscriptConfig holds runtime configuration for transcripts and certificates.
type TranscriptConfig struct {
	SchoolName       string `json:"school_name"`
	SchoolAddress    string `json:"school_address"`
	SchoolPhone      string `json:"school_phone"`
	SchoolLogoPath   string `json:"school_logo_path"`
	PrincipalName    string `json:"principal_name"`
	PublicBaseURL    string `json:"public_base_url"`
	FailMakesGPAZero bool   `json:"fail_makes_gpa_zero"`
}

// LoadTranscriptConfig loads configuration from environment variables with sensible defaults.
func LoadTranscriptConfig() TranscriptConfig {
	cfg := TranscriptConfig{
		SchoolName:       getEnvWithFallback("TRANSCRIPT_SCHOOL_NAME", "SCHOOL_NAME", DefaultTranscriptSchoolName),
		SchoolAddress:    getEnvWithFallback("TRANSCRIPT_SCHOOL_ADDRESS", "SCHOOL_ADDRESS", DefaultTranscriptSchoolAddress),
		SchoolPhone:      getEnvWithFallback("TRANSCRIPT_SCHOOL_PHONE", "SCHOOL_PHONE", DefaultTranscriptSchoolPhone),
		SchoolLogoPath:   getEnvWithFallback("TRANSCRIPT_SCHOOL_LOGO_PATH", "SCHOOL_LOGO_PATH", DefaultTranscriptSchoolLogoPath),
		PrincipalName:    getEnvWithFallback("TRANSCRIPT_PRINCIPAL_NAME", "PRINCIPAL_NAME", DefaultTranscriptPrincipalName),
		PublicBaseURL:    resolvePublicBaseURL(),
		FailMakesGPAZero: DefaultFailMakesGPAZero,
	}

	if val := os.Getenv("FAIL_MAKES_GPA_ZERO"); val != "" {
		if b, err := strconv.ParseBool(val); err == nil {
			cfg.FailMakesGPAZero = b
		}
	} else if val := os.Getenv("TRANSCRIPT_FAIL_MAKES_GPA_ZERO"); val != "" {
		if b, err := strconv.ParseBool(val); err == nil {
			cfg.FailMakesGPAZero = b
		}
	}

	return cfg
}

func resolvePublicBaseURL() string {
	for _, key := range []string{"PUBLIC_BASE_URL", "TRANSCRIPT_PUBLIC_BASE_URL", "RENDER_EXTERNAL_URL"} {
		if val := os.Getenv(key); val != "" {
			return val
		}
	}
	return DefaultTranscriptPublicBaseURL
}

func getEnvWithFallback(primaryKey, fallbackKey, defaultValue string) string {
	if val := os.Getenv(primaryKey); val != "" {
		return val
	}
	if fallbackKey != "" {
		if val := os.Getenv(fallbackKey); val != "" {
			return val
		}
	}
	return defaultValue
}
