package services

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/user/vidya-pathsala/internal/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrPeerStudentNotFound  = errors.New("student profile not found for user")
	ErrPeerSubjectNotFound  = errors.New("subject not found in your class")
	ErrPeerIneligibleTutor  = errors.New("not eligible to tutor this subject based on minimum results and score threshold")
	ErrPeerSelfRequest      = errors.New("cannot request tutoring from yourself")
	ErrPeerDifferentClass   = errors.New("peer tutoring is strictly limited to classmates in the same class")
	ErrPeerTutorUnavailable = errors.New("selected tutor is not opted in, ineligible, or currently at maximum active sessions")
	ErrPeerDuplicatePending = errors.New("you already have a pending tutoring request with this tutor for this subject")
	ErrPeerPendingLimit     = errors.New("pending tutoring request limit reached")
	ErrPeerMessageTooLong   = errors.New("message exceeds 300 characters")
	ErrPeerRequestNotFound  = errors.New("tutoring request not found")
	ErrPeerForbiddenActor   = errors.New("forbidden: you cannot perform this action on this request")
	ErrPeerInvalidState     = errors.New("invalid request state transition")
)

// StudentSubjectMetric is internal SQL-aggregated performance for one student+subject.
type StudentSubjectMetric struct {
	SubjectID   uint
	SubjectName string
	SubjectCode string
	ResultCount int
	AvgPercent  float64
}

// EligibleTutorCandidate is internal-only service data used to rank tutors before stripping marks.
type EligibleTutorCandidate struct {
	TutorStudentID uint
	Name           string
	SectionName    string
	ClassID        uint
	SubjectID      uint
	SubjectName    string
	Note           string
	AvailableDays  string
	AvgPercent     float64 // Never exposed in API DTOs
}

// PeerSubjectAdvice describes a class subject from the authenticated student's own perspective (no other students).
type PeerSubjectAdvice struct {
	SubjectID   uint   `json:"subject_id"`
	SubjectName string `json:"subject_name"`
	SubjectCode string `json:"subject_code"`
	IsWeak      bool   `json:"is_weak"`
	IsEligible  bool   `json:"is_eligible"`
	OptedIn     bool   `json:"opted_in"`
	Note        string `json:"note"`
	Available   string `json:"available_days"`
	ResultCount int    `json:"result_count"`
}

// PeerMeResponse returns the authenticated student's own peer-tutor overview (zero other students' data).
type PeerMeResponse struct {
	StudentID          uint                `json:"student_id"`
	StudentName        string              `json:"student_name"`
	ClassID            uint                `json:"class_id"`
	ClassName          string              `json:"class_name"`
	SectionName        string              `json:"section_name"`
	PendingOutgoing    int                 `json:"pending_outgoing_count"`
	MaxPendingRequests int                 `json:"max_pending_requests"`
	WeakSubjects       []PeerSubjectAdvice `json:"weak_subjects"`
	EligibleSubjects   []PeerSubjectAdvice `json:"eligible_subjects"`
	AllClassSubjects   []PeerSubjectAdvice `json:"all_class_subjects"`
}

// SuggestedTutorItem is the public classmate tutor card.
// PRIVACY: deliberately contains NO marks or percentage fields whatsoever.
type SuggestedTutorItem struct {
	TutorStudentID uint   `json:"tutor_student_id"`
	Name           string `json:"name"`
	SectionName    string `json:"section_name"`
	SubjectID      uint   `json:"subject_id"`
	SubjectName    string `json:"subject_name"`
	StrengthTier   string `json:"strength_tier"` // e.g. "Honor Peer Mentor" | "High Achiever" (never numeric marks)
	Note           string `json:"note"`
	AvailableDays  string `json:"available_days"`
	ActiveSessions int    `json:"active_sessions"`
}

// PeerRequestDTO represents an incoming or outgoing tutoring request.
// PRIVACY: For pending/unaccepted incoming requests, requester identity fields are masked.
type PeerRequestDTO struct {
	ID              uint       `json:"id"`
	Role            string     `json:"role"` // incoming | outgoing
	SubjectID       uint       `json:"subject_id"`
	SubjectName     string     `json:"subject_name"`
	SubjectCode     string     `json:"subject_code"`
	Status          string     `json:"status"`
	Message         string     `json:"message"`
	CounterpartID   uint       `json:"counterpart_id,omitempty"`
	CounterpartName string     `json:"counterpart_name"`
	CounterpartSec  string     `json:"counterpart_section,omitempty"`
	IdentityVisible bool       `json:"identity_visible"`
	CreatedAt       time.Time  `json:"created_at"`
	RespondedAt     *time.Time `json:"responded_at,omitempty"`
	CompletedAt     *time.Time `json:"completed_at,omitempty"`
}

