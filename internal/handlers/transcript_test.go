package handlers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/middleware"
	"github.com/user/vidya-pathsala/internal/models"
	"github.com/user/vidya-pathsala/internal/services"
	"github.com/user/vidya-pathsala/internal/utils"
)

type mockHandlerTranscriptRepo struct {
	sync.Mutex
	nextID    uint
	students  map[uint]*models.Student
	results   map[uint][]models.Result
	documents map[string]*models.IssuedDocument
}

func newMockHandlerRepo() *mockHandlerTranscriptRepo {
	return &mockHandlerTranscriptRepo{
		students:  make(map[uint]*models.Student),
		results:   make(map[uint][]models.Result),
		documents: make(map[string]*models.IssuedDocument),
	}
}

func (m *mockHandlerTranscriptRepo) GetStudentFull(studentID uint) (*models.Student, error) {
	m.Lock()
	defer m.Unlock()
	s, ok := m.students[studentID]
	if !ok {
		return nil, services.ErrStudentNotFound
	}
	return s, nil
}

func (m *mockHandlerTranscriptRepo) GetStudentByUserID(userID uint) (*models.Student, error) {
	m.Lock()
	defer m.Unlock()
	for _, s := range m.students {
		if s.UserID == userID {
			return s, nil
		}
	}
	return nil, services.ErrStudentNotFound
}

func (m *mockHandlerTranscriptRepo) GetStudentResultsBySession(studentID uint, session string) ([]models.Result, error) {
	m.Lock()
	defer m.Unlock()
	resList, ok := m.results[studentID]
	if !ok {
		return []models.Result{}, nil
	}
	return resList, nil
}

func (m *mockHandlerTranscriptRepo) CreateIssuedDocument(doc *models.IssuedDocument) error {
	m.Lock()
	defer m.Unlock()
	m.nextID++
	doc.ID = m.nextID
	if doc.CertNumber == "" {
		year := doc.IssuedAt.Year()
		if year == 0 {
			year = time.Now().Year()
		}
		doc.CertNumber = models.FormatCertNumber(doc.Type, year, doc.ID)
	}
	m.documents[doc.CertNumber] = doc
	return nil
}

func (m *mockHandlerTranscriptRepo) FindLatestDocument(studentID uint, docType string) (*models.IssuedDocument, error) {
	m.Lock()
	defer m.Unlock()
	for _, d := range m.documents {
		if d.StudentID == studentID && d.Type == docType {
			return d, nil
		}
	}
	return nil, nil
}

func (m *mockHandlerTranscriptRepo) FindValidDocumentByHash(studentID uint, docType, dataHash string) (*models.IssuedDocument, error) {
	m.Lock()
	defer m.Unlock()
	for _, d := range m.documents {
		if d.StudentID == studentID && d.Type == docType && d.DataHash == dataHash && d.Status == models.DocStatusValid {
			return d, nil
		}
	}
	return nil, nil
}

func (m *mockHandlerTranscriptRepo) GetDocumentByCert(certNumber string) (*models.IssuedDocument, error) {
	m.Lock()
	defer m.Unlock()
	doc, ok := m.documents[certNumber]
	if !ok {
		return nil, services.ErrDocumentNotFound
	}
	return doc, nil
}

func (m *mockHandlerTranscriptRepo) GetDocumentByID(id uint) (*models.IssuedDocument, error) {
	m.Lock()
	defer m.Unlock()
	for _, doc := range m.documents {
		if doc.ID == id {
			return doc, nil
		}
	}
	return nil, services.ErrDocumentNotFound
}

func (m *mockHandlerTranscriptRepo) ListDocuments(filter services.DocumentFilter) ([]models.IssuedDocument, int64, error) {
	m.Lock()
	defer m.Unlock()
	var list []models.IssuedDocument
	for _, doc := range m.documents {
		if filter.StudentID > 0 && doc.StudentID != filter.StudentID {
			continue
		}
		list = append(list, *doc)
	}
	return list, int64(len(list)), nil
}

