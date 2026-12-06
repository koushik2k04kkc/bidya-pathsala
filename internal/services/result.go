package services

import (
	"errors"
	"math"
	"strings"
	"time"

	"github.com/user/vidya-pathsala/internal/models"
	"github.com/user/vidya-pathsala/internal/utils"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrResultForbidden      = errors.New("forbidden: access denied")
	ErrResultNotFound       = errors.New("result record not found")
	ErrExamNotFound         = errors.New("exam not found")
	ErrInvalidExamInput     = errors.New("exam name, valid type (class_test|term|final), class_id, and session are required")
	ErrInvalidMarksInput    = errors.New("invalid marks: marks_obtained must be between 0 and full_marks (full_marks > 0)")
	ErrInvalidResultTargets = errors.New("student_id, exam_id, and subject_id are required")
)

type ResultFilter struct {
	ClassID   uint
	ExamID    uint
	SubjectID uint
	StudentID uint
	Session   string
	Search    string
}

type CreateExamInput struct {
	Name      string `json:"name"`
	Type      string `json:"type"` // class_test | term | final
	ClassID   uint   `json:"class_id"`
	Session   string `json:"session"`
	StartDate string `json:"start_date"`
	EndDate   string `json:"end_date"`
}

type UpsertResultInput struct {
	StudentID     uint    `json:"student_id"`
	ExamID        uint    `json:"exam_id"`
	SubjectID     uint    `json:"subject_id"`
	MarksObtained float64 `json:"marks_obtained"`
	FullMarks     float64 `json:"full_marks"`
}

type ResultRowView struct {
	ID            uint    `json:"id"`
	StudentID     uint    `json:"student_id"`
	StudentName   string  `json:"student_name"`
	RollNumber    string  `json:"roll_number"`
	ClassID       uint    `json:"class_id"`
	ClassName     string  `json:"class_name"`
	ExamID        uint    `json:"exam_id"`
	ExamName      string  `json:"exam_name"`
	ExamType      string  `json:"exam_type"`
	Session       string  `json:"session"`
	SubjectID     uint    `json:"subject_id"`
	SubjectName   string  `json:"subject_name"`
	MarksObtained float64 `json:"marks_obtained"`
	FullMarks     float64 `json:"full_marks"`
	Percentage    float64 `json:"percentage"`
	Grade         string  `json:"grade"`
	GradePoint    float64 `json:"grade_point"`
}

type StudentOptionView struct {
	ID         uint   `json:"id"`
	Name       string `json:"name"`
	RollNumber string `json:"roll_number"`
	ClassID    uint   `json:"class_id"`
}

type ResultLookupsResponse struct {
	Classes  []models.Class      `json:"classes"`
	Subjects []models.Subject    `json:"subjects"`
	Exams    []models.Exam       `json:"exams"`
	Students []StudentOptionView `json:"students"`
}

type GPASummaryResponse struct {
	StudentID     uint    `json:"student_id,omitempty"`
	ExamID        uint    `json:"exam_id,omitempty"`
	SubjectsCount int     `json:"subjects_count"`
	TotalObtained float64 `json:"total_obtained"`
	TotalFull     float64 `json:"total_full"`
	Percentage    float64 `json:"percentage"`
	GPA           float64 `json:"gpa"`
	OverallGrade  string  `json:"overall_grade"`
	Passed        bool    `json:"passed"`
}

type ResultRepository interface {
	GetLookups(includeStudents bool) (*ResultLookupsResponse, error)
	CreateExam(exam *models.Exam) error
	ListExams(classID uint, session, examType string) ([]models.Exam, error)
	GetExamByID(id uint) (*models.Exam, error)
	GetStudentByUserID(userID uint) (*models.Student, error)
	UpsertResult(res *models.Result) error
	ListResults(filter ResultFilter) ([]ResultRowView, error)
	DeleteResult(id uint) error
}

type GORMResultRepository struct {
	db *gorm.DB
}

func NewGORMResultRepository(db *gorm.DB) *GORMResultRepository {
	return &GORMResultRepository{db: db}
}