// PeerSubjectStat summarizes non-sensitive aggregate tutoring supply/demand per subject.
type PeerSubjectStat struct {
	SubjectID        uint   `json:"subject_id"`
	SubjectName      string `json:"subject_name"`
	ClassName        string `json:"class_name"`
	OptedInTutors    int64  `json:"opted_in_tutors"`
	PendingRequests  int64  `json:"pending_requests"`
	AcceptedSessions int64  `json:"accepted_sessions"`
	CompletedCount   int64  `json:"completed_sessions"`
}

// PeerStatsResponse presents anonymized aggregate statistics for teachers and admins (no weak student lists).
type PeerStatsResponse struct {
	TotalOptedInProfiles int64             `json:"total_opted_in_profiles"`
	ActiveTutorStudents  int64             `json:"active_tutor_students"`
	PendingRequests      int64             `json:"pending_requests"`
	AcceptedRequests     int64             `json:"accepted_requests"`
	CompletedRequests    int64             `json:"completed_requests"`
	DeclinedRequests     int64             `json:"declined_requests"`
	CancelledRequests    int64             `json:"cancelled_requests"`
	BySubject            []PeerSubjectStat `json:"by_subject"`
}

// UpdateTutorProfileInput binds PUT /api/peer/profile payloads.
type UpdateTutorProfileInput struct {
	SubjectID     uint   `json:"subject_id"`
	OptedIn       bool   `json:"opted_in"`
	Note          string `json:"note"`
	AvailableDays string `json:"available_days"`
}

// CreatePeerRequestInput binds POST /api/peer/requests payloads.
type CreatePeerRequestInput struct {
	TutorStudentID uint   `json:"tutor_student_id"`
	SubjectID      uint   `json:"subject_id"`
	Message        string `json:"message"`
}

// PeerRepository abstracts database persistence for Peer Tutor Matching.
type PeerRepository interface {
	GetStudentByUserID(userID uint) (*models.Student, error)
	GetStudentByID(studentID uint) (*models.Student, error)
	GetClassSubjects(classID uint) ([]models.Subject, error)
	GetStudentSubjectMetrics(studentID uint) ([]StudentSubjectMetric, error)
	GetStudentSubjectMetric(studentID, subjectID uint) (*StudentSubjectMetric, error)
	ListStudentProfiles(studentID uint) ([]models.TutorProfile, error)
	UpsertTutorProfile(profile *models.TutorProfile) (*models.TutorProfile, error)
	ListEligibleOptedInTutors(classID, subjectID uint, minResults int, strongPct float64) ([]EligibleTutorCandidate, error)
	CountActiveAcceptedByTutors(tutorIDs []uint) (map[uint]int, error)
	CountPendingByRequester(requesterID uint) (int, error)
	HasPendingRequest(requesterID, tutorID, subjectID uint) (bool, error)
	CreateRequest(req *models.TutorRequest) (*models.TutorRequest, error)
	GetRequestByID(id uint) (*models.TutorRequest, error)
	UpdateRequest(req *models.TutorRequest) error
	ListRequestsForStudent(studentID uint, roleFilter string) ([]models.TutorRequest, error)
	GetAggregateStats() (*PeerStatsResponse, error)
}

// GORMPeerRepository implements PeerRepository with GORM & PostgreSQL aggregation.
type GORMPeerRepository struct {
	db *gorm.DB
}

// NewGORMPeerRepository builds a GORMPeerRepository.
func NewGORMPeerRepository(db *gorm.DB) *GORMPeerRepository {
	return &GORMPeerRepository{db: db}
}

func (r *GORMPeerRepository) GetStudentByUserID(userID uint) (*models.Student, error) {
	if r.db == nil {
		return nil, ErrPeerStudentNotFound
	}
	var st models.Student
	err := r.db.Preload("User").Preload("Class").Preload("Section").
		Where("user_id = ?", userID).First(&st).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrPeerStudentNotFound
		}
		return nil, err
	}
	return &st, nil
}

func (r *GORMPeerRepository) GetStudentByID(studentID uint) (*models.Student, error) {
	if r.db == nil {
		return nil, ErrPeerStudentNotFound
	}
	var st models.Student
	err := r.db.Preload("User").Preload("Class").Preload("Section").First(&st, studentID).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrPeerStudentNotFound
		}
		return nil, err
	}
	return &st, nil
}

func (r *GORMPeerRepository) GetClassSubjects(classID uint) ([]models.Subject, error) {
	if r.db == nil {
		return []models.Subject{}, nil
	}
	var subs []models.Subject
	err := r.db.Where("class_id = ?", classID).Order("id ASC").Find(&subs).Error
	return subs, err
}

