package services

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/user/vidya-pathsala/internal/models"
	"github.com/user/vidya-pathsala/internal/utils"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrMeritClassRequired   = errors.New("class_id is required")
	ErrMeritSessionRequired = errors.New("session is required")
	ErrMeritInvalidExamType = errors.New("invalid exam_type: must be all, class_test, term, or final")
	ErrMeritClassNotFound   = errors.New("class not found")
	ErrMeritNotPublished    = errors.New("merit list has not been published yet for this session and exam type")
	ErrMeritStudentNotFound = errors.New("student profile not found for user")
	ErrMeritForbidden       = errors.New("forbidden: teacher is not assigned to this class")
)

// MeritEntry represents a single student's evaluated standing in a merit run.
type MeritEntry struct {
	StudentID       uint     `json:"student_id"`
	ClassRank       int      `json:"class_rank"`
	SectionRank     int      `json:"section_rank"`
	Name            string   `json:"name"`
	RollNumber      string   `json:"roll_number"`
	SectionID       uint     `json:"section_id"`
	SectionName     string   `json:"section_name"`
	TotalMarks      float64  `json:"total_marks"`
	FullMarks       float64  `json:"full_marks"`
	Percentage      float64  `json:"percentage"`
	GPA             float64  `json:"gpa"`
	Grade           string   `json:"grade"`
	Status          string   `json:"status"` // ranked | failed | incomplete
	IsTie           bool     `json:"is_tie"`
	IsSectionTie    bool     `json:"is_section_tie"`
	FailedSubjects  []string `json:"failed_subjects,omitempty"`
	MissingSubjects []string `json:"missing_subjects,omitempty"`
}

// SubjectTopScorer identifies one top scorer for a specific subject.
type SubjectTopScorer struct {
	StudentID   uint    `json:"student_id"`
	Name        string  `json:"name"`
	RollNumber  string  `json:"roll_number"`
	SectionName string  `json:"section_name"`
	Marks       float64 `json:"marks"`
	FullMarks   float64 `json:"full_marks"`
	Percentage  float64 `json:"percentage"`
}

// SubjectHighestItem holds the highest score and all tied top scorers for a subject.
type SubjectHighestItem struct {
	SubjectID    uint               `json:"subject_id"`
	SubjectName  string             `json:"subject_name"`
	SubjectCode  string             `json:"subject_code"`
	HighestMarks float64            `json:"highest_marks"`
	FullMarks    float64            `json:"full_marks"`
	Percentage   float64            `json:"percentage"`
	IsTie        bool               `json:"is_tie"`
	Scorers      []SubjectTopScorer `json:"scorers"`
}

// MeritPublicationInfo summarizes publication state.
type MeritPublicationInfo struct {
	Published   bool       `json:"published"`
	PublishedBy uint       `json:"published_by,omitempty"`
	PublishedAt *time.Time `json:"published_at,omitempty"`
}

// MeritSummary holds summary statistics for a class merit list.
type MeritSummary struct {
	TotalStudents    int     `json:"total_students"`
	RankedCount      int     `json:"ranked_count"`
	FailedCount      int     `json:"failed_count"`
	IncompleteCount  int     `json:"incomplete_count"`
	PassRate         float64 `json:"pass_rate"`
	HighestGPA       float64 `json:"highest_gpa"`
	HighestTotal     float64 `json:"highest_total"`
	AverageGPA       float64 `json:"average_gpa"`
	AveragePercent   float64 `json:"average_percentage"`
	HasData          bool    `json:"has_data"`
	SubjectsExpected int     `json:"subjects_expected"`
}

// MeritListResponse is the complete API response for merit list generation.
type MeritListResponse struct {
	ClassID        uint                 `json:"class_id"`
	ClassName      string               `json:"class_name"`
	SectionID      uint                 `json:"section_id,omitempty"`
	SectionName    string               `json:"section_name,omitempty"`
	Session        string               `json:"session"`
	ExamType       string               `json:"exam_type"`
	Publication    MeritPublicationInfo `json:"publication"`
	Summary        MeritSummary         `json:"summary"`
	MeritList      []MeritEntry         `json:"merit_list"`
	FailedList     []MeritEntry         `json:"failed_list"`
	IncompleteList []MeritEntry         `json:"incomplete_list"`
	Toppers        []MeritEntry         `json:"toppers"`
	SubjectHighest []SubjectHighestItem `json:"subject_highest"`
	GeneratedAt    time.Time            `json:"generated_at"`
}