func (r *GORMResultRepository) GetLookups(includeStudents bool) (*ResultLookupsResponse, error) {
	out := &ResultLookupsResponse{}
	if err := r.db.Order("name ASC").Find(&out.Classes).Error; err != nil {
		return nil, err
	}
	if err := r.db.Order("name ASC").Find(&out.Subjects).Error; err != nil {
		return nil, err
	}
	if err := r.db.Preload("Class").Order("id DESC").Find(&out.Exams).Error; err != nil {
		return nil, err
	}
	if includeStudents {
		if err := r.db.Table("students s").
			Select("s.id, u.name, s.roll_number, s.class_id").
			Joins("JOIN users u ON u.id = s.user_id AND u.deleted_at IS NULL AND u.is_active = TRUE").
			Where("s.deleted_at IS NULL").
			Order("s.class_id ASC, s.roll_number ASC").
			Scan(&out.Students).Error; err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (r *GORMResultRepository) CreateExam(exam *models.Exam) error {
	return r.db.Create(exam).Error
}

func (r *GORMResultRepository) ListExams(classID uint, session, examType string) ([]models.Exam, error) {
	q := r.db.Preload("Class").Model(&models.Exam{})
	if classID > 0 {
		q = q.Where("class_id = ?", classID)
	}
	if s := strings.TrimSpace(session); s != "" {
		q = q.Where("session = ?", s)
	}
	if t := strings.TrimSpace(examType); t != "" {
		q = q.Where("type = ?", t)
	}
	var list []models.Exam
	err := q.Order("id DESC").Find(&list).Error
	return list, err
}

func (r *GORMResultRepository) GetExamByID(id uint) (*models.Exam, error) {
	var e models.Exam
	if err := r.db.First(&e, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrExamNotFound
		}
		return nil, err
	}
	return &e, nil
}

func (r *GORMResultRepository) GetStudentByUserID(userID uint) (*models.Student, error) {
	var st models.Student
	if err := r.db.Where("user_id = ? AND deleted_at IS NULL", userID).First(&st).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrStudentNotFound
		}
		return nil, err
	}
	return &st, nil
}

func (r *GORMResultRepository) UpsertResult(res *models.Result) error {
	return r.db.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "student_id"}, {Name: "exam_id"}, {Name: "subject_id"}},
		DoUpdates: clause.Assignments(map[string]interface{}{
			"marks_obtained": res.MarksObtained,
			"full_marks":     res.FullMarks,
			"grade":          res.Grade,
			"grade_point":    res.GradePoint,
			"deleted_at":     nil,
			"updated_at":     time.Now().UTC(),
		}),
	}).Create(res).Error
}

func (r *GORMResultRepository) ListResults(filter ResultFilter) ([]ResultRowView, error) {
	q := r.db.Table("results r").
		Select(`
			r.id, r.student_id, u.name AS student_name, s.roll_number,
			s.class_id, COALESCE(c.name, '') AS class_name,
			r.exam_id, e.name AS exam_name, e.type AS exam_type, e.session,
			r.subject_id, sub.name AS subject_name,
			r.marks_obtained, r.full_marks, r.grade, r.grade_point
		`).
		Joins("JOIN students s ON s.id = r.student_id AND s.deleted_at IS NULL").
		Joins("JOIN users u ON u.id = s.user_id AND u.deleted_at IS NULL").
		Joins("LEFT JOIN classes c ON c.id = s.class_id AND c.deleted_at IS NULL").
		Joins("JOIN exams e ON e.id = r.exam_id AND e.deleted_at IS NULL").
		Joins("JOIN subjects sub ON sub.id = r.subject_id AND sub.deleted_at IS NULL").
		Where("r.deleted_at IS NULL")

	if filter.StudentID > 0 {
		q = q.Where("r.student_id = ?", filter.StudentID)
	}
	if filter.ClassID > 0 {
		q = q.Where("s.class_id = ?", filter.ClassID)
	}
	if filter.ExamID > 0 {
		q = q.Where("r.exam_id = ?", filter.ExamID)
	}
	if filter.SubjectID > 0 {
		q = q.Where("r.subject_id = ?", filter.SubjectID)
	}
	if s := strings.TrimSpace(filter.Session); s != "" {
		q = q.Where("e.session = ?", s)
	}
	if term := strings.TrimSpace(filter.Search); term != "" {
		like := "%" + term + "%"
		q = q.Where("(u.name ILIKE ? OR s.roll_number ILIKE ?)", like, like)
	}

	var rows []ResultRowView
	if err := q.Order("r.exam_id DESC, s.roll_number ASC, sub.name ASC").Limit(500).Scan(&rows).Error; err != nil {
		return nil, err
	}
	for i := range rows {
		if rows[i].FullMarks > 0 {
			rows[i].Percentage = math.Round((rows[i].MarksObtained/rows[i].FullMarks)*10000) / 100
		}
	}
	return rows, nil
}

func (r *GORMResultRepository) DeleteResult(id uint) error {
	tx := r.db.Delete(&models.Result{}, id)
	if tx.Error != nil {
		return tx.Error
	}
	if tx.RowsAffected == 0 {
		return ErrResultNotFound
	}
	return nil
}

// ResultService implements Exams & Results management and 5.0 GPA calculation.
type ResultService struct {
	repo ResultRepository
}

func NewResultService(repo ResultRepository) *ResultService {
	return &ResultService{repo: repo}
}

func (s *ResultService) GetLookups(role string) (*ResultLookupsResponse, error) {
	if role != models.RoleAdmin && role != models.RoleTeacher && role != models.RoleStudent {
		return nil, ErrResultForbidden
	}
	return s.repo.GetLookups(role == models.RoleAdmin || role == models.RoleTeacher)
}

