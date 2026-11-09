package handlers

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/middleware"
	"github.com/user/vidya-pathsala/internal/models"
	"github.com/user/vidya-pathsala/internal/services"
	"github.com/user/vidya-pathsala/internal/utils"
)

type mockForecastRepo struct {
	students []models.Student
	subjects []models.Subject
	results  []models.Result
}

func (m *mockForecastRepo) GetStudent(studentID uint) (*models.Student, error) {
	for _, s := range m.students {
		if s.ID == studentID {
			return &s, nil
		}
	}
	return nil, errors.New("student not found")
}

func (m *mockForecastRepo) GetStudentByUserID(userID uint) (*models.Student, error) {
	for _, s := range m.students {
		if s.UserID == userID {
			return &s, nil
		}
	}
	return nil, errors.New("student not found")
}

func (m *mockForecastRepo) GetStudentResults(studentID uint, session string) ([]models.Result, error) {
	var matched []models.Result
	for _, r := range m.results {
		if r.StudentID == studentID {
			matched = append(matched, r)
		}
	}
	return matched, nil
}

func (m *mockForecastRepo) GetClassSubjects(classID uint) ([]models.Subject, error) {
	var matched []models.Subject
	for _, s := range m.subjects {
		if s.ClassID == classID {
			matched = append(matched, s)
		}
	}
	return matched, nil
}

func (m *mockForecastRepo) SearchStudents(search string, limit int) ([]services.StudentSearchResult, error) {
	var out []services.StudentSearchResult
	for _, s := range m.students {
		name := ""
		if s.User != nil {
			name = s.User.Name
		}
		out = append(out, services.StudentSearchResult{
			ID:         s.ID,
			Name:       name,
			RollNumber: s.RollNumber,
		})
	}
	return out, nil
}

const testJWTSecret = "test-jwt-secret-forecast-handlers-123"

func setupTestForecastRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()

	subMath := models.Subject{ID: 1, Name: "Math", ClassID: 1}
	subEng := models.Subject{ID: 2, Name: "English", ClassID: 1}

	examCT := &models.Exam{ID: 1, Type: models.ExamTypeClassTest, Session: "2026"}
	examTerm := &models.Exam{ID: 2, Type: models.ExamTypeTerm, Session: "2026"}

	mockRepo := &mockForecastRepo{
		students: []models.Student{
			{
				ID:         1,
				UserID:     101,
				RollNumber: "R101",
				ClassID:    1,
				User:       &models.User{ID: 101, Name: "Alice Student", Role: models.RoleStudent},
			},
			{
				ID:         2,
				UserID:     102,
				RollNumber: "R102",
				ClassID:    1,
				User:       &models.User{ID: 102, Name: "Bob Student", Role: models.RoleStudent},
			},
		},
		subjects: []models.Subject{subMath, subEng},
		results: []models.Result{
			{StudentID: 1, SubjectID: 1, ExamID: 1, Exam: examCT, MarksObtained: 80, FullMarks: 100},
			{StudentID: 1, SubjectID: 1, ExamID: 2, Exam: examTerm, MarksObtained: 75, FullMarks: 100},
		},
	}

	svc := services.NewForecastService(mockRepo)
	handler := NewForecastHandler(svc)

	api := r.Group("/api")
	api.Use(middleware.AuthRequired(testJWTSecret))
	{
		api.GET("/forecast", handler.GetForecast)
		api.POST("/forecast/simulate", handler.Simulate)
		api.GET("/forecast/target", handler.RequiredMarksForTarget)
		api.GET("/forecast/students", handler.GetStudents)
	}

	return r
}

