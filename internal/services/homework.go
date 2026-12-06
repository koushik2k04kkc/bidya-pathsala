package services

import (
	"errors"
	"strings"
	"time"

	"github.com/user/vidya-pathsala/internal/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrHomeworkForbidden     = errors.New("forbidden: access denied")
	ErrHomeworkNotFound      = errors.New("homework assignment not found")
	ErrSubmissionNotFound    = errors.New("homework submission not found")
	ErrInvalidHomeworkInput  = errors.New("title, type (homework|assignment), class_id, subject_id, valid due_date (YYYY-MM-DD), and max_marks > 0 are required")
	ErrEmptySubmissionInput  = errors.New("submission text or attachment link is required")
	ErrInvalidGradeMarks     = errors.New("marks_awarded must be between 0 and max_marks")
)

type CreateHomeworkInput struct {
	Title         string  `json:"title"`
	Type          string  `json:"type"` // homework | assignment
	ClassID       uint    `json:"class_id"`
	SubjectID     uint    `json:"subject_id"`
	Description   string  `json:"description"`
	AttachmentURL string  `json:"attachment_url"`
	DueDate       string  `json:"due_date"` // YYYY-MM-DD
	MaxMarks      float64 `json:"max_marks"`
}

type SubmitHomeworkInput struct {
	StudentID      uint   `json:"student_id,omitempty"` // honored ONLY for admin/teacher preview mode
	SubmissionText string `json:"submission_text"`
	AttachmentURL  string `json:"attachment_url"`
}

type GradeHomeworkInput struct {
	MarksAwarded    float64 `json:"marks_awarded"`
	TeacherFeedback string  `json:"teacher_feedback"`
}

type HomeworkAssignmentView struct {
	ID                uint       `json:"id"`
	Title             string     `json:"title"`
	Type              string     `json:"type"`
	ClassID           uint       `json:"class_id"`
	ClassName         string     `json:"class_name"`
	SubjectID         uint       `json:"subject_id"`
	SubjectName       string     `json:"subject_name"`
	Description       string     `json:"description"`
	AttachmentURL     string     `json:"attachment_url,omitempty"`
	DueDate           string     `json:"due_date"`
	MaxMarks          float64    `json:"max_marks"`
	IsOverdue         bool       `json:"is_overdue"`
	ClassStudentCount int        `json:"class_student_count"`
	SubmittedCount    int        `json:"submitted_count"`
	GradedCount       int        `json:"graded_count"`
	MyStatus          string     `json:"my_status,omitempty"` // pending | submitted | graded
	MySubmissionText  string     `json:"my_submission_text,omitempty"`
	MyAttachmentURL   string     `json:"my_attachment_url,omitempty"`
	MySubmittedAt     *time.Time `json:"my_submitted_at,omitempty"`
	MyMarksAwarded    *float64   `json:"my_marks_awarded,omitempty"`
	MyFeedback        string     `json:"my_feedback,omitempty"`
}

type HomeworkSubmissionRow struct {
	SubmissionID    uint       `json:"submission_id"`
	AssignmentID    uint       `json:"assignment_id"`
	StudentID       uint       `json:"student_id"`
	StudentName     string     `json:"student_name"`
	RollNumber      string     `json:"roll_number"`
	Status          string     `json:"status"` // pending | submitted | graded
	SubmissionText  string     `json:"submission_text,omitempty"`
	AttachmentURL   string     `json:"attachment_url,omitempty"`
	SubmittedAt     *time.Time `json:"submitted_at,omitempty"`
	MarksAwarded    *float64   `json:"marks_awarded,omitempty"`
	TeacherFeedback string     `json:"teacher_feedback,omitempty"`
}

type HomeworkLookupsResponse struct {
	Classes  []models.Class      `json:"classes"`
	Subjects []models.Subject    `json:"subjects"`
	Students []StudentOptionView `json:"students"`
}

