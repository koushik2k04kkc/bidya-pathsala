package services

import (
	"errors"
	"testing"

	"github.com/user/vidya-pathsala/internal/models"
)

type fakeResultRepo struct {
	exams    []models.Exam
	rows     []ResultRowView
	students map[uint]*models.Student
}

func (f *fakeResultRepo) GetLookups(bool) (*ResultLookupsResponse, error) {
	return &ResultLookupsResponse{Exams: f.exams}, nil
}
func (f *fakeResultRepo) CreateExam(e *models.Exam) error {
	e.ID = uint(len(f.exams) + 1)
	f.exams = append(f.exams, *e)
	return nil
}
func (f *fakeResultRepo) ListExams(uint, string, string) ([]models.Exam, error) {
	return f.exams, nil
}
func (f *fakeResultRepo) GetExamByID(id uint) (*models.Exam, error) {
	for _, e := range f.exams {
		if e.ID == id {
			return &e, nil
		}
	}
	return nil, ErrExamNotFound
}
func (f *fakeResultRepo) GetStudentByUserID(uid uint) (*models.Student, error) {
	st, ok := f.students[uid]
	if !ok {
		return nil, ErrStudentNotFound
	}
	return st, nil
}
func (f *fakeResultRepo) UpsertResult(res *models.Result) error {
	for i := range f.rows {
		if f.rows[i].StudentID == res.StudentID && f.rows[i].ExamID == res.ExamID && f.rows[i].SubjectID == res.SubjectID {
			f.rows[i].MarksObtained = res.MarksObtained
			f.rows[i].FullMarks = res.FullMarks
			f.rows[i].Grade = res.Grade
			f.rows[i].GradePoint = res.GradePoint
			return nil
		}
	}
	res.ID = uint(len(f.rows) + 1)
	f.rows = append(f.rows, ResultRowView{
		ID: res.ID, StudentID: res.StudentID, ExamID: res.ExamID, SubjectID: res.SubjectID,
		MarksObtained: res.MarksObtained, FullMarks: res.FullMarks, Grade: res.Grade, GradePoint: res.GradePoint,
	})
	return nil
}
func (f *fakeResultRepo) ListResults(filter ResultFilter) ([]ResultRowView, error) {
	var out []ResultRowView
	for _, rw := range f.rows {
		if filter.StudentID > 0 && rw.StudentID != filter.StudentID {
			continue
		}
		if filter.ExamID > 0 && rw.ExamID != filter.ExamID {
			continue
		}
		out = append(out, rw)
	}
	return out, nil
}
func (f *fakeResultRepo) DeleteResult(id uint) error {
	for i, rw := range f.rows {
		if rw.ID == id {
			f.rows = append(f.rows[:i], f.rows[i+1:]...)
			return nil
		}
	}
	return ErrResultNotFound
}

func TestResultService_MarksGPAScopingAndValidation(t *testing.T) {
	repo := &fakeResultRepo{
		students: map[uint]*models.Student{
			101: {ID: 1, UserID: 101},
			102: {ID: 2, UserID: 102},
		},
	}
	svc := NewResultService(repo)

	if _, err := svc.CreateExam(models.RoleStudent, CreateExamInput{Name: "Term", Type: "term", ClassID: 1, Session: "2026"}); !errors.Is(err, ErrResultForbidden) {
		t.Fatalf("student should not create exam, got %v", err)
	}
	ex, err := svc.CreateExam(models.RoleTeacher, CreateExamInput{Name: "Mid Term", Type: "term", ClassID: 1, Session: "2026"})
	if err != nil || ex.ID == 0 {
		t.Fatalf("teacher create exam failed: %v", err)
	}

	if _, err := svc.UpsertMark(models.RoleTeacher, UpsertResultInput{StudentID: 1, ExamID: ex.ID, SubjectID: 1, MarksObtained: 110, FullMarks: 100}); !errors.Is(err, ErrInvalidMarksInput) {
		t.Fatalf("expected ErrInvalidMarksInput for > full_marks, got %v", err)
	}

	r1, err := svc.UpsertMark(models.RoleTeacher, UpsertResultInput{StudentID: 1, ExamID: ex.ID, SubjectID: 1, MarksObtained: 42, FullMarks: 50})
	if err != nil || r1.Grade != "A+" || r1.GradePoint != 5.0 {
		t.Fatalf("expected 42/50 -> A+ (5.0), got %+v err=%v", r1, err)
	}
	_, _ = svc.UpsertMark(models.RoleTeacher, UpsertResultInput{StudentID: 1, ExamID: ex.ID, SubjectID: 2, MarksObtained: 72, FullMarks: 100})
	_, _ = svc.UpsertMark(models.RoleTeacher, UpsertResultInput{StudentID: 2, ExamID: ex.ID, SubjectID: 1, MarksObtained: 20, FullMarks: 100})

	// Student 101 sees ONLY student 1 rows even if querying student_id=2
	s1Rows, err := svc.ListResults(models.RoleStudent, 101, ResultFilter{StudentID: 2})
	if err != nil || len(s1Rows) != 2 {
		t.Fatalf("expected 2 scoped rows for student 101, got %d err=%v", len(s1Rows), err)
	}

	gpa1, err := svc.ComputeGPASummary(models.RoleStudent, 101, 2, ex.ID)
	if err != nil || !gpa1.Passed || gpa1.GPA != 4.5 {
		t.Fatalf("expected GPA 4.50 for student 1 (5.0+4.0)/2, got %+v err=%v", gpa1, err)
	}

	gpa2, err := svc.ComputeGPASummary(models.RoleStudent, 102, 2, ex.ID)
	if err != nil || gpa2.Passed || gpa2.GPA != 0 || gpa2.OverallGrade != "F" {
		t.Fatalf("expected Fail / GPA 0 for student 2, got %+v err=%v", gpa2, err)
	}
}
