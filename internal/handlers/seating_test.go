package handlers

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/middleware"
	"github.com/user/vidya-pathsala/internal/models"
	"github.com/user/vidya-pathsala/internal/services"
	"github.com/user/vidya-pathsala/internal/utils"
)

type mockSeatingRepo struct {
	halls       []models.ExamHall
	exams       []models.Exam
	students    []services.StudentAllocInfo
	plans       map[uint]*models.SeatingPlan
	planByExam  map[uint]*models.SeatingPlan
	assignments map[uint][]models.SeatAssignment // planID -> assignments
	studentMap  map[uint]*models.Student         // userID -> Student
}

func newMockSeatingRepo() *mockSeatingRepo {
	return &mockSeatingRepo{
		halls: []models.ExamHall{
			{ID: 1, Name: "Main Auditorium", Rows: 5, Columns: 6, Capacity: 30, IsActive: true},
			{ID: 2, Name: "Science Hall", Rows: 4, Columns: 5, Capacity: 20, IsActive: true},
		},
		exams: []models.Exam{
			{ID: 10, Name: "Math Final", ClassID: 1, Session: "2026"},
			{ID: 20, Name: "Physics Final", ClassID: 2, Session: "2026"},
		},
		students: []services.StudentAllocInfo{
			{StudentID: 101, RollNumber: "101", Name: "Student 1", ClassID: 1, ClassName: "Class 9"},
			{StudentID: 102, RollNumber: "102", Name: "Student 2", ClassID: 1, ClassName: "Class 9"},
		},
		plans:       make(map[uint]*models.SeatingPlan),
		planByExam:  make(map[uint]*models.SeatingPlan),
		assignments: make(map[uint][]models.SeatAssignment),
		studentMap: map[uint]*models.Student{
			1: {ID: 101, UserID: 1, RollNumber: "101", ClassID: 1, User: &models.User{ID: 1, Name: "Student 1"}, Class: &models.Class{ID: 1, Name: "Class 9"}},
			2: {ID: 102, UserID: 2, RollNumber: "102", ClassID: 1, User: &models.User{ID: 2, Name: "Student 2"}, Class: &models.Class{ID: 1, Name: "Class 9"}},
		},
	}
}

func (m *mockSeatingRepo) GetExam(examID uint) (*models.Exam, error) {
	for _, e := range m.exams {
		if e.ID == examID {
			return &e, nil
		}
	}
	return nil, errors.New("exam not found")
}

func (m *mockSeatingRepo) GetExams(examIDs []uint) ([]models.Exam, error) {
	var out []models.Exam
	for _, id := range examIDs {
		for _, e := range m.exams {
			if e.ID == id {
				out = append(out, e)
			}
		}
	}
	return out, nil
}

func (m *mockSeatingRepo) GetEligibleStudents(classIDs []uint) ([]services.StudentAllocInfo, error) {
	if len(classIDs) == 0 {
		return m.students, nil
	}
	var out []services.StudentAllocInfo
	for _, s := range m.students {
		for _, cID := range classIDs {
			if s.ClassID == cID {
				out = append(out, s)
			}
		}
	}
	return out, nil
}

func (m *mockSeatingRepo) GetHalls(hallIDs []uint, activeOnly bool) ([]models.ExamHall, error) {
	var out []models.ExamHall
	for _, h := range m.halls {
		if activeOnly && !h.IsActive {
			continue
		}
		if len(hallIDs) == 0 {
			out = append(out, h)
			continue
		}
		for _, id := range hallIDs {
			if h.ID == id {
				out = append(out, h)
			}
		}
	}
	return out, nil
}

func (m *mockSeatingRepo) GetAllHalls() ([]models.ExamHall, error) {
	return m.halls, nil
}

func (m *mockSeatingRepo) GetHallByID(id uint) (*models.ExamHall, error) {
	for _, h := range m.halls {
		if h.ID == id {
			return &h, nil
		}
	}
	return nil, errors.New("hall not found")
}

func (m *mockSeatingRepo) CreateHall(hall *models.ExamHall) error {
	for _, h := range m.halls {
		if h.Name == hall.Name {
			return errors.New("duplicate hall name")
		}
	}
	hall.ID = uint(len(m.halls) + 1)
	hall.Capacity = hall.Rows * hall.Columns
	m.halls = append(m.halls, *hall)
	return nil
}

func (m *mockSeatingRepo) UpdateHall(hall *models.ExamHall) error {
	for i, h := range m.halls {
		if h.ID == hall.ID {
			m.halls[i] = *hall
			return nil
		}
	}
	return errors.New("hall not found")
}

func (m *mockSeatingRepo) DeleteHall(id uint) error {
	for i, h := range m.halls {
		if h.ID == id {
			m.halls = append(m.halls[:i], m.halls[i+1:]...)
			return nil
		}
	}
	return errors.New("hall not found")
}

func (m *mockSeatingRepo) IsHallUsedInPlan(hallID uint) (bool, error) {
	for _, assigns := range m.assignments {
		for _, a := range assigns {
			if a.HallID == hallID {
				return true, nil
			}
		}
	}
	return false, nil
}