func (r *GORMPeerRepository) GetStudentSubjectMetrics(studentID uint) ([]StudentSubjectMetric, error) {
	if r.db == nil {
		return []StudentSubjectMetric{}, nil
	}
	var rows []StudentSubjectMetric
	err := r.db.Table("results").
		Select(`results.subject_id,
			COALESCE(subjects.name, '') AS subject_name,
			COALESCE(subjects.code, '') AS subject_code,
			COUNT(results.id) AS result_count,
			COALESCE(AVG((results.marks_obtained / NULLIF(CASE WHEN results.full_marks > 0 THEN results.full_marks ELSE 100 END, 0)) * 100.0), 0) AS avg_percent`).
		Joins("LEFT JOIN subjects ON subjects.id = results.subject_id AND subjects.deleted_at IS NULL").
		Where("results.student_id = ? AND results.deleted_at IS NULL", studentID).
		Group("results.subject_id, subjects.name, subjects.code").
		Scan(&rows).Error
	return rows, err
}

func (r *GORMPeerRepository) GetStudentSubjectMetric(studentID, subjectID uint) (*StudentSubjectMetric, error) {
	if r.db == nil {
		return nil, nil
	}
	var row StudentSubjectMetric
	err := r.db.Table("results").
		Select(`results.subject_id,
			COALESCE(subjects.name, '') AS subject_name,
			COALESCE(subjects.code, '') AS subject_code,
			COUNT(results.id) AS result_count,
			COALESCE(AVG((results.marks_obtained / NULLIF(CASE WHEN results.full_marks > 0 THEN results.full_marks ELSE 100 END, 0)) * 100.0), 0) AS avg_percent`).
		Joins("LEFT JOIN subjects ON subjects.id = results.subject_id AND subjects.deleted_at IS NULL").
		Where("results.student_id = ? AND results.subject_id = ? AND results.deleted_at IS NULL", studentID, subjectID).
		Group("results.subject_id, subjects.name, subjects.code").
		Scan(&row).Error
	if err != nil {
		return nil, err
	}
	if row.ResultCount == 0 {
		return nil, nil
	}
	return &row, nil
}

func (r *GORMPeerRepository) ListStudentProfiles(studentID uint) ([]models.TutorProfile, error) {
	if r.db == nil {
		return []models.TutorProfile{}, nil
	}
	var profiles []models.TutorProfile
	err := r.db.Where("student_id = ?", studentID).Find(&profiles).Error
	return profiles, err
}

func (r *GORMPeerRepository) UpsertTutorProfile(profile *models.TutorProfile) (*models.TutorProfile, error) {
	if r.db == nil {
		return nil, errors.New("database is nil")
	}
	err := r.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "student_id"}, {Name: "subject_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"opted_in", "note", "available_days", "updated_at"}),
	}).Create(profile).Error
	if err != nil {
		return nil, err
	}
	var out models.TutorProfile
	if err := r.db.Preload("Subject").Where("student_id = ? AND subject_id = ?", profile.StudentID, profile.SubjectID).First(&out).Error; err != nil {
		return nil, err
	}
	return &out, nil
}

func (r *GORMPeerRepository) ListEligibleOptedInTutors(classID, subjectID uint, minResults int, strongPct float64) ([]EligibleTutorCandidate, error) {
	if r.db == nil {
		return []EligibleTutorCandidate{}, nil
	}
	var rows []EligibleTutorCandidate
	err := r.db.Table("tutor_profiles").
		Select(`tutor_profiles.student_id AS tutor_student_id,
			users.name AS name,
			COALESCE(sections.name, '') AS section_name,
			students.class_id,
			tutor_profiles.subject_id,
			COALESCE(subjects.name, '') AS subject_name,
			tutor_profiles.note,
			tutor_profiles.available_days,
			AVG((results.marks_obtained / NULLIF(CASE WHEN results.full_marks > 0 THEN results.full_marks ELSE 100 END, 0)) * 100.0) AS avg_percent`).
		Joins("JOIN students ON students.id = tutor_profiles.student_id AND students.deleted_at IS NULL").
		Joins("JOIN users ON users.id = students.user_id AND users.deleted_at IS NULL AND users.is_active = true").
		Joins("LEFT JOIN sections ON sections.id = students.section_id AND sections.deleted_at IS NULL").
		Joins("LEFT JOIN subjects ON subjects.id = tutor_profiles.subject_id AND subjects.deleted_at IS NULL").
		Joins("JOIN results ON results.student_id = tutor_profiles.student_id AND results.subject_id = tutor_profiles.subject_id AND results.deleted_at IS NULL").
		Where("tutor_profiles.opted_in = true AND students.class_id = ? AND tutor_profiles.subject_id = ?", classID, subjectID).
		Group("tutor_profiles.student_id, users.name, sections.name, students.class_id, tutor_profiles.subject_id, subjects.name, tutor_profiles.note, tutor_profiles.available_days").
		Having("COUNT(results.id) >= ? AND AVG((results.marks_obtained / NULLIF(CASE WHEN results.full_marks > 0 THEN results.full_marks ELSE 100 END, 0)) * 100.0) >= ?", minResults, strongPct).
		Scan(&rows).Error
	return rows, err
}

