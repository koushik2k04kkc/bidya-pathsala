package services

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/user/vidya-pathsala/internal/models"
	"gorm.io/gorm"
)

// StudentSubjectAggRow holds SQL-aggregated marks for one student in one subject within a query scope.
type StudentSubjectAggRow struct {
	StudentID   uint
	SectionID   uint
	SectionName string
	SubjectID   uint
	SubjectName string
	SubjectCode string
	TotalMarks  float64
	TotalFull   float64
}

// SubjectSQLAggRow holds SQL-aggregated subject statistics computed directly in PostgreSQL.
type SubjectSQLAggRow struct {
	SubjectID         uint
	SubjectName       string
	SubjectCode       string
	Appeared          int
	FailedCount       int
	AvgPercentage     float64
	HighestPercentage float64
	LowestPercentage  float64
}

// AnalyticsOverview holds class/session/exam overview statistics.
type AnalyticsOverview struct {
	ClassID       uint    `json:"class_id"`
	ClassName     string  `json:"class_name"`
	SectionID     uint    `json:"section_id,omitempty"`
	SectionName   string  `json:"section_name,omitempty"`
	Session       string  `json:"session"`
	ExamType      string  `json:"exam_type"`
	HasData       bool    `json:"has_data"`
	NoData        bool    `json:"no_data"`
	Appeared      int     `json:"appeared"`
	Passed        int     `json:"passed"`
	Failed        int     `json:"failed"`
	PassRate      float64 `json:"pass_rate"`
	AvgGPA        float64 `json:"avg_gpa"`
	AvgPercentage float64 `json:"avg_percentage"`
	HighestTotal  float64 `json:"highest_total"`
	LowestTotal   float64 `json:"lowest_total"`
	Cached        bool    `json:"cached"`
}

// SubjectAnalyticsItem captures performance and difficulty ranking for one subject.
type SubjectAnalyticsItem struct {
	DifficultyRank    int     `json:"difficulty_rank"`
	SubjectID         uint    `json:"subject_id"`
	SubjectName       string  `json:"subject_name"`
	SubjectCode       string  `json:"subject_code"`
	Appeared          int     `json:"appeared"`
	Passed            int     `json:"passed"`
	FailedCount       int     `json:"fail_count"`
	PassRate          float64 `json:"pass_rate"`
	AvgPercentage     float64 `json:"avg_percentage"`
	HighestPercentage float64 `json:"highest_percentage"`
	LowestPercentage  float64 `json:"lowest_percentage"`
}

// SubjectAnalyticsResponse wraps ranked subject statistics (hardest to easiest).
type SubjectAnalyticsResponse struct {
	ClassID   uint                   `json:"class_id"`
	ClassName string                 `json:"class_name"`
	Session   string                 `json:"session"`
	ExamType  string                 `json:"exam_type"`
	HasData   bool                   `json:"has_data"`
	NoData    bool                   `json:"no_data"`
	Subjects  []SubjectAnalyticsItem `json:"subjects"`
	Cached    bool                   `json:"cached"`
}

// DistributionBucket represents one GPA or Letter Grade bucket.
type DistributionBucket struct {
	Label      string  `json:"label"`
	Count      int     `json:"count"`
	Percentage float64 `json:"percentage"`
}

// AnalyticsDistributionResponse provides GPA buckets and A+..F letter grade distributions.
type AnalyticsDistributionResponse struct {
	ClassID           uint                 `json:"class_id"`
	ClassName         string               `json:"class_name"`
	Session           string               `json:"session"`
	ExamType          string               `json:"exam_type"`
	HasData           bool                 `json:"has_data"`
	NoData            bool                 `json:"no_data"`
	Appeared          int                  `json:"appeared"`
	GPABuckets        []DistributionBucket `json:"gpa_buckets"`
	GradeDistribution []DistributionBucket `json:"grade_distribution"`
	Cached            bool                 `json:"cached"`
}

// SectionComparisonItem captures performance summary for a single class section.
type SectionComparisonItem struct {
	SectionID     uint    `json:"section_id"`
	SectionName   string  `json:"section_name"`
	HasData       bool    `json:"has_data"`
	Appeared      int     `json:"appeared"`
	Passed        int     `json:"passed"`
	Failed        int     `json:"failed"`
	PassRate      float64 `json:"pass_rate"`
	AvgGPA        float64 `json:"avg_gpa"`
	AvgPercentage float64 `json:"avg_percentage"`
	HighestTotal  float64 `json:"highest_total"`
	LowestTotal   float64 `json:"lowest_total"`
}

// AnalyticsSectionsResponse compares performance across all sections in a class.
type AnalyticsSectionsResponse struct {
	ClassID   uint                    `json:"class_id"`
	ClassName string                  `json:"class_name"`
	Session   string                  `json:"session"`
	ExamType  string                  `json:"exam_type"`
	HasData   bool                    `json:"has_data"`
	NoData    bool                    `json:"no_data"`
	Sections  []SectionComparisonItem `json:"sections"`
	Cached    bool                    `json:"cached"`
}

