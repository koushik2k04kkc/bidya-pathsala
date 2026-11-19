package services

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/user/vidya-pathsala/internal/models"
	"github.com/user/vidya-pathsala/internal/utils"
	"gorm.io/gorm"
)

var (
	ErrStudentNotFound        = errors.New("student not found")
	ErrDocumentNotFound       = errors.New("document not found")
	ErrDocumentAlreadyRevoked = errors.New("document is already revoked")
)

// StudentInfo holds flattened student information for documents.
type StudentInfo struct {
	ID            uint       `json:"id"`
	UserID        uint       `json:"user_id"`
	Name          string     `json:"name"`
	Email         string     `json:"email"`
	RollNumber    string     `json:"roll_number"`
	ClassID       uint       `json:"class_id"`
	ClassName     string     `json:"class_name"`
	SectionID     uint       `json:"section_id"`
	SectionName   string     `json:"section_name"`
	DOB           *time.Time `json:"dob,omitempty"`
	Gender        string     `json:"gender"`
	Address       string     `json:"address"`
	Photo         string     `json:"photo"`
	GuardianName  string     `json:"guardian_name"`
	GuardianPhone string     `json:"guardian_phone"`
	GuardianEmail string     `json:"guardian_email"`
	AdmissionDate *time.Time `json:"admission_date,omitempty"`
}

// SubjectResult represents marks and grades for a single subject in an exam.
type SubjectResult struct {
	SubjectID     uint    `json:"subject_id"`
	SubjectName   string  `json:"subject_name"`
	SubjectCode   string  `json:"subject_code"`
	MarksObtained float64 `json:"marks_obtained"`
	FullMarks     float64 `json:"full_marks"`
	Percentage    float64 `json:"percentage"`
	Grade         string  `json:"grade"`
	GradePoint    float64 `json:"grade_point"`
}

// ExamResultGroup represents all subject results under a specific exam.
type ExamResultGroup struct {
	ExamID             uint            `json:"exam_id"`
	ExamName           string          `json:"exam_name"`
	ExamType           string          `json:"exam_type"` // class_test | term | final
	Session            string          `json:"session"`
	Subjects           []SubjectResult `json:"subjects"`
	TotalMarksObtained float64         `json:"total_marks_obtained"`
	TotalFullMarks     float64         `json:"total_full_marks"`
	ExamPercentage     float64         `json:"exam_percentage"`
	ExamGPA            float64         `json:"exam_gpa"`
	HasFail            bool            `json:"has_fail"`
}

// TranscriptData contains complete data required to render and snapshot a transcript.
type TranscriptData struct {
	Student           StudentInfo       `json:"student"`
	Session           string            `json:"session"`
	Exams             []ExamResultGroup `json:"exams"`
	TotalMarks        float64           `json:"total_marks"`
	OverallFullMarks  float64           `json:"overall_full_marks"`
	OverallPercentage float64           `json:"overall_percentage"`
	OverallGPA        float64           `json:"overall_gpa"`
	Passed            bool              `json:"passed"`
	FailedSubjects    []string          `json:"failed_subjects"`
	HasRecords        bool              `json:"has_records"`
	Message           string            `json:"message,omitempty"`
}

// TestimonialData contains data required to generate an official testimonial certificate.
type TestimonialData struct {
	Student        StudentInfo `json:"student"`
	Session        string      `json:"session"`
	AdmissionDate  *time.Time  `json:"admission_date,omitempty"`
	LatestFinalGPA *float64    `json:"latest_final_gpa,omitempty"`
	CharacterNote  string      `json:"character_note"`
}

// BonafideData contains data required to generate an official bonafide student certificate.
type BonafideData struct {
	Student       StudentInfo `json:"student"`
	Session       string      `json:"session"`
	AdmissionDate *time.Time  `json:"admission_date,omitempty"`
	Purpose       string      `json:"purpose,omitempty"`
}