func (r *GORMPeerRepository) CountActiveAcceptedByTutors(tutorIDs []uint) (map[uint]int, error) {
	counts := make(map[uint]int)
	if r.db == nil || len(tutorIDs) == 0 {
		return counts, nil
	}
	type countRow struct {
		TutorStudentID uint
		Cnt            int
	}
	var rows []countRow
	err := r.db.Table("tutor_requests").
		Select("tutor_student_id, COUNT(*) AS cnt").
		Where("tutor_student_id IN ? AND status = ?", tutorIDs, models.PeerStatusAccepted).
		Group("tutor_student_id").
		Scan(&rows).Error
	if err != nil {
		return counts, err
	}
	for _, r := range rows {
		counts[r.TutorStudentID] = r.Cnt
	}
	return counts, nil
}

func (r *GORMPeerRepository) CountPendingByRequester(requesterID uint) (int, error) {
	if r.db == nil {
		return 0, nil
	}
	var cnt int64
	err := r.db.Model(&models.TutorRequest{}).
		Where("requester_id = ? AND status = ?", requesterID, models.PeerStatusPending).
		Count(&cnt).Error
	return int(cnt), err
}

func (r *GORMPeerRepository) HasPendingRequest(requesterID, tutorID, subjectID uint) (bool, error) {
	if r.db == nil {
		return false, nil
	}
	var cnt int64
	err := r.db.Model(&models.TutorRequest{}).
		Where("requester_id = ? AND tutor_student_id = ? AND subject_id = ? AND status = ?",
			requesterID, tutorID, subjectID, models.PeerStatusPending).
		Count(&cnt).Error
	return cnt > 0, err
}

func (r *GORMPeerRepository) CreateRequest(req *models.TutorRequest) (*models.TutorRequest, error) {
	if r.db == nil {
		return nil, errors.New("database is nil")
	}
	if err := r.db.Create(req).Error; err != nil {
		return nil, err
	}
	return r.GetRequestByID(req.ID)
}

func (r *GORMPeerRepository) GetRequestByID(id uint) (*models.TutorRequest, error) {
	if r.db == nil {
		return nil, ErrPeerRequestNotFound
	}
	var req models.TutorRequest
	err := r.db.Preload("Requester.User").
		Preload("Requester.Section").
		Preload("TutorStudent.User").
		Preload("TutorStudent.Section").
		Preload("Subject").
		First(&req, id).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrPeerRequestNotFound
		}
		return nil, err
	}
	return &req, nil
}

func (r *GORMPeerRepository) UpdateRequest(req *models.TutorRequest) error {
	if r.db == nil {
		return errors.New("database is nil")
	}
	return r.db.Save(req).Error
}

func (r *GORMPeerRepository) ListRequestsForStudent(studentID uint, roleFilter string) ([]models.TutorRequest, error) {
	if r.db == nil {
		return []models.TutorRequest{}, nil
	}
	var list []models.TutorRequest
	q := r.db.Preload("Requester.User").
		Preload("Requester.Section").
		Preload("TutorStudent.User").
		Preload("TutorStudent.Section").
		Preload("Subject")

	switch roleFilter {
	case "incoming":
		q = q.Where("tutor_student_id = ?", studentID)
	case "outgoing":
		q = q.Where("requester_id = ?", studentID)
	default:
		q = q.Where("tutor_student_id = ? OR requester_id = ?", studentID, studentID)
	}

	err := q.Order("created_at DESC, id DESC").Find(&list).Error
	return list, err
}

