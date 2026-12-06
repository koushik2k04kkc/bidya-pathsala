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
	openAIChatCompletionsURL = "https://api.openai.com/v1/chat/completions"
)

var (
	ErrLLMNotConfigured = errors.New("OpenAI API key is not configured")
)

type OpenAIFunctionDef struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	Parameters  map[string]interface{} `json:"parameters"`
}

type OpenAIToolDef struct {
	Type     string            `json:"type"` // "function"
	Function OpenAIFunctionDef `json:"function"`
}

type OpenAIToolCallFunction struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type OpenAIToolCall struct {
	ID       string                 `json:"id"`
	Type     string                 `json:"type"` // "function"
	Function OpenAIToolCallFunction `json:"function"`
}

type OpenAIImageURL struct {
	URL    string `json:"url"`
	Detail string `json:"detail,omitempty"`
}

type OpenAIContentPart struct {
	Type     string          `json:"type"` // "text" | "image_url"
	Text     string          `json:"text,omitempty"`
	ImageURL *OpenAIImageURL `json:"image_url,omitempty"`
}

type OpenAIMessage struct {
	Role       string              `json:"role"` // system | user | assistant | tool
	Content    string              `json:"content,omitempty"`
	Parts      []OpenAIContentPart `json:"-"`
	ToolCalls  []OpenAIToolCall    `json:"tool_calls,omitempty"`
	ToolCallID string              `json:"tool_call_id,omitempty"`
}

func (m OpenAIMessage) MarshalJSON() ([]byte, error) {
	if len(m.Parts) > 0 {
		type multiMsg struct {
			Role  string              `json:"role"`
			Parts []OpenAIContentPart `json:"content"`
		}
		return json.Marshal(multiMsg{Role: m.Role, Parts: m.Parts})
	}
	type plainMsg struct {
		Role       string           `json:"role"`
		Content    string           `json:"content,omitempty"`
		ToolCalls  []OpenAIToolCall `json:"tool_calls,omitempty"`
		ToolCallID string           `json:"tool_call_id,omitempty"`
	}
	return json.Marshal(plainMsg{
		Role:       m.Role,
		Content:    m.Content,
		ToolCalls:  m.ToolCalls,
		ToolCallID: m.ToolCallID,
	})
}

type OpenAIChatRequest struct {
	Model     string          `json:"model"`
	MaxTokens int             `json:"max_tokens,omitempty"`
	Messages  []OpenAIMessage `json:"messages"`
	Tools     []OpenAIToolDef `json:"tools,omitempty"`
}

type OpenAIUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens,omitempty"`
}

type OpenAIChoice struct {
	Index        int           `json:"index"`
	Message      OpenAIMessage `json:"message"`
	FinishReason string        `json:"finish_reason"` // stop | tool_calls | length | content_filter
}

type OpenAIChatResponse struct {
	ID      string         `json:"id"`
	Model   string         `json:"model"`
	Choices []OpenAIChoice `json:"choices"`
	Usage   OpenAIUsage    `json:"usage"`
}

// LLMClient abstracts OpenAI Chat Completions API communication so unit tests inject fakes without network calls.
type LLMClient interface {
	CreateChatCompletion(ctx context.Context, req OpenAIChatRequest) (*OpenAIChatResponse, error)
}

// HTTPOpenAIClient executes OpenAI Chat Completions API requests using stdlib net/http only.
type HTTPOpenAIClient struct {
	apiKey     string
	endpoint   string
	httpClient *http.Client
}

func NewHTTPOpenAIClient(apiKey string, timeout time.Duration) *HTTPOpenAIClient {
	if timeout <= 0 {
		timeout = DefaultChatbotTimeoutSeconds * time.Second
	}
	return &HTTPOpenAIClient{
		apiKey:   strings.TrimSpace(apiKey),
		endpoint: openAIChatCompletionsURL,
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

func (c *HTTPOpenAIClient) CreateChatCompletion(ctx context.Context, req OpenAIChatRequest) (*OpenAIChatResponse, error) {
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
	httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)
	httpReq.Header.Set("Content-Type", "application/json")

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

	var parsed OpenAIChatResponse
	if err := json.Unmarshal(rawBody, &parsed); err != nil {
		return nil, fmt.Errorf("failed decoding LLM response")
	}
	return &parsed, nil
}