// DocumentFilter specifies query filters for listing issued documents.
type DocumentFilter struct {
	StudentID  uint
	Type       string
	Status     string
	CertNumber string
	Page       int
	PageSize   int
}

// StudentLookupItem represents a lightweight student record for pickers.
type StudentLookupItem struct {
	ID          uint   `json:"id"`
	UserID      uint   `json:"user_id"`
	Name        string `json:"name"`
	RollNumber  string `json:"roll_number"`
	ClassName   string `json:"class_name"`
	SectionName string `json:"section_name"`
}

// TranscriptRepository defines database persistence operations for transcripts and documents.
type TranscriptRepository interface {
	GetStudentFull(studentID uint) (*models.Student, error)
	GetStudentByUserID(userID uint) (*models.Student, error)
	GetStudentResultsBySession(studentID uint, session string) ([]models.Result, error)
	CreateIssuedDocument(doc *models.IssuedDocument) error
	FindLatestDocument(studentID uint, docType string) (*models.IssuedDocument, error)
	FindValidDocumentByHash(studentID uint, docType, dataHash string) (*models.IssuedDocument, error)
	GetDocumentByCert(certNumber string) (*models.IssuedDocument, error)
	GetDocumentByID(id uint) (*models.IssuedDocument, error)
	ListDocuments(filter DocumentFilter) ([]models.IssuedDocument, int64, error)
	RevokeDocument(id uint, reason string) error
	SearchStudents(query string, limit int) ([]StudentLookupItem, error)
}

// GORMTranscriptRepository implements TranscriptRepository using GORM.
type GORMTranscriptRepository struct {
	db *gorm.DB
}

// NewGORMTranscriptRepository creates a new GORM repository instance.
func NewGORMTranscriptRepository(db *gorm.DB) *GORMTranscriptRepository {
	return &GORMTranscriptRepository{db: db}
}

func (r *GORMTranscriptRepository) GetStudentFull(studentID uint) (*models.Student, error) {
	if r.db == nil {
		return nil, ErrStudentNotFound
	}
	var student models.Student
	err := r.db.Preload("User").Preload("Class").Preload("Section").First(&student, studentID).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrStudentNotFound
		}
		return nil, err
	}
	return &student, nil
}

func (r *GORMTranscriptRepository) GetStudentByUserID(userID uint) (*models.Student, error) {
	if r.db == nil {
		return nil, ErrStudentNotFound
	}
	var student models.Student
	err := r.db.Preload("User").Preload("Class").Preload("Section").Where("user_id = ?", userID).First(&student).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrStudentNotFound
		}
		return nil, err
	}
	return &student, nil
}

func (r *GORMTranscriptRepository) GetStudentResultsBySession(studentID uint, session string) ([]models.Result, error) {
	if r.db == nil {
		return []models.Result{}, nil
	}
	var results []models.Result
	q := r.db.Preload("Exam").Preload("Subject").
		Joins("JOIN exams ON exams.id = results.exam_id").
		Where("results.student_id = ?", studentID)

	if session != "" {
		q = q.Where("exams.session = ?", session)
	}

	err := q.Order("exams.start_date ASC, exams.id ASC, results.subject_id ASC").Find(&results).Error
	return results, err
}

func (r *GORMTranscriptRepository) CreateIssuedDocument(doc *models.IssuedDocument) error {
	if r.db == nil {
		return errors.New("database not initialized")
	}
	return r.db.Transaction(func(tx *gorm.DB) error {
		if doc.CertNumber == "" {
			doc.CertNumber = fmt.Sprintf("PENDING-%d-%d", time.Now().UnixNano(), doc.StudentID)
		}
		if err := tx.Create(doc).Error; err != nil {
			return err
		}
		year := doc.IssuedAt.Year()
		if year == 0 {
			year = time.Now().Year()
		}
		doc.CertNumber = models.FormatCertNumber(doc.Type, year, doc.ID)
		return tx.Model(doc).Update("cert_number", doc.CertNumber).Error
	})
}

