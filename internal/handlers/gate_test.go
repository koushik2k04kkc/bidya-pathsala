package handlers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/middleware"
	"github.com/user/vidya-pathsala/internal/models"
	"github.com/user/vidya-pathsala/internal/services"
	"github.com/user/vidya-pathsala/internal/utils"
	"gorm.io/gorm"
)

const testGateJWTSecret = "test-jwt-secret-gate-handlers-456"

// mockGateRepo implements services.GateRepository for handler testing.
type mockGateRepo struct {
	mu          sync.Mutex
	students    map[uint]*models.Student
	studentQRs  map[uint]*models.StudentQR
	attendance  map[string]*models.Attendance
	scanLogs    []models.GateScanLog
	classes     []models.Class
	sections    []models.Section
}

func newMockGateRepo() *mockGateRepo {
	return &mockGateRepo{
		students:   make(map[uint]*models.Student),
		studentQRs: make(map[uint]*models.StudentQR),
		attendance: make(map[string]*models.Attendance),
	}
}

func (m *mockGateRepo) GetDB() *gorm.DB {
	return nil
}

func (m *mockGateRepo) GetStudent(studentID uint) (*models.Student, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.students[studentID]
	if !ok {
		return nil, fmt.Errorf("student not found")
	}
	return s, nil
}

func (m *mockGateRepo) GetStudentByUserID(userID uint) (*models.Student, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, s := range m.students {
		if s.UserID == userID {
			return s, nil
		}
	}
	return nil, fmt.Errorf("student not found for user %d", userID)
}

func (m *mockGateRepo) GetOrCreateStudentQR(studentID uint) (*models.StudentQR, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	sqr, ok := m.studentQRs[studentID]
	if !ok {
		sqr = &models.StudentQR{
			StudentID: studentID,
			Version:   1,
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		}
		m.studentQRs[studentID] = sqr
	}
	return sqr, nil
}

func (m *mockGateRepo) BumpQRVersion(studentID uint, byUser uint) (*models.StudentQR, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	sqr, ok := m.studentQRs[studentID]
	if !ok {
		sqr = &models.StudentQR{
			StudentID: studentID,
			Version:   1,
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		}
		m.studentQRs[studentID] = sqr
	}
	sqr.Version++
	now := time.Now()
	sqr.RegeneratedAt = &now
	sqr.RegeneratedBy = &byUser
	return sqr, nil
}

func (m *mockGateRepo) GetAttendance(studentID uint, date time.Time) (*models.Attendance, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := fmt.Sprintf("%d_%s", studentID, date.Format("2006-01-02"))
	att, ok := m.attendance[key]
	if !ok {
		return nil, nil
	}
	return att, nil
}

func (m *mockGateRepo) CreateAttendanceIfAbsent(att *models.Attendance) (*models.Attendance, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := fmt.Sprintf("%d_%s", att.StudentID, att.Date.Format("2006-01-02"))
	if existing, ok := m.attendance[key]; ok {
		return existing, false, nil
	}
	att.ID = uint(len(m.attendance) + 1)
	m.attendance[key] = att
	return att, true, nil
}

func (m *mockGateRepo) UpdateAbsentToPresent(id uint, newStatus string, checkInTime time.Time) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, att := range m.attendance {
		if att.ID == id {
			if att.Status == models.AttendanceStatusAbsent {
				att.Status = newStatus
				att.CheckInTime = &checkInTime
				return true, nil
			}
			return false, nil
		}
	}
	return false, nil
}

func (m *mockGateRepo) CreateScanLog(scanLog *models.GateScanLog) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.scanLogs = append(m.scanLogs, *scanLog)
	return nil
}

func (m *mockGateRepo) ListTodayCheckIns(date time.Time, classID, sectionID uint) ([]models.Attendance, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	dateStr := date.Format("2006-01-02")
	var res []models.Attendance
	for key, att := range m.attendance {
		if strings.HasSuffix(key, dateStr) {
			s := m.students[att.StudentID]
			if s == nil {
				continue
			}
			if classID > 0 && s.ClassID != classID {
				continue
			}
			if sectionID > 0 && s.SectionID != sectionID {
				continue
			}
			res = append(res, *att)
		}
	}
	return res, nil
}

func (m *mockGateRepo) CountExpectedStudents(classID, sectionID uint) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var count int64
	for _, s := range m.students {
		if s.User != nil && s.User.IsActive && !s.DeletedAt.Valid {
			if classID > 0 && s.ClassID != classID {
				continue
			}
			if sectionID > 0 && s.SectionID != sectionID {
				continue
			}
			count++
		}
	}
	return count, nil
}

