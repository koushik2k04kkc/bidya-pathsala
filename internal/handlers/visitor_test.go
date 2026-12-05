package handlers

import (
	"bytes"
	"encoding/json"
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

const testVisitorSecret = "test-visitor-handler-secret"

type mockVisRepo struct {
	mu       sync.Mutex
	visitors map[string]*models.Visitor
	passes   map[uint]*models.VisitorPass
	nextID   uint
}

func newMockVisRepo() *mockVisRepo {
	return &mockVisRepo{
		visitors: make(map[string]*models.Visitor),
		passes:   make(map[uint]*models.VisitorPass),
		nextID:   1,
	}
}
func (m *mockVisRepo) UpsertVisitorByPhone(v *models.Visitor) (*models.Visitor, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if ex, ok := m.visitors[v.Phone]; ok {
		return ex, nil
	}
	cp := *v
	cp.ID = uint(len(m.visitors) + 1)
	m.visitors[cp.Phone] = &cp
	return &cp, nil
}
func (m *mockVisRepo) CreatePass(p *models.VisitorPass) (*models.VisitorPass, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := *p
	cp.ID = m.nextID
	m.nextID++
	cp.PassNumber = models.FormatVisitorPassNumber(cp.ValidFrom.Year(), cp.ID)
	for _, v := range m.visitors {
		if v.ID == cp.VisitorID {
			cp.Visitor = v
		}
	}
	m.passes[cp.ID] = &cp
	return &cp, nil
}
func (m *mockVisRepo) GetPass(id uint) (*models.VisitorPass, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.passes[id]
	if !ok {
		return nil, services.ErrVisitorPassNotFound
	}
	cp := *p
	return &cp, nil
}
func (m *mockVisRepo) ListPasses(f services.VisitorPassFilter) ([]models.VisitorPass, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []models.VisitorPass
	for _, p := range m.passes {
		out = append(out, *p)
	}
	return out, int64(len(out)), nil
}
func (m *mockVisRepo) TransitionPassStatus(id uint, from, to string, ver int, in, out *time.Time) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.passes[id]
	if !ok || p.Status != from || p.Version != ver {
		return false, nil
	}
	p.Status = to
	p.CheckedInAt = in
	p.CheckedOutAt = out
	return true, nil
}
func (m *mockVisRepo) CancelPass(id uint) (*models.VisitorPass, error) {
	return m.GetPass(id)
}
func (m *mockVisRepo) RegeneratePass(id uint) (*models.VisitorPass, error) {
	return m.GetPass(id)
}
func (m *mockVisRepo) CreateLog(l *models.VisitorLog) error                 { return nil }
func (m *mockVisRepo) GetPassLogs(id uint) ([]models.VisitorLog, error)  { return nil, nil }
func (m *mockVisRepo) ListCurrentlyInside() ([]models.VisitorPass, error) { return nil, nil }
func (m *mockVisRepo) GetTodayMetrics(s, e time.Time) (int64, int64, int64, int64, int64, []models.VisitorLog, error) {
	return 1, 0, 0, 0, 0, nil, nil
}
func (m *mockVisRepo) ListHosts() ([]services.VisitorLookupOption, []services.VisitorLookupOption, error) {
	return nil, nil, nil
}

func TestVisitorHandlers_PermissionsIssuePDFAndScan(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()

	cfg := services.VisitorConfig{
		GateTZ:            "Asia/Dhaka",
		Location:          time.FixedZone("Asia/Dhaka", 6*3600),
		QRSecret:          "handler-visitor-qr-secret",
		DefaultValidHours: 8,
		MaxStayHours:      4,
		CooldownSeconds:   5,
		SchoolName:        "Bidya Pathsala",
	}
	svc := services.NewVisitorService(newMockVisRepo(), cfg)
	h := NewVisitorHandler(svc)

	api := r.Group("/api", middleware.AuthRequired(testVisitorSecret))
	staff := api.Group("", middleware.RequireRole(models.RoleAdmin, models.RoleGateStaff))
	staff.POST("/visitors/passes", h.IssuePass)
	staff.GET("/visitors/passes", h.ListPasses)
	staff.GET("/visitors/passes/:id/pdf", h.GetPassPDF)
	staff.POST("/visitors/scan", h.Scan)
	staff.GET("/visitors/today", h.GetToday)
	api.GET("/visitors/export.csv", middleware.RequireRole(models.RoleAdmin), h.ExportCSV)

	adminTok, _ := utils.GenerateToken(1, models.RoleAdmin, testVisitorSecret, 1)
	gateTok, _ := utils.GenerateToken(2, models.RoleGateStaff, testVisitorSecret, 1)
	teacherTok, _ := utils.GenerateToken(3, models.RoleTeacher, testVisitorSecret, 1)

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

	// Teacher rejected (403); gate_staff & admin allowed
	if w := do("GET", "/api/visitors/today", teacherTok, ""); w.Code != http.StatusForbidden {
		t.Errorf("expected 403 for teacher, got %d", w.Code)
	}
	if w := do("GET", "/api/visitors/export.csv", gateTok, ""); w.Code != http.StatusForbidden {
		t.Errorf("expected 403 for gate_staff on CSV export, got %d", w.Code)
	}

	// Gate staff issues pass
	wIssue := do("POST", "/api/visitors/passes", gateTok, `{
		"name":"Visitor A","phone":"01700112233","id_type":"NID","id_number":"9999888877776666",
		"purpose":"Admissions","host_type":"office","host_note":"Front Desk"
	}`)
	if wIssue.Code != http.StatusCreated {
		t.Fatalf("expected 201 issuing pass, got %d (%s)", wIssue.Code, wIssue.Body.String())
	}
	if strings.Contains(wIssue.Body.String(), "9999888877776666") {
		t.Fatalf("full ID number leaked in HTTP response")
	}
	var resMap map[string]map[string]interface{}
	_ = json.Unmarshal(wIssue.Body.Bytes(), &resMap)
	tok := resMap["pass"]["token"].(string)

	// Gate staff downloads PDF & scans token
	if wPDF := do("GET", "/api/visitors/passes/1/pdf", gateTok, ""); wPDF.Code != http.StatusOK || !strings.HasPrefix(wPDF.Body.String(), "%PDF") {
		t.Errorf("expected A6 PDF 200, got %d", wPDF.Code)
	}
	if wScan := do("POST", "/api/visitors/scan", gateTok, `{"token":"`+tok+`"}`); wScan.Code != http.StatusOK {
		t.Errorf("expected 200 check-in scan, got %d (%s)", wScan.Code, wScan.Body.String())
	}

	// Admin exports CSV -> 200
	if wCSV := do("GET", "/api/visitors/export.csv", adminTok, ""); wCSV.Code != http.StatusOK || !strings.Contains(wCSV.Body.String(), "Pass Number") {
		t.Errorf("expected 200 CSV export for admin, got %d", wCSV.Code)
	}
}