// StudentMeritMineResponse contains ONLY the authenticated student's own published merit standing.
type StudentMeritMineResponse struct {
	Published       bool       `json:"published"`
	PublishedAt     *time.Time `json:"published_at,omitempty"`
	ClassID         uint       `json:"class_id"`
	ClassName       string     `json:"class_name"`
	SectionName     string     `json:"section_name"`
	Session         string     `json:"session"`
	ExamType        string     `json:"exam_type"`
	StudentID       uint       `json:"student_id"`
	StudentName     string     `json:"student_name"`
	RollNumber      string     `json:"roll_number"`
	ClassRank       int        `json:"class_rank"`
	SectionRank     int        `json:"section_rank"`
	TotalRanked     int        `json:"total_ranked"`
	TotalStudents   int        `json:"total_students"`
	TotalMarks      float64    `json:"total_marks"`
	FullMarks       float64    `json:"full_marks"`
	Percentage      float64    `json:"percentage"`
	GPA             float64    `json:"gpa"`
	Grade           string     `json:"grade"`
	Status          string     `json:"status"`
	IsTie           bool       `json:"is_tie"`
	FailedSubjects  []string   `json:"failed_subjects,omitempty"`
	MissingSubjects []string   `json:"missing_subjects,omitempty"`
}

// MeritLookupsResponse provides dropdown options for merit & analytics UIs.
type MeritLookupsResponse struct {
	Classes   []models.Class `json:"classes"`
	Sessions  []string       `json:"sessions"`
	ExamTypes []ExamTypeItem `json:"exam_types"`
}

// ExamTypeItem describes an exam type filter option.
type ExamTypeItem struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// MeritRepository abstracts DB persistence for unit testing.
type MeritRepository interface {
	ListClassesWithSections() ([]models.Class, error)
	ListTeacherClasses(userID uint) ([]models.Class, error)
	IsTeacherAssignedToClass(userID, classID uint) (bool, error)
	ListSessions() ([]string, error)
	GetClass(classID uint) (*models.Class, error)
	GetSubjectsByClass(classID uint) ([]models.Subject, error)
	GetExams(classID uint, session, examType string) ([]models.Exam, error)
	GetStudentsByClass(classID uint) ([]models.Student, error)
	GetStudentByUserID(userID uint) (*models.Student, error)
	GetResultsForExams(examIDs []uint) ([]models.Result, error)
	GetPublication(classID uint, session, examType string) (*models.MeritPublication, error)
	UpsertPublication(pub *models.MeritPublication) (*models.MeritPublication, error)
	DeletePublication(classID uint, session, examType string) error
}

// GORMMeritRepository implements MeritRepository using GORM.
type GORMMeritRepository struct {
	db *gorm.DB
}

// NewGORMMeritRepository creates a new GORM-backed MeritRepository.
func NewGORMMeritRepository(db *gorm.DB) *GORMMeritRepository {
	return &GORMMeritRepository{db: db}
}

func (r *GORMMeritRepository) ListClassesWithSections() ([]models.Class, error) {
	if r.db == nil {
		return []models.Class{}, nil
	}
	var classes []models.Class
	err := r.db.Preload("Sections", func(db *gorm.DB) *gorm.DB {
		return db.Order("sections.name ASC")
	}).Order("classes.id ASC").Find(&classes).Error
	return classes, err
}

func (r *GORMMeritRepository) ListTeacherClasses(userID uint) ([]models.Class, error) {
	if r.db == nil {
		return []models.Class{}, nil
	}
	var classIDs []uint
	err := r.db.Table("teacher_subjects").
		Select("DISTINCT teacher_subjects.class_id").
		Joins("JOIN teachers ON teachers.id = teacher_subjects.teacher_id").
		Where("teachers.user_id = ? AND teachers.deleted_at IS NULL", userID).
		Pluck("class_id", &classIDs).Error
	if err != nil {
		return nil, err
	}
	if len(classIDs) == 0 {
		return []models.Class{}, nil
	}
	var classes []models.Class
	err = r.db.Preload("Sections", func(db *gorm.DB) *gorm.DB {
		return db.Order("sections.name ASC")
	}).Where("id IN ?", classIDs).Order("id ASC").Find(&classes).Error
	return classes, err
}

func (r *GORMMeritRepository) IsTeacherAssignedToClass(userID, classID uint) (bool, error) {
	if r.db == nil {
		return false, nil
	}
	var count int64
	err := r.db.Table("teacher_subjects").
		Joins("JOIN teachers ON teachers.id = teacher_subjects.teacher_id").
		Where("teachers.user_id = ? AND teacher_subjects.class_id = ? AND teachers.deleted_at IS NULL", userID, classID).
		Count(&count).Error
	return count > 0, err
}

func (r *GORMMeritRepository) ListSessions() ([]string, error) {
	if r.db == nil {
		return []string{}, nil
	}
	var sessions []string
	err := r.db.Model(&models.Exam{}).Distinct("session").Order("session DESC").Pluck("session", &sessions).Error
	return sessions, err
}

func (r *GORMMeritRepository) GetClass(classID uint) (*models.Class, error) {
	if r.db == nil {
		return nil, ErrMeritClassNotFound
	}
	var cls models.Class
	if err := r.db.Preload("Sections").First(&cls, classID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrMeritClassNotFound
		}
		return nil, err
	}
	return &cls, nil
}

func (r *GORMMeritRepository) GetSubjectsByClass(classID uint) ([]models.Subject, error) {
	if r.db == nil {
		return []models.Subject{}, nil
	}
	var subjects []models.Subject
	err := r.db.Where("class_id = ?", classID).Order("id ASC").Find(&subjects).Error
	return subjects, err
}