func (m *mockGateRepo) ListStudentsForCards(classID, sectionID uint) ([]models.Student, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var res []models.Student
	for _, s := range m.students {
		if s.User != nil && s.User.IsActive && !s.DeletedAt.Valid {
			if classID > 0 && s.ClassID != classID {
				continue
			}
			if sectionID > 0 && s.SectionID != sectionID {
				continue
			}
			res = append(res, *s)
		}
	}
	return res, nil
}

func (m *mockGateRepo) GetClassLookups() ([]services.ClassLookupOption, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return []services.ClassLookupOption{
		{ClassID: 1, ClassName: "Class 10", SectionID: 1, SectionName: "A", StudentCount: 1},
	}, nil
}

func setupTestGateRouter(repo *mockGateRepo, cfg services.GateConfig) (*gin.Engine, *GateHandler) {
	gin.SetMode(gin.TestMode)
	r := gin.New()

	svc := services.NewGateService(repo, cfg)
	svc.SetAlertFunc(func(db *gorm.DB, studentID uint, arrivedAt time.Time) error {
		return nil
	})
	handler := NewGateHandler(svc)

	api := r.Group("/api", middleware.AuthRequired(testGateJWTSecret))

	gateAndAdmin := api.Group("", middleware.RequireRole(models.RoleGateStaff, models.RoleAdmin))
	gateAndAdmin.POST("/attendance/scan", handler.ScanAttendance)
	gateAndAdmin.GET("/gate/today", handler.GetTodaySummary)

	adminOnly := api.Group("", middleware.RequireRole(models.RoleAdmin))
	adminOnly.GET("/gate/cards", handler.GetBatchCardsPDF)
	adminOnly.GET("/gate/lookups", handler.GetLookups)
	adminOnly.POST("/gate/qr/:student_id/regenerate", handler.RegenerateQR)

	api.GET("/gate/qr/:student_id", handler.GetStudentQR)
	api.GET("/gate/card/:student_id", handler.GetSingleCardPDF)
	api.GET("/gate/photo/:student_id", handler.GetPhoto)

	return r, handler
}

func createTestAuthHeader(userID uint, role string) string {
	tok, _ := utils.GenerateToken(userID, role, testGateJWTSecret, 2)
	return "Bearer " + tok
}