func (r *GORMTranscriptRepository) FindLatestDocument(studentID uint, docType string) (*models.IssuedDocument, error) {
	if r.db == nil {
		return nil, nil
	}
	var doc models.IssuedDocument
	err := r.db.Where("student_id = ? AND type = ?", studentID, docType).
		Order("id DESC").First(&doc).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &doc, nil
}

func (r *GORMTranscriptRepository) FindValidDocumentByHash(studentID uint, docType, dataHash string) (*models.IssuedDocument, error) {
	if r.db == nil {
		return nil, nil
	}
	var doc models.IssuedDocument
	err := r.db.Where("student_id = ? AND type = ? AND data_hash = ? AND status = ?", studentID, docType, dataHash, models.DocStatusValid).
		Order("id DESC").First(&doc).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &doc, nil
}

func (r *GORMTranscriptRepository) GetDocumentByCert(certNumber string) (*models.IssuedDocument, error) {
	if r.db == nil {
		return nil, ErrDocumentNotFound
	}
	var doc models.IssuedDocument
	err := r.db.Preload("Student.User").Preload("Student.Class").Preload("Student.Section").Preload("Issuer").
		Where("cert_number = ?", certNumber).First(&doc).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrDocumentNotFound
		}
		return nil, err
	}
	return &doc, nil
}

func (r *GORMTranscriptRepository) GetDocumentByID(id uint) (*models.IssuedDocument, error) {
	if r.db == nil {
		return nil, ErrDocumentNotFound
	}
	var doc models.IssuedDocument
	err := r.db.Preload("Student.User").Preload("Student.Class").Preload("Student.Section").Preload("Issuer").
		First(&doc, id).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrDocumentNotFound
		}
		return nil, err
	}
	return &doc, nil
}

func (r *GORMTranscriptRepository) ListDocuments(filter DocumentFilter) ([]models.IssuedDocument, int64, error) {
	var docs []models.IssuedDocument
	var total int64
	q := r.db.Model(&models.IssuedDocument{})

	if filter.StudentID > 0 {
		q = q.Where("student_id = ?", filter.StudentID)
	}
	if filter.Type != "" {
		q = q.Where("type = ?", filter.Type)
	}
	if filter.Status != "" {
		q = q.Where("status = ?", filter.Status)
	}
	if filter.CertNumber != "" {
		q = q.Where("cert_number ILIKE ?", "%"+filter.CertNumber+"%")
	}

	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	page := filter.Page
	if page <= 0 {
		page = 1
	}
	pageSize := filter.PageSize
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}
	offset := (page - 1) * pageSize

	err := q.Preload("Student.User").Preload("Student.Class").Preload("Issuer").
		Order("id DESC").Offset(offset).Limit(pageSize).Find(&docs).Error
	return docs, total, err
}

func (r *GORMTranscriptRepository) RevokeDocument(id uint, reason string) error {
	now := time.Now()
	res := r.db.Model(&models.IssuedDocument{}).
		Where("id = ? AND status = ?", id, models.DocStatusValid).
		Updates(map[string]interface{}{
			"status":        models.DocStatusRevoked,
			"revoked_at":    &now,
			"revoke_reason": reason,
			"updated_at":    now,
		})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		var doc models.IssuedDocument
		if err := r.db.First(&doc, id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrDocumentNotFound
			}
			return err
		}
		if doc.Status == models.DocStatusRevoked {
			return ErrDocumentAlreadyRevoked
		}
	}
	return nil
}

