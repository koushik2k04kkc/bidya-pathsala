package services

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/user/vidya-pathsala/internal/models"
	"gorm.io/gorm"
)

const (
	// DefaultYearlyCacheSeconds sets the snapshot reuse window for identical session queries.
	DefaultYearlyCacheSeconds = 60

	// DefaultYearlyAttendanceThreshold is the cutoff below which students appear in the at-risk attendance list.
	DefaultYearlyAttendanceThreshold = 75.0
)

var (
	ErrYearlySessionRequired = errors.New("session query parameter is required")
	ErrYearlyInvalidSession  = errors.New("invalid academic session")
	ErrYearlyReportNotFound  = errors.New("yearly report snapshot not found")
	ErrYearlyForbidden       = errors.New("forbidden: yearly school report is restricted to administrators")

	yearTokenRegex = regexp.MustCompile(`(19\d{2}|20\d{2}|21\d{2})`)
)

// YearlyReportConfig configures Annual School Report generation and display defaults.
type YearlyReportConfig struct {
	CacheTTL            time.Duration
	AttendanceThreshold float64
	MaxStayHours        int
	TimeZone            string
	SchoolName          string
	SchoolAddress       string
	SchoolLogoPath      string
	PrincipalName       string
}

// LoadYearlyReportConfig reads Yearly Report settings with safe defaults.
func LoadYearlyReportConfig() YearlyReportConfig {
	tCfg := LoadTranscriptConfig()
	vCfg := LoadVisitorConfig()
	tz := strings.TrimSpace(os.Getenv("GATE_TZ"))
	if tz == "" {
		tz = "Asia/Dhaka"
	}

	cacheSec := DefaultYearlyCacheSeconds
	if val := strings.TrimSpace(os.Getenv("YEARLY_REPORT_CACHE_SECONDS")); val != "" {
		if n, err := strconv.Atoi(val); err == nil && n > 0 {
			cacheSec = n
		}
	}

	threshold := DefaultYearlyAttendanceThreshold
	if val := strings.TrimSpace(os.Getenv("ATTENDANCE_THRESHOLD_PERCENT")); val != "" {
		if f, err := strconv.ParseFloat(val, 64); err == nil && f > 0 && f <= 100 {
			threshold = f
		}
	}

	return YearlyReportConfig{
		CacheTTL:            time.Duration(cacheSec) * time.Second,
		AttendanceThreshold: threshold,
		MaxStayHours:        vCfg.MaxStayHours,
		TimeZone:            tz,
		SchoolName:          tCfg.SchoolName,
		SchoolAddress:       tCfg.SchoolAddress,
		SchoolLogoPath:      tCfg.SchoolLogoPath,
		PrincipalName:       tCfg.PrincipalName,
	}
}

// --- SQL Aggregation Row Types ---

type EnrollmentClassSectionRow struct {
	ClassID       uint
	ClassName     string
	SectionID     uint
	SectionName   string
	Total         int
	MaleCount     int
	FemaleCount   int
	OtherCount    int
	NewAdmissions int
}

type AttendanceOverallRow struct {
	TotalRecords   int
	PresentCount   int
	LateCount      int
	AbsentCount    int
	QRCheckInCount int
	AvgQRArrival   *float64 // seconds since midnight in school local TZ
}

type AttendanceMonthRow struct {
	Year    int
	Month   int
	Total   int
	Present int
	Late    int
	Absent  int
}

type AttendanceClassRow struct {
	ClassID      uint
	ClassName    string
	TotalRecords int
	PresentOrLat int
}

type AttendanceBelow75Row struct {
	StudentID   uint
	Name        string
	RollNumber  string
	ClassName   string
	SectionName string
	TotalDays   int
	PresentDays int
}

type PublishedMeritKey struct {
	ClassID  uint
	ExamType string
}

type FeeTotalsRow struct {
	TotalInvoices   int
	PaidInvoices    int
	PartialInvoices int
	DueInvoices     int
	TotalBilled     float64
	TotalCollected  float64
}

type FeeMonthRow struct {
	Month     int
	Billed    float64
	Collected float64
}

type FeeDueStudentRow struct {
	StudentID   uint
	Name        string
	RollNumber  string
	ClassName   string
	SectionName string
	Billed      float64
	Paid        float64
	Due         float64
}

type AlertAggRow struct {
	Type   string
	Status string
	Count  int
}

type VisitorAggRow struct {
	TotalPasses     int
	CheckedInCount  int
	CheckedOutCount int
	OverstayCount   int
	DeniedScans     int
}

// --- API & Snapshot Response Structs ---

type YearlyLookupsResponse struct {
	Sessions       []string `json:"sessions"`
	DefaultSession string   `json:"default_session"`
}

type YearlyReportHistoryItem struct {
	ID          uint      `json:"id"`
	Session     string    `json:"session"`
	GeneratedBy uint      `json:"generated_by"`
	GeneratedAt time.Time `json:"generated_at"`
	DataHash    string    `json:"data_hash"`
	Status      string    `json:"status"`
}

type YearlyCoverMetadata struct {
	SchoolName     string    `json:"school_name"`
	SchoolAddress  string    `json:"school_address"`
	SchoolLogoPath string    `json:"school_logo_path"`
	PrincipalName  string    `json:"principal_name"`
	Session        string    `json:"session"`
	GeneratedAt    time.Time `json:"generated_at"`
	TimeZone       string    `json:"time_zone"`
}

type GenderCountItem struct {
	Gender     string  `json:"gender"`
	Count      int     `json:"count"`
	Percentage float64 `json:"percentage"`
}

type ClassEnrollmentItem struct {
	ClassID       uint    `json:"class_id"`
	ClassName     string  `json:"class_name"`
	TotalStudents int     `json:"total_students"`
	MaleCount     int     `json:"male_count"`
	FemaleCount   int     `json:"female_count"`
	OtherCount    int     `json:"other_count"`
	NewAdmissions int     `json:"new_admissions"`
	SectionCount  int     `json:"section_count"`
	SharePercent  float64 `json:"share_percent"`
}

type SectionEnrollmentItem struct {
	ClassName     string `json:"class_name"`
	SectionName   string `json:"section_name"`
	TotalStudents int    `json:"total_students"`
	MaleCount     int    `json:"male_count"`
	FemaleCount   int    `json:"female_count"`
	OtherCount    int    `json:"other_count"`
	NewAdmissions int    `json:"new_admissions"`
}

type EnrollmentSection struct {
	HasData           bool                    `json:"has_data"`
	Note              string                  `json:"note,omitempty"`
	TotalStudents     int                     `json:"total_students"`
	TotalClasses      int                     `json:"total_classes"`
	NewAdmissions     int                     `json:"new_admissions"`
	GenderSplit       []GenderCountItem       `json:"gender_split"`
	ByClass           []ClassEnrollmentItem   `json:"by_class"`
	BySection         []SectionEnrollmentItem `json:"by_section"`
}

type MonthlyAttendanceItem struct {
	Year    int     `json:"year"`
	Month   int     `json:"month"`
	Label   string  `json:"label"`
	Total   int     `json:"total"`
	Present int     `json:"present"`
	Late    int     `json:"late"`
	Absent  int     `json:"absent"`
	Rate    float64 `json:"rate"`
}

type ClassAttendanceItem struct {
	ClassID      uint    `json:"class_id"`
	ClassName    string  `json:"class_name"`
	TotalRecords int     `json:"total_records"`
	AvgRate      float64 `json:"avg_rate"`
}

type BelowThresholdStudent struct {
	StudentID   uint    `json:"student_id"`
	Name        string  `json:"name"`
	RollNumber  string  `json:"roll_number"`
	ClassName   string  `json:"class_name"`
	SectionName string  `json:"section_name"`
	TotalDays   int     `json:"total_days"`
	PresentDays int     `json:"present_days"`
	Rate        float64 `json:"rate"`
}