func TestGateHandler_ScanAttendance(t *testing.T) {
	repo := newMockGateRepo()
	cfg := services.GateConfig{
		QRSecret:            "test-gate-secret-key",
		QRPrefix:            "VP",
		GateTZ:              "Asia/Dhaka",
		Location:            time.FixedZone("Asia/Dhaka", 6*3600),
		GateHoursEnforced:   false,
		GateLateAfter:       "09:00",
		LateHour:            9,
		LateMinute:          0,
		ScanCooldownSeconds: 0,
	}

	// Student 1: Active student
	repo.students[1] = &models.Student{
		ID:         1,
		UserID:     101,
		RollNumber: "101",
		ClassID:    1,
		SectionID:  1,
		User:       &models.User{ID: 101, Name: "Rahim", Role: models.RoleStudent, IsActive: true},
		Class:      &models.Class{ID: 1, Name: "Class 10"},
		Section:    &models.Section{ID: 1, Name: "A"},
	}

	// Student 2: Inactive student
	repo.students[2] = &models.Student{
		ID:         2,
		UserID:     102,
		RollNumber: "102",
		User:       &models.User{ID: 102, Name: "Karim", Role: models.RoleStudent, IsActive: false},
	}

	router, _ := setupTestGateRouter(repo, cfg)

	token1, _ := services.GenerateToken(1, 1, cfg.QRSecret, cfg.QRPrefix)
	token2, _ := services.GenerateToken(2, 1, cfg.QRSecret, cfg.QRPrefix)

	// 1. Success scan with gate_staff role
	t.Run("Gate Staff Scan 200 OK checked_in", func(t *testing.T) {
		body, _ := json.Marshal(map[string]string{"token": token1})
		req, _ := http.NewRequest(http.MethodPost, "/api/attendance/scan", bytes.NewReader(body))
		req.Header.Set("Authorization", createTestAuthHeader(200, models.RoleGateStaff))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
		}

		var res map[string]interface{}
		_ = json.Unmarshal(w.Body.Bytes(), &res)
		if res["result"] != "checked_in" {
			t.Errorf("expected result checked_in, got %v", res["result"])
		}
		if res["status"] == "" {
			t.Errorf("expected status present or late, got empty")
		}
	})

	// 2. Scan again -> already_checked_in
	t.Run("Scan again returns 200 already_checked_in", func(t *testing.T) {
		body, _ := json.Marshal(map[string]string{"token": token1})
		req, _ := http.NewRequest(http.MethodPost, "/api/attendance/scan", bytes.NewReader(body))
		req.Header.Set("Authorization", createTestAuthHeader(200, models.RoleGateStaff))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", w.Code)
		}
		var res map[string]interface{}
		_ = json.Unmarshal(w.Body.Bytes(), &res)
		if res["result"] != "already_checked_in" {
			t.Errorf("expected already_checked_in, got %v", res["result"])
		}
	})

	// 3. Scan inactive student -> 422
	t.Run("Scan inactive student returns 422", func(t *testing.T) {
		body, _ := json.Marshal(map[string]string{"token": token2})
		req, _ := http.NewRequest(http.MethodPost, "/api/attendance/scan", bytes.NewReader(body))
		req.Header.Set("Authorization", createTestAuthHeader(200, models.RoleGateStaff))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		if w.Code != http.StatusUnprocessableEntity {
			t.Fatalf("expected 422, got %d: %s", w.Code, w.Body.String())
		}
		var res map[string]interface{}
		_ = json.Unmarshal(w.Body.Bytes(), &res)
		if res["result"] != "inactive_student" {
			t.Errorf("expected result inactive_student, got %v", res["result"])
		}
	})

	// 4. Invalid token signature -> 422
	t.Run("Invalid signature returns 422 invalid_token", func(t *testing.T) {
		body, _ := json.Marshal(map[string]string{"token": "VP-1.1.badbadbadbadbadbadbadbadbadbadbadbadbadbad"})
		req, _ := http.NewRequest(http.MethodPost, "/api/attendance/scan", bytes.NewReader(body))
		req.Header.Set("Authorization", createTestAuthHeader(200, models.RoleGateStaff))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		if w.Code != http.StatusUnprocessableEntity {
			t.Fatalf("expected 422, got %d: %s", w.Code, w.Body.String())
		}
	})

	// 5. Empty token or oversized body -> 400
	t.Run("Empty token returns 400", func(t *testing.T) {
		body, _ := json.Marshal(map[string]string{"token": ""})
		req, _ := http.NewRequest(http.MethodPost, "/api/attendance/scan", bytes.NewReader(body))
		req.Header.Set("Authorization", createTestAuthHeader(200, models.RoleGateStaff))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		if w.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d", w.Code)
		}
	})

	t.Run("Oversized body > 4KB returns 400", func(t *testing.T) {
		hugePayload := map[string]string{
			"token": token1,
			"extra": strings.Repeat("A", 5000),
		}
		body, _ := json.Marshal(hugePayload)
		req, _ := http.NewRequest(http.MethodPost, "/api/attendance/scan", bytes.NewReader(body))
		req.Header.Set("Authorization", createTestAuthHeader(200, models.RoleGateStaff))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		if w.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d", w.Code)
		}
	})

	// 6. Non-gate-staff (e.g. Student) role forbidden -> 403
	t.Run("Student role scanning returns 403", func(t *testing.T) {
		body, _ := json.Marshal(map[string]string{"token": token1})
		req, _ := http.NewRequest(http.MethodPost, "/api/attendance/scan", bytes.NewReader(body))
		req.Header.Set("Authorization", createTestAuthHeader(101, models.RoleStudent))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		if w.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d", w.Code)
		}
	})
}