func (r *GORMPeerRepository) GetAggregateStats() (*PeerStatsResponse, error) {
	out := &PeerStatsResponse{BySubject: []PeerSubjectStat{}}
	if r.db == nil {
		return out, nil
	}

	r.db.Model(&models.TutorProfile{}).Where("opted_in = true").Count(&out.TotalOptedInProfiles)
	r.db.Table("tutor_profiles").Select("COUNT(DISTINCT student_id)").Where("opted_in = true").Scan(&out.ActiveTutorStudents)

	type statusCount struct {
		Status string
		Cnt    int64
	}
	var scRows []statusCount
	if err := r.db.Model(&models.TutorRequest{}).
		Select("status, COUNT(*) AS cnt").
		Group("status").
		Scan(&scRows).Error; err != nil {
		return nil, err
	}
	for _, r := range scRows {
		switch r.Status {
		case models.PeerStatusPending:
			out.PendingRequests = r.Cnt
		case models.PeerStatusAccepted:
			out.AcceptedRequests = r.Cnt
		case models.PeerStatusCompleted:
			out.CompletedRequests = r.Cnt
		case models.PeerStatusDeclined:
			out.DeclinedRequests = r.Cnt
		case models.PeerStatusCancelled:
			out.CancelledRequests = r.Cnt
		}
	}

	type subStatRow struct {
		SubjectID        uint
		SubjectName      string
		ClassName        string
		OptedInTutors    int64
		PendingRequests  int64
		AcceptedSessions int64
		CompletedCount   int64
	}
	var subRows []subStatRow
	err := r.db.Table("subjects").
		Select(`subjects.id AS subject_id,
			subjects.name AS subject_name,
			COALESCE(classes.name, '') AS class_name,
			COUNT(DISTINCT CASE WHEN tp.opted_in = true THEN tp.id END) AS opted_in_tutors,
			COUNT(DISTINCT CASE WHEN tr.status = 'pending' THEN tr.id END) AS pending_requests,
			COUNT(DISTINCT CASE WHEN tr.status = 'accepted' THEN tr.id END) AS accepted_sessions,
			COUNT(DISTINCT CASE WHEN tr.status = 'completed' THEN tr.id END) AS completed_count`).
		Joins("LEFT JOIN classes ON classes.id = subjects.class_id AND classes.deleted_at IS NULL").
		Joins("LEFT JOIN tutor_profiles tp ON tp.subject_id = subjects.id AND tp.opted_in = true").
		Joins("LEFT JOIN tutor_requests tr ON tr.subject_id = subjects.id").
		Where("subjects.deleted_at IS NULL").
		Group("subjects.id, subjects.name, classes.name").
		Having("COUNT(DISTINCT CASE WHEN tp.opted_in = true THEN tp.id END) > 0 OR COUNT(tr.id) > 0").
		Order("opted_in_tutors DESC, pending_requests DESC, subjects.name ASC").
		Scan(&subRows).Error
	if err != nil {
		return nil, err
	}

	for _, r := range subRows {
		out.BySubject = append(out.BySubject, PeerSubjectStat{
			SubjectID:        r.SubjectID,
			SubjectName:      r.SubjectName,
			ClassName:        r.ClassName,
			OptedInTutors:    r.OptedInTutors,
			PendingRequests:  r.PendingRequests,
			AcceptedSessions: r.AcceptedSessions,
			CompletedCount:   r.CompletedCount,
		})
	}
	return out, nil
}

// PeerService enforces privacy-preserving peer tutoring logic.
type PeerService struct {
	repo PeerRepository
	cfg  PeerConfig
}

// NewPeerService builds a PeerService.
func NewPeerService(repo PeerRepository, cfg PeerConfig) *PeerService {
	return &PeerService{repo: repo, cfg: cfg}
}

// GetMe computes weak subjects and eligible tutor subjects ONLY from the student's own results.
func (s *PeerService) GetMe(userID uint) (*PeerMeResponse, error) {
	st, err := s.repo.GetStudentByUserID(userID)
	if err != nil {
		return nil, err
	}

	subjects, err := s.repo.GetClassSubjects(st.ClassID)
	if err != nil {
		return nil, err
	}
	metrics, err := s.repo.GetStudentSubjectMetrics(st.ID)
	if err != nil {
		return nil, err
	}
	profiles, err := s.repo.ListStudentProfiles(st.ID)
	if err != nil {
		return nil, err
	}
	pendingCount, err := s.repo.CountPendingByRequester(st.ID)
	if err != nil {
		return nil, err
	}

	metricBySub := make(map[uint]StudentSubjectMetric, len(metrics))
	for _, m := range metrics {
		metricBySub[m.SubjectID] = m
	}
	profBySub := make(map[uint]models.TutorProfile, len(profiles))
	for _, p := range profiles {
		profBySub[p.SubjectID] = p
	}

	weakSubjects := []PeerSubjectAdvice{}
	eligibleSubjects := []PeerSubjectAdvice{}
	allClassSubjects := []PeerSubjectAdvice{}

	for _, sub := range subjects {
		m := metricBySub[sub.ID]
		p := profBySub[sub.ID]
		isWeak := m.ResultCount > 0 && m.AvgPercent < s.cfg.WeakPercent
		isEligible := m.ResultCount >= s.cfg.MinResultsForEligibility && m.AvgPercent >= s.cfg.StrongPercent

		item := PeerSubjectAdvice{
			SubjectID:   sub.ID,
			SubjectName: sub.Name,
			SubjectCode: sub.Code,
			IsWeak:      isWeak,
			IsEligible:  isEligible,
			OptedIn:     p.OptedIn,
			Note:        p.Note,
			Available:   p.AvailableDays,
			ResultCount: m.ResultCount,
		}
		allClassSubjects = append(allClassSubjects, item)
		if isWeak {
			weakSubjects = append(weakSubjects, item)
		}
		if isEligible {
			eligibleSubjects = append(eligibleSubjects, item)
		}
	}

	stName := ""
	if st.User != nil {
		stName = st.User.Name
	}
	className := ""
	if st.Class != nil {
		className = st.Class.Name
	}
	secName := ""
	if st.Section != nil {
		secName = st.Section.Name
	}

	return &PeerMeResponse{
		StudentID:          st.ID,
		StudentName:        stName,
		ClassID:            st.ClassID,
		ClassName:          className,
		SectionName:        secName,
		PendingOutgoing:    pendingCount,
		MaxPendingRequests: s.cfg.MaxPendingRequests,
		WeakSubjects:       weakSubjects,
		EligibleSubjects:   eligibleSubjects,
		AllClassSubjects:   allClassSubjects,
	}, nil
}