type AttendanceSection struct {
	HasData           bool                    `json:"has_data"`
	Note              string                  `json:"note,omitempty"`
	ThresholdPercent  float64                 `json:"threshold_percent"`
	TotalRecords      int                     `json:"total_records"`
	PresentCount      int                     `json:"present_count"`
	LateCount         int                     `json:"late_count"`
	AbsentCount       int                     `json:"absent_count"`
	SchoolAverageRate float64                 `json:"school_average_rate"`
	QRCheckInCount    int                     `json:"qr_check_in_count"`
	QRAvgArrivalTime  string                  `json:"qr_avg_arrival_time,omitempty"`
	MonthlyTrend      []MonthlyAttendanceItem `json:"monthly_trend"`
	ByClass           []ClassAttendanceItem   `json:"by_class"`
	Below75Count      int                     `json:"below_75_count"`
	Below75Students   []BelowThresholdStudent `json:"below_75_students"`
}

type ClassAcademicSummary struct {
	ClassID       uint    `json:"class_id"`
	ClassName     string  `json:"class_name"`
	HasData       bool    `json:"has_data"`
	Appeared      int     `json:"appeared"`
	Passed        int     `json:"passed"`
	Failed        int     `json:"failed"`
	PassRate      float64 `json:"pass_rate"`
	AvgGPA        float64 `json:"avg_gpa"`
	AvgPercentage float64 `json:"avg_percentage"`
}

type SchoolSubjectAverage struct {
	SubjectName   string  `json:"subject_name"`
	SubjectCode   string  `json:"subject_code"`
	Appeared      int     `json:"appeared"`
	Passed        int     `json:"passed"`
	PassRate      float64 `json:"pass_rate"`
	AvgPercentage float64 `json:"avg_percentage"`
}

type PublishedClassTopper struct {
	ClassID    uint    `json:"class_id"`
	ClassName  string  `json:"class_name"`
	ExamType   string  `json:"exam_type"`
	ClassRank  int     `json:"class_rank"`
	Name       string  `json:"name"`
	RollNumber string  `json:"roll_number"`
	Section    string  `json:"section"`
	TotalMarks float64 `json:"total_marks"`
	Percentage float64 `json:"percentage"`
	GPA        float64 `json:"gpa"`
	Grade      string  `json:"grade"`
	IsTie      bool    `json:"is_tie"`
}

type AcademicsSection struct {
	HasData             bool                   `json:"has_data"`
	Note                string                 `json:"note,omitempty"`
	ClassesEvaluated    int                    `json:"classes_evaluated"`
	TotalAppeared       int                    `json:"total_appeared"`
	TotalPassed         int                    `json:"total_passed"`
	TotalFailed         int                    `json:"total_failed"`
	OverallPassRate     float64                `json:"overall_pass_rate"`
	OverallAvgGPA       float64                `json:"overall_avg_gpa"`
	PublishedMeritCount int                    `json:"published_merit_count"`
	ClassResults        []ClassAcademicSummary `json:"class_results"`
	SubjectAverages     []SchoolSubjectAverage `json:"subject_averages"`
	GradeDistribution   []DistributionBucket   `json:"grade_distribution"`
	GPABuckets          []DistributionBucket   `json:"gpa_buckets"`
	PublishedToppers    []PublishedClassTopper `json:"published_toppers"`
}

type MonthlyFeeItem struct {
	Month          int     `json:"month"`
	Label          string  `json:"label"`
	Billed         float64 `json:"billed"`
	Collected      float64 `json:"collected"`
	Due            float64 `json:"due"`
	CollectionRate float64 `json:"collection_rate"`
}

type DueStudentSummary struct {
	StudentID   uint    `json:"student_id"`
	Name        string  `json:"name"`
	RollNumber  string  `json:"roll_number"`
	ClassName   string  `json:"class_name"`
	SectionName string  `json:"section_name"`
	Billed      float64 `json:"billed"`
	Paid        float64 `json:"paid"`
	Due         float64 `json:"due"`
}

type FeesSection struct {
	HasData          bool                `json:"has_data"`
	Note             string              `json:"note,omitempty"`
	TotalInvoices    int                 `json:"total_invoices"`
	PaidInvoices     int                 `json:"paid_invoices"`
	PartialInvoices  int                 `json:"partial_invoices"`
	DueInvoices      int                 `json:"due_invoices"`
	TotalBilled      float64             `json:"total_billed"`
	TotalCollected   float64             `json:"total_collected"`
	TotalDue         float64             `json:"total_due"`
	CollectionRate   float64             `json:"collection_rate"`
	DueStudentsCount int                 `json:"due_students_count"`
	MonthlyBreakdown []MonthlyFeeItem    `json:"monthly_breakdown"`
	TopDueStudents   []DueStudentSummary `json:"top_due_students"`
}

type CountBreakdownItem struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Count int    `json:"count"`
}

type CommsSafetySection struct {
	HasData         bool                 `json:"has_data"`
	HasAlerts       bool                 `json:"has_alerts"`
	HasVisitors     bool                 `json:"has_visitors"`
	Note            string               `json:"note,omitempty"`
	TotalAlerts     int                  `json:"total_alerts"`
	AlertsSent      int                  `json:"alerts_sent"`
	AlertsFailed    int                  `json:"alerts_failed"`
	AlertsByType    []CountBreakdownItem `json:"alerts_by_type"`
	AlertsByStatus  []CountBreakdownItem `json:"alerts_by_status"`
	TotalPasses     int                  `json:"total_passes"`
	CheckedInCount  int                  `json:"checked_in_count"`
	CheckedOutCount int                  `json:"checked_out_count"`
	OverstayCount   int                  `json:"overstay_count"`
	DeniedScans     int                  `json:"denied_scans"`
}

// YearlyReportData is the complete payload returned by /api/yearly-report and rendered to PDF.
type YearlyReportData struct {
	ReportID    uint                `json:"report_id"`
	Session     string              `json:"session"`
	GeneratedAt time.Time           `json:"generated_at"`
	DataHash    string              `json:"data_hash"`
	Cached      bool                `json:"cached"`
	EmptyReport bool                `json:"empty_report"`
	Cover       YearlyCoverMetadata `json:"cover"`
	Highlights  []string            `json:"highlights"`
	Enrollment  EnrollmentSection   `json:"enrollment"`
	Attendance  AttendanceSection   `json:"attendance"`
	Academics   AcademicsSection    `json:"academics"`
	Fees        FeesSection         `json:"fees"`
	CommsSafety CommsSafetySection  `json:"comms_safety"`
}

// YearlyReportRepository abstracts database aggregations and snapshot persistence for testability.
type YearlyReportRepository interface {
	GetDistinctSessions() ([]string, error)
	GetLatestSnapshot(session string) (*models.YearlyReport, error)
	GetSnapshotByID(id uint) (*models.YearlyReport, error)
	SaveSnapshot(report *models.YearlyReport) error
	ListSnapshots(limit int) ([]models.YearlyReport, error)
	ListClassesInSession(session string) ([]models.Class, error)
	ListPublishedMeritKeys(session string) ([]PublishedMeritKey, error)
	GetEnrollmentAggs(endYear int, startYear int) ([]EnrollmentClassSectionRow, error)
	GetAttendanceAggs(startDate, endDate time.Time, tz string, threshold float64) (AttendanceOverallRow, []AttendanceMonthRow, []AttendanceClassRow, []AttendanceBelow75Row, error)
	GetFeeAggs(startYear, endYear int) (FeeTotalsRow, []FeeMonthRow, int, []FeeDueStudentRow, error)
	GetAlertAggs(startDate, endDate time.Time) ([]AlertAggRow, error)
	GetVisitorAggs(startDate, endDate time.Time, now time.Time, maxStayHours int) (VisitorAggRow, error)
}

// GORMYearlyReportRepository executes SQL aggregations against PostgreSQL.
type GORMYearlyReportRepository struct {
	db *gorm.DB
}

// NewGORMYearlyReportRepository constructs a PostgreSQL-backed YearlyReportRepository.
func NewGORMYearlyReportRepository(db *gorm.DB) *GORMYearlyReportRepository {
	return &GORMYearlyReportRepository{db: db}
}