func (s *ResultService) CreateExam(role string, in CreateExamInput) (*models.Exam, error) {
	if role != models.RoleAdmin && role != models.RoleTeacher {
		return nil, ErrResultForbidden
	}
	name := strings.TrimSpace(in.Name)
	typ := strings.TrimSpace(in.Type)
	sess := strings.TrimSpace(in.Session)
	if name == "" || in.ClassID == 0 || sess == "" ||
		(typ != models.ExamTypeClassTest && typ != models.ExamTypeTerm && typ != models.ExamTypeFinal) {
		return nil, ErrInvalidExamInput
	}

	exam := &models.Exam{
		Name:    name,
		Type:    typ,
		ClassID: in.ClassID,
		Session: sess,
	}
	if sd := strings.TrimSpace(in.StartDate); sd != "" {
		if t, err := time.Parse("2006-01-02", sd); err == nil {
			exam.StartDate = &t
		}
	}
	if ed := strings.TrimSpace(in.EndDate); ed != "" {
		if t, err := time.Parse("2006-01-02", ed); err == nil {
			exam.EndDate = &t
		}
	}
	if err := s.repo.CreateExam(exam); err != nil {
		return nil, err
	}
	return exam, nil
}

func (s *ResultService) ListExams(role string, classID uint, session, examType string) ([]models.Exam, error) {
	if role != models.RoleAdmin && role != models.RoleTeacher && role != models.RoleStudent {
		return nil, ErrResultForbidden
	}
	return s.repo.ListExams(classID, session, examType)
}

func (s *ResultService) UpsertMark(role string, in UpsertResultInput) (*models.Result, error) {
	if role != models.RoleAdmin && role != models.RoleTeacher {
		return nil, ErrResultForbidden
	}
	if in.StudentID == 0 || in.ExamID == 0 || in.SubjectID == 0 {
		return nil, ErrInvalidResultTargets
	}
	if in.FullMarks <= 0 || in.MarksObtained < 0 || in.MarksObtained > in.FullMarks {
		return nil, ErrInvalidMarksInput
	}

	grade, gp := utils.CalculateGradeFromScore(in.MarksObtained, in.FullMarks)
	rec := &models.Result{
		StudentID:     in.StudentID,
		ExamID:        in.ExamID,
		SubjectID:     in.SubjectID,
		MarksObtained: in.MarksObtained,
		FullMarks:     in.FullMarks,
		Grade:         grade,
		GradePoint:    gp,
	}
	if err := s.repo.UpsertResult(rec); err != nil {
		return nil, err
	}
	return rec, nil
}

func (s *ResultService) ListResults(role string, userID uint, filter ResultFilter) ([]ResultRowView, error) {
	switch role {
	case models.RoleAdmin, models.RoleTeacher:
		return s.repo.ListResults(filter)
	case models.RoleStudent:
		st, err := s.repo.GetStudentByUserID(userID)
		if err != nil {
			return nil, err
		}
		filter.StudentID = st.ID
		filter.Search = ""
		return s.repo.ListResults(filter)
	default:
		return nil, ErrResultForbidden
	}
}

func (s *ResultService) ComputeGPASummary(role string, userID uint, studentID, examID uint) (*GPASummaryResponse, error) {
	filter := ResultFilter{ExamID: examID, StudentID: studentID}
	if role == models.RoleStudent {
		st, err := s.repo.GetStudentByUserID(userID)
		if err != nil {
			return nil, err
		}
		filter.StudentID = st.ID
	} else if role != models.RoleAdmin && role != models.RoleTeacher {
		return nil, ErrResultForbidden
	}

	rows, err := s.repo.ListResults(filter)
	if err != nil {
		return nil, err
	}

	out := &GPASummaryResponse{
		StudentID: filter.StudentID,
		ExamID:    examID,
		Passed:    len(rows) > 0,
	}
	var sumGP float64
	for _, rw := range rows {
		out.SubjectsCount++
		out.TotalObtained += rw.MarksObtained
		out.TotalFull += rw.FullMarks
		sumGP += rw.GradePoint
		if rw.Grade == "F" {
			out.Passed = false
		}
	}
	if out.SubjectsCount > 0 {
		if out.TotalFull > 0 {
			out.Percentage = math.Round((out.TotalObtained/out.TotalFull)*10000) / 100
		}
		if !out.Passed {
			out.GPA = 0
			out.OverallGrade = "F"
		} else {
			out.GPA = math.Round((sumGP/float64(out.SubjectsCount))*100) / 100
			out.OverallGrade, _ = utils.CalculateGrade(out.Percentage)
		}
	}
	return out, nil
}

func (s *ResultService) DeleteResult(role string, id uint) error {
	if role != models.RoleAdmin {
		return ErrResultForbidden
	}
	return s.repo.DeleteResult(id)
}
