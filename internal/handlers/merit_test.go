package handlers

import (
	"bytes"
	"encoding/json"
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

const testMeritJWTSecret = "test-merit-handler-secret-123"

type mockMeritRepo struct {
	classes        map[uint]models.Class
	subjects       map[uint][]models.Subject
	exams          []models.Exam
	students       map[uint][]models.Student
	results        []models.Result
	teacherClasses map[uint][]uint
	publications   map[string]*models.MeritPublication
}

func newMockMeritRepo() *mockMeritRepo {
	r := &mockMeritRepo{
		classes:        make(map[uint]models.Class),
		subjects:       make(map[uint][]models.Subject),
		students:       make(map[uint][]models.Student),
		teacherClasses: map[uint][]uint{20: {1}}, // teacher userID 20 assigned to class 1 only
		publications:   make(map[string]*models.MeritPublication),
	}
	secA := models.Section{ID: 1, Name: "Section A", ClassID: 1}
	c1 := models.Class{ID: 1, Name: "Class 10", Sections: []models.Section{secA}}
	c2 := models.Class{ID: 2, Name: "Class 9"}
	r.classes[1] = c1
	r.classes[2] = c2

	sub := models.Subject{ID: 1, Name: "Mathematics", Code: "MAT", ClassID: 1}
	r.subjects[1] = []models.Subject{sub}
	ex := models.Exam{ID: 1, Name: "Final 2026", Type: models.ExamTypeFinal, ClassID: 1, Session: "2026"}
	r.exams = []models.Exam{ex}

	r.students[1] = []models.Student{
		{
			ID: 1, UserID: 30, RollNumber: "1001", ClassID: 1, Class: &c1, SectionID: 1, Section: &secA,
			User: &models.User{ID: 30, Name: "Student One", Role: models.RoleStudent, IsActive: true},
		},
		{
			ID: 2, UserID: 31, RollNumber: "1002", ClassID: 1, Class: &c1, SectionID: 1, Section: &secA,
			User: &models.User{ID: 31, Name: "Secret Other", Role: models.RoleStudent, IsActive: true},
		},
	}
	r.results = []models.Result{
		{StudentID: 1, ExamID: 1, Exam: &ex, SubjectID: 1, Subject: &sub, MarksObtained: 88, FullMarks: 100},
		{StudentID: 2, ExamID: 1, Exam: &ex, SubjectID: 1, Subject: &sub, MarksObtained: 95, FullMarks: 100},
	}
	return r
}

func (m *mockMeritRepo) pubKey(cid uint, sess, et string) string {
	return sess + ":" + et + ":" + string(rune(cid+'0'))
}
func (m *mockMeritRepo) ListClassesWithSections() ([]models.Class, error) {
	var out []models.Class
	for _, c := range m.classes {
		out = append(out, c)
	}
	return out, nil
}
func (m *mockMeritRepo) ListTeacherClasses(uid uint) ([]models.Class, error) {
	var out []models.Class
	for _, cid := range m.teacherClasses[uid] {
		if c, ok := m.classes[cid]; ok {
			out = append(out, c)
		}
	}
	return out, nil
}
func (m *mockMeritRepo) IsTeacherAssignedToClass(uid, cid uint) (bool, error) {
	for _, id := range m.teacherClasses[uid] {
		if id == cid {
			return true, nil
		}
	}
	return false, nil
}
func (m *mockMeritRepo) ListSessions() ([]string, error) { return []string{"2026"}, nil }
func (m *mockMeritRepo) GetClass(cid uint) (*models.Class, error) {
	c, ok := m.classes[cid]
	if !ok {
		return nil, services.ErrMeritClassNotFound
	}
	return &c, nil
}
func (m *mockMeritRepo) GetSubjectsByClass(cid uint) ([]models.Subject, error) { return m.subjects[cid], nil }
func (m *mockMeritRepo) GetExams(cid uint, sess, et string) ([]models.Exam, error) {
	var out []models.Exam
	for _, ex := range m.exams {
		if ex.ClassID == cid && ex.Session == sess && (et == "all" || et == "" || ex.Type == et) {
			out = append(out, ex)
		}
	}
	return out, nil
}
func (m *mockMeritRepo) GetStudentsByClass(cid uint) ([]models.Student, error) { return m.students[cid], nil }
func (m *mockMeritRepo) GetStudentByUserID(uid uint) (*models.Student, error) {
	for _, list := range m.students {
		for i := range list {
			if list[i].UserID == uid {
				s := list[i]
				return &s, nil
			}
		}
	}
	return nil, services.ErrMeritStudentNotFound
}
func (m *mockMeritRepo) GetResultsForExams(examIDs []uint) ([]models.Result, error) { return m.results, nil }
func (m *mockMeritRepo) GetPublication(cid uint, sess, et string) (*models.MeritPublication, error) {
	return m.publications[m.pubKey(cid, sess, et)], nil
}
func (m *mockMeritRepo) UpsertPublication(pub *models.MeritPublication) (*models.MeritPublication, error) {
	cp := *pub
	m.publications[m.pubKey(cp.ClassID, cp.Session, cp.ExamType)] = &cp
	return &cp, nil
}
func (m *mockMeritRepo) DeletePublication(cid uint, sess, et string) error {
	delete(m.publications, m.pubKey(cid, sess, et))
	return nil
}

func setupMeritRouter(repo services.MeritRepository) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	svc := services.NewMeritService(repo, services.LoadMeritConfig())
	h := NewMeritHandler(svc)

	api := r.Group("/api", middleware.AuthRequired(testMeritJWTSecret))
	staff := api.Group("", middleware.RequireRole(models.RoleAdmin, models.RoleTeacher))
	staff.GET("/merit/toppers", h.GetToppers)
	staff.GET("/merit/subject-highest", h.GetSubjectHighest)
	staff.GET("/merit/export.csv", h.ExportCSV)
	staff.GET("/merit/export.pdf", h.ExportPDF)
	staff.GET("/merit", h.GetMerit)

	api.GET("/merit/lookups", h.GetLookups)
	api.GET("/merit/mine", middleware.RequireRole(models.RoleStudent), h.GetMine)

	admin := api.Group("", middleware.RequireRole(models.RoleAdmin))
	admin.POST("/merit/publish", h.Publish)
	admin.DELETE("/merit/publish", h.Unpublish)
	return r
}

