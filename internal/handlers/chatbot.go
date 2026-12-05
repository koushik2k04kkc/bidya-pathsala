package handlers

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/services"
)

// ChatbotHandler serves AI Assistant endpoints and the /assistant UI page.
type ChatbotHandler struct {
	svc *services.ChatbotService
}

func NewChatbotHandler(svc *services.ChatbotService) *ChatbotHandler {
	return &ChatbotHandler{svc: svc}
}

func handleChatbotError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, services.ErrChatbotForbidden):
		c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
	case errors.Is(err, services.ErrChatbotRateMinLimit), errors.Is(err, services.ErrChatbotDailyLimit):
		c.JSON(http.StatusTooManyRequests, gin.H{"error": err.Error()})
	case errors.Is(err, services.ErrChatbotInputEmpty), errors.Is(err, services.ErrChatbotInputTooLong):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.Is(err, services.ErrChatbotDisabled):
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": err.Error()})
	default:
		// Never surface internal LLM errors or keys
		c.JSON(http.StatusInternalServerError, gin.H{"error": "assistant request could not be processed"})
	}
}

// GetStatus handles GET /api/chat/status (all roles except gate_staff; never exposes secrets).
func (h *ChatbotHandler) GetStatus(c *gin.Context) {
	roleVal, _ := c.Get("role")
	role, _ := roleVal.(string)
	userIDVal, _ := c.Get("user_id")
	userID, _ := userIDVal.(uint)

	res, err := h.svc.GetStatus(role, userID)
	if err != nil {
		handleChatbotError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

// SendMessage handles POST /api/chat (all roles except gate_staff).
func (h *ChatbotHandler) SendMessage(c *gin.Context) {
	roleVal, _ := c.Get("role")
	role, _ := roleVal.(string)
	userIDVal, _ := c.Get("user_id")
	userID, _ := userIDVal.(uint)

	var body services.ChatRequestInput
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid chat message payload"})
		return
	}

	res, err := h.svc.SendMessage(c.Request.Context(), role, userID, body)
	if err != nil {
		handleChatbotError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

// ServeAssistantPage renders GET /assistant.
func (h *ChatbotHandler) ServeAssistantPage(c *gin.Context) {
	c.HTML(http.StatusOK, "assistant.html", gin.H{
		"title": "AI Assistant - Bidya Pathsala",
	})
}