// ExamTrendPoint captures aggregated performance for one stage (class_test -> term -> final).
type ExamTrendPoint struct {
	ExamType      string  `json:"exam_type"`
	Label         string  `json:"label"`
	HasData       bool    `json:"has_data"`
	Appeared      int     `json:"appeared"`
	Passed        int     `json:"passed"`
	Failed        int     `json:"failed"`
	PassRate      float64 `json:"pass_rate"`
	AvgGPA        float64 `json:"avg_gpa"`
	AvgPercentage float64 `json:"avg_percentage"`
}

// SessionSummaryPoint holds headline figures for session comparison.
type SessionSummaryPoint struct {
	Session       string  `json:"session"`
	HasData       bool    `json:"has_data"`
	Appeared      int     `json:"appeared"`
	PassRate      float64 `json:"pass_rate"`
	AvgGPA        float64 `json:"avg_gpa"`
	AvgPercentage float64 `json:"avg_percentage"`
}

// SessionComparison summarizes current vs previous session deltas when prior data exists.
type SessionComparison struct {
	HasPrevious        bool                 `json:"has_previous"`
	CurrentSession     SessionSummaryPoint  `json:"current_session"`
	PreviousSession    *SessionSummaryPoint `json:"previous_session,omitempty"`
	PassRateDelta      float64              `json:"pass_rate_delta"`
	AvgGPADelta        float64              `json:"avg_gpa_delta"`
	AvgPercentageDelta float64              `json:"avg_percentage_delta"`
}

// AnalyticsTrendResponse provides progression across exam types and previous session comparison.
type AnalyticsTrendResponse struct {
	ClassID           uint              `json:"class_id"`
	ClassName         string            `json:"class_name"`
	Session           string            `json:"session"`
	HasData           bool              `json:"has_data"`
	NoData            bool              `json:"no_data"`
	ExamTrend         []ExamTrendPoint  `json:"exam_trend"`
	SessionComparison SessionComparison `json:"session_comparison"`
	Cached            bool              `json:"cached"`
}

// AnalyticsRepository defines SQL-aggregated data access for Result Analytics.
type AnalyticsRepository interface {
	GetClass(classID uint) (*models.Class, error)
	GetStudentSubjectAggregates(classID uint, session, examType string, sectionID uint) ([]StudentSubjectAggRow, error)
	GetSubjectSQLStats(classID uint, session, examType string, sectionID uint) ([]SubjectSQLAggRow, error)
	FindPreviousSession(classID uint, currentSession string) (string, error)
}

// GORMAnalyticsRepository executes GROUP BY SQL aggregations against PostgreSQL.
type GORMAnalyticsRepository struct {
	db *gorm.DB
}

// NewGORMAnalyticsRepository creates a GORM-backed AnalyticsRepository.
func NewGORMAnalyticsRepository(db *gorm.DB) *GORMAnalyticsRepository {
	return &GORMAnalyticsRepository{db: db}
}

func (r *GORMAnalyticsRepository) GetClass(classID uint) (*models.Class, error) {
	if r.db == nil {
		return nil, ErrMeritClassNotFound
	}
	var cls models.Class
	if err := r.db.Preload("Sections", func(db *gorm.DB) *gorm.DB {
		return db.Order("sections.name ASC")
	}).First(&cls, classID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrMeritClassNotFound
		}
		return nil, err
	}
	return &cls, nil
}

func (r *GORMAnalyticsRepository) GetStudentSubjectAggregates(classID uint, session, examType string, sectionID uint) ([]StudentSubjectAggRow, error) {
	if r.db == nil {
		return []StudentSubjectAggRow{}, nil
	}

	var rows []StudentSubjectAggRow
	return r.queryStudentSubjectAggs(classID, session, examType, sectionID, &rows)
}

func (r *GORMAnalyticsRepository) queryStudentSubjectAggs(classID uint, session, examType string, sectionID uint, out *[]StudentSubjectAggRow) ([]StudentSubjectAggRow, error) {
	q := r.db.Table("results").
		Select(`results.student_id,
			students.section_id,
			COALESCE(sections.name, '') AS section_name,
			results.subject_id,
			COALESCE(subjects.name, '') AS subject_name,
			COALESCE(subjects.code, '') AS subject_code,
			SUM(results.marks_obtained) AS total_marks,
			SUM(CASE WHEN results.full_marks > 0 THEN results.full_marks ELSE 100 END) AS total_full`).
		Joins("JOIN exams ON exams.id = results.exam_id AND exams.deleted_at IS NULL").
		Joins("JOIN students ON students.id = results.student_id AND students.deleted_at IS NULL").
		Joins("LEFT JOIN sections ON sections.id = students.section_id AND sections.deleted_at IS NULL").
		Joins("LEFT JOIN subjects ON subjects.id = results.subject_id AND subjects.deleted_at IS NULL").
		Where("exams.class_id = ? AND exams.session = ? AND results.deleted_at IS NULL", classID, session)

	if examType != "" && examType != MeritExamTypeAll {
		q = q.Where("exams.type = ?", examType)
	}
	if sectionID > 0 {
		q = q.Where("students.section_id = ?", sectionID)
	}

	err := q.Group("results.student_id, students.section_id, sections.name, results.subject_id, subjects.name, subjects.code").
		Order("results.student_id ASC, results.subject_id ASC").
		Scan(out).Error
	return *out, err
}