func TestMeritHandlers_AuthAndStatusCodes(t *testing.T) {
	repo := newMockMeritRepo()
	r := setupMeritRouter(repo)

	adminTok, _ := utils.GenerateToken(1, models.RoleAdmin, testMeritJWTSecret, 1)
	teacherTok, _ := utils.GenerateToken(20, models.RoleTeacher, testMeritJWTSecret, 1)
	studentTok, _ := utils.GenerateToken(30, models.RoleStudent, testMeritJWTSecret, 1)

	doReq := func(method, path, tok string, body string) *httptest.ResponseRecorder {
		var req *http.Request
		if body != "" {
			req, _ = http.NewRequest(method, path, bytes.NewBufferString(body))
			req.Header.Set("Content-Type", "application/json")
		} else {
			req, _ = http.NewRequest(method, path, nil)
		}
		if tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}

	// 1. Missing class_id -> 400
	if w := doReq("GET", "/api/merit?session=2026", adminTok, ""); w.Code != http.StatusBadRequest {
		t.Errorf("expected 400 without class_id, got %d", w.Code)
	}

	// 2. Non-existent class -> 404
	if w := doReq("GET", "/api/merit?class_id=999&session=2026", adminTok, ""); w.Code != http.StatusNotFound {
		t.Errorf("expected 404 for unknown class, got %d", w.Code)
	}

	// 3. Admin gets 200
	if w := doReq("GET", "/api/merit?class_id=1&session=2026&exam_type=final", adminTok, ""); w.Code != http.StatusOK {
		t.Errorf("expected 200 for admin, got %d", w.Code)
	}

	// 4. Assigned teacher gets 200 on class 1, 403 on unassigned class 2
	if w := doReq("GET", "/api/merit?class_id=1&session=2026&exam_type=final", teacherTok, ""); w.Code != http.StatusOK {
		t.Errorf("expected 200 for assigned teacher, got %d", w.Code)
	}
	if w := doReq("GET", "/api/merit?class_id=2&session=2026&exam_type=final", teacherTok, ""); w.Code != http.StatusForbidden {
		t.Errorf("expected 403 for unassigned class, got %d", w.Code)
	}

	// 5. Student forbidden from class merit and publish -> 403
	if w := doReq("GET", "/api/merit?class_id=1&session=2026", studentTok, ""); w.Code != http.StatusForbidden {
		t.Errorf("expected 403 for student on /api/merit, got %d", w.Code)
	}
	if w := doReq("POST", "/api/merit/publish", studentTok, `{"class_id":1,"session":"2026","exam_type":"final"}`); w.Code != http.StatusForbidden {
		t.Errorf("expected 403 for student publish, got %d", w.Code)
	}

	// 6. Student /mine before publish -> 404
	if w := doReq("GET", "/api/merit/mine?session=2026&exam_type=final", studentTok, ""); w.Code != http.StatusNotFound {
		t.Errorf("expected 404 when merit list unpublished, got %d", w.Code)
	}

	// 7. Admin publishes -> 200, then student sees ONLY their own data
	if w := doReq("POST", "/api/merit/publish", adminTok, `{"class_id":1,"session":"2026","exam_type":"final"}`); w.Code != http.StatusOK {
		t.Fatalf("expected 200 on publish, got %d (%s)", w.Code, w.Body.String())
	}
	wMine := doReq("GET", "/api/merit/mine?session=2026&exam_type=final", studentTok, "")
	if wMine.Code != http.StatusOK {
		t.Fatalf("expected 200 on /api/merit/mine after publish, got %d", wMine.Code)
	}
	if strings.Contains(wMine.Body.String(), "Secret Other") || strings.Contains(wMine.Body.String(), "1002") {
		t.Errorf("privacy violation: other student's data leaked in /api/merit/mine")
	}
	var parsed map[string]interface{}
	_ = json.Unmarshal(wMine.Body.Bytes(), &parsed)
	if int(parsed["class_rank"].(float64)) != 2 {
		t.Errorf("expected class_rank=2 for student 1001, got %v", parsed["class_rank"])
	}

	// 8. Export PDF & CSV return 200
	if w := doReq("GET", "/api/merit/export.csv?class_id=1&session=2026&exam_type=final", adminTok, ""); w.Code != http.StatusOK {
		t.Errorf("expected 200 on export.csv, got %d", w.Code)
	}
	if w := doReq("GET", "/api/merit/export.pdf?class_id=1&session=2026&exam_type=final", adminTok, ""); w.Code != http.StatusOK || !strings.HasPrefix(w.Body.String(), "%PDF") {
		t.Errorf("expected valid PDF from export.pdf, got code %d", w.Code)
	}
}