func (m *mockHandlerTranscriptRepo) RevokeDocument(id uint, reason string) error {
	m.Lock()
	defer m.Unlock()
	for _, doc := range m.documents {
		if doc.ID == id {
			if doc.Status == models.DocStatusRevoked {
				return services.ErrDocumentAlreadyRevoked
			}
			doc.Status = models.DocStatusRevoked
			doc.RevokeReason = reason
			now := time.Now()
			doc.RevokedAt = &now
			return nil
		}
	}
	return services.ErrDocumentNotFound
}

func (m *mockHandlerTranscriptRepo) SearchStudents(query string, limit int) ([]services.StudentLookupItem, error) {
	m.Lock()
	defer m.Unlock()
	var items []services.StudentLookupItem
	for _, s := range m.students {
		items = append(items, services.StudentLookupItem{
			ID:         s.ID,
			UserID:     s.UserID,
			Name:       s.User.Name,
			RollNumber: s.RollNumber,
		})
	}
	return items, nil
}

const transcriptTestJWTSecret = "test-jwt-secret-transcript-handlers-123"

func setupTestTranscriptRouter(repo *mockHandlerTranscriptRepo) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()

	// Seed basic student and result data
	dob := time.Date(2008, 1, 1, 0, 0, 0, 0, time.UTC)
	repo.students[1] = &models.Student{
		ID:         1,
		UserID:     101,
		RollNumber: "ROLL-001",
		ClassID:    1,
		SectionID:  1,
		DOB:        &dob,
		Gender:     "male",
		User:       &models.User{ID: 101, Name: "Rahim Student", Email: "rahim@example.com", Role: models.RoleStudent},
		Class:      &models.Class{ID: 1, Name: "Class 10"},
		Section:    &models.Section{ID: 1, Name: "A"},
	}
	repo.students[2] = &models.Student{
		ID:         2,
		UserID:     102,
		RollNumber: "ROLL-002",
		User:       &models.User{ID: 102, Name: "Karim Student", Email: "karim@example.com", Role: models.RoleStudent},
	}

	exam := &models.Exam{ID: 1, Name: "Term Exam", Type: models.ExamTypeTerm, Session: "2026"}
	repo.results[1] = []models.Result{
		{ExamID: 1, Exam: exam, SubjectID: 1, Subject: &models.Subject{ID: 1, Name: "Bangla"}, MarksObtained: 85, FullMarks: 100},
	}

	cfg := services.LoadTranscriptConfig()
	svc := services.NewTranscriptService(repo, cfg)
	handler := NewTranscriptHandler(svc)

	// Public routes
	r.GET("/api/verify/:cert_number", handler.VerifyDocumentJSON)
	r.GET("/verify/:cert_number", handler.ServeVerifyPage)

	// Protected routes
	api := r.Group("/api")
	api.Use(middleware.AuthRequired(transcriptTestJWTSecret))
	{
		adminOnly := api.Group("", middleware.RequireRole(models.RoleAdmin))
		adminOnly.GET("/transcripts/students", handler.GetStudentLookup)
		adminOnly.GET("/transcripts/documents", handler.ListDocuments)
		adminOnly.POST("/transcripts/revoke/:id", handler.RevokeDocument)

		adminOnly.GET("/certificates/testimonial/:student_id", handler.GetTestimonialPDF)
		adminOnly.GET("/certificates/bonafide/:student_id", handler.GetBonafidePDF)
		adminOnly.GET("/certificates/:type/:student_id", handler.GetCertificatePDF)

		api.GET("/transcripts/pdf", handler.GetTranscriptPDF)
		api.GET("/transcripts/:student_id", handler.GetTranscriptPDF)
	}

	return r
}

func createTestToken(t *testing.T, userID uint, role string) string {
	token, err := utils.GenerateToken(userID, role, transcriptTestJWTSecret, 24)
	if err != nil {
		t.Fatalf("failed to generate token: %v", err)
	}
	return "Bearer " + token
}