// GetSubjectSQLStats runs a nested SQL GROUP BY aggregation inside PostgreSQL so subject
// pass rates, averages, highest, and lowest percentages are computed without loading all rows.
func (r *GORMAnalyticsRepository) GetSubjectSQLStats(classID uint, session, examType string, sectionID uint) ([]SubjectSQLAggRow, error) {
	if r.db == nil {
		return []SubjectSQLAggRow{}, nil
	}

	subQ := r.db.Table("results").
		Select(`results.student_id,
			results.subject_id,
			COALESCE(subjects.name, '') AS subject_name,
			COALESCE(subjects.code, '') AS subject_code,
			(SUM(results.marks_obtained) / NULLIF(SUM(CASE WHEN results.full_marks > 0 THEN results.full_marks ELSE 100 END), 0)) * 100.0 AS pct`).
		Joins("JOIN exams ON exams.id = results.exam_id AND exams.deleted_at IS NULL").
		Joins("JOIN students ON students.id = results.student_id AND students.deleted_at IS NULL").
		Joins("LEFT JOIN subjects ON subjects.id = results.subject_id AND subjects.deleted_at IS NULL").
		Where("exams.class_id = ? AND exams.session = ? AND results.deleted_at IS NULL", classID, session)

	if examType != "" && examType != MeritExamTypeAll {
		subQ = subQ.Where("exams.type = ?", examType)
	}
	if sectionID > 0 {
		subQ = subQ.Where("students.section_id = ?", sectionID)
	}
	subQ = subQ.Group("results.student_id, results.subject_id, subjects.name, subjects.code")

	var rows []SubjectSQLAggRow
	err := r.db.Table("(?) AS agg", subQ).
		Select(`agg.subject_id,
			agg.subject_name,
			agg.subject_code,
			COUNT(*) AS appeared,
			SUM(CASE WHEN agg.pct < 33.0 THEN 1 ELSE 0 END) AS failed_count,
			COALESCE(AVG(agg.pct), 0) AS avg_percentage,
			COALESCE(MAX(agg.pct), 0) AS highest_percentage,
			COALESCE(MIN(agg.pct), 0) AS lowest_percentage`).
		Group("agg.subject_id, agg.subject_name, agg.subject_code").
		Scan(&rows).Error
	return rows, err
}

func (r *GORMAnalyticsRepository) FindPreviousSession(classID uint, currentSession string) (string, error) {
	if r.db == nil {
		return "", nil
	}
	var session string
	err := r.db.Table("exams").
		Select("exams.session").
		Joins("JOIN results ON results.exam_id = exams.id AND results.deleted_at IS NULL").
		Where("exams.class_id = ? AND exams.session < ? AND exams.deleted_at IS NULL", classID, currentSession).
		Group("exams.session").
		Order("exams.session DESC").
		Limit(1).
		Scan(&session).Error
	return strings.TrimSpace(session), err
}

// AnalyticsCache provides a thread-safe 60-second in-memory TTL cache protected by sync.RWMutex
// to reduce repeated PostgreSQL aggregation queries when users toggle analytics views or re-apply filters.
type AnalyticsCache struct {
	mu      sync.RWMutex
	ttl     time.Duration
	entries map[string]analyticsCacheEntry
	nowFn   func() time.Time
}

type analyticsCacheEntry struct {
	expiresAt time.Time
	value     interface{}
}

// NewAnalyticsCache creates an in-memory TTL cache protected by a RWMutex.
func NewAnalyticsCache(ttl time.Duration) *AnalyticsCache {
	if ttl <= 0 {
		ttl = DefaultAnalyticsCacheTTLSeconds * time.Second
	}
	return &AnalyticsCache{
		ttl:     ttl,
		entries: make(map[string]analyticsCacheEntry),
		nowFn:   time.Now,
	}
}

func (c *AnalyticsCache) Get(key string) (interface{}, bool) {
	if c == nil {
		return nil, false
	}
	c.mu.RLock()
	entry, ok := c.entries[key]
	now := c.nowFn()
	c.mu.RUnlock()

	if !ok || now.After(entry.expiresAt) {
		return nil, false
	}
	return entry.value, true
}