func TestGateHandler_RateLimiter(t *testing.T) {
	repo := newMockGateRepo()
	cfg := services.GateConfig{
		QRSecret:          "test-gate-secret-key",
		QRPrefix:          "VP",
		Location:          time.FixedZone("Asia/Dhaka", 6*3600),
		GateHoursEnforced: false,
	}
	repo.students[1] = &models.Student{
		ID:         1,
		UserID:     101,
		User:       &models.User{ID: 101, Name: "Rahim", Role: models.RoleStudent, IsActive: true},
		RollNumber: "101",
	}

	router, handler := setupTestGateRouter(repo, cfg)
	// Set rate limiter to capacity 2 tokens for easy test
	handler.SetRateLimiter(NewGateRateLimiter(1.0, 2.0))

	token1, _ := services.GenerateToken(1, 1, cfg.QRSecret, cfg.QRPrefix)
	body, _ := json.Marshal(map[string]string{"token": token1})

	// First 2 requests should succeed (status 200)
	for i := 0; i < 2; i++ {
		req, _ := http.NewRequest(http.MethodPost, "/api/attendance/scan", bytes.NewReader(body))
		req.Header.Set("Authorization", createTestAuthHeader(999, models.RoleAdmin))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("request %d expected 200, got %d", i+1, w.Code)
		}
	}

	// 3rd rapid request should return 429 Too Many Requests
	req, _ := http.NewRequest(http.MethodPost, "/api/attendance/scan", bytes.NewReader(body))
	req.Header.Set("Authorization", createTestAuthHeader(999, models.RoleAdmin))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 Too Many Requests, got %d: %s", w.Code, w.Body.String())
	}
}

func TestGateHandler_GateClosed(t *testing.T) {
	repo := newMockGateRepo()
	cfg := services.GateConfig{
		QRSecret:          "test-gate-secret-key",
		QRPrefix:          "VP",
		Location:          time.FixedZone("Asia/Dhaka", 6*3600),
		GateHoursEnforced: true,
		GateOpenFrom:      "07:00",
		GateOpenUntil:     "07:01", // ultra short window unlikely to be now
		OpenHour:          7,
		OpenMinute:        0,
		CloseHour:         7,
		CloseMinute:       1,
	}
	repo.students[1] = &models.Student{
		ID:         1,
		UserID:     101,
		User:       &models.User{ID: 101, Name: "Rahim", Role: models.RoleStudent, IsActive: true},
		RollNumber: "101",
	}

	router, _ := setupTestGateRouter(repo, cfg)
	token1, _ := services.GenerateToken(1, 1, cfg.QRSecret, cfg.QRPrefix)
	body, _ := json.Marshal(map[string]string{"token": token1})

	req, _ := http.NewRequest(http.MethodPost, "/api/attendance/scan", bytes.NewReader(body))
	req.Header.Set("Authorization", createTestAuthHeader(200, models.RoleGateStaff))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	// Since current time is outside 07:00-07:01, it must return 409 Conflict
	if w.Code != http.StatusConflict {
		t.Fatalf("expected 409 Conflict for gate closed, got %d: %s", w.Code, w.Body.String())
	}
	var res map[string]interface{}
	_ = json.Unmarshal(w.Body.Bytes(), &res)
	if res["result"] != "gate_closed" {
		t.Errorf("expected result 'gate_closed', got %v", res["result"])
	}
}