// UpdateProfile toggles a student's opt-in tutor status for an eligible subject.
func (s *PeerService) UpdateProfile(userID uint, input UpdateTutorProfileInput) (*models.TutorProfile, error) {
	if input.SubjectID == 0 {
		return nil, ErrPeerSubjectNotFound
	}
	note := strings.TrimSpace(input.Note)
	if len(note) > 300 {
		return nil, ErrPeerMessageTooLong
	}
	avail := strings.TrimSpace(input.AvailableDays)
	if len(avail) > 120 {
		avail = avail[:120]
	}

	st, err := s.repo.GetStudentByUserID(userID)
	if err != nil {
		return nil, err
	}

	classSubjects, err := s.repo.GetClassSubjects(st.ClassID)
	if err != nil {
		return nil, err
	}
	foundSub := false
	for _, sub := range classSubjects {
		if sub.ID == input.SubjectID {
			foundSub = true
			break
		}
	}
	if !foundSub {
		return nil, ErrPeerSubjectNotFound
	}

	if input.OptedIn {
		metric, err := s.repo.GetStudentSubjectMetric(st.ID, input.SubjectID)
		if err != nil {
			return nil, err
		}
		if metric == nil || metric.ResultCount < s.cfg.MinResultsForEligibility || metric.AvgPercent < s.cfg.StrongPercent {
			return nil, ErrPeerIneligibleTutor
		}
	}

	prof := &models.TutorProfile{
		StudentID:     st.ID,
		SubjectID:     input.SubjectID,
		OptedIn:       input.OptedIn,
		Note:          note,
		AvailableDays: avail,
	}
	return s.repo.UpsertTutorProfile(prof)
}

// GetSuggestions returns same-class, opt-in, eligible tutors with fewer than MaxActiveSessionsPerTutor active accepted requests.
// Response intentionally omits all marks and percentage fields.
func (s *PeerService) GetSuggestions(userID uint, subjectID uint) ([]SuggestedTutorItem, error) {
	if subjectID == 0 {
		return nil, ErrPeerSubjectNotFound
	}

	st, err := s.repo.GetStudentByUserID(userID)
	if err != nil {
		return nil, err
	}

	classSubjects, err := s.repo.GetClassSubjects(st.ClassID)
	if err != nil {
		return nil, err
	}
	validSub := false
	for _, sub := range classSubjects {
		if sub.ID == subjectID {
			validSub = true
			break
		}
	}
	if !validSub {
		return nil, ErrPeerSubjectNotFound
	}

	candidates, err := s.repo.ListEligibleOptedInTutors(
		st.ClassID, subjectID, s.cfg.MinResultsForEligibility, s.cfg.StrongPercent,
	)
	if err != nil {
		return nil, err
	}

	tutorIDs := make([]uint, 0, len(candidates))
	for _, c := range candidates {
		if c.TutorStudentID != st.ID {
			tutorIDs = append(tutorIDs, c.TutorStudentID)
		}
	}

	activeCounts, err := s.repo.CountActiveAcceptedByTutors(tutorIDs)
	if err != nil {
		return nil, err
	}

	type scoredSuggestion struct {
		item       SuggestedTutorItem
		avgPercent float64
	}
	var filtered []scoredSuggestion
	for _, c := range candidates {
		if c.TutorStudentID == st.ID {
			continue
		}
		activeCnt := activeCounts[c.TutorStudentID]
		if activeCnt >= s.cfg.MaxActiveSessionsPerTutor {
			continue // Hide overloaded tutors (>= 3 active accepted requests)
		}

		tier := "Verified Peer Tutor"
		if c.AvgPercent >= 90 {
			tier = "Honor Mentor"
		}
		filtered = append(filtered, scoredSuggestion{
			avgPercent: c.AvgPercent,
			item: SuggestedTutorItem{
				TutorStudentID: c.TutorStudentID,
				Name:           c.Name,
				SectionName:    c.SectionName,
				SubjectID:      c.SubjectID,
				SubjectName:    c.SubjectName,
				StrengthTier:   tier,
				Note:           c.Note,
				AvailableDays:  c.AvailableDays,
				ActiveSessions: activeCnt,
			},
		})
	}

	sort.SliceStable(filtered, func(i, j int) bool {
		if filtered[i].avgPercent != filtered[j].avgPercent {
			return filtered[i].avgPercent > filtered[j].avgPercent
		}
		if filtered[i].item.ActiveSessions != filtered[j].item.ActiveSessions {
			return filtered[i].item.ActiveSessions < filtered[j].item.ActiveSessions
		}
		return filtered[i].item.Name < filtered[j].item.Name
	})

	out := make([]SuggestedTutorItem, 0, len(filtered))
	for _, sc := range filtered {
		out = append(out, sc.item)
	}
	return out, nil
}