func (r *GORMMeritRepository) GetExams(classID uint, session, examType string) ([]models.Exam, error) {
	if r.db == nil {
		return []models.Exam{}, nil
	}
	var exams []models.Exam
	q := r.db.Where("class_id = ? AND session = ?", classID, session)
	if examType != "" && examType != MeritExamTypeAll {
		q = q.Where("type = ?", examType)
	}
	err := q.Order("start_date ASC, id ASC").Find(&exams).Error
	return exams, err
}

func (r *GORMMeritRepository) GetStudentsByClass(classID uint) ([]models.Student, error) {
	if r.db == nil {
		return []models.Student{}, nil
	}
	var students []models.Student
	err := r.db.Preload("User").Preload("Class").Preload("Section").
		Where("class_id = ?", classID).
		Order("id ASC").
		Find(&students).Error
	return students, err
}

func (r *GORMMeritRepository) GetStudentByUserID(userID uint) (*models.Student, error) {
	if r.db == nil {
		return nil, ErrMeritStudentNotFound
	}
	var st models.Student
	err := r.db.Preload("User").Preload("Class").Preload("Section").
		Where("user_id = ?", userID).First(&st).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrMeritStudentNotFound
		}
		return nil, err
	}
	return &st, nil
}

func (r *GORMMeritRepository) GetResultsForExams(examIDs []uint) ([]models.Result, error) {
	if r.db == nil || len(examIDs) == 0 {
		return []models.Result{}, nil
	}
	var results []models.Result
	err := r.db.Preload("Subject").Preload("Exam").
		Where("exam_id IN ?", examIDs).
		Find(&results).Error
	return results, err
}

func (r *GORMMeritRepository) GetPublication(classID uint, session, examType string) (*models.MeritPublication, error) {
	if r.db == nil {
		return nil, nil
	}
	var pub models.MeritPublication
	err := r.db.Where("class_id = ? AND session = ? AND exam_type = ?", classID, session, examType).First(&pub).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &pub, nil
}

func (r *GORMMeritRepository) UpsertPublication(pub *models.MeritPublication) (*models.MeritPublication, error) {
	if r.db == nil {
		return nil, errors.New("database is nil")
	}
	err := r.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "class_id"}, {Name: "session"}, {Name: "exam_type"}},
		DoUpdates: clause.AssignmentColumns([]string{"published_by", "published_at", "updated_at"}),
	}).Create(pub).Error
	if err != nil {
		return nil, err
	}
	return r.GetPublication(pub.ClassID, pub.Session, pub.ExamType)
}

func (r *GORMMeritRepository) DeletePublication(classID uint, session, examType string) error {
	if r.db == nil {
		return errors.New("database is nil")
	}
	return r.db.Where("class_id = ? AND session = ? AND exam_type = ?", classID, session, examType).
		Delete(&models.MeritPublication{}).Error
}

// MeritService encapsulates merit calculation, ranking, publishing, and export logic.
type MeritService struct {
	repo MeritRepository
	cfg  MeritConfig
}

// NewMeritService constructs a MeritService.
func NewMeritService(repo MeritRepository, cfg MeritConfig) *MeritService {
	if cfg.ToppersCount <= 0 {
		cfg.ToppersCount = DefaultMeritToppersCount
	}
	return &MeritService{repo: repo, cfg: cfg}
}

// RoundTo2 rounds a floating-point number to 2 decimal places.
func RoundTo2(val float64) float64 {
	if math.IsNaN(val) || math.IsInf(val, 0) {
		return 0
	}
	return math.Round(val*100) / 100
}

// GradeFromGPA maps a 5.0-scale GPA and pass status to a letter grade.
func GradeFromGPA(gpa float64, passed bool) string {
	if !passed || gpa < 1.0 {
		return "F"
	}
	switch {
	case gpa >= 5.0:
		return "A+"
	case gpa >= 4.0:
		return "A"
	case gpa >= 3.5:
		return "A-"
	case gpa >= 3.0:
		return "B"
	case gpa >= 2.0:
		return "C"
	case gpa >= 1.0:
		return "D"
	default:
		return "F"
	}
}

// NormalizeMeritExamType validates and normalizes exam_type filter.
func NormalizeMeritExamType(examType string) (string, error) {
	t := strings.ToLower(strings.TrimSpace(examType))
	switch t {
	case "", MeritExamTypeAll:
		return MeritExamTypeAll, nil
	case models.ExamTypeClassTest, models.ExamTypeTerm, models.ExamTypeFinal:
		return t, nil
	default:
		return "", ErrMeritInvalidExamType
	}
}

// CompareRollNumbers compares roll numbers numerically when possible, else lexically.
func CompareRollNumbers(a, b string) bool {
	na, errA := strconv.Atoi(strings.TrimSpace(a))
	nb, errB := strconv.Atoi(strings.TrimSpace(b))
	if errA == nil && errB == nil && na != nb {
		return na < nb
	}
	la := strings.ToLower(a)
	lb := strings.ToLower(b)
	if la != lb {
		return la < lb
	}
	return a < b
}

