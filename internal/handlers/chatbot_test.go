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

const testChatSecret = "test-chat-jwt-secret"

type mockChatRepo struct {
	count int
}

func (m *mockChatRepo) GetUsage(uint, time.Time) (*models.ChatUsage, error) {
	return &models.ChatUsage{MessageCount: m.count}, nil
}
func (m *mockChatRepo) IncrementUsage(_ uint, _ time.Time, msg, _, _ int) error {
	m.count += msg
	return nil
}
func (m *mockChatRepo) GetUpcomingEvents(int, time.Time) ([]services.UnifiedCalendarItem, error) {
	return nil, nil
}
func (m *mockChatRepo) GetStudentProfileByUserID(uint) (*models.Student, error) {
	return &models.Student{ID: 1, UserID: 30, RollNumber: "1001"}, nil
}
func (m *mockChatRepo) GetStudentAttendance(uint, string, time.Time) (*services.ChatAttendanceStats, error) {
	return &services.ChatAttendanceStats{Period: "this_month", TotalDays: 10, PresentCount: 8, RatePercent: 80}, nil
}
func (m *mockChatRepo) GetStudentMargin(uint, time.Time) (*services.AttendanceMarginResult, error) {
	return &services.AttendanceMarginResult{}, nil
}
func (m *mockChatRepo) GetStudentFeeDues(uint, time.Time) (*services.ChatFeeDuesResult, error) {
	return &services.ChatFeeDuesResult{PendingCount: 1, TotalDueBDT: 1500}, nil
}
func (m *mockChatRepo) GetStudentResults(uint, string) ([]services.ChatResultItem, error) {
	return nil, nil
}
func (m *mockChatRepo) GetStudentStreakSummary(uint) (int, int, int, error) { return 3, 5, 1, nil }
func (m *mockChatRepo) GetTeacherClasses(uint) ([]services.ChatTeacherClassItem, []uint, error) {
	return nil, nil, nil
}
func (m *mockChatRepo) FindStudents(string, uint, []uint, string) ([]services.ChatStudentSummaryResult, error) {
	return nil, nil
}
func (m *mockChatRepo) GetStudentSummaryScoped(string, uint, []uint, uint) (*services.ChatStudentSummaryResult, error) {
	return nil, nil
}
func (m *mockChatRepo) GetSchoolStats() (*services.ChatSchoolStats, error) {
	return &services.ChatSchoolStats{}, nil
}

func TestChatbotHandlers_Responses400403429(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()

	cfg := services.LoadChatbotConfig()
	cfg.APIKey = ""
	cfg.PerMinute = 2
	cfg.MaxInputChars = 500
	svc := services.NewChatbotService(&mockChatRepo{}, nil, cfg)
	h := NewChatbotHandler(svc)

	api := r.Group("/api", middleware.AuthRequired(testChatSecret))
	allowed := api.Group("", middleware.RequireRole(models.RoleStudent, models.RoleTeacher, models.RoleAdmin))
	allowed.GET("/chat/status", h.GetStatus)
	allowed.POST("/chat", h.SendMessage)

	studentTok, _ := utils.GenerateToken(30, models.RoleStudent, testChatSecret, 1)
	gateTok, _ := utils.GenerateToken(40, models.RoleGateStaff, testChatSecret, 1)

	doReq := func(method, path, body, tok string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}

	if rec := doReq("GET", "/api/chat/status", "", gateTok); rec.Code != http.StatusForbidden {
		t.Fatalf("gate_staff /chat/status expected 403, got %d", rec.Code)
	}
	if rec := doReq("POST", "/api/chat", `{"message":"hi"}`, gateTok); rec.Code != http.StatusForbidden {
		t.Fatalf("gate_staff /chat expected 403, got %d", rec.Code)
	}
	if rec := doReq("GET", "/api/chat/status", "", studentTok); rec.Code != http.StatusOK {
		t.Fatalf("student /chat/status expected 200, got %d", rec.Code)
	}
	if rec := doReq("POST", "/api/chat", `{"message":"   "}`, studentTok); rec.Code != http.StatusBadRequest {
		t.Fatalf("empty message expected 400, got %d", rec.Code)
	}
	if rec := doReq("POST", "/api/chat", `{"message":"My fee dues?"}`, studentTok); rec.Code != http.StatusOK {
		t.Fatalf("chat expected 200, got %d body=%s", rec.Code, rec.Body.String())
	}
	_ = doReq("POST", "/api/chat", `{"message":"attendance"}`, studentTok)
	if rec := doReq("POST", "/api/chat", `{"message":"3rd in minute"}`, studentTok); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 rate limit on 3rd msg in minute, got %d", rec.Code)
	}
}
