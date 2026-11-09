package services

import (
	"errors"
	"strings"
	"testing"

	"github.com/user/vidya-pathsala/internal/models"
)

type fakeForecastRepo struct {
	students []models.Student
	subjects []models.Subject
	results  []models.Result
}

func (r *fakeForecastRepo) GetStudent(studentID uint) (*models.Student, error) {
	for _, s := range r.students {
		if s.ID == studentID {
			return &s, nil
		}
	}
	return nil, errors.New("student not found")
}

func (r *fakeForecastRepo) GetStudentByUserID(userID uint) (*models.Student, error) {
	for _, s := range r.students {
		if s.UserID == userID {
			return &s, nil
		}
	}
	return nil, errors.New("student not found")
}

func (r *fakeForecastRepo) GetStudentResults(studentID uint, session string) ([]models.Result, error) {
	var matched []models.Result
	for _, res := range r.results {
		if res.StudentID == studentID {
			if session == "" || (res.Exam != nil && res.Exam.Session == session) {
				matched = append(matched, res)
			}
		}
	}
	return matched, nil
}

func (r *fakeForecastRepo) GetClassSubjects(classID uint) ([]models.Subject, error) {
	var matched []models.Subject
	for _, s := range r.subjects {
		if s.ClassID == classID {
			matched = append(matched, s)
		}
	}
	return matched, nil
}

func (r *fakeForecastRepo) SearchStudents(search string, limit int) ([]StudentSearchResult, error) {
	var out []StudentSearchResult
	for _, s := range r.students {
		name := ""
		if s.User != nil {
			name = s.User.Name
		}
		if search == "" || strings.Contains(strings.ToLower(name), strings.ToLower(search)) {
			out = append(out, StudentSearchResult{
				ID:         s.ID,
				Name:       name,
				RollNumber: s.RollNumber,
			})
		}
	}
	return out, nil
}

func setupTestService(subjects []models.Subject, results []models.Result) *ForecastService {
	repo := &fakeForecastRepo{
		students: []models.Student{
			{
				ID:         1,
				UserID:     10,
				RollNumber: "101",
				ClassID:    1,
				User:       &models.User{ID: 10, Name: "Test Student"},
				Class:      &models.Class{ID: 1, Name: "Class 9"},
			},
		},
		subjects: subjects,
		results:  results,
	}
	return NewForecastService(repo)
}