// ExamTypeLabel returns a human-readable label for exam_type.
func ExamTypeLabel(examType string) string {
	switch examType {
	case MeritExamTypeAll, "":
		return "All Exams Combined"
	case models.ExamTypeClassTest:
		return "Class Test"
	case models.ExamTypeTerm:
		return "Mid-Term Exam"
	case models.ExamTypeFinal:
		return "Annual Final Exam"
	default:
		return examType
	}
}

// EvaluateSubjectScore computes scaled percentage, letter grade, grade point, and pass/fail status
// using the canonical 5.0 grade scale in utils/grade.go.
func EvaluateSubjectScore(marksObtained, fullMarks float64) (pct float64, grade string, gp float64, isFail bool) {
	if fullMarks <= 0 {
		fullMarks = 100.0
	}
	pct = RoundTo2((marksObtained / fullMarks) * 100.0)
	grade, gp = utils.CalculateGradeFromScore(marksObtained, fullMarks)
	isFail = (grade == "F" || gp == 0.0)
	return pct, grade, gp, isFail
}

// CheckTeacherClassAccess verifies whether a teacher is assigned to classID.
func (s *MeritService) CheckTeacherClassAccess(userID, classID uint) error {
	ok, err := s.repo.IsTeacherAssignedToClass(userID, classID)
	if err != nil {
		return err
	}
	if !ok {
		return ErrMeritForbidden
	}
	return nil
}

// GetLookups returns classes (filtered for teachers), sessions, and exam types.
func (s *MeritService) GetLookups(role string, userID uint) (*MeritLookupsResponse, error) {
	var classes []models.Class
	var err error
	if role == models.RoleTeacher {
		classes, err = s.repo.ListTeacherClasses(userID)
	} else {
		classes, err = s.repo.ListClassesWithSections()
	}
	if err != nil {
		return nil, err
	}

	sort.SliceStable(classes, func(i, j int) bool {
		return CompareRollNumbers(strings.TrimPrefix(classes[i].Name, "Class "), strings.TrimPrefix(classes[j].Name, "Class "))
	})

	sessions, err := s.repo.ListSessions()
	if err != nil {
		return nil, err
	}
	if len(sessions) == 0 {
		sessions = []string{time.Now().Format("2006")}
	}

	return &MeritLookupsResponse{
		Classes:  classes,
		Sessions: sessions,
		ExamTypes: []ExamTypeItem{
			{Value: MeritExamTypeAll, Label: "All Exams Combined"},
			{Value: models.ExamTypeClassTest, Label: "Class Test"},
			{Value: models.ExamTypeTerm, Label: "Mid-Term Exam"},
			{Value: models.ExamTypeFinal, Label: "Annual Final Exam"},
		},
	}, nil
}