func (r *GORMYearlyReportRepository) GetDistinctSessions() ([]string, error) {
	seen := make(map[string]struct{})
	add := func(s string) {
		s = strings.TrimSpace(s)
		if s != "" {
			seen[s] = struct{}{}
		}
	}

	var examSessions []string
	if err := r.db.Model(&models.Exam{}).Where("deleted_at IS NULL AND session <> ''").Distinct("session").Pluck("session", &examSessions).Error; err != nil {
		return nil, err
	}
	for _, s := range examSessions {
		add(s)
	}

	var reportSessions []string
	if err := r.db.Model(&models.YearlyReport{}).Where("session <> ''").Distinct("session").Pluck("session", &reportSessions).Error; err != nil {
		return nil, err
	}
	for _, s := range reportSessions {
		add(s)
	}

	var feeYears []int
	if err := r.db.Model(&models.Fee{}).Where("deleted_at IS NULL AND year > 0").Distinct("year").Pluck("year", &feeYears).Error; err != nil {
		return nil, err
	}
	for _, y := range feeYears {
		add(strconv.Itoa(y))
	}

	var attYears []int
	if err := r.db.Raw(`SELECT DISTINCT EXTRACT(YEAR FROM date)::int AS y FROM attendances WHERE deleted_at IS NULL AND date IS NOT NULL`).Scan(&attYears).Error; err == nil {
		for _, y := range attYears {
			if y > 0 {
				add(strconv.Itoa(y))
			}
		}
	}

	var admYears []int
	if err := r.db.Raw(`SELECT DISTINCT EXTRACT(YEAR FROM admission_date)::int AS y FROM students WHERE deleted_at IS NULL AND admission_date IS NOT NULL`).Scan(&admYears).Error; err == nil {
		for _, y := range admYears {
			if y > 0 {
				add(strconv.Itoa(y))
			}
		}
	}

	out := make([]string, 0, len(seen))
	for s := range seen {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i] > out[j]
	})
	return out, nil
}

func (r *GORMYearlyReportRepository) GetLatestSnapshot(session string) (*models.YearlyReport, error) {
	var rec models.YearlyReport
	err := r.db.Where("session = ?", session).Order("generated_at DESC, id DESC").First(&rec).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &rec, nil
}

func (r *GORMYearlyReportRepository) GetSnapshotByID(id uint) (*models.YearlyReport, error) {
	var rec models.YearlyReport
	err := r.db.First(&rec, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrYearlyReportNotFound
	}
	if err != nil {
		return nil, err
	}
	return &rec, nil
}

func (r *GORMYearlyReportRepository) SaveSnapshot(report *models.YearlyReport) error {
	return r.db.Create(report).Error
}

func (r *GORMYearlyReportRepository) ListSnapshots(limit int) ([]models.YearlyReport, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	var list []models.YearlyReport
	err := r.db.Select("id, session, generated_by, generated_at, data_hash, status, created_at, updated_at").
		Order("generated_at DESC, id DESC").
		Limit(limit).
		Find(&list).Error
	return list, err
}

func (r *GORMYearlyReportRepository) ListClassesInSession(session string) ([]models.Class, error) {
	var classes []models.Class
	err := r.db.Model(&models.Class{}).
		Joins("JOIN exams ON exams.class_id = classes.id AND exams.deleted_at IS NULL").
		Where("classes.deleted_at IS NULL AND exams.session = ?", session).
		Distinct("classes.id, classes.name, classes.created_at, classes.updated_at, classes.deleted_at").
		Order("classes.name ASC").
		Find(&classes).Error
	return classes, err
}

func (r *GORMYearlyReportRepository) ListPublishedMeritKeys(session string) ([]PublishedMeritKey, error) {
	var rows []PublishedMeritKey
	err := r.db.Model(&models.MeritPublication{}).
		Select("class_id, exam_type").
		Where("session = ?", session).
		Find(&rows).Error
	return rows, err
}

