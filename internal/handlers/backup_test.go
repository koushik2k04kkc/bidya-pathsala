package handlers

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/middleware"
	"github.com/user/vidya-pathsala/internal/models"
	"github.com/user/vidya-pathsala/internal/services"
	"github.com/user/vidya-pathsala/internal/utils"
)

const testBackupSecret = "test-backup-jwt-secret"

type mockBackupHandlerRepo struct {
	mu      sync.Mutex
	records map[uint]*models.BackupRecord
	nextID  uint
}

func newMockBackupHandlerRepo() *mockBackupHandlerRepo {
	return &mockBackupHandlerRepo{records: make(map[uint]*models.BackupRecord), nextID: 1}
}
func (m *mockBackupHandlerRepo) CreateRecord(rec *models.BackupRecord) (*models.BackupRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := *rec
	cp.ID = m.nextID
	m.nextID++
	m.records[cp.ID] = &cp
	return &cp, nil
}
func (m *mockBackupHandlerRepo) UpdateRecord(rec *models.BackupRecord) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := *rec
	m.records[cp.ID] = &cp
	return nil
}
func (m *mockBackupHandlerRepo) GetRecord(id uint) (*models.BackupRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.records[id]
	if !ok {
		return nil, services.ErrBackupNotFound
	}
	cp := *r
	return &cp, nil
}
func (m *mockBackupHandlerRepo) ListRecords() ([]models.BackupRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []models.BackupRecord
	for _, r := range m.records {
		out = append(out, *r)
	}
	return out, nil
}
func (m *mockBackupHandlerRepo) SoftDeleteRecord(id uint) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.records, id)
	return nil
}
func (m *mockBackupHandlerRepo) ListSuccessfulOrderedNewest() ([]models.BackupRecord, error) {
	return m.ListRecords()
}

type mockPgRunner struct {
	available bool
	delayCh   chan struct{}
}

func (m *mockPgRunner) IsAvailable(p string) bool { return m.available }
func (m *mockPgRunner) RunDump(ctx context.Context, p string, target services.ParsedDatabaseTarget, out io.Writer) error {
	if !m.available {
		return errors.New("pg_dump missing")
	}
	if m.delayCh != nil {
		<-m.delayCh
	}
	_, err := io.WriteString(out, "-- sql dump")
	return err
}

func TestBackupHandlers_AdminOnlyMissingToolAndDownload(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tmp := t.TempDir()
	dbSecret := "TopSecretHandlerPW77"

	cfg := services.BackupConfig{
		BackupDir:     filepath.Join(tmp, "backups"),
		UploadsDir:    filepath.Join(tmp, "uploads"),
		KeepMin:       3,
		RetentionDays: 14,
		MaxRunSeconds: 30,
		DatabaseURL:   "postgres://u:" + dbSecret + "@localhost:5432/bidya",
	}

	repo := newMockBackupHandlerRepo()
	runner := &mockPgRunner{available: true}
	svc := services.NewBackupService(repo, cfg, runner)
	h := NewBackupHandler(svc)

	r := gin.New()
	api := r.Group("/api", middleware.AuthRequired(testBackupSecret))
	admin := api.Group("", middleware.RequireRole(models.RoleAdmin))
	admin.GET("/backups/status", h.Status)
	admin.POST("/backups/verify/:id", h.Verify)
	admin.GET("/backups", h.List)
	admin.POST("/backups", h.Create)
	admin.GET("/backups/:id/download", h.Download)
	admin.DELETE("/backups/:id", h.Delete)

	adminTok, _ := utils.GenerateToken(1, models.RoleAdmin, testBackupSecret, 1)
	teacherTok, _ := utils.GenerateToken(2, models.RoleTeacher, testBackupSecret, 1)
	studentTok, _ := utils.GenerateToken(3, models.RoleStudent, testBackupSecret, 1)

	do := func(m, p, tok, body string) *httptest.ResponseRecorder {
		var req *http.Request
		if body != "" {
			req, _ = http.NewRequest(m, p, bytes.NewBufferString(body))
			req.Header.Set("Content-Type", "application/json")
		} else {
			req, _ = http.NewRequest(m, p, nil)
		}
		req.Header.Set("Authorization", "Bearer "+tok)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}

	// Non-admins receive 403 everywhere
	for _, ep := range []string{"/api/backups/status", "/api/backups"} {
		if w := do("GET", ep, teacherTok, ""); w.Code != http.StatusForbidden {
			t.Errorf("teacher expected 403 on %s, got %d", ep, w.Code)
		}
		if w := do("GET", ep, studentTok, ""); w.Code != http.StatusForbidden {
			t.Errorf("student expected 403 on %s, got %d", ep, w.Code)
		}
	}

	// Admin status never leaks DATABASE_URL or password
	wStat := do("GET", "/api/backups/status", adminTok, "")
	if wStat.Code != http.StatusOK || strings.Contains(wStat.Body.String(), dbSecret) || strings.Contains(wStat.Body.String(), "postgres://") {
		t.Fatalf("unexpected/leaky status response (%d): %s", wStat.Code, wStat.Body.String())
	}

	// Admin create, verify, download, delete -> 201, 200, 200, 200
	if w := do("POST", "/api/backups", adminTok, `{"kind":"manual"}`); w.Code != http.StatusCreated {
		t.Fatalf("expected 201 create backup, got %d (%s)", w.Code, w.Body.String())
	}
	if w := do("POST", "/api/backups/verify/1", adminTok, ""); w.Code != http.StatusOK {
		t.Errorf("expected 200 verify, got %d", w.Code)
	}
	wDL := do("GET", "/api/backups/1/download", adminTok, "")
	if wDL.Code != http.StatusOK || !strings.Contains(wDL.Header().Get("Content-Disposition"), "attachment;") {
		t.Errorf("expected attachment download 200, got %d", wDL.Code)
	}
	if w := do("DELETE", "/api/backups/1", adminTok, ""); w.Code != http.StatusOK {
		t.Errorf("expected 200 delete, got %d", w.Code)
	}

	// Missing pg_dump -> 503
	runner.available = false
	if w := do("POST", "/api/backups", adminTok, `{"kind":"manual"}`); w.Code != http.StatusServiceUnavailable {
		t.Errorf("expected 503 when pg_dump missing, got %d (%s)", w.Code, w.Body.String())
	}
}