// GetMeritList calculates rankings, toppers, failed list, incomplete list, and subject highest scorers.
func (s *MeritService) GetMeritList(classID uint, session, examType string, sectionID uint) (*MeritListResponse, error) {
	if classID == 0 {
		return nil, ErrMeritClassRequired
	}
	session = strings.TrimSpace(session)
	if session == "" {
		return nil, ErrMeritSessionRequired
	}
	normType, err := NormalizeMeritExamType(examType)
	if err != nil {
		return nil, err
	}

	cls, err := s.repo.GetClass(classID)
	if err != nil {
		return nil, err
	}

	classSubjects, err := s.repo.GetSubjectsByClass(classID)
	if err != nil {
		return nil, err
	}
	exams, err := s.repo.GetExams(classID, session, normType)
	if err != nil {
		return nil, err
	}
	students, err := s.repo.GetStudentsByClass(classID)
	if err != nil {
		return nil, err
	}

	pub, err := s.repo.GetPublication(classID, session, normType)
	if err != nil {
		return nil, err
	}
	pubInfo := MeritPublicationInfo{Published: false}
	if pub != nil {
		t := pub.PublishedAt
		pubInfo = MeritPublicationInfo{
			Published:   true,
			PublishedBy: pub.PublishedBy,
			PublishedAt: &t,
		}
	}

	sectionName := ""
	if sectionID > 0 {
		for _, sec := range cls.Sections {
			if sec.ID == sectionID {
				sectionName = sec.Name
				break
			}
		}
	}

	resp := &MeritListResponse{
		ClassID:        classID,
		ClassName:      cls.Name,
		SectionID:      sectionID,
		SectionName:    sectionName,
		Session:        session,
		ExamType:       normType,
		Publication:    pubInfo,
		MeritList:      []MeritEntry{},
		FailedList:     []MeritEntry{},
		IncompleteList: []MeritEntry{},
		Toppers:        []MeritEntry{},
		SubjectHighest: []SubjectHighestItem{},
		GeneratedAt:    time.Now().UTC(),
	}

	if len(exams) == 0 || len(students) == 0 {
		return resp, nil
	}

	examIDs := make([]uint, 0, len(exams))
	examByID := make(map[uint]models.Exam, len(exams))
	for _, ex := range exams {
		examIDs = append(examIDs, ex.ID)
		examByID[ex.ID] = ex
	}

	results, err := s.repo.GetResultsForExams(examIDs)
	if err != nil {
		return nil, err
	}
	if len(results) == 0 {
		return resp, nil
	}

	// Only evaluate exams within this scope that actually have recorded marks.
	examHasResult := make(map[uint]bool)
	subjectFromResults := make(map[uint]models.Subject)
	// resultsByStudent[studentID][examID][subjectID] = Result
	resultsByStudent := make(map[uint]map[uint]map[uint]models.Result)

	for _, r := range results {
		examHasResult[r.ExamID] = true
		if r.Subject != nil {
			subjectFromResults[r.SubjectID] = *r.Subject
		} else if _, ok := subjectFromResults[r.SubjectID]; !ok {
			subjectFromResults[r.SubjectID] = models.Subject{ID: r.SubjectID, Name: fmt.Sprintf("Subject #%d", r.SubjectID)}
		}
		if resultsByStudent[r.StudentID] == nil {
			resultsByStudent[r.StudentID] = make(map[uint]map[uint]models.Result)
		}
		if resultsByStudent[r.StudentID][r.ExamID] == nil {
			resultsByStudent[r.StudentID][r.ExamID] = make(map[uint]models.Result)
		}
		resultsByStudent[r.StudentID][r.ExamID][r.SubjectID] = r
	}

	var activeExams []models.Exam
	for _, ex := range exams {
		if examHasResult[ex.ID] {
			activeExams = append(activeExams, ex)
		}
	}
	if len(activeExams) == 0 {
		return resp, nil
	}

	expectedSubjects := classSubjects
	if len(expectedSubjects) == 0 {
		for _, sub := range subjectFromResults {
			expectedSubjects = append(expectedSubjects, sub)
		}
		sort.Slice(expectedSubjects, func(i, j int) bool {
			return expectedSubjects[i].ID < expectedSubjects[j].ID
		})
	}
	if len(expectedSubjects) == 0 {
		return resp, nil
	}

	var candidates []MeritEntry
	var failedList []MeritEntry
	var incompleteList []MeritEntry

	// For subject-wise highest across students matching optional section filter
	type subjBest struct {
		maxMarks  float64
		fullMarks float64
		pct       float64
		scorers   []SubjectTopScorer
	}
	subjBestMap := make(map[uint]*subjBest)

	for _, st := range students {
		stName := fmt.Sprintf("Student #%d", st.ID)
		isActive := true
		if st.User != nil {
			if st.User.Name != "" {
				stName = st.User.Name
			}
			isActive = st.User.IsActive
		}
		secName := ""
		if st.Section != nil {
			secName = st.Section.Name
		}

		exMap := resultsByStudent[st.ID]
		// Skip inactive users that didn't participate in exams at all
		if !isActive && len(exMap) == 0 {
			continue
		}

		var missing []string
		var failed []string
		var totalObtained float64
		var totalFull float64
		var sumGP float64
		evaluatedSubCount := 0

		for _, sub := range expectedSubjects {
			subObt := 0.0
			subFull := 0.0
			subEntries := 0

			for _, ex := range activeExams {
				if examRes, ok := exMap[ex.ID]; ok {
					if r, exists := examRes[sub.ID]; exists {
						fm := r.FullMarks
						if fm <= 0 {
							fm = 100
						}
						subObt += r.MarksObtained
						subFull += fm
						subEntries++
						continue
					}
				}
				if len(activeExams) == 1 {
					missing = append(missing, sub.Name)
				} else {
					missing = append(missing, fmt.Sprintf("%s (%s)", sub.Name, ex.Name))
				}
			}

			if subEntries > 0 {
				totalObtained += subObt
				totalFull += subFull
				subGrade, subGP := utils.CalculateGradeFromScore(subObt, subFull)
				if subGrade == "F" || subGP == 0.0 {
					failed = append(failed, sub.Name)
				}
				sumGP += subGP
				evaluatedSubCount++

				// Subject highest aggregation within active section scope
				if sectionID == 0 || st.SectionID == sectionID {
					roundedSubMarks := RoundTo2(subObt)
					roundedSubFull := RoundTo2(subFull)
					subPct := 0.0
					if roundedSubFull > 0 {
						subPct = RoundTo2((roundedSubMarks / roundedSubFull) * 100)
					}
					sb, exists := subjBestMap[sub.ID]
					if !exists {
						subjBestMap[sub.ID] = &subjBest{
							maxMarks:  roundedSubMarks,
							fullMarks: roundedSubFull,
							pct:       subPct,
							scorers: []SubjectTopScorer{{
								StudentID:   st.ID,
								Name:        stName,
								RollNumber:  st.RollNumber,
								SectionName: secName,
								Marks:       roundedSubMarks,
								FullMarks:   roundedSubFull,
								Percentage:  subPct,
							}},
						}
					} else if roundedSubMarks > sb.maxMarks {
						sb.maxMarks = roundedSubMarks
						sb.fullMarks = roundedSubFull
						sb.pct = subPct
						sb.scorers = []SubjectTopScorer{{
							StudentID:   st.ID,
							Name:        stName,
							RollNumber:  st.RollNumber,
							SectionName: secName,
							Marks:       roundedSubMarks,
							FullMarks:   roundedSubFull,
							Percentage:  subPct,
						}}
					} else if roundedSubMarks == sb.maxMarks {
						sb.scorers = append(sb.scorers, SubjectTopScorer{
							StudentID:   st.ID,
							Name:        stName,
							RollNumber:  st.RollNumber,
							SectionName: secName,
							Marks:       roundedSubMarks,
							FullMarks:   roundedSubFull,
							Percentage:  subPct,
						})
					}
				}
			}
		}

		totalObtained = RoundTo2(totalObtained)
		totalFull = RoundTo2(totalFull)
		pct := 0.0
		if totalFull > 0 {
			pct = RoundTo2((totalObtained / totalFull) * 100)
		}

		entry := MeritEntry{
			StudentID:   st.ID,
			Name:        stName,
			RollNumber:  st.RollNumber,
			SectionID:   st.SectionID,
			SectionName: secName,
			TotalMarks:  totalObtained,
			FullMarks:   totalFull,
			Percentage:  pct,
		}

		if len(missing) > 0 {
			entry.Status = "incomplete"
			entry.Grade = "INC"
			entry.GPA = 0
			entry.MissingSubjects = missing
			if len(failed) > 0 {
				entry.FailedSubjects = failed
			}
			incompleteList = append(incompleteList, entry)
			continue
		}

		hasFail := len(failed) > 0
		rawGPA := 0.0
		if evaluatedSubCount > 0 {
			rawGPA = RoundTo2(sumGP / float64(evaluatedSubCount))
		}

		if hasFail {
			entry.FailedSubjects = failed
			if s.cfg.FailMakesGPAZero {
				entry.GPA = 0.0
			} else {
				entry.GPA = rawGPA
			}
			entry.Grade = "F"
			entry.Status = "failed"
			if s.cfg.FailedExcludedFromMerit {
				failedList = append(failedList, entry)
			} else {
				candidates = append(candidates, entry)
			}
			continue
		}

		entry.GPA = rawGPA
		entry.Grade = GradeFromGPA(rawGPA, true)
		entry.Status = "ranked"
		candidates = append(candidates, entry)
	}

	// Sort merit candidates: GPA desc, total desc, roll asc.
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].GPA != candidates[j].GPA {
			return candidates[i].GPA > candidates[j].GPA
		}
		if candidates[i].TotalMarks != candidates[j].TotalMarks {
			return candidates[i].TotalMarks > candidates[j].TotalMarks
		}
		return CompareRollNumbers(candidates[i].RollNumber, candidates[j].RollNumber)
	})

	// Assign ClassRank across whole class using competition ranking (1, 2, 2, 4).
	for i := range candidates {
		if i > 0 && candidates[i].GPA == candidates[i-1].GPA && candidates[i].TotalMarks == candidates[i-1].TotalMarks {
			candidates[i].ClassRank = candidates[i-1].ClassRank
			candidates[i].IsTie = true
			candidates[i-1].IsTie = true
		} else {
			candidates[i].ClassRank = i + 1
		}
	}

	// Assign SectionRank within each section in sorted order (1, 2, 2, 4).
	type secRankState struct {
		count   int
		lastIdx int
	}
	secStates := make(map[uint]*secRankState)
	for i := range candidates {
		secID := candidates[i].SectionID
		st, ok := secStates[secID]
		if !ok {
			st = &secRankState{count: 0, lastIdx: -1}
			secStates[secID] = st
		}
		st.count++
		if st.lastIdx >= 0 &&
			candidates[i].GPA == candidates[st.lastIdx].GPA &&
			candidates[i].TotalMarks == candidates[st.lastIdx].TotalMarks {
			candidates[i].SectionRank = candidates[st.lastIdx].SectionRank
			candidates[i].IsSectionTie = true
			candidates[st.lastIdx].IsSectionTie = true
		} else {
			candidates[i].SectionRank = st.count
		}
		st.lastIdx = i
	}

	// Sort failed list (total desc, roll asc) and incomplete list (roll asc).
	sort.SliceStable(failedList, func(i, j int) bool {
		if failedList[i].TotalMarks != failedList[j].TotalMarks {
			return failedList[i].TotalMarks > failedList[j].TotalMarks
		}
		return CompareRollNumbers(failedList[i].RollNumber, failedList[j].RollNumber)
	})
	sort.SliceStable(incompleteList, func(i, j int) bool {
		return CompareRollNumbers(incompleteList[i].RollNumber, incompleteList[j].RollNumber)
	})

	// Filter outputs if section_id is specified while keeping true ClassRank and SectionRank intact.
	if sectionID > 0 {
		var fMerit, fFailed, fInc []MeritEntry
		for _, e := range candidates {
			if e.SectionID == sectionID {
				fMerit = append(fMerit, e)
			}
		}
		for _, e := range failedList {
			if e.SectionID == sectionID {
				fFailed = append(fFailed, e)
			}
		}
		for _, e := range incompleteList {
			if e.SectionID == sectionID {
				fInc = append(fInc, e)
			}
		}
		candidates = fMerit
		failedList = fFailed
		incompleteList = fInc
	}
	if candidates == nil {
		candidates = []MeritEntry{}
	}
	if failedList == nil {
		failedList = []MeritEntry{}
	}
	if incompleteList == nil {
		incompleteList = []MeritEntry{}
	}

	// Build toppers (up to ToppersCount by rank within active view).
	var toppers []MeritEntry
	for _, e := range candidates {
		rankToCheck := e.ClassRank
		if sectionID > 0 {
			rankToCheck = e.SectionRank
		}
		if rankToCheck > 0 && rankToCheck <= s.cfg.ToppersCount {
			toppers = append(toppers, e)
		}
	}
	if toppers == nil {
		toppers = []MeritEntry{}
	}

	// Build SubjectHighest slice ordered by subject ID.
	subjHighest := make([]SubjectHighestItem, 0, len(expectedSubjects))
	for _, sub := range expectedSubjects {
		sb, ok := subjBestMap[sub.ID]
		if !ok || len(sb.scorers) == 0 {
			continue
		}
		sort.SliceStable(sb.scorers, func(i, j int) bool {
			return CompareRollNumbers(sb.scorers[i].RollNumber, sb.scorers[j].RollNumber)
		})
		subjHighest = append(subjHighest, SubjectHighestItem{
			SubjectID:    sub.ID,
			SubjectName:  sub.Name,
			SubjectCode:  sub.Code,
			HighestMarks: sb.maxMarks,
			FullMarks:    sb.fullMarks,
			Percentage:   sb.pct,
			IsTie:        len(sb.scorers) > 1,
			Scorers:      sb.scorers,
		})
	}

	// Compute summary metrics cleanly.
	totalEvaluated := len(candidates) + len(failedList)
	var sumRankGPA, sumRankPct float64
	var maxGPA, maxTotal float64
	passedCount := 0
	for _, e := range candidates {
		if e.Status == "ranked" {
			passedCount++
		}
		sumRankGPA += e.GPA
		sumRankPct += e.Percentage
		if e.GPA > maxGPA {
			maxGPA = e.GPA
		}
		if e.TotalMarks > maxTotal {
			maxTotal = e.TotalMarks
		}
	}
	avgGPA := 0.0
	avgPct := 0.0
	if len(candidates) > 0 {
		avgGPA = RoundTo2(sumRankGPA / float64(len(candidates)))
		avgPct = RoundTo2(sumRankPct / float64(len(candidates)))
	}
	passRate := 0.0
	if totalEvaluated > 0 {
		passRate = RoundTo2((float64(passedCount) / float64(totalEvaluated)) * 100)
	}

	resp.MeritList = candidates
	resp.FailedList = failedList
	resp.IncompleteList = incompleteList
	resp.Toppers = toppers
	resp.SubjectHighest = subjHighest
	resp.Summary = MeritSummary{
		TotalStudents:    len(candidates) + len(failedList) + len(incompleteList),
		RankedCount:      len(candidates),
		FailedCount:      len(failedList),
		IncompleteCount:  len(incompleteList),
		PassRate:         passRate,
		HighestGPA:       RoundTo2(maxGPA),
		HighestTotal:     RoundTo2(maxTotal),
		AverageGPA:       avgGPA,
		AveragePercent:   avgPct,
		HasData:          len(candidates) > 0 || len(failedList) > 0 || len(incompleteList) > 0,
		SubjectsExpected: len(expectedSubjects),
	}

	return resp, nil
}