func (r *GORMTranscriptRepository) SearchStudents(query string, limit int) ([]StudentLookupItem, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	var students []models.Student
	q := r.db.Preload("User").Preload("Class").Preload("Section")
	if query != "" {
		likePattern := "%" + strings.ToLower(query) + "%"
		q = q.Joins("LEFT JOIN users ON users.id = students.user_id").
			Where("LOWER(students.roll_number) LIKE ? OR LOWER(users.name) LIKE ?", likePattern, likePattern)
	}
	if err := q.Order("students.id ASC").Limit(limit).Find(&students).Error; err != nil {
		return nil, err
	}
	var items []StudentLookupItem
	for _, s := range students {
		name := ""
		if s.User != nil {
			name = s.User.Name
		}
		className := ""
		if s.Class != nil {
			className = s.Class.Name
		}
		secName := ""
		if s.Section != nil {
			secName = s.Section.Name
		}
		items = append(items, StudentLookupItem{
			ID:          s.ID,
			UserID:      s.UserID,
			Name:        name,
			RollNumber:  s.RollNumber,
			ClassName:   className,
			SectionName: secName,
		})
	}
	return items, nil
}

// TranscriptService encapsulates business logic for data assembly.
type TranscriptService struct {
	repo TranscriptRepository
	cfg  TranscriptConfig
}

// NewTranscriptService creates a new TranscriptService.
func NewTranscriptService(repo TranscriptRepository, cfg TranscriptConfig) *TranscriptService {
	return &TranscriptService{
		repo: repo,
		cfg:  cfg,
	}
}

// ListDocuments returns a paginated list of issued documents matching the filter.
func (s *TranscriptService) ListDocuments(filter DocumentFilter) ([]models.IssuedDocument, int64, error) {
	return s.repo.ListDocuments(filter)
}

// SearchStudents performs search for student pickers.
func (s *TranscriptService) SearchStudents(query string, limit int) ([]StudentLookupItem, error) {
	return s.repo.SearchStudents(query, limit)
}

// GetStudentByUserID retrieves student record linked to a User ID.
func (s *TranscriptService) GetStudentByUserID(userID uint) (*models.Student, error) {
	return s.repo.GetStudentByUserID(userID)
}

// GetStudentFull retrieves student record by student ID.
func (s *TranscriptService) GetStudentFull(studentID uint) (*models.Student, error) {
	return s.repo.GetStudentFull(studentID)
}

// ExtractStudentInfo maps a models.Student to StudentInfo.
func ExtractStudentInfo(student *models.Student) StudentInfo {
	info := StudentInfo{
		ID:            student.ID,
		UserID:        student.UserID,
		RollNumber:    student.RollNumber,
		ClassID:       student.ClassID,
		SectionID:     student.SectionID,
		DOB:           student.DOB,
		Gender:        student.Gender,
		Address:       student.Address,
		Photo:         student.Photo,
		GuardianName:  student.GuardianName,
		GuardianPhone: student.GuardianPhone,
		GuardianEmail: student.GuardianEmail,
		AdmissionDate: student.AdmissionDate,
	}
	if student.User != nil {
		info.Name = student.User.Name
		info.Email = student.User.Email
	}
	if student.Class != nil {
		info.ClassName = student.Class.Name
	}
	if student.Section != nil {
		info.SectionName = student.Section.Name
	}
	return info
}