type HomeworkRepository interface {
	GetLookups(includeStudents bool) (*HomeworkLookupsResponse, error)
	CreateAssignment(a *models.HomeworkAssignment) error
	GetAssignmentByID(id uint) (*models.HomeworkAssignment, error)
	DeleteAssignment(id uint) error
	GetStudentByUserID(userID uint) (*models.Student, error)
	ListAssignments(classID, subjectID uint, hwType string, studentID uint, today time.Time) ([]HomeworkAssignmentView, error)
	UpsertSubmission(sub *models.HomeworkSubmission) error
	ListClassSubmissions(assignmentID, classID uint) ([]HomeworkSubmissionRow, error)
	GetSubmissionWithAssignment(subID uint) (*models.HomeworkSubmission, *models.HomeworkAssignment, error)
	UpdateSubmissionGrade(subID uint, marks float64, feedback string, gradedAt time.Time) error
}

type GORMHomeworkRepository struct {
	db *gorm.DB
}

func NewGORMHomeworkRepository(db *gorm.DB) *GORMHomeworkRepository {
	return &GORMHomeworkRepository{db: db}
}

func (r *GORMHomeworkRepository) GetLookups(includeStudents bool) (*HomeworkLookupsResponse, error) {
	out := &HomeworkLookupsResponse{}
	if err := r.db.Order("name ASC").Find(&out.Classes).Error; err != nil {
		return nil, err
	}
	if err := r.db.Order("name ASC").Find(&out.Subjects).Error; err != nil {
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

func (r *GORMHomeworkRepository) CreateAssignment(a *models.HomeworkAssignment) error {
	return r.db.Create(a).Error
}

func (r *GORMHomeworkRepository) GetAssignmentByID(id uint) (*models.HomeworkAssignment, error) {
	var a models.HomeworkAssignment
	if err := r.db.Where("id = ? AND deleted_at IS NULL", id).First(&a).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrHomeworkNotFound
		}
		return nil, err
	}
	return &a, nil
}

func (r *GORMHomeworkRepository) DeleteAssignment(id uint) error {
	tx := r.db.Delete(&models.HomeworkAssignment{}, id)
	if tx.Error != nil {
		return tx.Error
	}
	if tx.RowsAffected == 0 {
		return ErrHomeworkNotFound
	}
	return nil
}

func (r *GORMHomeworkRepository) GetStudentByUserID(userID uint) (*models.Student, error) {
	var st models.Student
	if err := r.db.Where("user_id = ? AND deleted_at IS NULL", userID).First(&st).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrStudentNotFound
		}
		return nil, err
	}
	return &st, nil
}