// CreateRequest validates all rules (not self, same class, opted in + eligible + not overloaded, no duplicates, pending limit).
func (s *PeerService) CreateRequest(userID uint, input CreatePeerRequestInput) (*PeerRequestDTO, error) {
	msg := strings.TrimSpace(input.Message)
	if len(msg) > 300 {
		return nil, ErrPeerMessageTooLong
	}
	if input.SubjectID == 0 {
		return nil, ErrPeerSubjectNotFound
	}

	requester, err := s.repo.GetStudentByUserID(userID)
	if err != nil {
		return nil, err
	}
	if input.TutorStudentID == 0 || input.TutorStudentID == requester.ID {
		return nil, ErrPeerSelfRequest
	}

	tutor, err := s.repo.GetStudentByID(input.TutorStudentID)
	if err != nil {
		return nil, ErrPeerTutorUnavailable
	}
	if s.cfg.SameClassOnly && tutor.ClassID != requester.ClassID {
		return nil, ErrPeerDifferentClass
	}
	if tutor.User != nil && !tutor.User.IsActive {
		return nil, ErrPeerTutorUnavailable
	}

	pendingCount, err := s.repo.CountPendingByRequester(requester.ID)
	if err != nil {
		return nil, err
	}
	if pendingCount >= s.cfg.MaxPendingRequests {
		return nil, fmt.Errorf("%w (max %d pending requests)", ErrPeerPendingLimit, s.cfg.MaxPendingRequests)
	}

	dup, err := s.repo.HasPendingRequest(requester.ID, tutor.ID, input.SubjectID)
	if err != nil {
		return nil, err
	}
	if dup {
		return nil, ErrPeerDuplicatePending
	}

	// Ensure tutor is currently opted-in, eligible, and under max active sessions
	eligibleList, err := s.repo.ListEligibleOptedInTutors(
		requester.ClassID, input.SubjectID, s.cfg.MinResultsForEligibility, s.cfg.StrongPercent,
	)
	if err != nil {
		return nil, err
	}
	isTutorEligible := false
	for _, c := range eligibleList {
		if c.TutorStudentID == tutor.ID {
			isTutorEligible = true
			break
		}
	}
	if !isTutorEligible {
		return nil, ErrPeerTutorUnavailable
	}

	activeCounts, err := s.repo.CountActiveAcceptedByTutors([]uint{tutor.ID})
	if err != nil {
		return nil, err
	}
	if activeCounts[tutor.ID] >= s.cfg.MaxActiveSessionsPerTutor {
		return nil, ErrPeerTutorUnavailable
	}

	created, err := s.repo.CreateRequest(&models.TutorRequest{
		RequesterID:    requester.ID,
		TutorStudentID: tutor.ID,
		SubjectID:      input.SubjectID,
		Message:        msg,
		Status:         models.PeerStatusPending,
	})
	if err != nil {
		return nil, err
	}
	dto := s.toRequestDTO(created, requester.ID)
	return &dto, nil
}

