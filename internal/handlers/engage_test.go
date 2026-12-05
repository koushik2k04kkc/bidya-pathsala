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

const testEngageSecret = "test-engage-jwt-secret"

type mockEngageRepo struct{}

func (m *mockEngageRepo) GetStudentByUserID(uid uint) (*models.Student, error) {
	if uid != 30 {
		return nil, services.ErrStudentNotFound
	}
	cls := models.Class{ID: 1, Name: "Class 10"}
	return &models.Student{ID: 1, UserID: 30, ClassID: 1, Class: &cls, User: &models.User{ID: 30, Name: "Student One"}}, nil
}
func (m *mockEngageRepo) ListAllActiveStudents(cid uint) ([]models.Student, error) {
	return nil, nil
}
func (m *mockEngageRepo) ListClassesForViewer(role string, uid uint) ([]models.Class, error) {
	if role == models.RoleAdmin {
		return []models.Class{{ID: 1, Name: "Class 10"}, {ID: 2, Name: "Class 9"}}, nil
	}
	return []models.Class{{ID: 1, Name: "Class 10"}}, nil
}
func (m *mockEngageRepo) IsTeacherAssignedToClass(uid, cid uint) (bool, error) {
	return cid == 1, nil
}
func (m *mockEngageRepo) ComputeStudentStreak(uint, time.Time, services.EngageConfig) (services.StreakEvalResult, error) {
	return services.StreakEvalResult{CurrentStreak: 5, LongestStreak: 5}, nil
}
func (m *mockEngageRepo) GetCalendarTiles(uint, time.Time, int, services.EngageConfig) ([]services.CalendarDayTile, error) {
	return nil, nil
}
func (m *mockEngageRepo) FindPerfectMonths(uint, time.Time, services.EngageConfig) ([]string, error) {
	return nil, nil
}
func (m *mockEngageRepo) FindEarlyBirdMonths(uint, time.Time, services.EngageConfig) ([]string, int, error) {
	return nil, 0, nil
}
func (m *mockEngageRepo) EvaluateComeback(uint, time.Time, services.EngageConfig) (services.ComebackEvalResult, error) {
	return services.ComebackEvalResult{}, nil
}
func (m *mockEngageRepo) FindClassExamPairImprovers(uint, time.Time) (string, []services.TopImproverCandidate, error) {
	return "", nil, nil
}
func (m *mockEngageRepo) AwardBadgeIdempotent(uint, string, string, time.Time) (bool, error) {
	return false, nil
}
func (m *mockEngageRepo) ListStudentBadges(uint) ([]models.StudentBadge, error) { return nil, nil }
func (m *mockEngageRepo) GetBoardOptIn(uint) (bool, error)                      { return false, nil }
func (m *mockEngageRepo) SetBoardOptIn(uint, bool, time.Time) error             { return nil }
func (m *mockEngageRepo) ListClassOptedInStudents(uint) ([]models.Student, map[uint]int, error) {
	return nil, nil, nil
}
func (m *mockEngageRepo) CountBadgesByType(uint, []uint) (map[string]int, int, error) {
	return map[string]int{}, 0, nil
}

func TestEngageHandlers_RoleChecks(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()

	svc := services.NewEngageService(&mockEngageRepo{}, services.LoadEngageConfig())
	h := NewEngageHandler(svc)

	api := r.Group("/api", middleware.AuthRequired(testEngageSecret))
	st := api.Group("", middleware.RequireRole(models.RoleStudent))
	st.GET("/engage/me", h.GetMe)
	st.PUT("/engage/board-optin", h.UpdateBoardOptIn)
	st.GET("/engage/board", h.GetBoard)
	api.GET("/engage/badges", middleware.RequireRole(models.RoleStudent, models.RoleTeacher, models.RoleAdmin), h.GetBadges)
	api.GET("/engage/overview", middleware.RequireRole(models.RoleAdmin, models.RoleTeacher), h.GetOverview)
	api.POST("/engage/recalculate", middleware.RequireRole(models.RoleAdmin), h.Recalculate)

	adminTok, _ := utils.GenerateToken(1, models.RoleAdmin, testEngageSecret, 1)
	teacherTok, _ := utils.GenerateToken(20, models.RoleTeacher, testEngageSecret, 1)
	studentTok, _ := utils.GenerateToken(30, models.RoleStudent, testEngageSecret, 1)
	gateTok, _ := utils.GenerateToken(40, models.RoleGateStaff, testEngageSecret, 1)

	cases := []struct {
		method string
		path   string
		body   string
		tok    string
		want   int
	}{
		{"GET", "/api/engage/me", "", studentTok, http.StatusOK},
		{"PUT", "/api/engage/board-optin", `{"opted_in":true}`, studentTok, http.StatusOK},
		{"GET", "/api/engage/board", "", studentTok, http.StatusOK},
		{"GET", "/api/engage/badges", "", studentTok, http.StatusOK},
		{"GET", "/api/engage/me", "", teacherTok, http.StatusForbidden},
		{"GET", "/api/engage/overview?class_id=1", "", teacherTok, http.StatusOK},
		{"GET", "/api/engage/overview?class_id=2", "", teacherTok, http.StatusForbidden},
		{"GET", "/api/engage/overview?class_id=2", "", adminTok, http.StatusOK},
		{"GET", "/api/engage/overview", "", studentTok, http.StatusForbidden},
		{"POST", "/api/engage/recalculate", "", teacherTok, http.StatusForbidden},
		{"POST", "/api/engage/recalculate", "", adminTok, http.StatusOK},
		{"GET", "/api/engage/badges", "", gateTok, http.StatusForbidden},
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