func (c *AnalyticsCache) Set(key string, val interface{}) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.nowFn()
	// Opportunistically evict expired keys to bound memory growth
	for k, e := range c.entries {
		if now.After(e.expiresAt) {
			delete(c.entries, k)
		}
	}
	c.entries[key] = analyticsCacheEntry{
		expiresAt: now.Add(c.ttl),
		value:     val,
	}
}

// Clear empties all cached analytics entries.
func (c *AnalyticsCache) Clear() {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries = make(map[string]analyticsCacheEntry)
}

// AnalyticsService computes exam analytics using SQL aggregations, shared grading helpers
// from services/merit.go, and a 60-second mutex-protected in-memory cache.
type AnalyticsService struct {
	repo     AnalyticsRepository
	meritSvc *MeritService
	cfg      AnalyticsConfig
	cache    *AnalyticsCache
}

// NewAnalyticsService constructs an AnalyticsService.
func NewAnalyticsService(repo AnalyticsRepository, meritSvc *MeritService, cfg AnalyticsConfig) *AnalyticsService {
	return &AnalyticsService{
		repo:     repo,
		meritSvc: meritSvc,
		cfg:      cfg,
		cache:    NewAnalyticsCache(cfg.CacheTTL),
	}
}

// GetLookups delegates class/session/exam_type lookup filtering to MeritService.
func (s *AnalyticsService) GetLookups(role string, userID uint) (*MeritLookupsResponse, error) {
	return s.meritSvc.GetLookups(role, userID)
}

// CheckTeacherClassAccess delegates class assignment verification to MeritService.
func (s *AnalyticsService) CheckTeacherClassAccess(userID, classID uint) error {
	return s.meritSvc.CheckTeacherClassAccess(userID, classID)
}

// ClearCache clears the internal 60s analytics TTL cache.
func (s *AnalyticsService) ClearCache() {
	s.cache.Clear()
}

type evaluatedStudentSummary struct {
	StudentID   uint
	SectionID   uint
	SectionName string
	TotalMarks  float64
	FullMarks   float64
	Percentage  float64
	GPA         float64
	Grade       string
	Passed      bool
}

func (s *AnalyticsService) evaluateStudentsFromAggs(rows []StudentSubjectAggRow) []evaluatedStudentSummary {
	type stHolder struct {
		sectionID   uint
		sectionName string
		totalMarks  float64
		totalFull   float64
		sumGP       float64
		subCount    int
		hasFail     bool
	}
	byStudent := make(map[uint]*stHolder)
	var order []uint

	for _, row := range rows {
		h, exists := byStudent[row.StudentID]
		if !exists {
			h = &stHolder{
				sectionID:   row.SectionID,
				sectionName: row.SectionName,
			}
			byStudent[row.StudentID] = h
			order = append(order, row.StudentID)
		}

		fm := row.TotalFull
		if fm <= 0 {
			fm = 100.0
		}
		_, _, gp, isFail := EvaluateSubjectScore(row.TotalMarks, fm)
		if isFail {
			h.hasFail = true
		}
		h.totalMarks += row.TotalMarks
		h.totalFull += fm
		h.sumGP += gp
		h.subCount++
	}

	out := make([]evaluatedStudentSummary, 0, len(order))
	for _, stID := range order {
		h := byStudent[stID]
		pct := 0.0
		if h.totalFull > 0 {
			pct = RoundTo2((h.totalMarks / h.totalFull) * 100.0)
		}
		gpa := 0.0
		if h.subCount > 0 {
			gpa = RoundTo2(h.sumGP / float64(h.subCount))
		}
		passed := !h.hasFail
		if !passed && s.cfg.FailMakesGPAZero {
			gpa = 0.0
		}
		grade := GradeFromGPA(gpa, passed)

		out = append(out, evaluatedStudentSummary{
			StudentID:   stID,
			SectionID:   h.sectionID,
			SectionName: h.sectionName,
			TotalMarks:  RoundTo2(h.totalMarks),
			FullMarks:   RoundTo2(h.totalFull),
			Percentage:  pct,
			GPA:         gpa,
			Grade:       grade,
			Passed:      passed,
		})
	}
	return out
}

func (s *AnalyticsService) resolveScope(classID uint, session, examType string) (string, string, *models.Class, error) {
	if classID == 0 {
		return "", "", nil, ErrMeritClassRequired
	}
	session = strings.TrimSpace(session)
	if session == "" {
		return "", "", nil, ErrMeritSessionRequired
	}
	normType, err := NormalizeMeritExamType(examType)
	if err != nil {
		return "", "", nil, err
	}
	cls, err := s.repo.GetClass(classID)
	if err != nil {
		return "", "", nil, err
	}
	return session, normType, cls, nil
}

