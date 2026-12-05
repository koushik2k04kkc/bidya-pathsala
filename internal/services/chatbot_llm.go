package services

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	anthropicMessagesURL = "https://api.anthropic.com/v1/messages"
	anthropicAPIVersion  = "2023-06-01"
)

var (
	ErrLLMNotConfigured = errors.New("anthropic API key is not configured")
)

type AnthropicToolDef struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	InputSchema map[string]interface{} `json:"input_schema"`
}

type AnthropicContentBlock struct {
	Type      string                 `json:"type"` // text | tool_use | tool_result
	Text      string                 `json:"text,omitempty"`
	ID        string                 `json:"id,omitempty"`
	Name      string                 `json:"name,omitempty"`
	Input     map[string]interface{} `json:"input,omitempty"`
	ToolUseID string                 `json:"tool_use_id,omitempty"`
	Content   string                 `json:"content,omitempty"`
	IsError   bool                   `json:"is_error,omitempty"`
}

type AnthropicMessage struct {
	Role    string                  `json:"role"` // user | assistant
	Content []AnthropicContentBlock `json:"content"`
}

type AnthropicRequest struct {
	Model     string             `json:"model"`
	MaxTokens int                `json:"max_tokens"`
	System    string             `json:"system,omitempty"`
	Messages  []AnthropicMessage `json:"messages"`
	Tools     []AnthropicToolDef `json:"tools,omitempty"`
}

type AnthropicUsage struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
}

type AnthropicResponse struct {
	ID         string                  `json:"id"`
	Type       string                  `json:"type"`
	Role       string                  `json:"role"`
	Model      string                  `json:"model"`
	StopReason string                  `json:"stop_reason"`
	Content    []AnthropicContentBlock `json:"content"`
	Usage      AnthropicUsage          `json:"usage"`
}

// LLMClient abstracts Anthropic Messages API communication so unit tests inject fakes without HTTP calls.
type LLMClient interface {
	CreateMessage(ctx context.Context, req AnthropicRequest) (*AnthropicResponse, error)
}

// HTTPAnthropicClient executes Anthropic Messages API requests using stdlib net/http only.
type HTTPAnthropicClient struct {
	apiKey     string
	endpoint   string
	httpClient *http.Client
}

func NewHTTPAnthropicClient(apiKey string, timeout time.Duration) *HTTPAnthropicClient {
	if timeout <= 0 {
		timeout = DefaultChatbotTimeoutSeconds * time.Second
	}
	return &HTTPAnthropicClient{
		apiKey:   strings.TrimSpace(apiKey),
		endpoint: anthropicMessagesURL,
		httpClient: &http.Client{
			Timeout: timeout,
		},
	}
}

func sanitizeSecretString(s, secret string) string {
	if secret == "" || s == "" {
		return s
	}
	return strings.ReplaceAll(s, secret, "[REDACTED]")
}

func (c *HTTPAnthropicClient) CreateMessage(ctx context.Context, req AnthropicRequest) (*AnthropicResponse, error) {
	if c.apiKey == "" {
		return nil, ErrLLMNotConfigured
	}
	payloadBytes, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("failed encoding LLM request")
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(payloadBytes))
	if err != nil {
		return nil, fmt.Errorf("failed creating LLM request: %s", sanitizeSecretString(err.Error(), c.apiKey))
	}
	httpReq.Header.Set("x-api-key", c.apiKey)
	httpReq.Header.Set("anthropic-version", anthropicAPIVersion)
	httpReq.Header.Set("content-type", "application/json")

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("LLM transport failure: %s", sanitizeSecretString(err.Error(), c.apiKey))
	}
	defer resp.Body.Close()

	// Cap body read cleanly to 1MB
	rawBody, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("failed reading LLM response body")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		// Never expose API keys in returned errors
		return nil, fmt.Errorf("LLM provider returned HTTP %d", resp.StatusCode)
	}

	var parsed AnthropicResponse
	if err := json.Unmarshal(rawBody, &parsed); err != nil {
		return nil, fmt.Errorf("failed decoding LLM response")
	}
	return &parsed, nil
}
