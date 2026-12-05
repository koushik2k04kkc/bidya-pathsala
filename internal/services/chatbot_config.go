package services

import (
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultChatbotEnabled         = true
	// Verify current Anthropic model identifier in official Anthropic docs when deploying.
	DefaultChatbotModel           = "claude-haiku-5-5"
	DefaultChatbotDailyLimit      = 30
	DefaultChatbotPerMinute       = 6
	DefaultChatbotMaxInputChars   = 500
	DefaultChatbotMaxTokens       = 600
	DefaultChatbotTimeoutSeconds  = 20
	DefaultChatbotMaxToolRounds   = 4
	DefaultChatbotHistoryMessages = 10
)

// ChatbotConfig configures the AI Chatbot Assistant and its strict safety bounds.
type ChatbotConfig struct {
	Enabled         bool          `json:"chatbot_enabled"`
	APIKey          string        `json:"-"` // Never expose to client or logs
	Model           string        `json:"model"`
	DailyLimit      int           `json:"daily_limit"`
	PerMinute       int           `json:"per_minute"`
	MaxInputChars   int           `json:"max_input_chars"`
	MaxTokens       int           `json:"max_tokens"`
	Timeout         time.Duration `json:"-"`
	MaxToolRounds   int           `json:"max_tool_rounds"`
	HistoryMessages int           `json:"history_messages"`
	SchoolName      string        `json:"-"`
	SchoolAddress   string        `json:"-"`
	SchoolPhone     string        `json:"-"`
	TimeZone        string        `json:"-"`
}

// LoadChatbotConfig loads AI Chatbot Assistant settings from environment variables.
func LoadChatbotConfig() ChatbotConfig {
	tCfg := LoadTranscriptConfig()

	enabled := DefaultChatbotEnabled
	if raw := strings.TrimSpace(os.Getenv("CHATBOT_ENABLED")); raw != "" {
		if b, err := strconv.ParseBool(raw); err == nil {
			enabled = b
		}
	}

	apiKey := strings.TrimSpace(os.Getenv("ANTHROPIC_API_KEY"))

	// Note: Verify current model name in Anthropic documentation (default: claude-haiku-5-5).
	model := strings.TrimSpace(os.Getenv("CHATBOT_MODEL"))
	if model == "" {
		model = DefaultChatbotModel
	}

	readInt := func(key string, def, min, max int) int {
		if raw := strings.TrimSpace(os.Getenv(key)); raw != "" {
			if n, err := strconv.Atoi(raw); err == nil && n >= min && n <= max {
				return n
			}
		}
		return def
	}

	dailyLimit := readInt("CHATBOT_DAILY_LIMIT", DefaultChatbotDailyLimit, 1, 500)
	perMinute := readInt("CHATBOT_PER_MINUTE", DefaultChatbotPerMinute, 1, 120)
	maxInput := readInt("CHATBOT_MAX_INPUT_CHARS", DefaultChatbotMaxInputChars, 50, 2000)
	maxTokens := readInt("CHATBOT_MAX_TOKENS", DefaultChatbotMaxTokens, 64, 4096)
	timeoutSec := readInt("CHATBOT_TIMEOUT_SECONDS", DefaultChatbotTimeoutSeconds, 3, 120)
	maxRounds := readInt("CHATBOT_MAX_TOOL_ROUNDS", DefaultChatbotMaxToolRounds, 1, 10)
	histLimit := readInt("CHATBOT_HISTORY_MESSAGES", DefaultChatbotHistoryMessages, 0, 40)

	tz := strings.TrimSpace(os.Getenv("GATE_TZ"))
	if tz == "" {
		tz = "Asia/Dhaka"
	}

	return ChatbotConfig{
		Enabled:         enabled,
		APIKey:          apiKey,
		Model:           model,
		DailyLimit:      dailyLimit,
		PerMinute:       perMinute,
		MaxInputChars:   maxInput,
		MaxTokens:       maxTokens,
		Timeout:         time.Duration(timeoutSec) * time.Second,
		MaxToolRounds:   maxRounds,
		HistoryMessages: histLimit,
		SchoolName:      tCfg.SchoolName,
		SchoolAddress:   tCfg.SchoolAddress,
		SchoolPhone:     tCfg.SchoolPhone,
		TimeZone:        tz,
	}
}