// GetOverview computes overview metrics (appeared, passed, failed, pass rate, avg GPA, avg %, highest/lowest total).
func (s *AnalyticsService) GetOverview(classID uint, session, examType string, sectionID uint) (*AnalyticsOverview, error) {
	session, normType, cls, err := s.resolveScope(classID, session, examType)
	if err != nil {
		return nil, err
	}

	cacheKey := fmt.Sprintf("overview:%d:%s:%s:%d", classID, session, normType, sectionID)
	if cached, ok := s.cache.Get(cacheKey); ok {
		cp := cached.(AnalyticsOverview)
		cp.Cached = true
		return &cp, nil
	}

	rows, err := s.repo.GetStudentSubjectAggregates(classID, session, normType, sectionID)
	if err != nil {
		return nil, err
	}
	students := s.evaluateStudentsFromAggs(rows)

	sectionName := ""
	if sectionID > 0 {
		for _, sec := range cls.Sections {
			if sec.ID == sectionID {
				sectionName = sec.Name
				break
			}
		}
	}

	out := computeOverviewMetrics(classID, cls.Name, sectionID, sectionName, session, normType, students)
	s.cache.Set(cacheKey, out)
	return &out, nil
}

func computeOverviewMetrics(classID uint, className string, sectionID uint, sectionName, session, examType string, students []evaluatedStudentSummary) AnalyticsOverview {
	out := AnalyticsOverview{
		ClassID:     classID,
		ClassName:   className,
		SectionID:   sectionID,
		SectionName: sectionName,
		Session:     session,
		ExamType:    examType,
		HasData:     len(students) > 0,
		NoData:      len(students) == 0,
	}
	if len(students) == 0 {
		return out
	}

	var sumGPA, sumPct float64
	var highTotal, lowTotal float64
	passed := 0

	for i, st := range students {
		if st.Passed {
			passed++
		}
		sumGPA += st.GPA
		sumPct += st.Percentage
		if i == 0 || st.TotalMarks > highTotal {
			highTotal = st.TotalMarks
		}
		if i == 0 || st.TotalMarks < lowTotal {
			lowTotal = st.TotalMarks
		}
	}

	appeared := len(students)
	out.Appeared = appeared
	out.Passed = passed
	out.Failed = appeared - passed
	out.PassRate = RoundTo2((float64(passed) / float64(appeared)) * 100.0)
	out.AvgGPA = RoundTo2(sumGPA / float64(appeared))
	out.AvgPercentage = RoundTo2(sumPct / float64(appeared))
	out.HighestTotal = RoundTo2(highTotal)
	out.LowestTotal = RoundTo2(lowTotal)
	return out
}

// GetSubjects returns subject analytics ranked from hardest to easiest using SQL-aggregated metrics.
func (s *AnalyticsService) GetSubjects(classID uint, session, examType string, sectionID uint) (*SubjectAnalyticsResponse, error) {
	session, normType, cls, err := s.resolveScope(classID, session, examType)
	if err != nil {
		return nil, err
	}

	cacheKey := fmt.Sprintf("subjects:%d:%s:%s:%d", classID, session, normType, sectionID)
	if cached, ok := s.cache.Get(cacheKey); ok {
		cp := cached.(SubjectAnalyticsResponse)
		cp.Cached = true
		return &cp, nil
	}

	sqlRows, err := s.repo.GetSubjectSQLStats(classID, session, normType, sectionID)
	if err != nil {
		return nil, err
	}

	items := make([]SubjectAnalyticsItem, 0, len(sqlRows))
	for _, r := range sqlRows {
		if r.Appeared <= 0 {
			continue
		}
		passed := r.Appeared - r.FailedCount
		if passed < 0 {
			passed = 0
		}
		passRate := RoundTo2((float64(passed) / float64(r.Appeared)) * 100.0)
		items = append(items, SubjectAnalyticsItem{
			SubjectID:         r.SubjectID,
			SubjectName:       r.SubjectName,
			SubjectCode:       r.SubjectCode,
			Appeared:          r.Appeared,
			Passed:            passed,
			FailedCount:       r.FailedCount,
			PassRate:          passRate,
			AvgPercentage:     RoundTo2(r.AvgPercentage),
			HighestPercentage: RoundTo2(r.HighestPercentage),
			LowestPercentage:  RoundTo2(r.LowestPercentage),
		})
	}

	// Sort hardest to easiest: lowest pass rate first, then lowest average percentage.
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].PassRate != items[j].PassRate {
			return items[i].PassRate < items[j].PassRate
		}
		if items[i].AvgPercentage != items[j].AvgPercentage {
			return items[i].AvgPercentage < items[j].AvgPercentage
		}
		return items[i].SubjectName < items[j].SubjectName
	})
	for i := range items {
		items[i].DifficultyRank = i + 1
	}

	res := SubjectAnalyticsResponse{
		ClassID:   classID,
		ClassName: cls.Name,
		Session:   session,
		ExamType:  normType,
		HasData:   len(items) > 0,
		NoData:    len(items) == 0,
		Subjects:  items,
	}
	s.cache.Set(cacheKey, res)
	return &res, nil
}

