package handlers

import (
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/models"
	"github.com/user/vidya-pathsala/internal/services"
)

// BackupHandler handles admin-only Activity Backup API and web page endpoints.
type BackupHandler struct {
	svc *services.BackupService
}

// NewBackupHandler constructs a BackupHandler.
func NewBackupHandler(svc *services.BackupService) *BackupHandler {
	return &BackupHandler{svc: svc}
}

// CreateBackupPayload binds POST /api/backups JSON bodies.
type CreateBackupPayload struct {
	Kind string `json:"kind"`
}

func sanitizeDownloadFilename(name string) string {
	base := filepath.Base(name)
	var b strings.Builder
	for _, r := range base {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '_' || r == '-' {
			b.WriteRune(r)
		}
	}
	res := b.String()
	if res == "" {
		return "backup-archive"
	}
	return res
}

func parseBackupRecordID(c *gin.Context) (uint, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid backup record id"})
		return 0, false
	}
	return uint(id), true
}

// Create handles POST /api/backups {kind} (admin only).
func (h *BackupHandler) Create(c *gin.Context) {
	var body CreateBackupPayload
	if c.Request.ContentLength != 0 {
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
			return
		}
	}
	kind := strings.ToLower(strings.TrimSpace(body.Kind))
	if kind == "" {
		kind = models.BackupKindManual
	}
	if kind == models.BackupKindScheduled {
		kind = models.BackupKindManual
	}

	userIDVal, _ := c.Get("user_id")
	userID, _ := userIDVal.(uint)
	var uidPtr *uint
	if userID > 0 {
		uidPtr = &userID
	}

	rec, err := h.svc.RunBackup(c.Request.Context(), kind, uidPtr)
	if err != nil {
		switch {
		case errors.Is(err, services.ErrBackupInProgress):
			c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
		case errors.Is(err, services.ErrBackupToolMissing):
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": err.Error(), "record": rec})
		case errors.Is(err, services.ErrBackupInvalidKind):
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		case errors.Is(err, services.ErrBackupLowDiskSpace):
			c.JSON(http.StatusInsufficientStorage, gin.H{"error": err.Error()})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error(), "record": rec})
		}
		return
	}
	c.JSON(http.StatusCreated, gin.H{"backup": rec})
}

// List handles GET /api/backups (admin only).
func (h *BackupHandler) List(c *gin.Context) {
	records, err := h.svc.ListBackups()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"backups": records,
		"count":   len(records),
	})
}

// Download handles GET /api/backups/:id/download (admin only).
func (h *BackupHandler) Download(c *gin.Context) {
	id, ok := parseBackupRecordID(c)
	if !ok {
		return
	}
	safePath, dlName, err := h.svc.GetDownloadFile(id)
	if err != nil {
		switch {
		case errors.Is(err, services.ErrBackupNotFound), errors.Is(err, services.ErrBackupNotReadyFile):
			c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		case errors.Is(err, services.ErrBackupPathViolation):
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		}
		return
	}

	safeHeaderName := sanitizeDownloadFilename(dlName)
	c.Header("Cache-Control", "no-store, no-cache, must-revalidate")
	c.Header("Pragma", "no-cache")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", safeHeaderName))
	c.File(safePath)
}

// Delete handles DELETE /api/backups/:id (admin only).
func (h *BackupHandler) Delete(c *gin.Context) {
	id, ok := parseBackupRecordID(c)
	if !ok {
		return
	}
	if err := h.svc.DeleteBackup(id); err != nil {
		switch {
		case errors.Is(err, services.ErrBackupNotFound):
			c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		case errors.Is(err, services.ErrBackupInProgress):
			c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		}
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "backup deleted"})
}

// Status handles GET /api/backups/status (admin only, never exposes secrets).
func (h *BackupHandler) Status(c *gin.Context) {
	st, err := h.svc.GetStatus()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, st)
}

// Verify handles POST /api/backups/verify/:id (admin only).
func (h *BackupHandler) Verify(c *gin.Context) {
	id, ok := parseBackupRecordID(c)
	if !ok {
		return
	}
	res, err := h.svc.VerifyBackup(id)
	if err != nil {
		switch {
		case errors.Is(err, services.ErrBackupNotFound), errors.Is(err, services.ErrBackupNotReadyFile):
			c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		case errors.Is(err, services.ErrBackupPathViolation):
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		}
		return
	}
	c.JSON(http.StatusOK, res)
}

// ServeBackupsPage renders GET /backups.
func (h *BackupHandler) ServeBackupsPage(c *gin.Context) {
	c.HTML(http.StatusOK, "backups.html", gin.H{
		"title": "Activity Backups - Bidya Pathsala",
	})
}
