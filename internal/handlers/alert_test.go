package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/middleware"
	"github.com/user/vidya-pathsala/internal/models"
	"github.com/user/vidya-pathsala/internal/services"
	"github.com/user/vidya-pathsala/internal/utils"
)

type mockAlertHandlerRepo struct {
	mu        sync.Mutex
	alerts    map[uint]*models.Alert
	alertList []*models.Alert
	nextID    uint
}

func newMockAlertHandlerRepo() *mockAlertHandlerRepo {
	r := &mockAlertHandlerRepo{
		alerts:    make(map[uint]*models.Alert),
		alertList: make([]*models.Alert, 0),
		nextID:    1,
	}
	// Seed some mock alerts
	now := time.Now()
	r.save(&models.Alert{
		StudentID: 101,
		Type:      models.AlertTypeLowAttendance,
		Channel:   models.AlertChannelEmail,
		Recipient: "guardian101@example.com",
		Subject:   "Low Attendance Alert",
		Message:   "Attendance is 65%",
		Status:    models.AlertStatusSent,
		Attempts:  1,
		DedupKey:  "low_attendance:101:2026-11-12",
		SentAt:    &now,
		CreatedAt: now,
		UpdatedAt: now,
	})
	r.save(&models.Alert{
		StudentID: 102,
		Type:      models.AlertTypeOverdueFee,
		Channel:   models.AlertChannelSMS,
		Recipient: "+8801722222222",
		Subject:   "Fee Overdue",
		Message:   "Fee overdue for Oct 2026",
		Status:    models.AlertStatusFailed,
		Attempts:  1,
		ErrorMsg:  "simulated gateway timeout",
		DedupKey:  "overdue_fee:102:2026-11-12",
		CreatedAt: now,
		UpdatedAt: now,
	})
	return r
}

func (m *mockAlertHandlerRepo) save(a *models.Alert) {
	a.ID = m.nextID
	m.nextID++
	m.alerts[a.ID] = a
	m.alertList = append(m.alertList, a)
}

func (m *mockAlertHandlerRepo) GetStudentsWithAttendanceStats(startDate, endDate time.Time, minDays int) ([]services.StudentAttendanceStats, error) {
	return nil, nil
}

func (m *mockAlertHandlerRepo) GetOverdueFees(beforeDate time.Time) ([]services.StudentOverdueFeeAggregate, error) {
	return nil, nil
}

func (m *mockAlertHandlerRepo) GetStudent(studentID uint) (*models.Student, error) {
	return &models.Student{ID: studentID}, nil
}

func (m *mockAlertHandlerRepo) CreateAlertIfNotExists(alert *models.Alert) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.save(alert)
	return true, nil
}

func (m *mockAlertHandlerRepo) UpdateAlert(alert *models.Alert) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if existing, ok := m.alerts[alert.ID]; ok {
		*existing = *alert
		return nil
	}
	return errors.New("alert not found")
}

func (m *mockAlertHandlerRepo) ListAlerts(f services.AlertFilter) ([]models.Alert, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []models.Alert
	for _, a := range m.alertList {
		if f.Type != "" && a.Type != f.Type {
			continue
		}
		if f.Status != "" && a.Status != f.Status {
			continue
		}
		if f.Channel != "" && a.Channel != f.Channel {
			continue
		}
		out = append(out, *a)
	}
	return out, int64(len(out)), nil
}

func (m *mockAlertHandlerRepo) GetAlert(id uint) (*models.Alert, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.alerts[id]
	if !ok {
		return nil, errors.New("alert not found")
	}
	cloned := *a
	return &cloned, nil
}

func (m *mockAlertHandlerRepo) GetPendingOrRetryableAlerts(maxAttempts int) ([]models.Alert, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []models.Alert
	for _, a := range m.alertList {
		if a.Status == models.AlertStatusPending || (a.Status == models.AlertStatusFailed && a.Attempts < maxAttempts) {
			out = append(out, *a)
		}
	}
	return out, nil
}

func (m *mockAlertHandlerRepo) GetStats(todayStart, thirtyDaysAgo time.Time) (services.AlertStatsSummary, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return services.AlertStatsSummary{
		TotalToday:      int64(len(m.alertList)),
		SentToday:       1,
		FailedToday:     1,
		ByStatus30Days:  map[string]int64{"sent": 1, "failed": 1},
		ByType30Days:    map[string]int64{"low_attendance": 1, "overdue_fee": 1},
		ByChannel30Days: map[string]int64{"email": 1, "sms": 1},
	}, nil
}

func setupTestAlertRouter(handler *AlertHandler, jwtSecret string) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()

	api := r.Group("/api")
	api.Use(middleware.AuthRequired(jwtSecret))

	adminOnly := api.Group("", middleware.RequireRole(models.RoleAdmin))
	adminOnly.GET("/alerts", handler.GetAlerts)
	adminOnly.GET("/alerts/stats", handler.GetStats)
	adminOnly.POST("/alerts/run", handler.RunNow)
	adminOnly.GET("/alerts/settings", handler.GetSettings)
	adminOnly.POST("/alerts/resend/:id", handler.Resend)

	return r
}