// GetDistribution computes GPA buckets and A+..F letter grade distribution.
func (s *AnalyticsService) GetDistribution(classID uint, session, examType string, sectionID uint) (*AnalyticsDistributionResponse, error) {
	session, normType, cls, err := s.resolveScope(classID, session, examType)
	if err != nil {
		return nil, err
	}

	cacheKey := fmt.Sprintf("distribution:%d:%s:%s:%d", classID, session, normType, sectionID)
	if cached, ok := s.cache.Get(cacheKey); ok {
		cp := cached.(AnalyticsDistributionResponse)
		cp.Cached = true
		return &cp, nil
	}

	rows, err := s.repo.GetStudentSubjectAggregates(classID, session, normType, sectionID)
	if err != nil {
		return nil, err
	}
	students := s.evaluateStudentsFromAggs(rows)

	gpaOrder := []string{"5.00", "4.00-4.99", "3.50-3.99", "3.00-3.49", "2.00-2.99", "1.00-1.99", "0.00-0.99"}
	gradeOrder := []string{"A+", "A", "A-", "B", "C", "D", "F"}

	gpaCounts := make(map[string]int, len(gpaOrder))
	gradeCounts := make(map[string]int, len(gradeOrder))

	for _, st := range students {
		gradeCounts[st.Grade]++
		switch {
		case st.GPA >= 5.0:
			gpaCounts["5.00"]++
		case st.GPA >= 4.0:
			gpaCounts["4.00-4.99"]++
		case st.GPA >= 3.5:
			gpaCounts["3.50-3.99"]++
		case st.GPA >= 3.0:
			gpaCounts["3.00-3.49"]++
		case st.GPA >= 2.0:
			gpaCounts["2.00-2.99"]++
		case st.GPA >= 1.0:
			gpaCounts["1.00-1.99"]++
		default:
			gpaCounts["0.00-0.99"]++
		}
	}

	total := len(students)
	gpaBuckets := make([]DistributionBucket, 0, len(gpaOrder))
	for _, label := range gpaOrder {
		c := gpaCounts[label]
		pct := 0.0
		if total > 0 {
			pct = RoundTo2((float64(c) / float64(total)) * 100.0)
		}
		gpaBuckets = append(gpaBuckets, DistributionBucket{Label: label, Count: c, Percentage: pct})
	}

	gradeDist := make([]DistributionBucket, 0, len(gradeOrder))
	for _, g := range gradeOrder {
		c := gradeCounts[g]
		pct := 0.0
		if total > 0 {
			pct = RoundTo2((float64(c) / float64(total)) * 100.0)
		}
		gradeDist = append(gradeDist, DistributionBucket{Label: g, Count: c, Percentage: pct})
	}

	res := AnalyticsDistributionResponse{
		ClassID:           classID,
		ClassName:         cls.Name,
		Session:           session,
		ExamType:          normType,
		HasData:           total > 0,
		NoData:            total == 0,
		Appeared:          total,
		GPABuckets:        gpaBuckets,
		GradeDistribution: gradeDist,
	}
	s.cache.Set(cacheKey, res)
	return &res, nil
}