// GetStudentMine returns ONLY the authenticated student's own rank if published for their class/session/exam_type.
func (s *MeritService) GetStudentMine(userID uint, session, examType string) (*StudentMeritMineResponse, error) {
	session = strings.TrimSpace(session)
	if session == "" {
		return nil, ErrMeritSessionRequired
	}
	normType, err := NormalizeMeritExamType(examType)
	if err != nil {
		return nil, err
	}

	st, err := s.repo.GetStudentByUserID(userID)
	if err != nil || st == nil {
		return nil, ErrMeritStudentNotFound
	}

	pub, err := s.repo.GetPublication(st.ClassID, session, normType)
	if err != nil {
		return nil, err
	}
	if pub == nil {
		return nil, ErrMeritNotPublished
	}

	fullMerit, err := s.GetMeritList(st.ClassID, session, normType, 0)
	if err != nil {
		return nil, err
	}

	var matched *MeritEntry
	for i := range fullMerit.MeritList {
		if fullMerit.MeritList[i].StudentID == st.ID {
			matched = &fullMerit.MeritList[i]
			break
		}
	}
	if matched == nil {
		for i := range fullMerit.FailedList {
			if fullMerit.FailedList[i].StudentID == st.ID {
				matched = &fullMerit.FailedList[i]
				break
			}
		}
	}
	if matched == nil {
		for i := range fullMerit.IncompleteList {
			if fullMerit.IncompleteList[i].StudentID == st.ID {
				matched = &fullMerit.IncompleteList[i]
				break
			}
		}
	}
	if matched == nil {
		return nil, ErrMeritNotPublished
	}

	pubAt := pub.PublishedAt
	return &StudentMeritMineResponse{
		Published:       true,
		PublishedAt:     &pubAt,
		ClassID:         fullMerit.ClassID,
		ClassName:       fullMerit.ClassName,
		SectionName:     matched.SectionName,
		Session:         session,
		ExamType:        normType,
		StudentID:       matched.StudentID,
		StudentName:     matched.Name,
		RollNumber:      matched.RollNumber,
		ClassRank:       matched.ClassRank,
		SectionRank:     matched.SectionRank,
		TotalRanked:     fullMerit.Summary.RankedCount,
		TotalStudents:   fullMerit.Summary.TotalStudents,
		TotalMarks:      matched.TotalMarks,
		FullMarks:       matched.FullMarks,
		Percentage:      matched.Percentage,
		GPA:             matched.GPA,
		Grade:           matched.Grade,
		Status:          matched.Status,
		IsTie:           matched.IsTie,
		FailedSubjects:  matched.FailedSubjects,
		MissingSubjects: matched.MissingSubjects,
	}, nil
}

