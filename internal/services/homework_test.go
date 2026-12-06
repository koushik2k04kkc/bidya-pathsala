package services

import (
	"errors"
	"testing"
	"time"

	"github.com/user/vidya-pathsala/internal/models"
)

type fakeHomeworkRepo struct {
	assignments []models.HomeworkAssignment
	submissions []models.HomeworkSubmission
	students    map[uint]*models.Student
}

func (f *fakeHomeworkRepo) GetLookups(bool) (*HomeworkLookupsResponse, error) {
	return &HomeworkLookupsResponse{}, nil
}
func (f *fakeHomeworkRepo) CreateAssignment(a *models.HomeworkAssignment) error {
	a.ID = uint(len(f.assignments) + 1)
	f.assignments = append(f.assignments, *a)
	return nil
}
func (f *fakeHomeworkRepo) GetAssignmentByID(id uint) (*models.HomeworkAssignment, error) {
	for _, a := range f.assignments {
		if a.ID == id {
			return &a, nil
		}
	}
	return nil, ErrHomeworkNotFound
}
func (f *fakeHomeworkRepo) DeleteAssignment(id uint) error {
	for i, a := range f.assignments {
		if a.ID == id {
			f.assignments = append(f.assignments[:i], f.assignments[i+1:]...)
			return nil
		}
	}
	return ErrHomeworkNotFound
}
func (f *fakeHomeworkRepo) GetStudentByUserID(uid uint) (*models.Student, error) {
	st, ok := f.students[uid]
	if !ok {
		return nil, ErrStudentNotFound
	}
	return st, nil
}
func (f *fakeHomeworkRepo) ListAssignments(classID, _ uint, _ string, studentID uint, _ time.Time) ([]HomeworkAssignmentView, error) {
	var out []HomeworkAssignmentView
	for _, a := range f.assignments {
		if classID > 0 && a.ClassID != classID {
			continue
		}
		v := HomeworkAssignmentView{ID: a.ID, Title: a.Title, ClassID: a.ClassID, MaxMarks: a.MaxMarks}
		if studentID > 0 {
			v.MyStatus = "pending"
			for _, sb := range f.submissions {
				if sb.AssignmentID == a.ID && sb.StudentID == studentID {
					v.MyStatus = sb.Status
					v.MyMarksAwarded = sb.MarksAwarded
				}
			}
		}
		out = append(out, v)
	}
	return out, nil
}
func (f *fakeHomeworkRepo) UpsertSubmission(sub *models.HomeworkSubmission) error {
	sub.ID = uint(len(f.submissions) + 1)
	f.submissions = append(f.submissions, *sub)
	return nil
}
func (f *fakeHomeworkRepo) ListClassSubmissions(assignID, _ uint) ([]HomeworkSubmissionRow, error) {
	var out []HomeworkSubmissionRow
	for _, sb := range f.submissions {
		if sb.AssignmentID == assignID {
			out = append(out, HomeworkSubmissionRow{SubmissionID: sb.ID, StudentID: sb.StudentID, Status: sb.Status})
		}
	}
	return out, nil
}
func (f *fakeHomeworkRepo) GetSubmissionWithAssignment(subID uint) (*models.HomeworkSubmission, *models.HomeworkAssignment, error) {
	for _, sb := range f.submissions {
		if sb.ID == subID {
			a, _ := f.GetAssignmentByID(sb.AssignmentID)
			return &sb, a, nil
		}
	}
	return nil, nil, ErrSubmissionNotFound
}
func (f *fakeHomeworkRepo) UpdateSubmissionGrade(subID uint, marks float64, fb string, _ time.Time) error {
	for i := range f.submissions {
		if f.submissions[i].ID == subID {
			f.submissions[i].MarksAwarded = &marks
			f.submissions[i].TeacherFeedback = fb
			f.submissions[i].Status = models.SubmissionStatusGraded
			return nil
		}
	}
	return ErrSubmissionNotFound
}

func TestHomeworkService_TeacherCreateStudentSubmitAndGrade(t *testing.T) {
	repo := &fakeHomeworkRepo{
		students: map[uint]*models.Student{
			101: {ID: 1, UserID: 101, ClassID: 8},
			102: {ID: 2, UserID: 102, ClassID: 9},
		},
	}
	svc := NewHomeworkService(repo)

	if _, err := svc.CreateAssignment(models.RoleStudent, 101, CreateHomeworkInput{Title: "Essay", Type: "homework", ClassID: 8, SubjectID: 1, DueDate: "2026-12-20", MaxMarks: 20}); !errors.Is(err, ErrHomeworkForbidden) {
		t.Fatalf("student should not create assignment, got %v", err)
	}

	a, err := svc.CreateAssignment(models.RoleTeacher, 201, CreateHomeworkInput{Title: "Chapter 5 Worksheet", Type: "homework", ClassID: 8, SubjectID: 1, DueDate: "2026-12-20", MaxMarks: 20})
	if err != nil || a.ID == 0 {
		t.Fatalf("teacher create failed: %v", err)
	}

	// Student 102 (class 9) should NOT see class 8 homework
	s2List, _ := svc.ListAssignments(models.RoleStudent, 102, 0, 0, "", 0)
	if len(s2List) != 0 {
		t.Fatalf("expected 0 homework for class 9 student, got %d", len(s2List))
	}

	// Student 101 submits homework
	sub, err := svc.SubmitHomework(models.RoleStudent, 101, a.ID, SubmitHomeworkInput{SubmissionText: "Solved all 10 problems."})
	if err != nil || sub.Status != models.SubmissionStatusSubmitted {
		t.Fatalf("student submit failed: %+v err=%v", sub, err)
	}

	// Over-max grading rejected
	if err := svc.GradeSubmission(models.RoleTeacher, sub.ID, GradeHomeworkInput{MarksAwarded: 25, TeacherFeedback: "Good"}); !errors.Is(err, ErrInvalidGradeMarks) {
		t.Fatalf("expected ErrInvalidGradeMarks, got %v", err)
	}
	if err := svc.GradeSubmission(models.RoleTeacher, sub.ID, GradeHomeworkInput{MarksAwarded: 18, TeacherFeedback: "Well done!"}); err != nil {
		t.Fatalf("grade failed: %v", err)
	}

	s1List, _ := svc.ListAssignments(models.RoleStudent, 101, 0, 0, "", 0)
	if len(s1List) != 1 || s1List[0].MyStatus != "graded" || s1List[0].MyMarksAwarded == nil || *s1List[0].MyMarksAwarded != 18 {
		t.Fatalf("expected graded 18 for student 101, got %+v", s1List)
	}
}