// GetSections compares sections of a class safely (handling empty/uneven sections cleanly).
func (s *AnalyticsService) GetSections(classID uint, session, examType string) (*AnalyticsSectionsResponse, error) {
	session, normType, cls, err := s.resolveScope(classID, session, examType)
	if err != nil {
		return nil, err
	}

	cacheKey := fmt.Sprintf("sections:%d:%s:%s", classID, session, normType)
	if cached, ok := s.cache.Get(cacheKey); ok {
		cp := cached.(AnalyticsSectionsResponse)
		cp.Cached = true
		return &cp, nil
	}

	rows, err := s.repo.GetStudentSubjectAggregates(classID, session, normType, 0)
	if err != nil {
		return nil, err
	}
	students := s.evaluateStudentsFromAggs(rows)

	grouped := make(map[uint][]evaluatedStudentSummary)
	sectionNames := make(map[uint]string)
	for _, sec := range cls.Sections {
		sectionNames[sec.ID] = sec.Name
	}
	for _, st := range students {
		grouped[st.SectionID] = append(grouped[st.SectionID], st)
		if _, ok := sectionNames[st.SectionID]; !ok && st.SectionName != "" {
			sectionNames[st.SectionID] = st.SectionName
		}
	}

	seenSec := make(map[uint]bool)
	var orderedSecIDs []uint
	for _, sec := range cls.Sections {
		seenSec[sec.ID] = true
		orderedSecIDs = append(orderedSecIDs, sec.ID)
	}
	for secID := range grouped {
		if !seenSec[secID] {
			seenSec[secID] = true
			orderedSecIDs = append(orderedSecIDs, secID)
		}
	}

	items := make([]SectionComparisonItem, 0, len(orderedSecIDs))
	anyData := false
	for _, secID := range orderedSecIDs {
		secName := sectionNames[secID]
		if secName == "" {
			secName = fmt.Sprintf("Section %d", secID)
		}
		ov := computeOverviewMetrics(classID, cls.Name, secID, secName, session, normType, grouped[secID])
		if ov.HasData {
			anyData = true
		}
		items = append(items, SectionComparisonItem{
			SectionID:     secID,
			SectionName:   secName,
			HasData:       ov.HasData,
			Appeared:      ov.Appeared,
			Passed:        ov.Passed,
			Failed:        ov.Failed,
			PassRate:      ov.PassRate,
			AvgGPA:        ov.AvgGPA,
			AvgPercentage: ov.AvgPercentage,
			HighestTotal:  ov.HighestTotal,
			LowestTotal:   ov.LowestTotal,
		})
	}

	res := AnalyticsSectionsResponse{
		ClassID:   classID,
		ClassName: cls.Name,
		Session:   session,
		ExamType:  normType,
		HasData:   anyData,
		NoData:    !anyData,
		Sections:  items,
	}
	s.cache.Set(cacheKey, res)
	return &res, nil
}

// GetTrend builds exam progression trend (class_test -> term -> final) plus previous-session comparison.
func (s *AnalyticsService) GetTrend(classID uint, session string, sectionID uint) (*AnalyticsTrendResponse, error) {
	session, _, cls, err := s.resolveScope(classID, session, MeritExamTypeAll)
	if err != nil {
		return nil, err
	}

	cacheKey := fmt.Sprintf("trend:%d:%s:%d", classID, session, sectionID)
	if cached, ok := s.cache.Get(cacheKey); ok {
		cp := cached.(AnalyticsTrendResponse)
		cp.Cached = true
		return &cp, nil
	}

	stages := []string{models.ExamTypeClassTest, models.ExamTypeTerm, models.ExamTypeFinal}
	trend := make([]ExamTrendPoint, 0, len(stages))
	anyData := false

	for _, stg := range stages {
		rows, err := s.repo.GetStudentSubjectAggregates(classID, session, stg, sectionID)
		if err != nil {
			return nil, err
		}
		evals := s.evaluateStudentsFromAggs(rows)
		ov := computeOverviewMetrics(classID, cls.Name, sectionID, "", session, stg, evals)
		if ov.HasData {
			anyData = true
		}
		trend = append(trend, ExamTrendPoint{
			ExamType:      stg,
			Label:         ExamTypeLabel(stg),
			HasData:       ov.HasData,
			Appeared:      ov.Appeared,
			Passed:        ov.Passed,
			Failed:        ov.Failed,
			PassRate:      ov.PassRate,
			AvgGPA:        ov.AvgGPA,
			AvgPercentage: ov.AvgPercentage,
		})
	}

	// Current overall session summary (all exam types combined)
	currRows, err := s.repo.GetStudentSubjectAggregates(classID, session, MeritExamTypeAll, sectionID)
	if err != nil {
		return nil, err
	}
	currOv := computeOverviewMetrics(classID, cls.Name, sectionID, "", session, MeritExamTypeAll, s.evaluateStudentsFromAggs(currRows))
	if currOv.HasData {
		anyData = true
	}

	comp := SessionComparison{
		CurrentSession: SessionSummaryPoint{
			Session:       session,
			HasData:       currOv.HasData,
			Appeared:      currOv.Appeared,
			PassRate:      currOv.PassRate,
			AvgGPA:        currOv.AvgGPA,
			AvgPercentage: currOv.AvgPercentage,
		},
	}

	prevSession, err := s.repo.FindPreviousSession(classID, session)
	if err == nil && prevSession != "" {
		prevRows, err := s.repo.GetStudentSubjectAggregates(classID, prevSession, MeritExamTypeAll, sectionID)
		if err == nil {
			prevOv := computeOverviewMetrics(classID, cls.Name, sectionID, "", prevSession, MeritExamTypeAll, s.evaluateStudentsFromAggs(prevRows))
			if prevOv.HasData {
				comp.HasPrevious = true
				comp.PreviousSession = &SessionSummaryPoint{
					Session:       prevSession,
					HasData:       true,
					Appeared:      prevOv.Appeared,
					PassRate:      prevOv.PassRate,
					AvgGPA:        prevOv.AvgGPA,
					AvgPercentage: prevOv.AvgPercentage,
				}
				if currOv.HasData {
					comp.PassRateDelta = RoundTo2(currOv.PassRate - prevOv.PassRate)
					comp.AvgGPADelta = RoundTo2(currOv.AvgGPA - prevOv.AvgGPA)
					comp.AvgPercentageDelta = RoundTo2(currOv.AvgPercentage - prevOv.AvgPercentage)
				}
			}
		}
	}

	res := AnalyticsTrendResponse{
		ClassID:           classID,
		ClassName:         cls.Name,
		Session:           session,
		HasData:           anyData,
		NoData:            !anyData,
		ExamTrend:         trend,
		SessionComparison: comp,
	}
	s.cache.Set(cacheKey, res)
	return &res, nil
}

