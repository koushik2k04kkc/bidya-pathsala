package handlers

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/middleware"
	"github.com/user/vidya-pathsala/internal/models"
	"github.com/user/vidya-pathsala/internal/services"
	"github.com/user/vidya-pathsala/internal/utils"
)

const testYearlySecret = "test-yearly-jwt-secret"

type mockYearlyRepo struct {
	sessions  []string
	snapshots []models.YearlyReport
	nextID    uint
}

func (m *mockYearlyRepo) GetDistinctSessions() ([]string, error) { return m.sessions, nil }
func (m *mockYearlyRepo) GetLatestSnapshot(session string) (*models.YearlyReport, error) {
	for i := len(m.snapshots) - 1; i >= 0; i-- {
		if m.snapshots[i].Session == session {
			cp := m.snapshots[i]
			return &cp, nil
		}
	}
	return nil, nil
}
func (m *mockYearlyRepo) GetSnapshotByID(id uint) (*models.YearlyReport, error) {
	for _, s := range m.snapshots {
		if s.ID == id {
			cp := s
			return &cp, nil
		}
	}
	return nil, services.ErrYearlyReportNotFound
}
func (m *mockYearlyRepo) SaveSnapshot(report *models.YearlyReport) error {
	m.nextID++
	report.ID = m.nextID
	m.snapshots = append(m.snapshots, *report)
	return nil
}
func (m *mockYearlyRepo) ListSnapshots(limit int) ([]models.YearlyReport, error) {
	return m.snapshots, nil
}
func (m *mockYearlyRepo) ListClassesInSession(session string) ([]models.Class, error) {
	return nil, nil
}
func (m *mockYearlyRepo) ListPublishedMeritKeys(session string) ([]services.PublishedMeritKey, error) {
	return nil, nil
}
func (m *mockYearlyRepo) GetEnrollmentAggs(endYear, startYear int) ([]services.EnrollmentClassSectionRow, error) {
	return []services.EnrollmentClassSectionRow{
		{ClassID: 1, ClassName: "Class 10", SectionID: 1, SectionName: "Section A", Total: 20, MaleCount: 10, FemaleCount: 10, NewAdmissions: 4},
	}, nil
}
func (m *mockYearlyRepo) GetAttendanceAggs(startDate, endDate time.Time, tz string, threshold float64) (services.AttendanceOverallRow, []services.AttendanceMonthRow, []services.AttendanceClassRow, []services.AttendanceBelow75Row, error) {
	return services.AttendanceOverallRow{TotalRecords: 100, PresentCount: 92, AbsentCount: 8}, nil, nil, nil, nil
}
func (m *mockYearlyRepo) GetFeeAggs(startYear, endYear int) (services.FeeTotalsRow, []services.FeeMonthRow, int, []services.FeeDueStudentRow, error) {
	return services.FeeTotalsRow{TotalInvoices: 10, PaidInvoices: 9, DueInvoices: 1, TotalBilled: 5000, TotalCollected: 4500}, nil, 1, nil, nil
}
func (m *mockYearlyRepo) GetAlertAggs(startDate, endDate time.Time) ([]services.AlertAggRow, error) {
	return nil, nil
}
func (m *mockYearlyRepo) GetVisitorAggs(startDate, endDate time.Time, now time.Time, maxStayHours int) (services.VisitorAggRow, error) {
	return services.VisitorAggRow{}, nil
}

func TestYearlyReportHandlers_AdminOnlyResponsesAndPDF(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()

	meritSvc := services.NewMeritService(newMockMeritRepo(), services.LoadMeritConfig())
	analyticsSvc := services.NewAnalyticsService(&mockAnalyticsRepo{}, meritSvc, services.LoadAnalyticsConfig())
	yRepo := &mockYearlyRepo{sessions: []string{"2026"}}
	svc := services.NewYearlyReportService(yRepo, meritSvc, analyticsSvc, services.LoadYearlyReportConfig())
	h := NewYearlyReportHandler(svc)

	api := r.Group("/api", middleware.AuthRequired(testYearlySecret))
	adminOnly := api.Group("", middleware.RequireRole(models.RoleAdmin))
	adminOnly.GET("/yearly-report/lookups", h.GetLookups)
	adminOnly.GET("/yearly-report/history", h.GetHistory)
	adminOnly.GET("/yearly-report/pdf", h.ExportPDF)
	adminOnly.GET("/yearly-report", h.GetReport)

	adminTok, _ := utils.GenerateToken(1, models.RoleAdmin, testYearlySecret, 1)
	teacherTok, _ := utils.GenerateToken(20, models.RoleTeacher, testYearlySecret, 1)
	studentTok, _ := utils.GenerateToken(30, models.RoleStudent, testYearlySecret, 1)
	gateTok, _ := utils.GenerateToken(40, models.RoleGateStaff, testYearlySecret, 1)

	cases := []struct {
		name   string
		path   string
		token  string
		status int
		isPDF  bool
	}{
		{"Admin lookups ok", "/api/yearly-report/lookups", adminTok, http.StatusOK, false},
		{"Admin report ok", "/api/yearly-report?session=2026", adminTok, http.StatusOK, false},
		{"Admin history ok", "/api/yearly-report/history", adminTok, http.StatusOK, false},
		{"Admin PDF ok", "/api/yearly-report/pdf?session=2026", adminTok, http.StatusOK, true},
		{"Missing session -> 400", "/api/yearly-report", adminTok, http.StatusBadRequest, false},
		{"Invalid session -> 400", "/api/yearly-report?session=abc", adminTok, http.StatusBadRequest, false},
		{"Missing report_id -> 404", "/api/yearly-report?report_id=999", adminTok, http.StatusNotFound, false},
		{"PDF missing report_id -> 404", "/api/yearly-report/pdf?report_id=999", adminTok, http.StatusNotFound, false},
		{"Teacher forbidden on report", "/api/yearly-report?session=2026", teacherTok, http.StatusForbidden, false},
		{"Teacher forbidden on lookups", "/api/yearly-report/lookups", teacherTok, http.StatusForbidden, false},
		{"Student forbidden on report", "/api/yearly-report?session=2026", studentTok, http.StatusForbidden, false},
		{"Gate staff forbidden on pdf", "/api/yearly-report/pdf?session=2026", gateTok, http.StatusForbidden, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			req.Header.Set("Authorization", "Bearer "+tc.token)
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			if rec.Code != tc.status {
				t.Fatalf("expected status %d, got %d (body: %s)", tc.status, rec.Code, rec.Body.String())
			}
			if tc.isPDF {
				if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "application/pdf") {
					t.Fatalf("expected application/pdf content-type, got %q", ct)
				}
				if !bytes.HasPrefix(rec.Body.Bytes(), []byte("%PDF")) {
					t.Fatalf("expected PDF bytes starting with %%PDF")
				}
			}
		})
	}
}