func TestForecastHandlerAccessControl(t *testing.T) {
	r := setupTestForecastRouter()

	studentToken, _ := utils.GenerateToken(101, models.RoleStudent, testJWTSecret, 1)
	teacherToken, _ := utils.GenerateToken(201, models.RoleTeacher, testJWTSecret, 1)

	// 1. Student queries own student_id -> 200 OK
	req, _ := http.NewRequest(http.MethodGet, "/api/forecast?student_id=1&session=2026", nil)
	req.Header.Set("Authorization", "Bearer "+studentToken)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200 for student querying own ID, got %d: %s", w.Code, w.Body.String())
	}

	// 2. Student queries another student's ID (ID 2) -> 403 Forbidden
	req, _ = http.NewRequest(http.MethodGet, "/api/forecast?student_id=2&session=2026", nil)
	req.Header.Set("Authorization", "Bearer "+studentToken)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("expected 403 for student querying other student ID, got %d", w.Code)
	}

	// 3. Student queries without student_id -> defaults to own ID -> 200 OK
	req, _ = http.NewRequest(http.MethodGet, "/api/forecast?session=2026", nil)
	req.Header.Set("Authorization", "Bearer "+studentToken)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200 for student omitting student_id (default to own), got %d", w.Code)
	}

	// 4. Student calls /api/forecast/students -> 403 Forbidden
	req, _ = http.NewRequest(http.MethodGet, "/api/forecast/students", nil)
	req.Header.Set("Authorization", "Bearer "+studentToken)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("expected 403 for student accessing student search, got %d", w.Code)
	}

	// 5. Teacher calls /api/forecast/students -> 200 OK
	req, _ = http.NewRequest(http.MethodGet, "/api/forecast/students", nil)
	req.Header.Set("Authorization", "Bearer "+teacherToken)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200 for teacher searching students, got %d", w.Code)
	}

	// 6. Teacher queries without student_id -> 400 Bad Request
	req, _ = http.NewRequest(http.MethodGet, "/api/forecast", nil)
	req.Header.Set("Authorization", "Bearer "+teacherToken)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for teacher omitting student_id, got %d", w.Code)
	}

	// 7. Teacher queries with valid student_id -> 200 OK
	req, _ = http.NewRequest(http.MethodGet, "/api/forecast?student_id=1&session=2026", nil)
	req.Header.Set("Authorization", "Bearer "+teacherToken)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200 for teacher querying student 1, got %d", w.Code)
	}
}

func TestSimulateHandlerValidation(t *testing.T) {
	r := setupTestForecastRouter()
	teacherToken, _ := utils.GenerateToken(201, models.RoleTeacher, testJWTSecret, 1)

	// 1. Invalid marks: marks > full_marks -> 400 Bad Request
	bodyBad, _ := json.Marshal(SimulateRequest{
		StudentID: 1,
		Session:   "2026",
		Expected: []services.ExpectedMarkInput{
			{SubjectID: 1, ExamType: models.ExamTypeFinal, Marks: 120, FullMarks: 100},
		},
	})

	req, _ := http.NewRequest(http.MethodPost, "/api/forecast/simulate", bytes.NewReader(bodyBad))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+teacherToken)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for marks > fullMarks, got %d", w.Code)
	}

	// 2. Valid marks -> 200 OK
	bodyGood, _ := json.Marshal(SimulateRequest{
		StudentID: 1,
		Session:   "2026",
		Expected: []services.ExpectedMarkInput{
			{SubjectID: 1, ExamType: models.ExamTypeFinal, Marks: 85, FullMarks: 100},
		},
	})

	req, _ = http.NewRequest(http.MethodPost, "/api/forecast/simulate", bytes.NewReader(bodyGood))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+teacherToken)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200 for valid simulate request, got %d: %s", w.Code, w.Body.String())
	}
}

func TestTargetHandlerValidation(t *testing.T) {
	r := setupTestForecastRouter()
	teacherToken, _ := utils.GenerateToken(201, models.RoleTeacher, testJWTSecret, 1)

	// 1. Invalid target GPA -> 400 Bad Request
	req, _ := http.NewRequest(http.MethodGet, "/api/forecast/target?student_id=1&target_gpa=9.5", nil)
	req.Header.Set("Authorization", "Bearer "+teacherToken)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for invalid target GPA, got %d", w.Code)
	}

	// 2. Valid target GPA -> 200 OK
	req, _ = http.NewRequest(http.MethodGet, "/api/forecast/target?student_id=1&target_gpa=4.0", nil)
	req.Header.Set("Authorization", "Bearer "+teacherToken)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200 for valid target request, got %d: %s", w.Code, w.Body.String())
	}
}