func TestGateHandler_GetStudentQRAndCards(t *testing.T) {
	repo := newMockGateRepo()
	cfg := services.GateConfig{
		QRSecret:   "test-gate-secret-key",
		QRPrefix:   "VP",
		SchoolName: "Bidya High School",
		Location:   time.FixedZone("Asia/Dhaka", 6*3600),
	}

	repo.students[1] = &models.Student{
		ID:         1,
		UserID:     101,
		RollNumber: "101",
		ClassID:    1,
		SectionID:  1,
		User:       &models.User{ID: 101, Name: "Rahim", Role: models.RoleStudent, IsActive: true},
		Class:      &models.Class{ID: 1, Name: "Class 10"},
		Section:    &models.Section{ID: 1, Name: "A"},
	}

	repo.students[2] = &models.Student{
		ID:         2,
		UserID:     102,
		RollNumber: "102",
		ClassID:    1,
		SectionID:  1,
		User:       &models.User{ID: 102, Name: "Karim", Role: models.RoleStudent, IsActive: true},
		Class:      &models.Class{ID: 1, Name: "Class 10"},
		Section:    &models.Section{ID: 1, Name: "A"},
	}

	router, _ := setupTestGateRouter(repo, cfg)

	// Admin accesses student 1 QR JSON
	t.Run("Admin gets student QR JSON", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodGet, "/api/gate/qr/1", nil)
		req.Header.Set("Authorization", createTestAuthHeader(1, models.RoleAdmin))
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
		}
		var res map[string]interface{}
		_ = json.Unmarshal(w.Body.Bytes(), &res)
		if res["student_id"] != float64(1) || res["token"] == "" {
			t.Errorf("unexpected response: %v", res)
		}
	})

	// Admin accesses student 1 QR PNG
	t.Run("Admin gets student QR PNG", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodGet, "/api/gate/qr/1?format=png", nil)
		req.Header.Set("Authorization", createTestAuthHeader(1, models.RoleAdmin))
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", w.Code)
		}
		if w.Header().Get("Content-Type") != "image/png" {
			t.Errorf("expected Content-Type image/png, got %s", w.Header().Get("Content-Type"))
		}
	})

	// Student 1 accesses own QR -> 200
	t.Run("Student accesses own QR", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodGet, "/api/gate/qr/1", nil)
		req.Header.Set("Authorization", createTestAuthHeader(101, models.RoleStudent))
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", w.Code)
		}
	})

	// Student 1 tries to access student 2 QR -> 403 Forbidden
	t.Run("Student accesses another student QR returns 403", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodGet, "/api/gate/qr/2", nil)
		req.Header.Set("Authorization", createTestAuthHeader(101, models.RoleStudent))
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		if w.Code != http.StatusForbidden {
			t.Fatalf("expected 403 Forbidden, got %d", w.Code)
		}
	})

	// Teacher or GateStaff accessing QR endpoint -> 403 Forbidden
	t.Run("Teacher accessing QR endpoint returns 403", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodGet, "/api/gate/qr/1", nil)
		req.Header.Set("Authorization", createTestAuthHeader(300, models.RoleTeacher))
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		if w.Code != http.StatusForbidden {
			t.Fatalf("expected 403 Forbidden, got %d", w.Code)
		}
	})

	// Single Card PDF download
	t.Run("Admin downloads single card PDF", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodGet, "/api/gate/card/1", nil)
		req.Header.Set("Authorization", createTestAuthHeader(1, models.RoleAdmin))
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", w.Code)
		}
		if w.Header().Get("Content-Type") != "application/pdf" {
			t.Errorf("expected Content-Type application/pdf, got %s", w.Header().Get("Content-Type"))
		}
	})

	// Batch Cards PDF download
	t.Run("Admin downloads batch cards PDF", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodGet, "/api/gate/cards?class_id=1", nil)
		req.Header.Set("Authorization", createTestAuthHeader(1, models.RoleAdmin))
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
		}
		if w.Header().Get("Content-Type") != "application/pdf" {
			t.Errorf("expected application/pdf, got %s", w.Header().Get("Content-Type"))
		}
	})

	// Batch Cards without class_id -> 400
	t.Run("Batch cards missing class_id returns 400", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodGet, "/api/gate/cards", nil)
		req.Header.Set("Authorization", createTestAuthHeader(1, models.RoleAdmin))
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		if w.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d", w.Code)
		}
	})
}

func TestGateHandler_RegenerateQR(t *testing.T) {
	repo := newMockGateRepo()
	cfg := services.GateConfig{
		QRSecret:          "test-gate-secret-key",
		QRPrefix:          "VP",
		Location:          time.FixedZone("Asia/Dhaka", 6*3600),
		GateHoursEnforced: false,
	}

	repo.students[1] = &models.Student{
		ID:         1,
		UserID:     101,
		RollNumber: "101",
		User:       &models.User{ID: 101, Name: "Rahim", Role: models.RoleStudent, IsActive: true},
	}

	router, _ := setupTestGateRouter(repo, cfg)

	// Step 1: Initial token v1 works
	tokenV1, _ := services.GenerateToken(1, 1, cfg.QRSecret, cfg.QRPrefix)

	// Step 2: Admin regenerates QR
	req, _ := http.NewRequest(http.MethodPost, "/api/gate/qr/1/regenerate", nil)
	req.Header.Set("Authorization", createTestAuthHeader(1, models.RoleAdmin))
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var regenRes map[string]interface{}
	_ = json.Unmarshal(w.Body.Bytes(), &regenRes)
	if regenRes["version"] != float64(2) {
		t.Errorf("expected version 2, got %v", regenRes["version"])
	}
	newTok := regenRes["token"].(string)

	// Step 3: Old token v1 now fails with 422 revoked_card
	bodyV1, _ := json.Marshal(map[string]string{"token": tokenV1})
	scanReq, _ := http.NewRequest(http.MethodPost, "/api/attendance/scan", bytes.NewReader(bodyV1))
	scanReq.Header.Set("Authorization", createTestAuthHeader(200, models.RoleGateStaff))
	scanReq.Header.Set("Content-Type", "application/json")
	scanW := httptest.NewRecorder()
	router.ServeHTTP(scanW, scanReq)

	if scanW.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for revoked token, got %d: %s", scanW.Code, scanW.Body.String())
	}
	var scanRes map[string]interface{}
	_ = json.Unmarshal(scanW.Body.Bytes(), &scanRes)
	if scanRes["result"] != "revoked_card" {
		t.Errorf("expected revoked_card result, got %v", scanRes["result"])
	}

	// Step 4: New token v2 succeeds
	bodyV2, _ := json.Marshal(map[string]string{"token": newTok})
	scanReq2, _ := http.NewRequest(http.MethodPost, "/api/attendance/scan", bytes.NewReader(bodyV2))
	scanReq2.Header.Set("Authorization", createTestAuthHeader(200, models.RoleGateStaff))
	scanReq2.Header.Set("Content-Type", "application/json")
	scanW2 := httptest.NewRecorder()
	router.ServeHTTP(scanW2, scanReq2)

	if scanW2.Code != http.StatusOK {
		t.Fatalf("expected 200 for new token, got %d: %s", scanW2.Code, scanW2.Body.String())
	}
}