// PublishMerit marks a class/session/exam_type merit list as published for students.
func (s *MeritService) PublishMerit(classID uint, session, examType string, adminUserID uint) (*models.MeritPublication, error) {
	if classID == 0 {
		return nil, ErrMeritClassRequired
	}
	session = strings.TrimSpace(session)
	if session == "" {
		return nil, ErrMeritSessionRequired
	}
	normType, err := NormalizeMeritExamType(examType)
	if err != nil {
		return nil, err
	}
	if _, err := s.repo.GetClass(classID); err != nil {
		return nil, err
	}

	pub := &models.MeritPublication{
		ClassID:     classID,
		Session:     session,
		ExamType:    normType,
		PublishedBy: adminUserID,
		PublishedAt: time.Now().UTC(),
	}
	return s.repo.UpsertPublication(pub)
}

// UnpublishMerit removes student visibility for a class/session/exam_type merit list.
func (s *MeritService) UnpublishMerit(classID uint, session, examType string) error {
	if classID == 0 {
		return ErrMeritClassRequired
	}
	session = strings.TrimSpace(session)
	if session == "" {
		return ErrMeritSessionRequired
	}
	normType, err := NormalizeMeritExamType(examType)
	if err != nil {
		return err
	}
	return s.repo.DeletePublication(classID, session, normType)
}

