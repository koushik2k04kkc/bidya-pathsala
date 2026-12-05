package handlers

import (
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

const testFeedbackSecret = "test-feedback-jwt-secret"

type mockFeedbackRepo struct {
	items     []models.Feedback
	throttles map[string]bool
	nextID    uint
}

func newMockFeedbackRepo() *mockFeedbackRepo {
	return &mockFeedbackRepo{throttles: make(map[string]bool)}
}
func (m *mockFeedbackRepo) GetStudentClassIDByUserID(uid uint) (uint, error) {
	if uid != 30 {
		return 0, services.ErrStudentNotFound
	}
	return 10, nil
}
func (m *mockFeedbackRepo) GetTeacherIDByUserID(uid uint) (uint, error) {
	if uid != 20 {
		return 0, services.ErrFeedbackForbidden
	}
	return 50, nil
}
func (m *mockFeedbackRepo) ListClassTeachers(cid uint) ([]services.FeedbackTeacherOption, error) {
	return []services.FeedbackTeacherOption{{ID: 50, Name: "Teacher 50"}}, nil
}
func (m *mockFeedbackRepo) ListClassSubjects(cid uint) ([]services.FeedbackSubjectOption, error) {
	return []services.FeedbackSubjectOption{{ID: 100, Name: "Math", Code: "M10"}}, nil
}
func (m *mockFeedbackRepo) IsTeacherInClass(tid, cid uint) (bool, error) { return tid == 50, nil }
func (m *mockFeedbackRepo) IsSubjectInClass(sid, cid uint) (bool, error) { return sid == 100, nil }
func (m *mockFeedbackRepo) TokenExists(tok string) (bool, error) {
	return m.throttles[tok], nil
}
func (m *mockFeedbackRepo) InsertThrottleToken(tok string, _ time.Time) (bool, error) {
	if m.throttles[tok] {
		return false, nil
	}
	m.throttles[tok] = true
	return true, nil
}
func (m *mockFeedbackRepo) PurgeExpiredThrottleTokens(time.Time) (int64, error) { return 0, nil }
func (m *mockFeedbackRepo) CreateFeedback(fb *models.Feedback) error {
	m.nextID++
	fb.ID = m.nextID
	m.items = append(m.items, *fb)
	return nil
}
func (m *mockFeedbackRepo) GetFeedbackByID(id uint) (*models.Feedback, error) {
	for _, it := range m.items {
		if it.ID == id {
			cp := it
			return &cp, nil
		}
	}
	return nil, services.ErrFeedbackNotFound
}
func (m *mockFeedbackRepo) SaveFeedback(fb *models.Feedback) error {
	for i := range m.items {
		if m.items[i].ID == fb.ID {
			m.items[i] = *fb
			return nil
		}
	}
	return services.ErrFeedbackNotFound
}
func (m *mockFeedbackRepo) ListPublishedResponses(int) ([]models.Feedback, error) { return nil, nil }
func (m *mockFeedbackRepo) QueryTeacherSummary(uint) (services.TeacherFeedbackSummary, error) {
	return services.TeacherFeedbackSummary{}, nil
}
func (m *mockFeedbackRepo) ListTeacherReviewedComments(uint) (int, []models.Feedback, error) {
	return 0, nil, nil
}
func (m *mockFeedbackRepo) ListAdminFeedback(services.AdminFeedbackFilter) ([]services.AdminFeedbackItem, int64, error) {
	return nil, 0, nil
}
func (m *mockFeedbackRepo) QueryAdminStats() (services.FeedbackStatsResponse, error) {
	return services.FeedbackStatsResponse{}, nil
}

func TestFeedbackHandlers_RBACAnd403s(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()

	svc := services.NewFeedbackService(newMockFeedbackRepo(), services.LoadFeedbackConfig())
	h := NewFeedbackHandler(svc)

	api := r.Group("/api", middleware.AuthRequired(testFeedbackSecret))
	st := api.Group("", middleware.RequireRole(models.RoleStudent))
	st.GET("/feedback/lookups", h.GetLookups)
	st.POST("/feedback", h.Submit)

	nonGate := api.Group("", middleware.RequireRole(models.RoleStudent, models.RoleTeacher, models.RoleAdmin))
	nonGate.GET("/feedback/responses", h.ListResponses)

	tr := api.Group("", middleware.RequireRole(models.RoleTeacher))
	tr.GET("/feedback/teacher/summary", h.GetTeacherSummary)
	tr.GET("/feedback/teacher/comments", h.GetTeacherComments)

	adm := api.Group("", middleware.RequireRole(models.RoleAdmin))
	adm.GET("/feedback/stats", h.GetStats)
	adm.GET("/feedback", h.ListAdmin)
	adm.PATCH("/feedback/:id", h.Moderate)

	adminTok, _ := utils.GenerateToken(1, models.RoleAdmin, testFeedbackSecret, 1)
	teacherTok, _ := utils.GenerateToken(20, models.RoleTeacher, testFeedbackSecret, 1)
	studentTok, _ := utils.GenerateToken(30, models.RoleStudent, testFeedbackSecret, 1)
	gateTok, _ := utils.GenerateToken(40, models.RoleGateStaff, testFeedbackSecret, 1)

	cases := []struct {
		method string
		path   string
		body   string
		tok    string
		want   int
	}{
		{"GET", "/api/feedback/lookups", "", studentTok, http.StatusOK},
		{"POST", "/api/feedback", `{"category":"general","text":"Need cleaner desks"}`, studentTok, http.StatusCreated},
		{"POST", "/api/feedback", `{"category":"general","text":"nope"}`, teacherTok, http.StatusForbidden},
		{"GET", "/api/feedback/teacher/summary", "", teacherTok, http.StatusOK},
		{"GET", "/api/feedback/teacher/comments", "", teacherTok, http.StatusOK},
		{"GET", "/api/feedback/teacher/summary", "", studentTok, http.StatusForbidden},
		{"GET", "/api/feedback/stats", "", adminTok, http.StatusOK},
		{"GET", "/api/feedback", "", teacherTok, http.StatusForbidden},
		{"PATCH", "/api/feedback/1", `{"status":"reviewed"}`, adminTok, http.StatusOK},
		{"GET", "/api/feedback/responses", "", gateTok, http.StatusForbidden},
		{"GET", "/api/feedback/responses", "", studentTok, http.StatusOK},
	}

	for _, tc := range cases {
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		if tc.body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		req.Header.Set("Authorization", "Bearer "+tc.tok)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Fatalf("%s %s expected %d, got %d body=%s", tc.method, tc.path, tc.want, rec.Code, rec.Body.String())
		}
	}
}