// BuildTranscript gathers and calculates transcript metrics for a student.
func (s *TranscriptService) BuildTranscript(studentID uint, session string) (*TranscriptData, error) {
	student, err := s.repo.GetStudentFull(studentID)
	if err != nil {
		return nil, err
	}

	results, err := s.repo.GetStudentResultsBySession(studentID, session)
	if err != nil {
		return nil, err
	}

	studentInfo := ExtractStudentInfo(student)
	resolvedSession := session
	if resolvedSession == "" {
		if len(results) > 0 && results[0].Exam != nil && results[0].Exam.Session != "" {
			// Find most recent session in results
			for _, r := range results {
				if r.Exam != nil && r.Exam.Session > resolvedSession {
					resolvedSession = r.Exam.Session
				}
			}
		}
		if resolvedSession == "" {
			resolvedSession = fmt.Sprintf("%d", time.Now().Year())
		}
	}

	if len(results) == 0 {
		return &TranscriptData{
			Student:    studentInfo,
			Session:    resolvedSession,
			Exams:      []ExamResultGroup{},
			HasRecords: false,
			Message:    "No examination records available",
		}, nil
	}

	// Group results by ExamID preserving appearance order
	type examHolder struct {
		exam     *models.Exam
		subjects []SubjectResult
	}
	examMap := make(map[uint]*examHolder)
	var examOrder []uint

	failedMap := make(map[string]bool)

	for _, r := range results {
		examID := r.ExamID
		holder, exists := examMap[examID]
		if !exists {
			holder = &examHolder{
				exam:     r.Exam,
				subjects: []SubjectResult{},
			}
			examMap[examID] = holder
			examOrder = append(examOrder, examID)
		}

		subName := fmt.Sprintf("Subject %d", r.SubjectID)
		subCode := ""
		if r.Subject != nil {
			subName = r.Subject.Name
			subCode = r.Subject.Code
		}

		fullMarks := r.FullMarks
		if fullMarks <= 0 {
			fullMarks = 100
		}
		marksObt := r.MarksObtained
		pct := roundTo2((marksObt / fullMarks) * 100.0)
		grade, gp := utils.CalculateGradeFromScore(marksObt, fullMarks)

		if grade == "F" || gp == 0.0 {
			failedMap[subName] = true
		}

		holder.subjects = append(holder.subjects, SubjectResult{
			SubjectID:     r.SubjectID,
			SubjectName:   subName,
			SubjectCode:   subCode,
			MarksObtained: marksObt,
			FullMarks:     fullMarks,
			Percentage:    pct,
			Grade:         grade,
			GradePoint:    gp,
		})
	}

	var examGroups []ExamResultGroup
	var overallTotalMarks float64
	var overallFullMarks float64

	for _, examID := range examOrder {
		holder := examMap[examID]
		examName := fmt.Sprintf("Exam %d", examID)
		examType := models.ExamTypeTerm
		examSession := resolvedSession
		if holder.exam != nil {
			examName = holder.exam.Name
			examType = holder.exam.Type
			if holder.exam.Session != "" {
				examSession = holder.exam.Session
			}
		}

		var examTotalObt float64
		var examTotalFull float64
		var sumGP float64
		hasFail := false

		for _, sub := range holder.subjects {
			examTotalObt += sub.MarksObtained
			examTotalFull += sub.FullMarks
			sumGP += sub.GradePoint
			if sub.Grade == "F" || sub.GradePoint == 0.0 {
				hasFail = true
			}
		}

		examPct := 0.0
		if examTotalFull > 0 {
			examPct = roundTo2((examTotalObt / examTotalFull) * 100.0)
		}

		examGPA := 0.0
		if len(holder.subjects) > 0 {
			if s.cfg.FailMakesGPAZero && hasFail {
				examGPA = 0.0
			} else {
				examGPA = roundTo2(sumGP / float64(len(holder.subjects)))
			}
		}

		overallTotalMarks += examTotalObt
		overallFullMarks += examTotalFull

		examGroups = append(examGroups, ExamResultGroup{
			ExamID:             examID,
			ExamName:           examName,
			ExamType:           examType,
			Session:            examSession,
			Subjects:           holder.subjects,
			TotalMarksObtained: examTotalObt,
			TotalFullMarks:     examTotalFull,
			ExamPercentage:     examPct,
			ExamGPA:            examGPA,
			HasFail:            hasFail,
		})
	}

	var failedSubjects []string
	for sub := range failedMap {
		failedSubjects = append(failedSubjects, sub)
	}
	sort.Strings(failedSubjects)

	overallPct := 0.0
	if overallFullMarks > 0 {
		overallPct = roundTo2((overallTotalMarks / overallFullMarks) * 100.0)
	}

	overallGPA := 0.0
	if len(examGroups) > 0 {
		if s.cfg.FailMakesGPAZero && len(failedSubjects) > 0 {
			overallGPA = 0.0
		} else {
			var sumExamGPA float64
			for _, eg := range examGroups {
				sumExamGPA += eg.ExamGPA
			}
			overallGPA = roundTo2(sumExamGPA / float64(len(examGroups)))
		}
	}

	hasFinalFail := false
	for _, eg := range examGroups {
		if eg.ExamType == models.ExamTypeFinal && eg.HasFail {
			hasFinalFail = true
			break
		}
	}
	passed := overallGPA > 0.0 && !hasFinalFail && len(failedSubjects) == 0

	return &TranscriptData{
		Student:           studentInfo,
		Session:           resolvedSession,
		Exams:             examGroups,
		TotalMarks:        overallTotalMarks,
		OverallFullMarks:  overallFullMarks,
		OverallPercentage: overallPct,
		OverallGPA:        overallGPA,
		Passed:            passed,
		FailedSubjects:    failedSubjects,
		HasRecords:        true,
	}, nil
}

