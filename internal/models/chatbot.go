package models

import (
	"time"

	"github.com/user/vidya-pathsala/internal/database"
)

// ChatUsage tracks per-user daily message and token counters for the AI Assistant.
// Privacy rule: chat messages and prompts are NEVER persisted to the database.
type ChatUsage struct {
	ID           uint      `gorm:"primaryKey" json:"id"`
	UserID       uint      `gorm:"not null;uniqueIndex:idx_chat_usage_user_day" json:"user_id"`
	Day          time.Time `gorm:"type:date;not null;uniqueIndex:idx_chat_usage_user_day" json:"day"`
	MessageCount int       `gorm:"not null;default:0" json:"message_count"`
	InputTokens  int       `gorm:"not null;default:0" json:"input_tokens"`
	OutputTokens int       `gorm:"not null;default:0" json:"output_tokens"`
	UpdatedAt    time.Time `json:"updated_at"`
}

func init() {
	database.RegisterModel(&ChatUsage{})
}