func TestAlertHandlerStatusCodes(t *testing.T) {
	jwtSecret := "test-secret-alerts"
	repo := newMockAlertHandlerRepo()
	cfg := services.AlertConfig{
		AppEnv:                     "development",
		EffectiveDryRun:            true,
		AlertsEnabled:              true,
		AttendanceThresholdPercent: 75.0,
		AttendanceWindowDays:       30,
		MinSchoolDaysForAlert:      5,
		FeeOverdueGraceDays:        0,
		AlertMaxAttempts:           3,
		AlertCron:                  "0 9 * * *",
		Timezone:                   "Asia/Dhaka",
		SchoolName:                 "Bidya Pathsala",
		SMSProvider:                "log",
	}

	emailNotif := services.NewLogNotifier(models.AlertChannelEmail)
	smsNotif := services.NewLogNotifier(models.AlertChannelSMS)
	svc := services.NewAlertService(repo, cfg, emailNotif, smsNotif)
	handler := NewAlertHandler(svc)
	router := setupTestAlertRouter(handler, jwtSecret)

	adminToken, _ := utils.GenerateToken(1, models.RoleAdmin, jwtSecret, 1)
	studentToken, _ := utils.GenerateToken(2, models.RoleStudent, jwtSecret, 1)
	teacherToken, _ := utils.GenerateToken(3, models.RoleTeacher, jwtSecret, 1)

	// --- 1. Test 403 Forbidden: Student and Teacher access ---
	t.Run("403 Forbidden: student cannot access GET /api/alerts", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodGet, "/api/alerts", nil)
		req.Header.Set("Authorization", "Bearer "+studentToken)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != http.StatusForbidden {
			t.Errorf("expected 403 for student, got %d", w.Code)
		}
	})

	t.Run("403 Forbidden: teacher cannot access POST /api/alerts/run", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodPost, "/api/alerts/run", nil)
		req.Header.Set("Authorization", "Bearer "+teacherToken)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != http.StatusForbidden {
			t.Errorf("expected 403 for teacher, got %d", w.Code)
		}
	})

	// --- 2. Test 200 OK: Admin accesses GET /api/alerts, /stats, /settings ---
	t.Run("200 OK: admin lists alerts", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodGet, "/api/alerts?limit=10", nil)
		req.Header.Set("Authorization", "Bearer "+adminToken)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", w.Code)
		}

		var res struct {
			Alerts []AlertItemDTO `json:"alerts"`
			Total  int            `json:"total"`
		}
		_ = json.Unmarshal(w.Body.Bytes(), &res)
		if res.Total != 2 || len(res.Alerts) != 2 {
			t.Errorf("expected 2 alerts, got %d", res.Total)
		}
	})

	t.Run("200 OK: admin gets stats", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodGet, "/api/alerts/stats", nil)
		req.Header.Set("Authorization", "Bearer "+adminToken)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", w.Code)
		}
		if !strings.Contains(w.Body.String(), "total_today") {
			t.Errorf("expected total_today in stats response")
		}
	})

	t.Run("200 OK: admin gets settings", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodGet, "/api/alerts/settings", nil)
		req.Header.Set("Authorization", "Bearer "+adminToken)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", w.Code)
		}
		if strings.Contains(w.Body.String(), "password") || strings.Contains(w.Body.String(), "api_key") {
			t.Errorf("settings must never expose secrets")
		}
	})

	// --- 3. Test 400 Bad Request: Invalid ID on resend ---
	t.Run("400 Bad Request: invalid ID string", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodPost, "/api/alerts/resend/abc", nil)
		req.Header.Set("Authorization", "Bearer "+adminToken)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != http.StatusBadRequest {
			t.Errorf("expected 400, got %d", w.Code)
		}
	})

	// --- 4. Test 404 Not Found: Non-existent alert on resend ---
	t.Run("404 Not Found: missing alert id", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodPost, "/api/alerts/resend/9999", nil)
		req.Header.Set("Authorization", "Bearer "+adminToken)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != http.StatusNotFound {
			t.Errorf("expected 404, got %d", w.Code)
		}
	})

	// --- 5. Test 409 Conflict: Already sent alert without force ---
	t.Run("409 Conflict: resend sent alert without force", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodPost, "/api/alerts/resend/1", nil) // ID 1 is status: "sent"
		req.Header.Set("Authorization", "Bearer "+adminToken)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != http.StatusConflict {
			t.Errorf("expected 409, got %d", w.Code)
		}
	})

	// Resend with force=true should succeed 200
	t.Run("200 OK: resend sent alert with force=true", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodPost, "/api/alerts/resend/1?force=true", nil)
		req.Header.Set("Authorization", "Bearer "+adminToken)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Errorf("expected 200 on forced resend, got %d: %s", w.Code, w.Body.String())
		}
	})

	// Resend failed alert (ID 2) should succeed 200 without force
	t.Run("200 OK: resend failed alert", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodPost, "/api/alerts/resend/2", nil)
		req.Header.Set("Authorization", "Bearer "+adminToken)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Errorf("expected 200 on resending failed alert, got %d: %s", w.Code, w.Body.String())
		}
	})

	// --- 6. Test 429 Too Many Requests: Rate limiting on POST /api/alerts/run ---
	t.Run("200 then 429 on immediate second run", func(t *testing.T) {
		// First run: 200 OK
		req1, _ := http.NewRequest(http.MethodPost, "/api/alerts/run", nil)
		req1.Header.Set("Authorization", "Bearer "+adminToken)
		w1 := httptest.NewRecorder()
		router.ServeHTTP(w1, req1)
		if w1.Code != http.StatusOK {
			t.Fatalf("expected 200 on 1st run, got %d: %s", w1.Code, w1.Body.String())
		}

		// Immediate second run within 30s: 429 Too Many Requests
		req2, _ := http.NewRequest(http.MethodPost, "/api/alerts/run", nil)
		req2.Header.Set("Authorization", "Bearer "+adminToken)
		w2 := httptest.NewRecorder()
		router.ServeHTTP(w2, req2)
		if w2.Code != http.StatusTooManyRequests {
			t.Errorf("expected 429 on immediate second run, got %d: %s", w2.Code, w2.Body.String())
		}
		if !strings.Contains(w2.Body.String(), "Rate limit exceeded") {
			t.Errorf("expected rate limit error message in response, got %s", w2.Body.String())
		}
	})
}