// ExportAnalyticsCSV builds a structured CSV summary containing overview, subject difficulty,
// grade distribution, section comparison, and exam trend.
func (s *AnalyticsService) ExportAnalyticsCSV(classID uint, session, examType string, sectionID uint) ([]byte, string, error) {
	ov, err := s.GetOverview(classID, session, examType, sectionID)
	if err != nil {
		return nil, "", err
	}
	subs, err := s.GetSubjects(classID, session, examType, sectionID)
	if err != nil {
		return nil, "", err
	}
	dist, err := s.GetDistribution(classID, session, examType, sectionID)
	if err != nil {
		return nil, "", err
	}
	secs, err := s.GetSections(classID, session, examType)
	if err != nil {
		return nil, "", err
	}
	trend, err := s.GetTrend(classID, session, sectionID)
	if err != nil {
		return nil, "", err
	}

	var buf bytes.Buffer
	w := csv.NewWriter(&buf)

	_ = w.Write([]string{"Section", "Metric", "Value1", "Value2", "Value3", "Value4"})
	_ = w.Write([]string{"Overview", csvSafeCell(ov.ClassName), fmt.Sprintf("Session:%s", ov.Session), fmt.Sprintf("Exam:%s", ov.ExamType), fmt.Sprintf("Appeared:%d", ov.Appeared), fmt.Sprintf("PassRate:%.2f%%", ov.PassRate)})
	_ = w.Write([]string{"Overview", "Summary", fmt.Sprintf("Passed:%d", ov.Passed), fmt.Sprintf("Failed:%d", ov.Failed), fmt.Sprintf("AvgGPA:%.2f", ov.AvgGPA), fmt.Sprintf("AvgPct:%.2f%%", ov.AvgPercentage)})

	_ = w.Write([]string{})
	_ = w.Write([]string{"DifficultyRank", "Subject", "Appeared", "Failed", "PassRate%", "AvgPct%"})
	for _, sub := range subs.Subjects {
		_ = w.Write([]string{
			fmt.Sprintf("%d", sub.DifficultyRank),
			csvSafeCell(sub.SubjectName),
			fmt.Sprintf("%d", sub.Appeared),
			fmt.Sprintf("%d", sub.FailedCount),
			fmt.Sprintf("%.2f", sub.PassRate),
			fmt.Sprintf("%.2f", sub.AvgPercentage),
		})
	}

	_ = w.Write([]string{})
	_ = w.Write([]string{"Grade", "Count", "Percentage%"})
	for _, gd := range dist.GradeDistribution {
		_ = w.Write([]string{gd.Label, fmt.Sprintf("%d", gd.Count), fmt.Sprintf("%.2f", gd.Percentage)})
	}

	_ = w.Write([]string{})
	_ = w.Write([]string{"SectionName", "Appeared", "Passed", "Failed", "PassRate%", "AvgGPA"})
	for _, sec := range secs.Sections {
		_ = w.Write([]string{
			csvSafeCell(sec.SectionName),
			fmt.Sprintf("%d", sec.Appeared),
			fmt.Sprintf("%d", sec.Passed),
			fmt.Sprintf("%d", sec.Failed),
			fmt.Sprintf("%.2f", sec.PassRate),
			fmt.Sprintf("%.2f", sec.AvgGPA),
		})
	}

	_ = w.Write([]string{})
	_ = w.Write([]string{"ExamStage", "Appeared", "PassRate%", "AvgGPA", "AvgPct%"})
	for _, tp := range trend.ExamTrend {
		_ = w.Write([]string{
			tp.Label,
			fmt.Sprintf("%d", tp.Appeared),
			fmt.Sprintf("%.2f", tp.PassRate),
			fmt.Sprintf("%.2f", tp.AvgGPA),
			fmt.Sprintf("%.2f", tp.AvgPercentage),
		})
	}

	w.Flush()
	safeClass := strings.NewReplacer(" ", "-", "/", "-").Replace(strings.ToLower(ov.ClassName))
	filename := fmt.Sprintf("analytics-%s-%s-%s.csv", safeClass, ov.Session, ov.ExamType)
	return buf.Bytes(), filename, nil
}