// BuildTestimonialData creates data structure for a testimonial certificate.
func (s *TranscriptService) BuildTestimonialData(studentID uint) (*TestimonialData, error) {
	student, err := s.repo.GetStudentFull(studentID)
	if err != nil {
		return nil, err
	}

	results, err := s.repo.GetStudentResultsBySession(studentID, "")
	if err != nil {
		return nil, err
	}

	studentInfo := ExtractStudentInfo(student)
	session := fmt.Sprintf("%d", time.Now().Year())

	// Search for latest final exam
	var latestFinalExamID uint
	finalSubjects := make(map[uint][]SubjectResult)
	for _, r := range results {
		if r.Exam != nil && r.Exam.Type == models.ExamTypeFinal {
			latestFinalExamID = r.ExamID
			if r.Exam.Session != "" {
				session = r.Exam.Session
			}
			fullMarks := r.FullMarks
			if fullMarks <= 0 {
				fullMarks = 100
			}
			grade, gp := utils.CalculateGradeFromScore(r.MarksObtained, fullMarks)
			subName := fmt.Sprintf("Subject %d", r.SubjectID)
			if r.Subject != nil {
				subName = r.Subject.Name
			}
			finalSubjects[r.ExamID] = append(finalSubjects[r.ExamID], SubjectResult{
				SubjectID:     r.SubjectID,
				SubjectName:   subName,
				MarksObtained: r.MarksObtained,
				FullMarks:     fullMarks,
				Grade:         grade,
				GradePoint:    gp,
			})
		}
	}

	var latestGPA *float64
	if latestFinalExamID > 0 && len(finalSubjects[latestFinalExamID]) > 0 {
		subs := finalSubjects[latestFinalExamID]
		var sumGP float64
		hasFail := false
		for _, sub := range subs {
			sumGP += sub.GradePoint
			if sub.Grade == "F" || sub.GradePoint == 0.0 {
				hasFail = true
			}
		}
		gpa := 0.0
		if s.cfg.FailMakesGPAZero && hasFail {
			gpa = 0.0
		} else {
			gpa = roundTo2(sumGP / float64(len(subs)))
		}
		latestGPA = &gpa
	}

	return &TestimonialData{
		Student:        studentInfo,
		Session:        session,
		AdmissionDate:  student.AdmissionDate,
		LatestFinalGPA: latestGPA,
		CharacterNote:  "During their tenure at Bidya Pathsala, they bore an upright moral character, displayed satisfactory academic diligence, and took an active interest in institutional activities.",
	}, nil
}

// BuildBonafideData creates data structure for a bonafide student certificate.
func (s *TranscriptService) BuildBonafideData(studentID uint) (*BonafideData, error) {
	student, err := s.repo.GetStudentFull(studentID)
	if err != nil {
		return nil, err
	}

	studentInfo := ExtractStudentInfo(student)
	session := fmt.Sprintf("%d", time.Now().Year())
	if student.AdmissionDate != nil {
		session = fmt.Sprintf("%d", student.AdmissionDate.Year())
	}

	return &BonafideData{
		Student:       studentInfo,
		Session:       session,
		AdmissionDate: student.AdmissionDate,
		Purpose:       "for official / educational verification",
	}, nil
}

func roundTo2(val float64) float64 {
	return math.Round(val*100) / 100
}