func TestGateHandler_TodaySummaryAndLookups(t *testing.T) {
	repo := newMockGateRepo()
	cfg := services.GateConfig{
		QRSecret:          "test-gate-secret-key",
		QRPrefix:          "VP",
		Location:          time.FixedZone("Asia/Dhaka", 6*3600),
		GateHoursEnforced: false,
	}

	repo.students[1] = &models.Student{
		ID:         1,
		UserID:     101,
		RollNumber: "101",
		ClassID:    1,
		SectionID:  1,
		User:       &models.User{ID: 101, Name: "Rahim", Role: models.RoleStudent, IsActive: true},
	}

	router, _ := setupTestGateRouter(repo, cfg)

	// Today Summary
	t.Run("GetTodaySummary 200 OK", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodGet, "/api/gate/today", nil)
		req.Header.Set("Authorization", createTestAuthHeader(200, models.RoleGateStaff))
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
		}
		var res map[string]interface{}
		_ = json.Unmarshal(w.Body.Bytes(), &res)
		if res["total_enrolled"] == nil || res["not_arrived"] == nil {
			t.Errorf("missing summary counters in: %v", res)
		}
	})

	// Lookups
	t.Run("GetLookups 200 OK for Admin", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodGet, "/api/gate/lookups", nil)
		req.Header.Set("Authorization", createTestAuthHeader(1, models.RoleAdmin))
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
		}
	})
}

func TestGateHandler_GetPhotoSecurity(t *testing.T) {
	repo := newMockGateRepo()
	cfg := services.GateConfig{
		QRSecret: "test-gate-secret-key",
		Location: time.FixedZone("Asia/Dhaka", 6*3600),
	}

	// Create a temp test photo file
	tmpDir := t.TempDir()
	photoPath := filepath.Join(tmpDir, "student.jpg")
	_ = os.WriteFile(photoPath, []byte("fake-jpeg-data"), 0644)

	repo.students[1] = &models.Student{
		ID:         1,
		UserID:     101,
		Photo:      photoPath,
		User:       &models.User{ID: 101, Name: "Rahim", Role: models.RoleStudent, IsActive: true},
		RollNumber: "101",
	}

	repo.students[2] = &models.Student{
		ID:         2,
		UserID:     102,
		Photo:      "../../../../etc/passwd",
		User:       &models.User{ID: 102, Name: "Karim", Role: models.RoleStudent, IsActive: true},
		RollNumber: "102",
	}

	router, _ := setupTestGateRouter(repo, cfg)

	t.Run("Admin gets valid student photo", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodGet, "/api/gate/photo/1", nil)
		req.Header.Set("Authorization", createTestAuthHeader(1, models.RoleAdmin))
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
		}
	})

	t.Run("Path traversal attempt is rejected", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodGet, "/api/gate/photo/2", nil)
		req.Header.Set("Authorization", createTestAuthHeader(1, models.RoleAdmin))
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		if w.Code != http.StatusBadRequest && w.Code != http.StatusNotFound {
			t.Fatalf("expected 400 or 404 for traversal attempt, got %d", w.Code)
		}
	})

	t.Run("Student 1 accessing Student 2 photo returns 403", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodGet, "/api/gate/photo/2", nil)
		req.Header.Set("Authorization", createTestAuthHeader(101, models.RoleStudent))
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		if w.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d", w.Code)
		}
	})
}