func TestTranscriptHandler_AdminGetTranscriptPDF_Success(t *testing.T) {
	repo := newMockHandlerRepo()
	r := setupTestTranscriptRouter(repo)

	token := createTestToken(t, 1, models.RoleAdmin)
	req := httptest.NewRequest(http.MethodGet, "/api/transcripts/1?session=2026", nil)
	req.Header.Set("Authorization", token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d (body: %s)", w.Code, w.Body.String())
	}
	if w.Header().Get("Content-Type") != "application/pdf" {
		t.Errorf("expected Content-Type application/pdf, got %s", w.Header().Get("Content-Type"))
	}
	if !bytes.HasPrefix(w.Body.Bytes(), []byte("%PDF")) {
		t.Error("body does not contain valid %PDF signature")
	}
}

func TestTranscriptHandler_AdminMissingStudentID(t *testing.T) {
	repo := newMockHandlerRepo()
	r := setupTestTranscriptRouter(repo)

	token := createTestToken(t, 1, models.RoleAdmin)
	req := httptest.NewRequest(http.MethodGet, "/api/transcripts/pdf", nil)
	req.Header.Set("Authorization", token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400 Bad Request, got %d", w.Code)
	}
}

func TestTranscriptHandler_StudentGetOwnTranscript_Success(t *testing.T) {
	repo := newMockHandlerRepo()
	r := setupTestTranscriptRouter(repo)

	// User ID 101 is Student 1
	token := createTestToken(t, 101, models.RoleStudent)
	req := httptest.NewRequest(http.MethodGet, "/api/transcripts/pdf", nil)
	req.Header.Set("Authorization", token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for student's own transcript, got %d", w.Code)
	}
	if !bytes.HasPrefix(w.Body.Bytes(), []byte("%PDF")) {
		t.Error("expected valid PDF bytes")
	}
}

func TestTranscriptHandler_StudentGetOtherStudent_Forbidden(t *testing.T) {
	repo := newMockHandlerRepo()
	r := setupTestTranscriptRouter(repo)

	// User ID 101 (Student 1) attempts to query Student 2
	token := createTestToken(t, 101, models.RoleStudent)
	req := httptest.NewRequest(http.MethodGet, "/api/transcripts/2", nil)
	req.Header.Set("Authorization", token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("expected 403 Forbidden for querying another student, got %d", w.Code)
	}
}

func TestTranscriptHandler_TeacherForbidden(t *testing.T) {
	repo := newMockHandlerRepo()
	r := setupTestTranscriptRouter(repo)

	token := createTestToken(t, 55, models.RoleTeacher)
	req := httptest.NewRequest(http.MethodGet, "/api/transcripts/1", nil)
	req.Header.Set("Authorization", token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("expected 403 Forbidden for teacher, got %d", w.Code)
	}
}

func TestTranscriptHandler_Certificates_AdminOnly(t *testing.T) {
	repo := newMockHandlerRepo()
	r := setupTestTranscriptRouter(repo)

	adminToken := createTestToken(t, 1, models.RoleAdmin)
	studentToken := createTestToken(t, 101, models.RoleStudent)

	// Admin testimonial: 200 OK
	req1 := httptest.NewRequest(http.MethodGet, "/api/certificates/testimonial/1", nil)
	req1.Header.Set("Authorization", adminToken)
	w1 := httptest.NewRecorder()
	r.ServeHTTP(w1, req1)
	if w1.Code != http.StatusOK {
		t.Errorf("expected admin testimonial 200, got %d", w1.Code)
	}

	// Student testimonial: 403 Forbidden
	req2 := httptest.NewRequest(http.MethodGet, "/api/certificates/testimonial/1", nil)
	req2.Header.Set("Authorization", studentToken)
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req2)
	if w2.Code != http.StatusForbidden {
		t.Errorf("expected student testimonial 403, got %d", w2.Code)
	}

	// Admin bonafide: 200 OK
	req3 := httptest.NewRequest(http.MethodGet, "/api/certificates/bonafide/1", nil)
	req3.Header.Set("Authorization", adminToken)
	w3 := httptest.NewRecorder()
	r.ServeHTTP(w3, req3)
	if w3.Code != http.StatusOK {
		t.Errorf("expected admin bonafide 200, got %d", w3.Code)
	}
}