func (m *mockSeatingRepo) SavePlan(plan *models.SeatingPlan, assignments []models.SeatAssignment, replace bool) error {
	if _, exists := m.planByExam[plan.ExamID]; exists && !replace {
		return services.ErrPlanConflict
	}
	plan.ID = uint(len(m.plans) + 1)
	m.plans[plan.ID] = plan
	m.planByExam[plan.ExamID] = plan
	for i := range assignments {
		assignments[i].PlanID = plan.ID
		// link hall
		for _, h := range m.halls {
			if h.ID == assignments[i].HallID {
				hCopy := h
				assignments[i].Hall = &hCopy
			}
		}
		// link student
		for _, s := range m.students {
			if s.StudentID == assignments[i].StudentID {
				assignments[i].Student = &models.Student{
					ID:         s.StudentID,
					RollNumber: s.RollNumber,
					ClassID:    s.ClassID,
					User:       &models.User{Name: s.Name},
					Class:      &models.Class{Name: s.ClassName},
				}
			}
		}
	}
	plan.Assignments = assignments
	m.assignments[plan.ID] = assignments
	return nil
}

func (m *mockSeatingRepo) GetPlan(planID uint) (*models.SeatingPlan, error) {
	p, ok := m.plans[planID]
	if !ok {
		return nil, errors.New("seating plan not found")
	}
	return p, nil
}

func (m *mockSeatingRepo) GetPlanByExam(examID uint) (*models.SeatingPlan, error) {
	p, ok := m.planByExam[examID]
	if !ok {
		return nil, errors.New("plan not found")
	}
	return p, nil
}

func (m *mockSeatingRepo) GetStudentSeat(planID uint, studentID uint) (*models.SeatAssignment, error) {
	assigns := m.assignments[planID]
	for _, a := range assigns {
		if a.StudentID == studentID {
			return &a, nil
		}
	}
	return nil, errors.New("seat not found")
}

func (m *mockSeatingRepo) DeletePlan(planID uint) error {
	p, ok := m.plans[planID]
	if !ok {
		return errors.New("plan not found")
	}
	delete(m.planByExam, p.ExamID)
	delete(m.plans, planID)
	delete(m.assignments, planID)
	return nil
}

func (m *mockSeatingRepo) PublishPlan(planID uint) error {
	p, ok := m.plans[planID]
	if !ok {
		return errors.New("plan not found")
	}
	p.Status = services.PlanStatusPublished
	return nil
}

func (m *mockSeatingRepo) GetLookups() ([]services.ExamLookupInfo, []services.ClassLookupInfo, error) {
	var examLookups []services.ExamLookupInfo
	for _, e := range m.exams {
		examLookups = append(examLookups, services.ExamLookupInfo{
			ID:      e.ID,
			Name:    e.Name,
			ClassID: e.ClassID,
			Session: e.Session,
		})
	}
	return examLookups, []services.ClassLookupInfo{{ID: 1, Name: "Class 9", StudentCount: 2}}, nil
}

func (m *mockSeatingRepo) GetStudentByUserID(userID uint) (*models.Student, error) {
	s, ok := m.studentMap[userID]
	if !ok {
		return nil, errors.New("student not found")
	}
	return s, nil
}

const testSeatingJWTSecret = "test-seating-jwt-secret-xyz-12345"

func setupTestSeatingRouter(repo *mockSeatingRepo) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()

	svc := services.NewSeatingService(repo)
	handler := NewSeatingHandler(svc)

	api := r.Group("/api")
	api.Use(middleware.AuthRequired(testSeatingJWTSecret))
	{
		adminOnly := api.Group("", middleware.RequireRole(models.RoleAdmin))
		adminOnly.GET("/exam-halls", handler.GetHalls)
		adminOnly.POST("/exam-halls", handler.CreateHall)
		adminOnly.PUT("/exam-halls/:id", handler.UpdateHall)
		adminOnly.DELETE("/exam-halls/:id", handler.DeleteHall)

		api.GET("/seating-plan/lookups", middleware.RequireRole(models.RoleAdmin), handler.GetLookups)
		api.GET("/seating-plan/mine", handler.GetMySeat)
		api.GET("/seating-plan", middleware.RequireRole(models.RoleAdmin), handler.GetPlanByExam)
		api.POST("/seating-plan", middleware.RequireRole(models.RoleAdmin), handler.GeneratePlan)

		api.GET("/seating-plan/:id/export.csv", middleware.RequireRole(models.RoleAdmin), handler.ExportCSV)
		api.POST("/seating-plan/:id/publish", middleware.RequireRole(models.RoleAdmin), handler.PublishPlan)
		api.GET("/seating-plan/:id", middleware.RequireRole(models.RoleAdmin, models.RoleTeacher), handler.GetPlan)
		api.DELETE("/seating-plan/:id", middleware.RequireRole(models.RoleAdmin), handler.DeletePlan)
	}

	return r
}

