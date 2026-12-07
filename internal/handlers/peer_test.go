package handlers

import (
	"bytes"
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

const testPeerSecret = "test-peer-handler-secret"

type mockPeerHandlerRepo struct {
	students map[uint]models.Student
	subjects []models.Subject
	profiles map[uint]models.TutorProfile
	requests map[uint]*models.TutorRequest
	nextID   uint
}

func newMockPeerHandlerRepo() *mockPeerHandlerRepo {
	sec := models.Section{ID: 1, Name: "Section A", ClassID: 1}
	sub := models.Subject{ID: 1, Name: "Mathematics", Code: "MAT", ClassID: 1}
	return &mockPeerHandlerRepo{
		students: map[uint]models.Student{
			1: {ID: 1, UserID: 30, ClassID: 1, SectionID: 1, Section: &sec, User: &models.User{ID: 30, Name: "Requester Student", IsActive: true}},
			2: {ID: 2, UserID: 31, ClassID: 1, SectionID: 1, Section: &sec, User: &models.User{ID: 31, Name: "Tutor Student", IsActive: true}},
		},
		subjects: []models.Subject{sub},
		profiles: map[uint]models.TutorProfile{
			2: {ID: 1, StudentID: 2, SubjectID: 1, OptedIn: true, AvailableDays: "Sun, Tue"},
		},
		requests: make(map[uint]*models.TutorRequest),
		nextID:   1,
	}
}

func (m *mockPeerHandlerRepo) GetStudentByUserID(uid uint) (*models.Student, error) {
	for _, s := range m.students {
		if s.UserID == uid {
			cp := s
			return &cp, nil
		}
	}
	return nil, services.ErrPeerStudentNotFound
}
func (m *mockPeerHandlerRepo) GetStudentByID(sid uint) (*models.Student, error) {
	s, ok := m.students[sid]
	if !ok {
		return nil, services.ErrPeerStudentNotFound
	}
	return &s, nil
}
func (m *mockPeerHandlerRepo) GetClassSubjects(cid uint) ([]models.Subject, error) { return m.subjects, nil }
func (m *mockPeerHandlerRepo) GetStudentSubjectMetrics(sid uint) ([]services.StudentSubjectMetric, error) {
	pct := 45.0
	if sid == 2 {
		pct = 90.0
	}
	return []services.StudentSubjectMetric{{SubjectID: 1, SubjectName: "Mathematics", SubjectCode: "MAT", ResultCount: 2, AvgPercent: pct}}, nil
}
func (m *mockPeerHandlerRepo) GetStudentSubjectMetric(sid, subID uint) (*services.StudentSubjectMetric, error) {
	pct := 45.0
	if sid == 2 {
		pct = 90.0
	}
	return &services.StudentSubjectMetric{SubjectID: 1, SubjectName: "Mathematics", SubjectCode: "MAT", ResultCount: 2, AvgPercent: pct}, nil
}
func (m *mockPeerHandlerRepo) ListStudentProfiles(sid uint) ([]models.TutorProfile, error) {
	if p, ok := m.profiles[sid]; ok {
		return []models.TutorProfile{p}, nil
	}
	return nil, nil
}
func (m *mockPeerHandlerRepo) UpsertTutorProfile(p *models.TutorProfile) (*models.TutorProfile, error) {
	cp := *p
	m.profiles[p.StudentID] = cp
	return &cp, nil
}
func (m *mockPeerHandlerRepo) ListEligibleOptedInTutors(cid, subID uint, minRes int, strong float64) ([]services.EligibleTutorCandidate, error) {
	return []services.EligibleTutorCandidate{{
		TutorStudentID: 2, Name: "Tutor Student", SectionName: "Section A", ClassID: 1, SubjectID: 1, SubjectName: "Mathematics", AvgPercent: 90,
	}}, nil
}
func (m *mockPeerHandlerRepo) CountActiveAcceptedByTutors(ids []uint) (map[uint]int, error) { return map[uint]int{}, nil }
func (m *mockPeerHandlerRepo) CountPendingByRequester(reqID uint) (int, error)             { return 0, nil }
func (m *mockPeerHandlerRepo) HasPendingRequest(rID, tID, sID uint) (bool, error)          { return false, nil }
func (m *mockPeerHandlerRepo) CreateRequest(req *models.TutorRequest) (*models.TutorRequest, error) {
	cp := *req
	cp.ID = m.nextID
	m.nextID++
	rSt := m.students[cp.RequesterID]
	tSt := m.students[cp.TutorStudentID]
	sub := m.subjects[0]
	cp.Requester = &rSt
	cp.TutorStudent = &tSt
	cp.Subject = &sub
	m.requests[cp.ID] = &cp
	return &cp, nil
}
func (m *mockPeerHandlerRepo) GetRequestByID(id uint) (*models.TutorRequest, error) {
	r, ok := m.requests[id]
	if !ok {
		return nil, services.ErrPeerRequestNotFound
	}
	return r, nil
}
func (m *mockPeerHandlerRepo) UpdateRequest(req *models.TutorRequest) error {
	m.requests[req.ID] = req
	return nil
}
func (m *mockPeerHandlerRepo) ListRequestsForStudent(sid uint, rf string) ([]models.TutorRequest, error) {
	var out []models.TutorRequest
	for _, r := range m.requests {
		if rf == "incoming" && r.TutorStudentID != sid {
			continue
		}
		if rf == "outgoing" && r.RequesterID != sid {
			continue
		}
		out = append(out, *r)
	}
	return out, nil
}
func (m *mockPeerHandlerRepo) GetAggregateStats() (*services.PeerStatsResponse, error) {
	return &services.PeerStatsResponse{TotalOptedInProfiles: 1}, nil
}

func TestPeerHandlers_RolesPrivacyAndActions(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	svc := services.NewPeerService(newMockPeerHandlerRepo(), services.LoadPeerConfig())
	h := NewPeerHandler(svc)

	api := r.Group("/api", middleware.AuthRequired(testPeerSecret))
	st := api.Group("", middleware.RequireRole(models.RoleStudent))
	st.GET("/peer/me", h.GetMe)
	st.PUT("/peer/profile", h.UpdateProfile)
	st.GET("/peer/suggestions", h.GetSuggestions)
	st.GET("/peer/requests", h.ListRequests)
	st.POST("/peer/requests", h.CreateRequest)
	st.POST("/peer/requests/:id/accept", h.AcceptRequest)
	st.POST("/peer/requests/:id/decline", h.DeclineRequest)
	st.POST("/peer/requests/:id/cancel", h.CancelRequest)
	st.POST("/peer/requests/:id/complete", h.CompleteRequest)
	st.GET("/peer/my-rank-pair", h.GetMyRankPair)

	staff := api.Group("", middleware.RequireRole(models.RoleAdmin, models.RoleTeacher))
	staff.GET("/peer/stats", h.GetStats)
	staff.POST("/peer/activate-toppers", h.ActivateToppers)

	reqTok, _ := utils.GenerateToken(30, models.RoleStudent, testPeerSecret, 1)
	tutTok, _ := utils.GenerateToken(31, models.RoleStudent, testPeerSecret, 1)
	adminTok, _ := utils.GenerateToken(1, models.RoleAdmin, testPeerSecret, 1)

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

	// Student blocked from /api/peer/stats and /api/peer/activate-toppers (403); admin allowed /stats (200) & blocked from /my-rank-pair (403)
	if w := do("GET", "/api/peer/stats", reqTok, ""); w.Code != http.StatusForbidden {
		t.Errorf("expected 403 for student stats, got %d", w.Code)
	}
	if w := do("POST", "/api/peer/activate-toppers", reqTok, ""); w.Code != http.StatusForbidden {
		t.Errorf("expected 403 for student activate-toppers, got %d", w.Code)
	}
	if w := do("GET", "/api/peer/my-rank-pair", adminTok, ""); w.Code != http.StatusForbidden {
		t.Errorf("expected 403 for admin my-rank-pair, got %d", w.Code)
	}
	if w := do("GET", "/api/peer/stats", adminTok, ""); w.Code != http.StatusOK {
		t.Errorf("expected 200 for admin stats, got %d", w.Code)
	}

	// Suggestions must not leak marks
	wSug := do("GET", "/api/peer/suggestions?subject_id=1", reqTok, "")
	if wSug.Code != http.StatusOK || strings.Contains(wSug.Body.String(), "90") {
		t.Fatalf("unexpected suggestions response (%d): %s", wSug.Code, wSug.Body.String())
	}

	// Create request + verify pending incoming request hides requester name -> then accept reveals it
	if w := do("POST", "/api/peer/requests", reqTok, `{"tutor_student_id":2,"subject_id":1,"message":"Help please"}`); w.Code != http.StatusCreated {
		t.Fatalf("expected 201 create request, got %d", w.Code)
	}
	wInc := do("GET", "/api/peer/requests?role=incoming", tutTok, "")
	if strings.Contains(wInc.Body.String(), "Requester Student") {
		t.Fatalf("privacy leak: pending incoming response contained requester name: %s", wInc.Body.String())
	}

	if w := do("POST", "/api/peer/requests/1/accept", reqTok, ""); w.Code != http.StatusForbidden {
		t.Errorf("expected 403 when requester tries accept, got %d", w.Code)
	}
	wAcc := do("POST", "/api/peer/requests/1/accept", tutTok, "")
	if wAcc.Code != http.StatusOK || !strings.Contains(wAcc.Body.String(), "Requester Student") {
		t.Fatalf("expected 200 accept revealing requester name, got %d: %s", wAcc.Code, wAcc.Body.String())
	}
}