func TestForecastScenarios(t *testing.T) {
	subMath := models.Subject{ID: 1, Name: "Math", Code: "MATH101", ClassID: 1}
	subEnglish := models.Subject{ID: 2, Name: "English", Code: "ENG101", ClassID: 1}
	subScience := models.Subject{ID: 3, Name: "Science", Code: "SCI101", ClassID: 1}
	subjects := []models.Subject{subMath, subEnglish, subScience}

	examCT := &models.Exam{ID: 1, Type: models.ExamTypeClassTest, Session: "2026"}
	examTerm := &models.Exam{ID: 2, Type: models.ExamTypeTerm, Session: "2026"}
	examFinal := &models.Exam{ID: 3, Type: models.ExamTypeFinal, Session: "2026"}

	tests := []struct {
		name            string
		results         []models.Result
		expectedMarks   map[uint]map[string]float64
		wantGPA         float64
		wantFailedCount int
		wantMissingSub  string
		wantPartial     bool
	}{
		{
			name: "0 marks: student gets 0 on all exams resulting in 0.0 GPA and F grades",
			results: []models.Result{
				{StudentID: 1, SubjectID: 1, ExamID: 1, Exam: examCT, MarksObtained: 0, FullMarks: 100},
				{StudentID: 1, SubjectID: 1, ExamID: 2, Exam: examTerm, MarksObtained: 0, FullMarks: 100},
				{StudentID: 1, SubjectID: 1, ExamID: 3, Exam: examFinal, MarksObtained: 0, FullMarks: 100},
			},
			wantGPA:         0.0,
			wantFailedCount: 1,
			wantMissingSub:  "English",
		},
		{
			name: "full marks: student gets 100 on all exams resulting in 5.0 GPA",
			results: []models.Result{
				{StudentID: 1, SubjectID: 1, ExamID: 1, Exam: examCT, MarksObtained: 100, FullMarks: 100},
				{StudentID: 1, SubjectID: 1, ExamID: 2, Exam: examTerm, MarksObtained: 100, FullMarks: 100},
				{StudentID: 1, SubjectID: 1, ExamID: 3, Exam: examFinal, MarksObtained: 100, FullMarks: 100},
			},
			wantGPA:         5.0,
			wantFailedCount: 0,
		},
		{
			name: "all F: all subjects have marks below 33% resulting in 0.0 GPA",
			results: []models.Result{
				{StudentID: 1, SubjectID: 1, ExamID: 1, Exam: examCT, MarksObtained: 20, FullMarks: 100},
				{StudentID: 1, SubjectID: 1, ExamID: 2, Exam: examTerm, MarksObtained: 25, FullMarks: 100},
				{StudentID: 1, SubjectID: 1, ExamID: 3, Exam: examFinal, MarksObtained: 20, FullMarks: 100},
				{StudentID: 1, SubjectID: 2, ExamID: 1, Exam: examCT, MarksObtained: 15, FullMarks: 100},
				{StudentID: 1, SubjectID: 2, ExamID: 2, Exam: examTerm, MarksObtained: 10, FullMarks: 100},
				{StudentID: 1, SubjectID: 2, ExamID: 3, Exam: examFinal, MarksObtained: 30, FullMarks: 100},
			},
			wantGPA:         0.0,
			wantFailedCount: 2,
		},
		{
			name: "one F rule: one failed subject reduces overall GPA to 0.0 when FailMakesGPAZero is true",
			results: []models.Result{
				// Math has 85% -> A+ (5.0)
				{StudentID: 1, SubjectID: 1, ExamID: 1, Exam: examCT, MarksObtained: 85, FullMarks: 100},
				{StudentID: 1, SubjectID: 1, ExamID: 2, Exam: examTerm, MarksObtained: 85, FullMarks: 100},
				{StudentID: 1, SubjectID: 1, ExamID: 3, Exam: examFinal, MarksObtained: 85, FullMarks: 100},
				// English has 20% -> F (0.0)
				{StudentID: 1, SubjectID: 2, ExamID: 1, Exam: examCT, MarksObtained: 20, FullMarks: 100},
				{StudentID: 1, SubjectID: 2, ExamID: 2, Exam: examTerm, MarksObtained: 20, FullMarks: 100},
				{StudentID: 1, SubjectID: 2, ExamID: 3, Exam: examFinal, MarksObtained: 20, FullMarks: 100},
			},
			wantGPA:         0.0,
			wantFailedCount: 1,
		},
		{
			name: "missing subjects: subject without existing data or expected marks is listed in missing_subjects",
			results: []models.Result{
				{StudentID: 1, SubjectID: 1, ExamID: 1, Exam: examCT, MarksObtained: 80, FullMarks: 100},
				{StudentID: 1, SubjectID: 1, ExamID: 2, Exam: examTerm, MarksObtained: 80, FullMarks: 100},
				{StudentID: 1, SubjectID: 1, ExamID: 3, Exam: examFinal, MarksObtained: 80, FullMarks: 100},
			},
			wantGPA:        5.0,
			wantMissingSub: "English",
		},
		{
			name: "partial weights: re-normalizes available exam types (CT 20% + Term 30%) without final exam",
			results: []models.Result{
				// CT = 80%, Term = 70%. Normalized: 80*(0.2/0.5) + 70*(0.3/0.5) = 32 + 42 = 74% (A, 4.0)
				{StudentID: 1, SubjectID: 1, ExamID: 1, Exam: examCT, MarksObtained: 80, FullMarks: 100},
				{StudentID: 1, SubjectID: 1, ExamID: 2, Exam: examTerm, MarksObtained: 70, FullMarks: 100},
			},
			wantGPA:     4.0,
			wantPartial: true,
		},
		{
			name: "rounding: averages subject grade points rounded to 2 decimal places",
			results: []models.Result{
				// Math: 75% -> A (4.0)
				{StudentID: 1, SubjectID: 1, ExamID: 1, Exam: examCT, MarksObtained: 75, FullMarks: 100},
				{StudentID: 1, SubjectID: 1, ExamID: 2, Exam: examTerm, MarksObtained: 75, FullMarks: 100},
				{StudentID: 1, SubjectID: 1, ExamID: 3, Exam: examFinal, MarksObtained: 75, FullMarks: 100},
				// English: 65% -> A- (3.5)
				{StudentID: 1, SubjectID: 2, ExamID: 1, Exam: examCT, MarksObtained: 65, FullMarks: 100},
				{StudentID: 1, SubjectID: 2, ExamID: 2, Exam: examTerm, MarksObtained: 65, FullMarks: 100},
				{StudentID: 1, SubjectID: 2, ExamID: 3, Exam: examFinal, MarksObtained: 65, FullMarks: 100},
			},
			// Average of 4.0 and 3.5 = 3.75
			wantGPA: 3.75,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := setupTestService(subjects, tt.results)
			res, err := svc.Forecast(1, "2026", tt.expectedMarks)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if res.GPA != tt.wantGPA {
				t.Errorf("GPA = %v, want %v", res.GPA, tt.wantGPA)
			}
			if tt.wantFailedCount > 0 && len(res.FailedSubjects) != tt.wantFailedCount {
				t.Errorf("len(FailedSubjects) = %v, want %v", len(res.FailedSubjects), tt.wantFailedCount)
			}
			if tt.wantMissingSub != "" {
				found := false
				for _, ms := range res.MissingSubjects {
					if ms == tt.wantMissingSub {
						found = true
						break
					}
				}
				if !found {
					t.Errorf("expected %s in MissingSubjects, got %v", tt.wantMissingSub, res.MissingSubjects)
				}
			}
			if tt.wantPartial && !res.IsPartial {
				t.Errorf("expected IsPartial = true, got false")
			}
		})
	}
}

