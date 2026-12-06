package handlers

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"regexp"
	"strings"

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
		"title": "AI Assistant - বিদ্যা পাঠশালা",
	})
}

var pdfStreamRe = regexp.MustCompile(`(?s)stream\r?\n(.*?)\r?\nendstream`)
var pdfLiteralRe = regexp.MustCompile(`\(([^()\\]{2,200})\)`)

func extractSimplePDFText(data []byte) string {
	var out []string
	// Extract plain literal strings and Flate-compressed stream text tokens
	collect := func(buf []byte) {
		for _, m := range pdfLiteralRe.FindAllSubmatch(buf, 400) {
			txt := strings.TrimSpace(string(m[1]))
			if txt != "" {
				out = append(out, txt)
			}
		}
	}
	for _, sm := range pdfStreamRe.FindAllSubmatch(data, 40) {
		raw := sm[1]
		if zr, err := zlib.NewReader(bytes.NewReader(raw)); err == nil {
			if dec, err := io.ReadAll(io.LimitReader(zr, 512<<10)); err == nil {
				collect(dec)
			}
			zr.Close()
		} else {
			collect(raw)
		}
	}
	if len(out) == 0 {
		collect(data)
	}
	res := strings.Join(out, " ")
	if len(res) > 6000 {
		res = res[:6000]
	}
	return res
}

// ParseFile handles POST /api/chat/parse-file (max 3MB) converting images to base64 data URLs
// and extracting text from .txt/.md/.csv/.json/.pdf documents without persisting files on disk.
func (h *ChatbotHandler) ParseFile(c *gin.Context) {
	file, hdr, err := c.Request.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "file is required"})
		return
	}
	defer file.Close()

	const maxBytes = 3 << 20
	data, err := io.ReadAll(io.LimitReader(file, maxBytes+1))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "failed reading uploaded file"})
		return
	}
	if len(data) == 0 || len(data) > maxBytes {
		c.JSON(http.StatusBadRequest, gin.H{"error": "file must be between 1 byte and 3 MB"})
		return
	}

	mime := http.DetectContentType(data)
	ext := strings.ToLower(filepath.Ext(hdr.Filename))

	if mime == "image/png" || mime == "image/jpeg" || mime == "image/webp" {
		dataURL := "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data)
		c.JSON(http.StatusOK, gin.H{
			"kind":           "image",
			"file_name":      hdr.Filename,
			"image_data_url": dataURL,
		})
		return
	}

	if ext == ".pdf" || mime == "application/pdf" {
		txt := extractSimplePDFText(data)
		if strings.TrimSpace(txt) == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "this PDF appears to be scanned/image-only; please upload a screenshot/image instead"})
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"kind":          "document",
			"file_name":     hdr.Filename,
			"document_text": txt,
		})
		return
	}

	if ext == ".txt" || ext == ".md" || ext == ".csv" || ext == ".json" || strings.HasPrefix(mime, "text/") {
		txt := string(data)
		if len(txt) > 6000 {
			txt = txt[:6000]
		}
		c.JSON(http.StatusOK, gin.H{
			"kind":          "document",
			"file_name":     hdr.Filename,
			"document_text": txt,
		})
		return
	}

	c.JSON(http.StatusBadRequest, gin.H{"error": "supported files: PNG, JPEG, WEBP, PDF, TXT, CSV, MD, JSON"})
}