// ListRequests lists incoming or outgoing tutoring requests with privacy-preserving requester name masking.
func (s *PeerService) ListRequests(userID uint, roleFilter string) ([]PeerRequestDTO, error) {
	st, err := s.repo.GetStudentByUserID(userID)
	if err != nil {
		return nil, err
	}

	rf := strings.ToLower(strings.TrimSpace(roleFilter))
	if rf != "incoming" && rf != "outgoing" {
		rf = "all"
	}

	rows, err := s.repo.ListRequestsForStudent(st.ID, rf)
	if err != nil {
		return nil, err
	}

	out := make([]PeerRequestDTO, 0, len(rows))
	for i := range rows {
		out = append(out, s.toRequestDTO(&rows[i], st.ID))
	}
	return out, nil
}

func (s *PeerService) toRequestDTO(req *models.TutorRequest, viewerStudentID uint) PeerRequestDTO {
	subName := ""
	subCode := ""
	if req.Subject != nil {
		subName = req.Subject.Name
		subCode = req.Subject.Code
	}

	role := "outgoing"
	if req.TutorStudentID == viewerStudentID {
		role = "incoming"
	}

	dto := PeerRequestDTO{
		ID:          req.ID,
		Role:        role,
		SubjectID:   req.SubjectID,
		SubjectName: subName,
		SubjectCode: subCode,
		Status:      req.Status,
		Message:     req.Message,
		CreatedAt:   req.CreatedAt,
		RespondedAt: req.RespondedAt,
		CompletedAt: req.CompletedAt,
	}

	if role == "outgoing" {
		dto.IdentityVisible = true
		dto.CounterpartID = req.TutorStudentID
		if req.TutorStudent != nil {
			if req.TutorStudent.User != nil {
				dto.CounterpartName = req.TutorStudent.User.Name
			}
			if req.TutorStudent.Section != nil {
				dto.CounterpartSec = req.TutorStudent.Section.Name
			}
		}
		return dto
	}

	// Incoming request viewed by tutor:
	// PRIVACY: Requester identity stays hidden until tutor explicitly accepts!
	if req.Status == models.PeerStatusAccepted || req.Status == models.PeerStatusCompleted {
		dto.IdentityVisible = true
		dto.CounterpartID = req.RequesterID
		if req.Requester != nil {
			if req.Requester.User != nil {
				dto.CounterpartName = req.Requester.User.Name
			}
			if req.Requester.Section != nil {
				dto.CounterpartSec = req.Requester.Section.Name
			}
		}
	} else {
		dto.IdentityVisible = false
		dto.CounterpartName = "Classmate (Name visible after acceptance)"
	}

	return dto
}

// TransitionRequest applies accept, decline, cancel, or complete with strict actor and state checks.
func (s *PeerService) TransitionRequest(userID uint, requestID uint, action string) (*PeerRequestDTO, error) {
	st, err := s.repo.GetStudentByUserID(userID)
	if err != nil {
		return nil, err
	}
	req, err := s.repo.GetRequestByID(requestID)
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	switch action {
	case "accept":
		if req.TutorStudentID != st.ID {
			return nil, ErrPeerForbiddenActor
		}
		if req.Status != models.PeerStatusPending {
			return nil, ErrPeerInvalidState
		}
		activeCounts, err := s.repo.CountActiveAcceptedByTutors([]uint{st.ID})
		if err != nil {
			return nil, err
		}
		if activeCounts[st.ID] >= s.cfg.MaxActiveSessionsPerTutor {
			return nil, ErrPeerTutorUnavailable
		}
		req.Status = models.PeerStatusAccepted
		req.RespondedAt = &now

	case "decline":
		if req.TutorStudentID != st.ID {
			return nil, ErrPeerForbiddenActor
		}
		if req.Status != models.PeerStatusPending {
			return nil, ErrPeerInvalidState
		}
		req.Status = models.PeerStatusDeclined
		req.RespondedAt = &now

	case "cancel":
		if req.RequesterID != st.ID {
			return nil, ErrPeerForbiddenActor
		}
		if req.Status != models.PeerStatusPending {
			return nil, ErrPeerInvalidState
		}
		req.Status = models.PeerStatusCancelled
		req.RespondedAt = &now

	case "complete":
		if req.RequesterID != st.ID && req.TutorStudentID != st.ID {
			return nil, ErrPeerForbiddenActor
		}
		if req.Status != models.PeerStatusAccepted {
			return nil, ErrPeerInvalidState
		}
		req.Status = models.PeerStatusCompleted
		req.CompletedAt = &now

	default:
		return nil, ErrPeerInvalidState
	}

	if err := s.repo.UpdateRequest(req); err != nil {
		return nil, err
	}
	dto := s.toRequestDTO(req, st.ID)
	return &dto, nil
}

// GetStats returns anonymized aggregate statistics for teachers and admins (no weak student lists).
func (s *PeerService) GetStats() (*PeerStatsResponse, error) {
	return s.repo.GetAggregateStats()
}
