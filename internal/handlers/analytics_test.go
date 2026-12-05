package handlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/middleware"
	"github.com/user/vidya-pathsala/internal/models"
	"github.com/user/vidya-pathsala/internal/services"
	"github.com/user/vidya-pathsala/internal/utils"
)

const testAnalyticsSecret = "test-analytics-jwt-secret"

type mockAnalyticsRepo struct {
	classes map[uint]models.Class
	rows    []services.StudentSubjectAggRow
}

func (m *mockAnalyticsRepo) GetClass(cid uint) (*models.Class, error) {
	c, ok := m.classes[cid]
	if !ok {
		return nil, services.ErrMeritClassNotFound
	}
	return &c, nil
}
func (m *mockAnalyticsRepo) GetStudentSubjectAggregates(cid uint, session, examType string, sectionID uint) ([]services.StudentSubjectAggRow, error) {
	if cid != 1 {
		return nil, nil
	}
	return m.rows, nil
}
func (m *mockAnalyticsRepo) GetSubjectSQLStats(cid uint, session, examType string, sectionID uint) ([]services.SubjectSQLAggRow, error) {
	if cid != 1 {
		return nil, nil
	}
	return []services.SubjectSQLAggRow{{
		SubjectID: 1, SubjectName: "Math", SubjectCode: "MAT", Appeared: 1, FailedCount: 0, AvgPercentage: 90, HighestPercentage: 90, LowestPercentage: 90,
	}}, nil
}
func (m *mockAnalyticsRepo) FindPreviousSession(cid uint, curr string) (string, error) {
	return "", nil
}

func TestAnalyticsHandlers_PermissionsAndResponses(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()

	meritRepo := newMockMeritRepo() // teacher 20 assigned to class 1 only, not class 2
	meritSvc := services.NewMeritService(meritRepo, services.LoadMeritConfig())
	aRepo := &mockAnalyticsRepo{
		classes: map[uint]models.Class{
			1: {ID: 1, Name: "Class 10", Sections: []models.Section{{ID: 1, Name: "Section A", ClassID: 1}}},
			2: {ID: 2, Name: "Class 9"},
		},
		rows: []services.StudentSubjectAggRow{
			{StudentID: 1, SectionID: 1, SectionName: "Section A", SubjectID: 1, SubjectName: "Math", SubjectCode: "MAT", TotalMarks: 90, TotalFull: 100},
		},
	}
	aSvc := services.NewAnalyticsService(aRepo, meritSvc, services.LoadAnalyticsConfig())
	h := NewAnalyticsHandler(aSvc)

	api := r.Group("/api", middleware.AuthRequired(testAnalyticsSecret))
	staff := api.Group("", middleware.RequireRole(models.RoleAdmin, models.RoleTeacher))
	staff.GET("/analytics/lookups", h.GetLookups)
	staff.GET("/analytics/overview", h.GetOverview)
	staff.GET("/analytics/subjects", h.GetSubjects)
	staff.GET("/analytics/distribution", h.GetDistribution)
	staff.GET("/analytics/sections", h.GetSections)
	staff.GET("/analytics/trend", h.GetTrend)
	staff.GET("/analytics/export.csv", h.ExportCSV)

	adminTok, _ := utils.GenerateToken(1, models.RoleAdmin, testAnalyticsSecret, 1)
	teacherTok, _ := utils.GenerateToken(20, models.RoleTeacher, testAnalyticsSecret, 1)
	studentTok, _ := utils.GenerateToken(30, models.RoleStudent, testAnalyticsSecret, 1)
	gateTok, _ := utils.GenerateToken(40, models.RoleGateStaff, testAnalyticsSecret, 1)

	req := func(path, tok string) *httptest.ResponseRecorder {
		httpReq, _ := http.NewRequest("GET", path, nil)
		httpReq.Header.Set("Authorization", "Bearer "+tok)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httpReq)
		return w
	}

	// Students & gate_staff get 403 on all analytics endpoints
	for _, ep := range []string{
		"/api/analytics/lookups",
		"/api/analytics/overview?class_id=1&session=2026",
		"/api/analytics/subjects?class_id=1&session=2026",
		"/api/analytics/distribution?class_id=1&session=2026",
		"/api/analytics/sections?class_id=1&session=2026",
		"/api/analytics/trend?class_id=1&session=2026",
		"/api/analytics/export.csv?class_id=1&session=2026",
	} {
		if w := req(ep, studentTok); w.Code != http.StatusForbidden {
			t.Errorf("student on %s: expected 403, got %d", ep, w.Code)
		}
		if w := req(ep, gateTok); w.Code != http.StatusForbidden {
			t.Errorf("gate_staff on %s: expected 403, got %d", ep, w.Code)
		}
	}

	// Unassigned teacher (class 2) gets 403; assigned teacher (class 1) gets 200
	if w := req("/api/analytics/overview?class_id=2&session=2026", teacherTok); w.Code != http.StatusForbidden {
		t.Errorf("unassigned teacher expected 403, got %d", w.Code)
	}
	if w := req("/api/analytics/overview?class_id=1&session=2026", teacherTok); w.Code != http.StatusOK {
		t.Errorf("assigned teacher expected 200, got %d", w.Code)
	}

	// Admin 200 across all endpoints + CSV content
	for _, ep := range []string{
		"/api/analytics/lookups",
		"/api/analytics/overview?class_id=1&session=2026",
		"/api/analytics/subjects?class_id=1&session=2026",
		"/api/analytics/distribution?class_id=1&session=2026",
		"/api/analytics/sections?class_id=1&session=2026",
		"/api/analytics/trend?class_id=1&session=2026",
	} {
		if w := req(ep, adminTok); w.Code != http.StatusOK {
			t.Errorf("admin on %s: expected 200, got %d (%s)", ep, w.Code, w.Body.String())
		}
	}

	wCSV := req("/api/analytics/export.csv?class_id=1&session=2026", adminTok)
	if wCSV.Code != http.StatusOK || !strings.Contains(wCSV.Body.String(), "DifficultyRank") {
		t.Errorf("expected CSV export 200 with headers, got %d", wCSV.Code)
	}
}