func (r *GORMYearlyReportRepository) GetEnrollmentAggs(endYear, startYear int) ([]EnrollmentClassSectionRow, error) {
	var rows []EnrollmentClassSectionRow
	query := `
		SELECT
			s.class_id AS class_id,
			COALESCE(c.name, 'Unknown') AS class_name,
			s.section_id AS section_id,
			COALESCE(sec.name, 'Default') AS section_name,
			COUNT(s.id) AS total,
			COALESCE(SUM(CASE WHEN LOWER(TRIM(COALESCE(s.gender, ''))) = 'male' THEN 1 ELSE 0 END), 0) AS male_count,
			COALESCE(SUM(CASE WHEN LOWER(TRIM(COALESCE(s.gender, ''))) = 'female' THEN 1 ELSE 0 END), 0) AS female_count,
			COALESCE(SUM(CASE WHEN LOWER(TRIM(COALESCE(s.gender, ''))) NOT IN ('male', 'female') THEN 1 ELSE 0 END), 0) AS other_count,
			COALESCE(SUM(CASE WHEN s.admission_date IS NOT NULL AND EXTRACT(YEAR FROM s.admission_date)::int BETWEEN ? AND ? THEN 1 ELSE 0 END), 0) AS new_admissions
		FROM students s
		JOIN users u ON u.id = s.user_id AND u.deleted_at IS NULL AND u.is_active = TRUE
		LEFT JOIN classes c ON c.id = s.class_id AND c.deleted_at IS NULL
		LEFT JOIN sections sec ON sec.id = s.section_id AND sec.deleted_at IS NULL
		WHERE s.deleted_at IS NULL
			AND (s.admission_date IS NULL OR EXTRACT(YEAR FROM s.admission_date)::int <= ?)
		GROUP BY s.class_id, c.name, s.section_id, sec.name
		ORDER BY c.name ASC, sec.name ASC`
	if err := r.db.Raw(query, startYear, endYear, endYear).Scan(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func (r *GORMYearlyReportRepository) GetAttendanceAggs(startDate, endDate time.Time, tz string, threshold float64) (AttendanceOverallRow, []AttendanceMonthRow, []AttendanceClassRow, []AttendanceBelow75Row, error) {
	var overall AttendanceOverallRow
	overallSQL := `
		SELECT
			COUNT(a.id) AS total_records,
			COALESCE(SUM(CASE WHEN a.status = 'present' THEN 1 ELSE 0 END), 0) AS present_count,
			COALESCE(SUM(CASE WHEN a.status = 'late' THEN 1 ELSE 0 END), 0) AS late_count,
			COALESCE(SUM(CASE WHEN a.status = 'absent' THEN 1 ELSE 0 END), 0) AS absent_count,
			COALESCE(SUM(CASE WHEN a.source = 'qr' THEN 1 ELSE 0 END), 0) AS qr_check_in_count,
			AVG(
				CASE
					WHEN a.source = 'qr' AND a.check_in_time IS NOT NULL THEN
						EXTRACT(HOUR FROM (a.check_in_time AT TIME ZONE ?)) * 3600 +
						EXTRACT(MINUTE FROM (a.check_in_time AT TIME ZONE ?)) * 60 +
						EXTRACT(SECOND FROM (a.check_in_time AT TIME ZONE ?))
					ELSE NULL
				END
			) AS avg_qr_arrival
		FROM attendances a
		WHERE a.deleted_at IS NULL AND a.date >= ? AND a.date <= ?`
	if err := r.db.Raw(overallSQL, tz, tz, tz, startDate, endDate).Scan(&overall).Error; err != nil {
		return overall, nil, nil, nil, err
	}
	if overall.TotalRecords == 0 {
		return overall, nil, nil, nil, nil
	}

	var months []AttendanceMonthRow
	monthSQL := `
		SELECT
			EXTRACT(YEAR FROM a.date)::int AS year,
			EXTRACT(MONTH FROM a.date)::int AS month,
			COUNT(a.id) AS total,
			COALESCE(SUM(CASE WHEN a.status = 'present' THEN 1 ELSE 0 END), 0) AS present,
			COALESCE(SUM(CASE WHEN a.status = 'late' THEN 1 ELSE 0 END), 0) AS late,
			COALESCE(SUM(CASE WHEN a.status = 'absent' THEN 1 ELSE 0 END), 0) AS absent
		FROM attendances a
		WHERE a.deleted_at IS NULL AND a.date >= ? AND a.date <= ?
		GROUP BY EXTRACT(YEAR FROM a.date), EXTRACT(MONTH FROM a.date)
		ORDER BY year ASC, month ASC`
	if err := r.db.Raw(monthSQL, startDate, endDate).Scan(&months).Error; err != nil {
		return overall, nil, nil, nil, err
	}

	var byClass []AttendanceClassRow
	classSQL := `
		SELECT
			s.class_id AS class_id,
			COALESCE(c.name, 'Unknown') AS class_name,
			COUNT(a.id) AS total_records,
			COALESCE(SUM(CASE WHEN a.status IN ('present', 'late') THEN 1 ELSE 0 END), 0) AS present_or_lat
		FROM attendances a
		JOIN students s ON s.id = a.student_id AND s.deleted_at IS NULL
		LEFT JOIN classes c ON c.id = s.class_id AND c.deleted_at IS NULL
		WHERE a.deleted_at IS NULL AND a.date >= ? AND a.date <= ?
		GROUP BY s.class_id, c.name
		ORDER BY c.name ASC`
	if err := r.db.Raw(classSQL, startDate, endDate).Scan(&byClass).Error; err != nil {
		return overall, months, nil, nil, err
	}

	var below []AttendanceBelow75Row
	belowSQL := `
		SELECT
			a.student_id AS student_id,
			COALESCE(u.name, 'Unknown') AS name,
			s.roll_number AS roll_number,
			COALESCE(c.name, 'Unknown') AS class_name,
			COALESCE(sec.name, '') AS section_name,
			COUNT(a.id) AS total_days,
			COALESCE(SUM(CASE WHEN a.status IN ('present', 'late') THEN 1 ELSE 0 END), 0) AS present_days
		FROM attendances a
		JOIN students s ON s.id = a.student_id AND s.deleted_at IS NULL
		JOIN users u ON u.id = s.user_id AND u.deleted_at IS NULL
		LEFT JOIN classes c ON c.id = s.class_id AND c.deleted_at IS NULL
		LEFT JOIN sections sec ON sec.id = s.section_id AND sec.deleted_at IS NULL
		WHERE a.deleted_at IS NULL AND a.date >= ? AND a.date <= ?
		GROUP BY a.student_id, u.name, s.roll_number, c.name, sec.name
		HAVING (SUM(CASE WHEN a.status IN ('present', 'late') THEN 1 ELSE 0 END)::float / NULLIF(COUNT(a.id), 0)) * 100.0 < ?
		ORDER BY (SUM(CASE WHEN a.status IN ('present', 'late') THEN 1 ELSE 0 END)::float / NULLIF(COUNT(a.id), 0)) ASC, u.name ASC`
	if err := r.db.Raw(belowSQL, startDate, endDate, threshold).Scan(&below).Error; err != nil {
		return overall, months, byClass, nil, err
	}

	return overall, months, byClass, below, nil
}

func (r *GORMYearlyReportRepository) GetFeeAggs(startYear, endYear int) (FeeTotalsRow, []FeeMonthRow, int, []FeeDueStudentRow, error) {
	var totals FeeTotalsRow
	totalsSQL := `
		SELECT
			COUNT(f.id) AS total_invoices,
			COALESCE(SUM(CASE WHEN f.status = 'paid' THEN 1 ELSE 0 END), 0) AS paid_invoices,
			COALESCE(SUM(CASE WHEN f.status = 'partial' THEN 1 ELSE 0 END), 0) AS partial_invoices,
			COALESCE(SUM(CASE WHEN f.status = 'due' THEN 1 ELSE 0 END), 0) AS due_invoices,
			COALESCE(SUM(f.amount), 0) AS total_billed,
			COALESCE(SUM(f.paid_amount), 0) AS total_collected
		FROM fees f
		WHERE f.deleted_at IS NULL AND f.year BETWEEN ? AND ?`
	if err := r.db.Raw(totalsSQL, startYear, endYear).Scan(&totals).Error; err != nil {
		return totals, nil, 0, nil, err
	}
	if totals.TotalInvoices == 0 {
		return totals, nil, 0, nil, nil
	}

	var months []FeeMonthRow
	monthSQL := `
		SELECT
			f.month AS month,
			COALESCE(SUM(f.amount), 0) AS billed,
			COALESCE(SUM(f.paid_amount), 0) AS collected
		FROM fees f
		WHERE f.deleted_at IS NULL AND f.year BETWEEN ? AND ?
		GROUP BY f.month
		ORDER BY f.month ASC`
	if err := r.db.Raw(monthSQL, startYear, endYear).Scan(&months).Error; err != nil {
		return totals, nil, 0, nil, err
	}

	var dueCount int64
	dueCountSQL := `
		SELECT COUNT(*) FROM (
			SELECT f.student_id
			FROM fees f
			WHERE f.deleted_at IS NULL AND f.year BETWEEN ? AND ?
			GROUP BY f.student_id
			HAVING COALESCE(SUM(f.amount - f.paid_amount), 0) > 0.009
		) sub`
	if err := r.db.Raw(dueCountSQL, startYear, endYear).Scan(&dueCount).Error; err != nil {
		return totals, months, 0, nil, err
	}

	var dueStudents []FeeDueStudentRow
	dueStudentsSQL := `
		SELECT
			f.student_id AS student_id,
			COALESCE(u.name, 'Unknown') AS name,
			s.roll_number AS roll_number,
			COALESCE(c.name, 'Unknown') AS class_name,
			COALESCE(sec.name, '') AS section_name,
			COALESCE(SUM(f.amount), 0) AS billed,
			COALESCE(SUM(f.paid_amount), 0) AS paid,
			COALESCE(SUM(f.amount - f.paid_amount), 0) AS due
		FROM fees f
		JOIN students s ON s.id = f.student_id AND s.deleted_at IS NULL
		JOIN users u ON u.id = s.user_id AND u.deleted_at IS NULL
		LEFT JOIN classes c ON c.id = s.class_id AND c.deleted_at IS NULL
		LEFT JOIN sections sec ON sec.id = s.section_id AND sec.deleted_at IS NULL
		WHERE f.deleted_at IS NULL AND f.year BETWEEN ? AND ?
		GROUP BY f.student_id, u.name, s.roll_number, c.name, sec.name
		HAVING COALESCE(SUM(f.amount - f.paid_amount), 0) > 0.009
		ORDER BY due DESC, u.name ASC
		LIMIT 20`
	if err := r.db.Raw(dueStudentsSQL, startYear, endYear).Scan(&dueStudents).Error; err != nil {
		return totals, months, int(dueCount), nil, err
	}

	return totals, months, int(dueCount), dueStudents, nil
}

func (r *GORMYearlyReportRepository) GetAlertAggs(startDate, endDate time.Time) ([]AlertAggRow, error) {
	var rows []AlertAggRow
	sql := `
		SELECT
			a.type AS type,
			a.status AS status,
			COUNT(a.id) AS count
		FROM alerts a
		WHERE a.created_at >= ? AND a.created_at <= ?
		GROUP BY a.type, a.status
		ORDER BY a.type ASC, a.status ASC`
	if err := r.db.Raw(sql, startDate, endDate).Scan(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func (r *GORMYearlyReportRepository) GetVisitorAggs(startDate, endDate time.Time, now time.Time, maxStayHours int) (VisitorAggRow, error) {
	var row VisitorAggRow
	if maxStayHours <= 0 {
		maxStayHours = 4
	}
	passSQL := `
		SELECT
			COUNT(vp.id) AS total_passes,
			COALESCE(SUM(CASE WHEN vp.checked_in_at IS NOT NULL THEN 1 ELSE 0 END), 0) AS checked_in_count,
			COALESCE(SUM(CASE WHEN vp.checked_out_at IS NOT NULL THEN 1 ELSE 0 END), 0) AS checked_out_count,
			COALESCE(SUM(CASE
				WHEN (vp.checked_out_at IS NOT NULL AND vp.checked_out_at > vp.valid_until)
					OR (vp.checked_in_at IS NOT NULL AND vp.checked_out_at IS NULL AND vp.status = 'checked_in' AND (vp.valid_until < ? OR vp.checked_in_at + make_interval(hours => ?) < ?))
				THEN 1 ELSE 0 END), 0) AS overstay_count
		FROM visitor_passes vp
		WHERE vp.valid_from >= ? AND vp.valid_from <= ?`
	if err := r.db.Raw(passSQL, now, maxStayHours, now, startDate, endDate).Scan(&row).Error; err != nil {
		return row, err
	}

	var denied int64
	if err := r.db.Raw(`SELECT COUNT(id) FROM visitor_logs WHERE action = 'denied' AND at >= ? AND at <= ?`, startDate, endDate).Scan(&denied).Error; err == nil {
		row.DeniedScans = int(denied)
	}
	return row, nil
}

// YearlyReportService builds consolidated multi-section annual school reports.
type YearlyReportService struct {
	repo         YearlyReportRepository
	meritSvc     *MeritService
	analyticsSvc *AnalyticsService
	cfg          YearlyReportConfig
	mu           sync.Mutex
	nowFn        func() time.Time
}

// NewYearlyReportService constructs a YearlyReportService reusing MeritService and AnalyticsService.
func NewYearlyReportService(repo YearlyReportRepository, meritSvc *MeritService, analyticsSvc *AnalyticsService, cfg YearlyReportConfig) *YearlyReportService {
	if cfg.CacheTTL <= 0 {
		cfg.CacheTTL = DefaultYearlyCacheSeconds * time.Second
	}
	if cfg.AttendanceThreshold <= 0 {
		cfg.AttendanceThreshold = DefaultYearlyAttendanceThreshold
	}
	if cfg.SchoolName == "" {
		cfg.SchoolName = DefaultTranscriptSchoolName
	}
	if cfg.SchoolAddress == "" {
		cfg.SchoolAddress = DefaultTranscriptSchoolAddress
	}
	if cfg.PrincipalName == "" {
		cfg.PrincipalName = DefaultTranscriptPrincipalName
	}
	return &YearlyReportService{
		repo:         repo,
		meritSvc:     meritSvc,
		analyticsSvc: analyticsSvc,
		cfg:          cfg,
		nowFn:        time.Now,
	}
}

func parseSessionBounds(session string) (startYear, endYear int, startDate, endDate time.Time, err error) {
	trimmed := strings.TrimSpace(session)
	if trimmed == "" {
		return 0, 0, time.Time{}, time.Time{}, ErrYearlySessionRequired
	}
	if len(trimmed) > 30 || strings.ContainsAny(trimmed, ";\n\r\t") {
		return 0, 0, time.Time{}, time.Time{}, ErrYearlyInvalidSession
	}

	matches := yearTokenRegex.FindAllString(trimmed, -1)
	if len(matches) == 0 {
		return 0, 0, time.Time{}, time.Time{}, fmt.Errorf("%w: session %q must include a 4-digit year", ErrYearlyInvalidSession, trimmed)
	}

	startYear, _ = strconv.Atoi(matches[0])
	endYear = startYear
	if len(matches) > 1 {
		if y2, convErr := strconv.Atoi(matches[len(matches)-1]); convErr == nil && y2 >= startYear {
			endYear = y2
		}
	}

	startDate = time.Date(startYear, 1, 1, 0, 0, 0, 0, time.UTC)
	endDate = time.Date(endYear, 12, 31, 23, 59, 59, 999999999, time.UTC)
	return startYear, endYear, startDate, endDate, nil
}

// GetLookups returns all distinct academic sessions known across exams, fees, attendance, and reports.
func (s *YearlyReportService) GetLookups() (*YearlyLookupsResponse, error) {
	sessions, err := s.repo.GetDistinctSessions()
	if err != nil {
		return nil, err
	}
	curYear := strconv.Itoa(s.nowFn().Year())
	if len(sessions) == 0 {
		sessions = []string{curYear}
	}
	return &YearlyLookupsResponse{
		Sessions:       sessions,
		DefaultSession: sessions[0],
	}, nil
}

// GetHistory lists recently generated yearly report snapshots.
func (s *YearlyReportService) GetHistory(limit int) ([]YearlyReportHistoryItem, error) {
	records, err := s.repo.ListSnapshots(limit)
	if err != nil {
		return nil, err
	}
	items := make([]YearlyReportHistoryItem, 0, len(records))
	for _, rec := range records {
		items = append(items, YearlyReportHistoryItem{
			ID:          rec.ID,
			Session:     rec.Session,
			GeneratedBy: rec.GeneratedBy,
			GeneratedAt: rec.GeneratedAt,
			DataHash:    rec.DataHash,
			Status:      rec.Status,
		})
	}
	return items, nil
}

// GetSnapshotByID loads a persisted historical snapshot by ID.
func (s *YearlyReportService) GetSnapshotByID(id uint) (*YearlyReportData, error) {
	rec, err := s.repo.GetSnapshotByID(id)
	if err != nil {
		return nil, err
	}
	var payload YearlyReportData
	if err := json.Unmarshal([]byte(rec.SnapshotJSON), &payload); err != nil {
		return nil, fmt.Errorf("failed to decode yearly report snapshot %d: %w", id, err)
	}
	payload.ReportID = rec.ID
	payload.GeneratedAt = rec.GeneratedAt
	payload.DataHash = rec.DataHash
	payload.Cached = true
	return &payload, nil
}

// GetReport builds (or returns within 1-minute cache unless force=true) the consolidated annual school report.
func (s *YearlyReportService) GetReport(session string, force bool, generatedBy uint) (*YearlyReportData, error) {
	startYear, endYear, startDate, endDate, err := parseSessionBounds(session)
	if err != nil {
		return nil, err
	}
	cleanSession := strings.TrimSpace(session)

	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.nowFn()
	if !force {
		latest, err := s.repo.GetLatestSnapshot(cleanSession)
		if err != nil {
			return nil, err
		}
		if latest != nil && now.Sub(latest.GeneratedAt) <= s.cfg.CacheTTL && strings.TrimSpace(latest.SnapshotJSON) != "" {
			var cachedData YearlyReportData
			if err := json.Unmarshal([]byte(latest.SnapshotJSON), &cachedData); err == nil {
				cachedData.ReportID = latest.ID
				cachedData.GeneratedAt = latest.GeneratedAt
				cachedData.DataHash = latest.DataHash
				cachedData.Cached = true
				return &cachedData, nil
			}
		}
	}

	enrollmentSec, err := s.buildEnrollmentSection(endYear, startYear)
	if err != nil {
		return nil, err
	}

	attendanceSec, err := s.buildAttendanceSection(startDate, endDate)
	if err != nil {
		return nil, err
	}

	academicsSec, err := s.buildAcademicsSection(cleanSession)
	if err != nil {
		return nil, err
	}

	feesSec, err := s.buildFeesSection(startYear, endYear)
	if err != nil {
		return nil, err
	}

	commsSec, err := s.buildCommsSafetySection(startDate, endDate, now)
	if err != nil {
		return nil, err
	}

	emptyReport := !enrollmentSec.HasData && !attendanceSec.HasData && !academicsSec.HasData && !feesSec.HasData && !commsSec.HasData

	report := &YearlyReportData{
		Session:     cleanSession,
		GeneratedAt: now,
		Cached:      false,
		EmptyReport: emptyReport,
		Cover: YearlyCoverMetadata{
			SchoolName:     s.cfg.SchoolName,
			SchoolAddress:  s.cfg.SchoolAddress,
			SchoolLogoPath: s.cfg.SchoolLogoPath,
			PrincipalName:  s.cfg.PrincipalName,
			Session:        cleanSession,
			GeneratedAt:    now,
			TimeZone:       s.cfg.TimeZone,
		},
		Enrollment:  enrollmentSec,
		Attendance:  attendanceSec,
		Academics:   academicsSec,
		Fees:        feesSec,
		CommsSafety: commsSec,
	}

	report.Highlights = buildYearlyHighlights(report)

	rawBytes, err := json.Marshal(report)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal yearly report snapshot: %w", err)
	}
	hashBytes := sha256.Sum256(rawBytes)
	report.DataHash = hex.EncodeToString(hashBytes[:])

	rec := &models.YearlyReport{
		Session:      cleanSession,
		GeneratedBy:  generatedBy,
		GeneratedAt:  now,
		DataHash:     report.DataHash,
		SnapshotJSON: string(rawBytes),
		Status:       models.YearlyReportStatusGenerated,
	}
	if err := s.repo.SaveSnapshot(rec); err != nil {
		return nil, err
	}
	report.ReportID = rec.ID

	return report, nil
}

func (s *YearlyReportService) buildEnrollmentSection(endYear, startYear int) (EnrollmentSection, error) {
	rows, err := s.repo.GetEnrollmentAggs(endYear, startYear)
	if err != nil {
		return EnrollmentSection{}, err
	}
	if len(rows) == 0 {
		return EnrollmentSection{HasData: false, Note: "No enrollment records available"}, nil
	}

	sec := EnrollmentSection{HasData: true}
	classMap := make(map[uint]*ClassEnrollmentItem)
	classOrder := make([]uint, 0)
	sectionSeen := make(map[uint]map[uint]struct{})
	var maleTotal, femaleTotal, otherTotal int

	for _, r := range rows {
		sec.TotalStudents += r.Total
		sec.NewAdmissions += r.NewAdmissions
		maleTotal += r.MaleCount
		femaleTotal += r.FemaleCount
		otherTotal += r.OtherCount

		clsItem, exists := classMap[r.ClassID]
		if !exists {
			clsItem = &ClassEnrollmentItem{
				ClassID:   r.ClassID,
				ClassName: r.ClassName,
			}
			classMap[r.ClassID] = clsItem
			classOrder = append(classOrder, r.ClassID)
			sectionSeen[r.ClassID] = make(map[uint]struct{})
		}
		clsItem.TotalStudents += r.Total
		clsItem.MaleCount += r.MaleCount
		clsItem.FemaleCount += r.FemaleCount
		clsItem.OtherCount += r.OtherCount
		clsItem.NewAdmissions += r.NewAdmissions
		if r.SectionID > 0 {
			sectionSeen[r.ClassID][r.SectionID] = struct{}{}
		}

		sec.BySection = append(sec.BySection, SectionEnrollmentItem{
			ClassName:     r.ClassName,
			SectionName:   r.SectionName,
			TotalStudents: r.Total,
			MaleCount:     r.MaleCount,
			FemaleCount:   r.FemaleCount,
			OtherCount:    r.OtherCount,
			NewAdmissions: r.NewAdmissions,
		})
	}

	if sec.TotalStudents == 0 {
		return EnrollmentSection{HasData: false, Note: "No enrollment records available"}, nil
	}

	sec.TotalClasses = len(classOrder)
	for _, cid := range classOrder {
		c := classMap[cid]
		c.SectionCount = len(sectionSeen[cid])
		if c.SectionCount == 0 {
			c.SectionCount = 1
		}
		c.SharePercent = RoundTo2(float64(c.TotalStudents) * 100.0 / float64(sec.TotalStudents))
		sec.ByClass = append(sec.ByClass, *c)
	}
	sort.Slice(sec.ByClass, func(i, j int) bool {
		return sec.ByClass[i].ClassName < sec.ByClass[j].ClassName
	})

	sec.GenderSplit = []GenderCountItem{
		{Gender: "Male", Count: maleTotal, Percentage: RoundTo2(float64(maleTotal) * 100.0 / float64(sec.TotalStudents))},
		{Gender: "Female", Count: femaleTotal, Percentage: RoundTo2(float64(femaleTotal) * 100.0 / float64(sec.TotalStudents))},
	}
	if otherTotal > 0 {
		sec.GenderSplit = append(sec.GenderSplit, GenderCountItem{
			Gender:     "Other / Unspecified",
			Count:      otherTotal,
			Percentage: RoundTo2(float64(otherTotal) * 100.0 / float64(sec.TotalStudents)),
		})
	}

	return sec, nil
}

func (s *YearlyReportService) buildAttendanceSection(startDate, endDate time.Time) (AttendanceSection, error) {
	overall, months, byClass, below, err := s.repo.GetAttendanceAggs(startDate, endDate, s.cfg.TimeZone, s.cfg.AttendanceThreshold)
	if err != nil {
		return AttendanceSection{}, err
	}
	if overall.TotalRecords == 0 {
		return AttendanceSection{
			HasData:          false,
			ThresholdPercent: s.cfg.AttendanceThreshold,
			Note:             "No attendance records available for this session",
		}, nil
	}

	presentOrLate := overall.PresentCount + overall.LateCount
	sec := AttendanceSection{
		HasData:           true,
		ThresholdPercent:  s.cfg.AttendanceThreshold,
		TotalRecords:      overall.TotalRecords,
		PresentCount:      overall.PresentCount,
		LateCount:         overall.LateCount,
		AbsentCount:       overall.AbsentCount,
		SchoolAverageRate: RoundTo2(float64(presentOrLate) * 100.0 / float64(overall.TotalRecords)),
		QRCheckInCount:    overall.QRCheckInCount,
	}

	if overall.QRCheckInCount > 0 && overall.AvgQRArrival != nil && *overall.AvgQRArrival >= 0 {
		sec.QRAvgArrivalTime = formatSecondsOfDay(*overall.AvgQRArrival)
	}

	for _, m := range months {
		rate := 0.0
		if m.Total > 0 {
			rate = RoundTo2(float64(m.Present+m.Late) * 100.0 / float64(m.Total))
		}
		monthName := monthShortLabel(m.Month)
		sec.MonthlyTrend = append(sec.MonthlyTrend, MonthlyAttendanceItem{
			Year:    m.Year,
			Month:   m.Month,
			Label:   fmt.Sprintf("%s %d", monthName, m.Year),
			Total:   m.Total,
			Present: m.Present,
			Late:    m.Late,
			Absent:  m.Absent,
			Rate:    rate,
		})
	}

	for _, c := range byClass {
		rate := 0.0
		if c.TotalRecords > 0 {
			rate = RoundTo2(float64(c.PresentOrLat) * 100.0 / float64(c.TotalRecords))
		}
		sec.ByClass = append(sec.ByClass, ClassAttendanceItem{
			ClassID:      c.ClassID,
			ClassName:    c.ClassName,
			TotalRecords: c.TotalRecords,
			AvgRate:      rate,
		})
	}

	sec.Below75Count = len(below)
	for _, b := range below {
		rate := 0.0
		if b.TotalDays > 0 {
			rate = RoundTo2(float64(b.PresentDays) * 100.0 / float64(b.TotalDays))
		}
		sec.Below75Students = append(sec.Below75Students, BelowThresholdStudent{
			StudentID:   b.StudentID,
			Name:        b.Name,
			RollNumber:  b.RollNumber,
			ClassName:   b.ClassName,
			SectionName: b.SectionName,
			TotalDays:   b.TotalDays,
			PresentDays: b.PresentDays,
			Rate:        rate,
		})
	}

	return sec, nil
}

func (s *YearlyReportService) buildAcademicsSection(session string) (AcademicsSection, error) {
	classes, err := s.repo.ListClassesInSession(session)
	if err != nil {
		return AcademicsSection{}, err
	}
	if len(classes) == 0 || s.analyticsSvc == nil || s.meritSvc == nil {
		return AcademicsSection{HasData: false, Note: "No exam results available for this session"}, nil
	}

	pubKeys, err := s.repo.ListPublishedMeritKeys(session)
	if err != nil {
		return AcademicsSection{}, err
	}
	publishedMap := choosePreferredPublishedExamByClass(pubKeys)

	sec := AcademicsSection{}
	var weightedGPASum float64

	type subjectAgg struct {
		Name        string
		Code        string
		Appeared    int
		Passed      int
		WeightedPct float64
	}
	subjMap := make(map[string]*subjectAgg)
	gradeCounts := make(map[string]int)
	gpaCounts := make(map[string]int)
	var gradeOrder, gpaOrder []string

	for _, cls := range classes {
		ov, err := s.analyticsSvc.GetOverview(cls.ID, session, MeritExamTypeAll, 0)
		if err != nil || ov == nil || !ov.HasData {
			continue
		}

		sec.ClassesEvaluated++
		sec.TotalAppeared += ov.Appeared
		sec.TotalPassed += ov.Passed
		sec.TotalFailed += ov.Failed
		weightedGPASum += ov.AvgGPA * float64(ov.Appeared)

		sec.ClassResults = append(sec.ClassResults, ClassAcademicSummary{
			ClassID:       cls.ID,
			ClassName:     cls.Name,
			HasData:       true,
			Appeared:      ov.Appeared,
			Passed:        ov.Passed,
			Failed:        ov.Failed,
			PassRate:      ov.PassRate,
			AvgGPA:        ov.AvgGPA,
			AvgPercentage: ov.AvgPercentage,
		})

		if subRes, subErr := s.analyticsSvc.GetSubjects(cls.ID, session, MeritExamTypeAll, 0); subErr == nil && subRes != nil && subRes.HasData {
			for _, item := range subRes.Subjects {
				key := strings.ToLower(strings.TrimSpace(item.SubjectName))
				agg, exists := subjMap[key]
				if !exists {
					agg = &subjectAgg{Name: item.SubjectName, Code: item.SubjectCode}
					subjMap[key] = agg
				}
				agg.Appeared += item.Appeared
				agg.Passed += item.Passed
				agg.WeightedPct += item.AvgPercentage * float64(item.Appeared)
			}
		}

		if distRes, distErr := s.analyticsSvc.GetDistribution(cls.ID, session, MeritExamTypeAll, 0); distErr == nil && distRes != nil && distRes.HasData {
			for _, b := range distRes.GradeDistribution {
				if _, seen := gradeCounts[b.Label]; !seen {
					gradeOrder = append(gradeOrder, b.Label)
				}
				gradeCounts[b.Label] += b.Count
			}
			for _, b := range distRes.GPABuckets {
				if _, seen := gpaCounts[b.Label]; !seen {
					gpaOrder = append(gpaOrder, b.Label)
				}
				gpaCounts[b.Label] += b.Count
			}
		}

		// Toppers come ONLY from published merit lists
		if pubExamType, isPub := publishedMap[cls.ID]; isPub {
			meritRes, mErr := s.meritSvc.GetMeritList(cls.ID, session, pubExamType, 0)
			if mErr == nil && meritRes != nil && meritRes.Publication.Published {
				sec.PublishedMeritCount++
				for _, top := range meritRes.Toppers {
					sec.PublishedToppers = append(sec.PublishedToppers, PublishedClassTopper{
						ClassID:    cls.ID,
						ClassName:  cls.Name,
						ExamType:   ExamTypeLabel(pubExamType),
						ClassRank:  top.ClassRank,
						Name:       top.Name,
						RollNumber: top.RollNumber,
						Section:    top.SectionName,
						TotalMarks: top.TotalMarks,
						Percentage: top.Percentage,
						GPA:        top.GPA,
						Grade:      top.Grade,
						IsTie:      top.IsTie,
					})
				}
			}
		}
	}

	if sec.TotalAppeared == 0 {
		return AcademicsSection{HasData: false, Note: "No exam results available for this session"}, nil
	}

	sec.HasData = true
	sec.OverallPassRate = RoundTo2(float64(sec.TotalPassed) * 100.0 / float64(sec.TotalAppeared))
	sec.OverallAvgGPA = RoundTo2(weightedGPASum / float64(sec.TotalAppeared))

	for _, agg := range subjMap {
		if agg.Appeared == 0 {
			continue
		}
		sec.SubjectAverages = append(sec.SubjectAverages, SchoolSubjectAverage{
			SubjectName:   agg.Name,
			SubjectCode:   agg.Code,
			Appeared:      agg.Appeared,
			Passed:        agg.Passed,
			PassRate:      RoundTo2(float64(agg.Passed) * 100.0 / float64(agg.Appeared)),
			AvgPercentage: RoundTo2(agg.WeightedPct / float64(agg.Appeared)),
		})
	}
	sort.Slice(sec.SubjectAverages, func(i, j int) bool {
		if sec.SubjectAverages[i].AvgPercentage != sec.SubjectAverages[j].AvgPercentage {
			return sec.SubjectAverages[i].AvgPercentage > sec.SubjectAverages[j].AvgPercentage
		}
		return sec.SubjectAverages[i].SubjectName < sec.SubjectAverages[j].SubjectName
	})

	for _, label := range gradeOrder {
		cnt := gradeCounts[label]
		sec.GradeDistribution = append(sec.GradeDistribution, DistributionBucket{
			Label:      label,
			Count:      cnt,
			Percentage: RoundTo2(float64(cnt) * 100.0 / float64(sec.TotalAppeared)),
		})
	}
	for _, label := range gpaOrder {
		cnt := gpaCounts[label]
		sec.GPABuckets = append(sec.GPABuckets, DistributionBucket{
			Label:      label,
			Count:      cnt,
			Percentage: RoundTo2(float64(cnt) * 100.0 / float64(sec.TotalAppeared)),
		})
	}

	return sec, nil
}

func choosePreferredPublishedExamByClass(keys []PublishedMeritKey) map[uint]string {
	priority := map[string]int{
		models.ExamTypeFinal:     4,
		MeritExamTypeAll:         3,
		models.ExamTypeTerm:      2,
		models.ExamTypeClassTest: 1,
	}
	best := make(map[uint]string)
	for _, k := range keys {
		cur, exists := best[k.ClassID]
		if !exists || priority[k.ExamType] > priority[cur] {
			best[k.ClassID] = k.ExamType
		}
	}
	return best
}

func (s *YearlyReportService) buildFeesSection(startYear, endYear int) (FeesSection, error) {
	totals, months, dueStudentsCount, topDue, err := s.repo.GetFeeAggs(startYear, endYear)
	if err != nil {
		return FeesSection{}, err
	}
	if totals.TotalInvoices == 0 {
		return FeesSection{HasData: false, Note: "No fee records available for this session"}, nil
	}

	billed := RoundTo2(totals.TotalBilled)
	collected := RoundTo2(totals.TotalCollected)
	due := RoundTo2(billed - collected)
	if due < 0 {
		due = 0
	}
	rate := 0.0
	if billed > 0 {
		rate = RoundTo2(collected * 100.0 / billed)
	}

	sec := FeesSection{
		HasData:          true,
		TotalInvoices:    totals.TotalInvoices,
		PaidInvoices:     totals.PaidInvoices,
		PartialInvoices:  totals.PartialInvoices,
		DueInvoices:      totals.DueInvoices,
		TotalBilled:      billed,
		TotalCollected:   collected,
		TotalDue:         due,
		CollectionRate:   rate,
		DueStudentsCount: dueStudentsCount,
	}

	for _, m := range months {
		mDue := RoundTo2(m.Billed - m.Collected)
		if mDue < 0 {
			mDue = 0
		}
		mRate := 0.0
		if m.Billed > 0 {
			mRate = RoundTo2(m.Collected * 100.0 / m.Billed)
		}
		sec.MonthlyBreakdown = append(sec.MonthlyBreakdown, MonthlyFeeItem{
			Month:          m.Month,
			Label:          monthShortLabel(m.Month),
			Billed:         RoundTo2(m.Billed),
			Collected:      RoundTo2(m.Collected),
			Due:            mDue,
			CollectionRate: mRate,
		})
	}

	for _, d := range topDue {
		sec.TopDueStudents = append(sec.TopDueStudents, DueStudentSummary{
			StudentID:   d.StudentID,
			Name:        d.Name,
			RollNumber:  d.RollNumber,
			ClassName:   d.ClassName,
			SectionName: d.SectionName,
			Billed:      RoundTo2(d.Billed),
			Paid:        RoundTo2(d.Paid),
			Due:         RoundTo2(d.Due),
		})
	}

	return sec, nil
}

func (s *YearlyReportService) buildCommsSafetySection(startDate, endDate, now time.Time) (CommsSafetySection, error) {
	alerts, err := s.repo.GetAlertAggs(startDate, endDate)
	if err != nil {
		return CommsSafetySection{}, err
	}
	visitors, err := s.repo.GetVisitorAggs(startDate, endDate, now, s.cfg.MaxStayHours)
	if err != nil {
		return CommsSafetySection{}, err
	}

	sec := CommsSafetySection{}
	typeTotals := make(map[string]int)
	statusTotals := make(map[string]int)
	var typeOrder, statusOrder []string

	for _, a := range alerts {
		sec.TotalAlerts += a.Count
		if a.Status == models.AlertStatusSent {
			sec.AlertsSent += a.Count
		} else if a.Status == models.AlertStatusFailed {
			sec.AlertsFailed += a.Count
		}
		if _, ok := typeTotals[a.Type]; !ok {
			typeOrder = append(typeOrder, a.Type)
		}
		typeTotals[a.Type] += a.Count
		if _, ok := statusTotals[a.Status]; !ok {
			statusOrder = append(statusOrder, a.Status)
		}
		statusTotals[a.Status] += a.Count
	}

	for _, k := range typeOrder {
		sec.AlertsByType = append(sec.AlertsByType, CountBreakdownItem{
			Key:   k,
			Label: humanizeKey(k),
			Count: typeTotals[k],
		})
	}
	for _, k := range statusOrder {
		sec.AlertsByStatus = append(sec.AlertsByStatus, CountBreakdownItem{
			Key:   k,
			Label: humanizeKey(k),
			Count: statusTotals[k],
		})
	}

	sec.HasAlerts = sec.TotalAlerts > 0
	sec.TotalPasses = visitors.TotalPasses
	sec.CheckedInCount = visitors.CheckedInCount
	sec.CheckedOutCount = visitors.CheckedOutCount
	sec.OverstayCount = visitors.OverstayCount
	sec.DeniedScans = visitors.DeniedScans
	sec.HasVisitors = visitors.TotalPasses > 0 || visitors.DeniedScans > 0

	sec.HasData = sec.HasAlerts || sec.HasVisitors
	if !sec.HasData {
		sec.Note = "No alerts or visitor gate records available for this session"
	}
	return sec, nil
}

// buildYearlyHighlights derives 5-8 factual highlights solely from real non-zero metrics in the snapshot.
func buildYearlyHighlights(r *YearlyReportData) []string {
	var highlights []string

	if r.Enrollment.HasData && r.Enrollment.TotalStudents > 0 {
		msg := fmt.Sprintf("Active student enrollment totaled %d across %d class(es)", r.Enrollment.TotalStudents, r.Enrollment.TotalClasses)
		if r.Enrollment.NewAdmissions > 0 {
			msg += fmt.Sprintf(", with %d new admission(s) recorded for session %s", r.Enrollment.NewAdmissions, r.Session)
		}
		msg += "."
		highlights = append(highlights, msg)
	}

	if r.Attendance.HasData && r.Attendance.TotalRecords > 0 {
		msg := fmt.Sprintf("School-wide attendance averaged %.2f%% across %d recorded student-day entries", r.Attendance.SchoolAverageRate, r.Attendance.TotalRecords)
		if r.Attendance.Below75Count > 0 {
			msg += fmt.Sprintf(", while %d student(s) remained below %.0f%% attendance", r.Attendance.Below75Count, r.Attendance.ThresholdPercent)
		}
		msg += "."
		highlights = append(highlights, msg)

		if r.Attendance.QRCheckInCount > 0 && r.Attendance.QRAvgArrivalTime != "" {
			highlights = append(highlights, fmt.Sprintf("QR gate check-ins logged %d verified arrival(s) with an average arrival time of %s.", r.Attendance.QRCheckInCount, r.Attendance.QRAvgArrivalTime))
		}
	}

	if r.Academics.HasData && r.Academics.TotalAppeared > 0 {
		highlights = append(highlights, fmt.Sprintf("Academic evaluations across %d class(es) covered %d appeared entries, achieving a %.2f%% overall pass rate and %.2f average GPA.", r.Academics.ClassesEvaluated, r.Academics.TotalAppeared, r.Academics.OverallPassRate, r.Academics.OverallAvgGPA))

		if len(r.Academics.SubjectAverages) >= 2 {
			topSubj := r.Academics.SubjectAverages[0]
			hardSubj := r.Academics.SubjectAverages[len(r.Academics.SubjectAverages)-1]
			highlights = append(highlights, fmt.Sprintf("Subject performance peaked in %s (%.2f%% average), whereas %s recorded the lowest average at %.2f%%.", topSubj.SubjectName, topSubj.AvgPercentage, hardSubj.SubjectName, hardSubj.AvgPercentage))
		} else if len(r.Academics.SubjectAverages) == 1 {
			only := r.Academics.SubjectAverages[0]
			highlights = append(highlights, fmt.Sprintf("Evaluated subject %s averaged %.2f%% with a %.2f%% pass rate.", only.SubjectName, only.AvgPercentage, only.PassRate))
		}

		if len(r.Academics.PublishedToppers) > 0 {
			top := r.Academics.PublishedToppers[0]
			highlights = append(highlights, fmt.Sprintf("Published merit rankings across %d class(es) featured %s (%s) leading %s with GPA %.2f (%.2f%%).", r.Academics.PublishedMeritCount, top.Name, top.RollNumber, top.ClassName, top.GPA, top.Percentage))
		}
	}

	if r.Fees.HasData && r.Fees.TotalInvoices > 0 {
		msg := fmt.Sprintf("Fee collection reached %.2f%% (%.2f collected out of %.2f billed across %d invoice(s))", r.Fees.CollectionRate, r.Fees.TotalCollected, r.Fees.TotalBilled, r.Fees.TotalInvoices)
		if r.Fees.DueStudentsCount > 0 {
			msg += fmt.Sprintf(", leaving %.2f due across %d student(s)", r.Fees.TotalDue, r.Fees.DueStudentsCount)
		}
		msg += "."
		highlights = append(highlights, msg)
	}

	if r.CommsSafety.HasData {
		var parts []string
		if r.CommsSafety.HasAlerts {
			parts = append(parts, fmt.Sprintf("%d parent alert(s) logged (%d sent)", r.CommsSafety.TotalAlerts, r.CommsSafety.AlertsSent))
		}
		if r.CommsSafety.HasVisitors {
			parts = append(parts, fmt.Sprintf("%d visitor gate pass(es) issued (%d overstay flag(s))", r.CommsSafety.TotalPasses, r.CommsSafety.OverstayCount))
		}
		if len(parts) > 0 {
			highlights = append(highlights, "Communication and campus gate logs recorded "+strings.Join(parts, " and ")+".")
		}
	}

	if len(highlights) > 8 {
		highlights = highlights[:8]
	}
	return highlights
}

func formatSecondsOfDay(secs float64) string {
	total := int(secs + 0.5)
	if total < 0 {
		total = 0
	}
	total = total % 86400
	h := total / 3600
	m := (total % 3600) / 60
	t := time.Date(2000, 1, 1, h, m, 0, 0, time.UTC)
	return t.Format("03:04 PM")
}

func monthShortLabel(m int) string {
	if m < 1 || m > 12 {
		return fmt.Sprintf("M%d", m)
	}
	return time.Month(m).String()[:3]
}

func humanizeKey(s string) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "_", " "))
	if s == "" {
		return "Unknown"
	}
	parts := strings.Fields(s)
	for i, p := range parts {
		parts[i] = strings.ToUpper(p[:1]) + strings.ToLower(p[1:])
	}
	return strings.Join(parts, " ")
}