func TestSimulateInvalidMarks(t *testing.T) {
	subMath := models.Subject{ID: 1, Name: "Math", ClassID: 1}
	svc := setupTestService([]models.Subject{subMath}, nil)

	// Negative marks
	_, err := svc.Simulate(1, "2026", []ExpectedMarkInput{
		{SubjectID: 1, ExamType: models.ExamTypeFinal, Marks: -5, FullMarks: 100},
	})
	if err == nil {
		t.Error("expected error for negative marks, got nil")
	}

	// Marks exceeding full marks
	_, err = svc.Simulate(1, "2026", []ExpectedMarkInput{
		{SubjectID: 1, ExamType: models.ExamTypeFinal, Marks: 105, FullMarks: 100},
	})
	if err == nil {
		t.Error("expected error for marks exceeding full marks, got nil")
	}

	// Invalid exam type
	_, err = svc.Simulate(1, "2026", []ExpectedMarkInput{
		{SubjectID: 1, ExamType: "quiz", Marks: 80, FullMarks: 100},
	})
	if err == nil {
		t.Error("expected error for invalid exam type, got nil")
	}
}

func TestRequiredMarksForTarget(t *testing.T) {
	subMath := models.Subject{ID: 1, Name: "Math", ClassID: 1}
	subEnglish := models.Subject{ID: 2, Name: "English", ClassID: 1}
	subjects := []models.Subject{subMath, subEnglish}

	examCT := &models.Exam{ID: 1, Type: models.ExamTypeClassTest, Session: "2026"}
	examTerm := &models.Exam{ID: 2, Type: models.ExamTypeTerm, Session: "2026"}

	// Math: CT=70, Term=70; English: CT=70, Term=70 (current partial is 70% -> Grade A, 4.0)
	results := []models.Result{
		{StudentID: 1, SubjectID: 1, ExamID: 1, Exam: examCT, MarksObtained: 70, FullMarks: 100},
		{StudentID: 1, SubjectID: 1, ExamID: 2, Exam: examTerm, MarksObtained: 70, FullMarks: 100},
		{StudentID: 1, SubjectID: 2, ExamID: 1, Exam: examCT, MarksObtained: 70, FullMarks: 100},
		{StudentID: 1, SubjectID: 2, ExamID: 2, Exam: examTerm, MarksObtained: 70, FullMarks: 100},
	}

	svc := setupTestService(subjects, results)

	// 1. Target Already Reached
	targetLow, err := svc.RequiredMarksForTarget(1, "2026", 4.0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if targetLow.Status != "already_reached" {
		t.Errorf("status = %s, want already_reached", targetLow.Status)
	}

	// 2. Reachable Target
	target5, err := svc.RequiredMarksForTarget(1, "2026", 5.0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if target5.Status != "reachable" {
		t.Errorf("status = %s, want reachable", target5.Status)
	}
	if target5.RequiredFinalPercentage < 80.0 {
		t.Errorf("expected required final marks >= 80%% to get A+ (5.0), got %v", target5.RequiredFinalPercentage)
	}

	// 3. Unreachable Target: student has 10% in CT and Term, target 5.0 is impossible
	badResults := []models.Result{
		{StudentID: 1, SubjectID: 1, ExamID: 1, Exam: examCT, MarksObtained: 10, FullMarks: 100},
		{StudentID: 1, SubjectID: 1, ExamID: 2, Exam: examTerm, MarksObtained: 10, FullMarks: 100},
		{StudentID: 1, SubjectID: 2, ExamID: 1, Exam: examCT, MarksObtained: 10, FullMarks: 100},
		{StudentID: 1, SubjectID: 2, ExamID: 2, Exam: examTerm, MarksObtained: 10, FullMarks: 100},
	}
	badSvc := setupTestService(subjects, badResults)
	targetUnreach, err := badSvc.RequiredMarksForTarget(1, "2026", 5.0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if targetUnreach.Status != "unreachable" {
		t.Errorf("status = %s, want unreachable", targetUnreach.Status)
	}
}