// ExportMeritCSV generates a CSV export of ranked, failed, and incomplete entries.
func (s *MeritService) ExportMeritCSV(classID uint, session, examType string, sectionID uint) ([]byte, string, error) {
	data, err := s.GetMeritList(classID, session, examType, sectionID)
	if err != nil {
		return nil, "", err
	}

	var buf bytes.Buffer
	w := csv.NewWriter(&buf)

	_ = w.Write([]string{
		"Class Rank", "Section Rank", "Status", "Student Name", "Roll", "Section",
		"Total Marks", "Full Marks", "Percentage", "GPA", "Grade", "Tie", "Notes",
	})

	writeEntry := func(e MeritEntry) {
		cRank := "-"
		if e.ClassRank > 0 {
			cRank = strconv.Itoa(e.ClassRank)
		}
		sRank := "-"
		if e.SectionRank > 0 {
			sRank = strconv.Itoa(e.SectionRank)
		}
		tieStr := "No"
		if e.IsTie {
			tieStr = "Tie"
		}
		notes := ""
		if len(e.FailedSubjects) > 0 {
			notes = "Failed: " + strings.Join(e.FailedSubjects, "; ")
		}
		if len(e.MissingSubjects) > 0 {
			if notes != "" {
				notes += " | "
			}
			notes += "Missing: " + strings.Join(e.MissingSubjects, "; ")
		}

		_ = w.Write([]string{
			cRank,
			sRank,
			e.Status,
			csvSafeCell(e.Name),
			csvSafeCell(e.RollNumber),
			csvSafeCell(e.SectionName),
			fmt.Sprintf("%.2f", e.TotalMarks),
			fmt.Sprintf("%.2f", e.FullMarks),
			fmt.Sprintf("%.2f", e.Percentage),
			fmt.Sprintf("%.2f", e.GPA),
			e.Grade,
			tieStr,
			csvSafeCell(notes),
		})
	}

	for _, e := range data.MeritList {
		writeEntry(e)
	}
	for _, e := range data.FailedList {
		writeEntry(e)
	}
	for _, e := range data.IncompleteList {
		writeEntry(e)
	}
	w.Flush()

	safeClass := strings.NewReplacer(" ", "-", "/", "-").Replace(strings.ToLower(data.ClassName))
	filename := fmt.Sprintf("merit-list-%s-%s-%s.csv", safeClass, data.Session, data.ExamType)
	return buf.Bytes(), filename, nil
}

func csvSafeCell(s string) string {
	if s == "" {
		return s
	}
	switch s[0] {
	case '=', '+', '-', '@':
		return "'" + s
	}
	return s
}

// Config exposes the active MeritConfig.
func (s *MeritService) Config() MeritConfig {
	return s.cfg
}