func TestSeatingHandlerStatusCodes(t *testing.T) {
	repo := newMockSeatingRepo()
	r := setupTestSeatingRouter(repo)

	adminToken, _ := utils.GenerateToken(999, models.RoleAdmin, testSeatingJWTSecret, 1)
	studentToken, _ := utils.GenerateToken(1, models.RoleStudent, testSeatingJWTSecret, 1) // UserID 1 -> StudentID 101

	// --- 1. Test 403 Forbidden: Student tries to generate seating plan ---
	bodyGen, _ := json.Marshal(GeneratePlanPayload{
		ExamID:  10,
		HallIDs: []uint{1},
	})
	req, _ := http.NewRequest(http.MethodPost, "/api/seating-plan", bytes.NewReader(bodyGen))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+studentToken)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden {
		t.Errorf("expected 403 for student generating plan, got %d", w.Code)
	}

	// --- 2. Test 400 Bad Request: Create hall with invalid dimensions (> 30) ---
	bodyBadHall, _ := json.Marshal(HallInput{
		Name:    "Super Hall",
		Rows:    50,
		Columns: 10,
	})
	req, _ = http.NewRequest(http.MethodPost, "/api/exam-halls", bytes.NewReader(bodyBadHall))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+adminToken)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for rows > 30, got %d", w.Code)
	}

	// --- 3. Test 200 OK: Admin creates and lists halls ---
	bodyGoodHall, _ := json.Marshal(HallInput{
		Name:    "Room 101",
		Rows:    5,
		Columns: 5,
	})
	req, _ = http.NewRequest(http.MethodPost, "/api/exam-halls", bytes.NewReader(bodyGoodHall))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+adminToken)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Errorf("expected 201 for creating hall, got %d: %s", w.Code, w.Body.String())
	}

	req, _ = http.NewRequest(http.MethodGet, "/api/exam-halls", nil)
	req.Header.Set("Authorization", "Bearer "+adminToken)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("expected 200 for listing halls, got %d", w.Code)
	}

	// --- 4. Test 422 Unprocessable Entity: Capacity overflow ---
	// Add 50 more dummy students to repo
	for i := 200; i < 260; i++ {
		repo.students = append(repo.students, services.StudentAllocInfo{
			StudentID:  uint(i),
			RollNumber: fmt.Sprintf("R%d", i),
			ClassID:    1,
		})
	}
	// Select only Hall 2 (capacity 20) for 62 students -> capacity overflow!
	bodyOverflow, _ := json.Marshal(GeneratePlanPayload{
		ExamID:  10,
		HallIDs: []uint{2},
	})
	req, _ = http.NewRequest(http.MethodPost, "/api/seating-plan", bytes.NewReader(bodyOverflow))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+adminToken)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusUnprocessableEntity {
		t.Errorf("expected 422 for capacity overflow, got %d: %s", w.Code, w.Body.String())
	}

	// Reset students back to 2
	repo.students = repo.students[:2]

	// --- 5. Test 201 Created: Successful generation ---
	bodySuccess, _ := json.Marshal(GeneratePlanPayload{
		ExamID:  10,
		HallIDs: []uint{1, 2},
	})
	req, _ = http.NewRequest(http.MethodPost, "/api/seating-plan", bytes.NewReader(bodySuccess))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+adminToken)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Errorf("expected 201 for plan generation, got %d: %s", w.Code, w.Body.String())
	}

	// --- 6. Test 409 Conflict: Regenerate without replace flag ---
	req, _ = http.NewRequest(http.MethodPost, "/api/seating-plan", bytes.NewReader(bodySuccess))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+adminToken)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusConflict {
		t.Errorf("expected 409 for duplicate generation without replace, got %d: %s", w.Code, w.Body.String())
	}

	// --- 7. Test 404 Not Found: Student checks seat before plan is published ---
	req, _ = http.NewRequest(http.MethodGet, "/api/seating-plan/mine?exam_id=10", nil)
	req.Header.Set("Authorization", "Bearer "+studentToken)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusNotFound {
		t.Errorf("expected 404 for student seat before publication, got %d: %s", w.Code, w.Body.String())
	}

	// --- 8. Publish plan and test 200 OK for student seat ---
	req, _ = http.NewRequest(http.MethodPost, "/api/seating-plan/1/publish", nil)
	req.Header.Set("Authorization", "Bearer "+adminToken)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("expected 200 for publishing plan, got %d", w.Code)
	}

	req, _ = http.NewRequest(http.MethodGet, "/api/seating-plan/mine?exam_id=10", nil)
	req.Header.Set("Authorization", "Bearer "+studentToken)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("expected 200 for student seat after publication, got %d: %s", w.Code, w.Body.String())
	}

	// --- 9. Test CSV Export ---
	req, _ = http.NewRequest(http.MethodGet, "/api/seating-plan/1/export.csv", nil)
	req.Header.Set("Authorization", "Bearer "+adminToken)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("expected 200 for CSV export, got %d", w.Code)
	}
	if w.Header().Get("Content-Type") != "text/csv" {
		t.Errorf("expected Content-Type text/csv, got %s", w.Header().Get("Content-Type"))
	}
}