func (r *GORMHomeworkRepository) ListAssignments(classID, subjectID uint, hwType string, studentID uint, today time.Time) ([]HomeworkAssignmentView, error) {
	type rawRow struct {
		ID            uint
		Title         string
		Type          string
		ClassID       uint
		ClassName     string
		SubjectID     uint
		SubjectName   string
		Description   string
		AttachmentURL string
		DueDate       time.Time
		MaxMarks      float64
	}
	q := r.db.Table("homework_assignments a").
		Select("a.id, a.title, a.type, a.class_id, COALESCE(c.name, '') AS class_name, a.subject_id, COALESCE(sub.name, '') AS subject_name, a.description, COALESCE(a.attachment_url, '') AS attachment_url, a.due_date, a.max_marks").
		Joins("LEFT JOIN classes c ON c.id = a.class_id AND c.deleted_at IS NULL").
		Joins("LEFT JOIN subjects sub ON sub.id = a.subject_id AND sub.deleted_at IS NULL").
		Where("a.deleted_at IS NULL")

	if classID > 0 {
		q = q.Where("a.class_id = ?", classID)
	}
	if subjectID > 0 {
		q = q.Where("a.subject_id = ?", subjectID)
	}
	if t := strings.TrimSpace(hwType); t != "" {
		q = q.Where("a.type = ?", t)
	}

	var raws []rawRow
	if err := q.Order("a.due_date DESC, a.id DESC").Limit(200).Scan(&raws).Error; err != nil {
		return nil, err
	}
	if len(raws) == 0 {
		return []HomeworkAssignmentView{}, nil
	}

	assignIDs := make([]uint, 0, len(raws))
	classIDSet := make(map[uint]bool)
	for _, rw := range raws {
		assignIDs = append(assignIDs, rw.ID)
		classIDSet[rw.ClassID] = true
	}

	// Aggregate submission & graded counts via SQL
	type aggCount struct {
		AssignmentID   uint
		SubmittedCount int
		GradedCount    int
	}
	var aggs []aggCount
	_ = r.db.Table("homework_submissions").
		Select("assignment_id, COUNT(*)::int AS submitted_count, COALESCE(SUM(CASE WHEN status = 'graded' THEN 1 ELSE 0 END), 0)::int AS graded_count").
		Where("assignment_id IN ?", assignIDs).
		Group("assignment_id").
		Scan(&aggs).Error
	aggMap := make(map[uint]aggCount, len(aggs))
	for _, a := range aggs {
		aggMap[a.AssignmentID] = a
	}

	// Aggregate student counts per class via SQL
	var classIDs []uint
	for cid := range classIDSet {
		classIDs = append(classIDs, cid)
	}
	type clsCount struct {
		ClassID uint
		Total   int
	}
	var clsCounts []clsCount
	_ = r.db.Table("students").
		Select("class_id, COUNT(*)::int AS total").
		Where("class_id IN ? AND deleted_at IS NULL", classIDs).
		Group("class_id").
		Scan(&clsCounts).Error
	clsCountMap := make(map[uint]int, len(clsCounts))
	for _, cc := range clsCounts {
		clsCountMap[cc.ClassID] = cc.Total
	}

	mySubMap := make(map[uint]models.HomeworkSubmission)
	if studentID > 0 {
		var subs []models.HomeworkSubmission
		_ = r.db.Where("student_id = ? AND assignment_id IN ?", studentID, assignIDs).Find(&subs).Error
		for _, sb := range subs {
			mySubMap[sb.AssignmentID] = sb
		}
	}

	out := make([]HomeworkAssignmentView, 0, len(raws))
	todayDay := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)
	for _, rw := range raws {
		dueDay := time.Date(rw.DueDate.Year(), rw.DueDate.Month(), rw.DueDate.Day(), 0, 0, 0, 0, time.UTC)
		agg := aggMap[rw.ID]
		item := HomeworkAssignmentView{
			ID:                rw.ID,
			Title:             rw.Title,
			Type:              rw.Type,
			ClassID:           rw.ClassID,
			ClassName:         rw.ClassName,
			SubjectID:         rw.SubjectID,
			SubjectName:       rw.SubjectName,
			Description:       rw.Description,
			AttachmentURL:     rw.AttachmentURL,
			DueDate:           dueDay.Format("2006-01-02"),
			MaxMarks:          rw.MaxMarks,
			IsOverdue:         dueDay.Before(todayDay),
			ClassStudentCount: clsCountMap[rw.ClassID],
			SubmittedCount:    agg.SubmittedCount,
			GradedCount:       agg.GradedCount,
		}
		if studentID > 0 {
			if sb, ok := mySubMap[rw.ID]; ok {
				item.MyStatus = sb.Status
				item.MySubmissionText = sb.SubmissionText
				item.MyAttachmentURL = sb.AttachmentURL
				ts := sb.SubmittedAt
				item.MySubmittedAt = &ts
				item.MyMarksAwarded = sb.MarksAwarded
				item.MyFeedback = sb.TeacherFeedback
			} else {
				item.MyStatus = "pending"
			}
		}
		out = append(out, item)
	}
	return out, nil
}