func TestTranscriptHandler_AdminStudentSearchAndLogs(t *testing.T) {
	repo := newMockHandlerRepo()
	r := setupTestTranscriptRouter(repo)
	adminToken := createTestToken(t, 1, models.RoleAdmin)

	// Search students
	req1 := httptest.NewRequest(http.MethodGet, "/api/transcripts/students?q=Rahim", nil)
	req1.Header.Set("Authorization", adminToken)
	w1 := httptest.NewRecorder()
	r.ServeHTTP(w1, req1)
	if w1.Code != http.StatusOK {
		t.Fatalf("expected 200 for student search, got %d", w1.Code)
	}

	// List document logs
	req2 := httptest.NewRequest(http.MethodGet, "/api/transcripts/documents", nil)
	req2.Header.Set("Authorization", adminToken)
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req2)
	if w2.Code != http.StatusOK {
		t.Fatalf("expected 200 for document list, got %d", w2.Code)
	}
}

func TestTranscriptHandler_Revocation(t *testing.T) {
	repo := newMockHandlerRepo()
	r := setupTestTranscriptRouter(repo)
	adminToken := createTestToken(t, 1, models.RoleAdmin)

	// Issue doc
	cfg := services.LoadTranscriptConfig()
	svc := services.NewTranscriptService(repo, cfg)
	doc, _, err := svc.IssueDocument(models.DocTypeTranscript, 1, 1, "2026")
	if err != nil {
		t.Fatalf("IssueDocument failed: %v", err)
	}

	// Revoke: 200 OK
	bodyBytes, _ := json.Marshal(RevokePayload{Reason: "Issued with typo in name"})
	req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/transcripts/revoke/%d", doc.ID), bytes.NewReader(bodyBytes))
	req.Header.Set("Authorization", adminToken)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 on revoke, got %d: %s", w.Code, w.Body.String())
	}

	// Revoke again: 409 Conflict
	req2 := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/transcripts/revoke/%d", doc.ID), bytes.NewReader(bodyBytes))
	req2.Header.Set("Authorization", adminToken)
	req2.Header.Set("Content-Type", "application/json")
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req2)
	if w2.Code != http.StatusConflict {
		t.Errorf("expected 409 Conflict on already revoked doc, got %d", w2.Code)
	}

	// Revoke non-existent: 404 Not Found
	req3 := httptest.NewRequest(http.MethodPost, "/api/transcripts/revoke/99999", bytes.NewReader(bodyBytes))
	req3.Header.Set("Authorization", adminToken)
	req3.Header.Set("Content-Type", "application/json")
	w3 := httptest.NewRecorder()
	r.ServeHTTP(w3, req3)
	if w3.Code != http.StatusNotFound {
		t.Errorf("expected 404 on nonexistent doc revoke, got %d", w3.Code)
	}
}

func TestTranscriptHandler_PublicVerifyJSON(t *testing.T) {
	repo := newMockHandlerRepo()
	r := setupTestTranscriptRouter(repo)

	// Issue a document
	cfg := services.LoadTranscriptConfig()
	svc := services.NewTranscriptService(repo, cfg)
	doc, _, err := svc.IssueDocument(models.DocTypeTranscript, 1, 1, "2026")
	if err != nil {
		t.Fatalf("IssueDocument failed: %v", err)
	}

	// Verify without token: 200 OK
	req := httptest.NewRequest(http.MethodGet, "/api/verify/"+doc.CertNumber, nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 for public verification, got %d", w.Code)
	}

	var res services.VerifyResult
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
		t.Fatalf("failed to decode verify JSON: %v", err)
	}
	if res.CertNumber != doc.CertNumber {
		t.Errorf("expected cert %s, got %s", doc.CertNumber, res.CertNumber)
	}
	if res.Status != "valid" {
		t.Errorf("expected status valid, got %s", res.Status)
	}

	// Non-existent cert: 404 Not Found
	reqNotFound := httptest.NewRequest(http.MethodGet, "/api/verify/VP-TR-2026-999999", nil)
	wNotFound := httptest.NewRecorder()
	r.ServeHTTP(wNotFound, reqNotFound)
	if wNotFound.Code != http.StatusNotFound {
		t.Errorf("expected 404 for unknown cert, got %d", wNotFound.Code)
	}
}