func (r *GORMHomeworkRepository) UpsertSubmission(sub *models.HomeworkSubmission) error {
	return r.db.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "assignment_id"}, {Name: "student_id"}},
		DoUpdates: clause.Assignments(map[string]interface{}{
			"submission_text": sub.SubmissionText,
			"attachment_url":  sub.AttachmentURL,
			"submitted_at":    sub.SubmittedAt,
			"status":          models.SubmissionStatusSubmitted,
			"updated_at":      time.Now().UTC(),
		}),
	}).Create(sub).Error
}

func (r *GORMHomeworkRepository) ListClassSubmissions(assignmentID, classID uint) ([]HomeworkSubmissionRow, error) {
	var rows []HomeworkSubmissionRow
	err := r.db.Table("students s").
		Select(`
			COALESCE(hs.id, 0) AS submission_id,
			? AS assignment_id,
			s.id AS student_id,
			u.name AS student_name,
			s.roll_number,
			COALESCE(hs.status, 'pending') AS status,
			COALESCE(hs.submission_text, '') AS submission_text,
			COALESCE(hs.attachment_url, '') AS attachment_url,
			hs.submitted_at,
			hs.marks_awarded,
			COALESCE(hs.teacher_feedback, '') AS teacher_feedback
		`, assignmentID).
		Joins("JOIN users u ON u.id = s.user_id AND u.deleted_at IS NULL AND u.is_active = TRUE").
		Joins("LEFT JOIN homework_submissions hs ON hs.student_id = s.id AND hs.assignment_id = ?", assignmentID).
		Where("s.class_id = ? AND s.deleted_at IS NULL", classID).
		Order("s.roll_number ASC").
		Scan(&rows).Error
	return rows, err
}

func (r *GORMHomeworkRepository) GetSubmissionWithAssignment(subID uint) (*models.HomeworkSubmission, *models.HomeworkAssignment, error) {
	var sub models.HomeworkSubmission
	if err := r.db.First(&sub, subID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, ErrSubmissionNotFound
		}
		return nil, nil, err
	}
	a, err := r.GetAssignmentByID(sub.AssignmentID)
	if err != nil {
		return nil, nil, err
	}
	return &sub, a, nil
}

func (r *GORMHomeworkRepository) UpdateSubmissionGrade(subID uint, marks float64, feedback string, gradedAt time.Time) error {
	return r.db.Model(&models.HomeworkSubmission{}).
		Where("id = ?", subID).
		Updates(map[string]interface{}{
			"marks_awarded":    marks,
			"teacher_feedback": feedback,
			"status":           models.SubmissionStatusGraded,
			"graded_at":        gradedAt,
			"updated_at":       gradedAt,
		}).Error
}

type HomeworkService struct {
	repo HomeworkRepository
}

func NewHomeworkService(repo HomeworkRepository) *HomeworkService {
	return &HomeworkService{repo: repo}
}

func (s *HomeworkService) GetLookups(role string) (*HomeworkLookupsResponse, error) {
	if role != models.RoleAdmin && role != models.RoleTeacher && role != models.RoleStudent {
		return nil, ErrHomeworkForbidden
	}
	return s.repo.GetLookups(role == models.RoleAdmin || role == models.RoleTeacher)
}

func (s *HomeworkService) CreateAssignment(role string, userID uint, in CreateHomeworkInput) (*models.HomeworkAssignment, error) {
	if role != models.RoleAdmin && role != models.RoleTeacher {
		return nil, ErrHomeworkForbidden
	}
	title := strings.TrimSpace(in.Title)
	typ := strings.TrimSpace(in.Type)
	if typ == "" {
		typ = models.HomeworkTypeHomework
	}
	due, err := time.Parse("2006-01-02", strings.TrimSpace(in.DueDate))
	if title == "" || in.ClassID == 0 || in.SubjectID == 0 || err != nil || in.MaxMarks <= 0 ||
		(typ != models.HomeworkTypeHomework && typ != models.HomeworkTypeAssignment) {
		return nil, ErrInvalidHomeworkInput
	}

	rec := &models.HomeworkAssignment{
		Title:         title,
		Type:          typ,
		ClassID:       in.ClassID,
		SubjectID:     in.SubjectID,
		TeacherUserID: userID,
		Description:   strings.TrimSpace(in.Description),
		AttachmentURL: strings.TrimSpace(in.AttachmentURL),
		DueDate:       due,
		MaxMarks:      in.MaxMarks,
	}
	if err := s.repo.CreateAssignment(rec); err != nil {
		return nil, err
	}
	return rec, nil
}

func (s *HomeworkService) ListAssignments(role string, userID uint, classID, subjectID uint, hwType string, previewStudentID uint) ([]HomeworkAssignmentView, error) {
	today := time.Now().UTC()
	switch role {
	case models.RoleStudent:
		st, err := s.repo.GetStudentByUserID(userID)
		if err != nil {
			return nil, err
		}
		return s.repo.ListAssignments(st.ClassID, subjectID, hwType, st.ID, today)
	case models.RoleAdmin, models.RoleTeacher:
		return s.repo.ListAssignments(classID, subjectID, hwType, previewStudentID, today)
	default:
		return nil, ErrHomeworkForbidden
	}
}

func (s *HomeworkService) SubmitHomework(role string, userID uint, assignmentID uint, in SubmitHomeworkInput) (*models.HomeworkSubmission, error) {
	txt := strings.TrimSpace(in.SubmissionText)
	att := strings.TrimSpace(in.AttachmentURL)
	if txt == "" && att == "" {
		return nil, ErrEmptySubmissionInput
	}

	if _, err := s.repo.GetAssignmentByID(assignmentID); err != nil {
		return nil, err
	}

	var sid uint
	switch role {
	case models.RoleStudent:
		st, err := s.repo.GetStudentByUserID(userID)
		if err != nil {
			return nil, err
		}
		sid = st.ID
	case models.RoleAdmin, models.RoleTeacher:
		if in.StudentID == 0 {
			return nil, ErrStudentNotFound
		}
		sid = in.StudentID
	default:
		return nil, ErrHomeworkForbidden
	}

	sub := &models.HomeworkSubmission{
		AssignmentID:   assignmentID,
		StudentID:      sid,
		SubmissionText: txt,
		AttachmentURL:  att,
		SubmittedAt:    time.Now().UTC(),
		Status:         models.SubmissionStatusSubmitted,
	}
	if err := s.repo.UpsertSubmission(sub); err != nil {
		return nil, err
	}
	return sub, nil
}

func (s *HomeworkService) ListSubmissions(role string, assignmentID uint) ([]HomeworkSubmissionRow, error) {
	if role != models.RoleAdmin && role != models.RoleTeacher {
		return nil, ErrHomeworkForbidden
	}
	a, err := s.repo.GetAssignmentByID(assignmentID)
	if err != nil {
		return nil, err
	}
	return s.repo.ListClassSubmissions(a.ID, a.ClassID)
}

func (s *HomeworkService) GradeSubmission(role string, subID uint, in GradeHomeworkInput) error {
	if role != models.RoleAdmin && role != models.RoleTeacher {
		return ErrHomeworkForbidden
	}
	_, a, err := s.repo.GetSubmissionWithAssignment(subID)
	if err != nil {
		return err
	}
	if in.MarksAwarded < 0 || in.MarksAwarded > a.MaxMarks {
		return ErrInvalidGradeMarks
	}
	return s.repo.UpdateSubmissionGrade(subID, in.MarksAwarded, strings.TrimSpace(in.TeacherFeedback), time.Now().UTC())
}

func (s *HomeworkService) DeleteAssignment(role string, id uint) error {
	if role != models.RoleAdmin && role != models.RoleTeacher {
		return ErrHomeworkForbidden
	}
	return s.repo.DeleteAssignment(id)
}
