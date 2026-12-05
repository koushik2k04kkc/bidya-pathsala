package services

import (
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/user/vidya-pathsala/internal/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrEngageForbidden = errors.New("forbidden: teacher is not assigned to this class")
)

type CalendarDayTile struct {
	Date     string `json:"date"`
	DayLabel string `json:"day_label"`
	Status   string `json:"status"` // present | late | absent | no_school | pending
}

type EarnedBadgeView struct {
	Code        string    `json:"code"`
	Name        string    `json:"name"`
	Emoji       string    `json:"emoji"`
	Description string    `json:"description"`
	Rule        string    `json:"rule"`
	PeriodKey   string    `json:"period_key"`
	AwardedAt   time.Time `json:"awarded_at"`
}

type BadgeCatalogItemView struct {
	BadgeDefinition
	Earned      bool       `json:"earned"`
	AwardedAt   *time.Time `json:"awarded_at,omitempty"`
	EarnedCount int        `json:"earned_count"`
}

type NextBadgeProgress struct {
	Code      string `json:"code"`
	Name      string `json:"name"`
	Emoji     string `json:"emoji"`
	Current   int    `json:"current"`
	Target    int    `json:"target"`
	Remaining int    `json:"remaining"`
	Percent   int    `json:"percent"`
}

type EngageMeResponse struct {
	StudentID       uint                   `json:"student_id"`
	StudentName     string                 `json:"student_name"`
	ClassName       string                 `json:"class_name"`
	CurrentStreak   int                    `json:"current_streak"`
	LongestStreak   int                    `json:"longest_streak"`
	BoardOptedIn    bool                   `json:"board_opted_in"`
	Calendar        []CalendarDayTile      `json:"calendar"`
	BadgesEarned    []EarnedBadgeView      `json:"badges_earned"`
	NextBadge       *NextBadgeProgress     `json:"next_badge,omitempty"`
	MonthlyQRCount  int                    `json:"monthly_early_bird_count"`
	TimeZone        string                 `json:"time_zone"`
	LastEvaluatedAt time.Time              `json:"last_evaluated_at"`
}

// StreakBoardEntry contains ONLY non-sensitive public streak board fields (never marks, absences, or percentages).
type StreakBoardEntry struct {
	Rank          int    `json:"rank"`
	StudentID     uint   `json:"student_id"`
	Name          string `json:"name"`
	CurrentStreak int    `json:"current_streak"`
	BadgeCount    int    `json:"badge_count"`
	IsMe          bool   `json:"is_me"`
}

type StreakBoardResponse struct {
	ClassID      uint               `json:"class_id"`
	ClassName    string             `json:"class_name"`
	ViewerOptedIn bool              `json:"viewer_opted_in"`
	Entries      []StreakBoardEntry `json:"entries"`
}

type BadgeTypeSummary struct {
	BadgeCode string `json:"badge_code"`
	Name      string `json:"name"`
	Emoji     string `json:"emoji"`
	Count     int    `json:"count"`
}

type StreakBrokeItem struct {
	StudentID   uint   `json:"student_id"`
	Name        string `json:"name"`
	RollNumber  string `json:"roll_number"`
	ClassName   string `json:"class_name"`
	PriorStreak int    `json:"prior_streak"`
}

type EngageOverviewResponse struct {
	ClassID             uint               `json:"class_id,omitempty"`
	Classes             []models.Class     `json:"classes"`
	TotalStudents       int                `json:"total_students"`
	AverageStreak       float64            `json:"average_streak"`
	TotalBadgesAwarded  int                `json:"total_badges_awarded"`
	BadgesByType        []BadgeTypeSummary `json:"badges_by_type"`
	StreakBrokeCount    int                `json:"streak_broke_count"`
	StreakBrokeStudents []StreakBrokeItem  `json:"streak_broke_students"`
}

type StreakEvalResult struct {
	CurrentStreak       int
	LongestStreak       int
	StreakBrokeThisWeek bool
	PriorBrokenStreak   int
}

type TopImproverCandidate struct {
	StudentID uint
	PrevAvg   float64
	CurrAvg   float64
	Gain      float64
}

type ComebackEvalResult struct {
	Qualified    bool
	PriorSchool  int
	PriorAtt     int
	RecentSchool int
	RecentAtt    int
}

// EngageRepository abstracts SQL streak/badge queries and awards persistence for unit testing.
type EngageRepository interface {
	GetStudentByUserID(userID uint) (*models.Student, error)
	ListAllActiveStudents(classID uint) ([]models.Student, error)
	ListClassesForViewer(role string, userID uint) ([]models.Class, error)
	IsTeacherAssignedToClass(userID, classID uint) (bool, error)
	ComputeStudentStreak(studentID uint, todayLocal time.Time, cfg EngageConfig) (StreakEvalResult, error)
	GetCalendarTiles(studentID uint, todayLocal time.Time, days int, cfg EngageConfig) ([]CalendarDayTile, error)
	FindPerfectMonths(studentID uint, todayLocal time.Time, cfg EngageConfig) ([]string, error)
	FindEarlyBirdMonths(studentID uint, nowUTC time.Time, cfg EngageConfig) ([]string, int, error)
	EvaluateComeback(studentID uint, todayLocal time.Time, cfg EngageConfig) (ComebackEvalResult, error)
	FindClassExamPairImprovers(classID uint, todayLocal time.Time) (periodKey string, candidates []TopImproverCandidate, err error)
	AwardBadgeIdempotent(studentID uint, badgeCode, periodKey string, awardedAt time.Time) (bool, error)
	ListStudentBadges(studentID uint) ([]models.StudentBadge, error)
	GetBoardOptIn(studentID uint) (bool, error)
	SetBoardOptIn(studentID uint, optedIn bool, now time.Time) error
	ListClassOptedInStudents(classID uint) ([]models.Student, map[uint]int, error)
	CountBadgesByType(classID uint, assignedClassIDs []uint) (map[string]int, int, error)
}

type GORGEngageRepository struct {
	db *gorm.DB
}

func NewGORGEngageRepository(db *gorm.DB) *GORGEngageRepository {
	return &GORGEngageRepository{db: db}
}

func (r *GORGEngageRepository) GetStudentByUserID(userID uint) (*models.Student, error) {
	var st models.Student
	err := r.db.Preload("User").Preload("Class").Preload("Section").
		Where("user_id = ? AND deleted_at IS NULL", userID).
		First(&st).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrStudentNotFound
	}
	return &st, err
}

func (r *GORGEngageRepository) ListAllActiveStudents(classID uint) ([]models.Student, error) {
	q := r.db.Preload("User").Preload("Class").
		Joins("JOIN users ON users.id = students.user_id AND users.deleted_at IS NULL AND users.is_active = TRUE").
		Where("students.deleted_at IS NULL")
	if classID > 0 {
		q = q.Where("students.class_id = ?", classID)
	}
	var list []models.Student
	err := q.Order("students.id ASC").Find(&list).Error
	return list, err
}

func (r *GORGEngageRepository) ListClassesForViewer(role string, userID uint) ([]models.Class, error) {
	if role == models.RoleAdmin {
		var classes []models.Class
		err := r.db.Where("deleted_at IS NULL").Order("name ASC").Find(&classes).Error
		return classes, err
	}
	var classes []models.Class
	err := r.db.Model(&models.Class{}).
		Joins("JOIN teacher_subjects ts ON ts.class_id = classes.id").
		Joins("JOIN teachers t ON t.id = ts.teacher_id AND t.deleted_at IS NULL").
		Where("classes.deleted_at IS NULL AND t.user_id = ?", userID).
		Distinct("classes.id, classes.name, classes.created_at, classes.updated_at, classes.deleted_at").
		Order("classes.name ASC").
		Find(&classes).Error
	return classes, err
}

func (r *GORGEngageRepository) IsTeacherAssignedToClass(userID, classID uint) (bool, error) {
	var count int64
	err := r.db.Table("teacher_subjects ts").
		Joins("JOIN teachers t ON t.id = ts.teacher_id AND t.deleted_at IS NULL").
		Where("t.user_id = ? AND ts.class_id = ?", userID, classID).
		Count(&count).Error
	return count > 0, err
}

// ComputeStudentStreak uses PostgreSQL CTE Gaps-and-Islands over school days (>= minCoverage active students)
// without loading raw attendance history into Go memory.
func (r *GORGEngageRepository) ComputeStudentStreak(studentID uint, todayLocal time.Time, cfg EngageConfig) (StreakEvalResult, error) {
	todayStr := todayLocal.Format("2006-01-02")
	weekAgoStr := todayLocal.AddDate(0, 0, -7).Format("2006-01-02")

	type islandRow struct {
		CurrentStreak int
		LongestStreak int
		MaxEffSeq     int
		TopEndSeq     int
		BrokePriorLen int
	}
	var row islandRow

	sql := `
	WITH active_cnt AS (
		SELECT GREATEST(COUNT(*), 1) AS cnt
		FROM students s
		JOIN users u ON u.id = s.user_id AND u.deleted_at IS NULL AND u.is_active = TRUE
		WHERE s.deleted_at IS NULL
	),
	school_days_raw AS (
		SELECT a.date::date AS day
		FROM attendances a, active_cnt ac
		WHERE a.deleted_at IS NULL AND a.date::date <= ?::date
		GROUP BY a.date::date, ac.cnt
		HAVING COUNT(DISTINCT a.student_id)::float / ac.cnt::float >= ?
	),
	student_has_today AS (
		SELECT EXISTS (
			SELECT 1 FROM attendances
			WHERE student_id = ? AND date::date = ?::date AND deleted_at IS NULL
		) AS has_today
	),
	eff_school_days AS (
		SELECT sd.day, ROW_NUMBER() OVER (ORDER BY sd.day ASC) AS seq
		FROM school_days_raw sd, student_has_today sht
		WHERE sd.day < ?::date OR (sd.day = ?::date AND sht.has_today)
	),
	student_att AS (
		SELECT esd.day, esd.seq,
			CASE WHEN a.id IS NOT NULL AND (a.status = 'present' OR (? AND a.status = 'late')) THEN 1 ELSE 0 END AS ok
		FROM eff_school_days esd
		LEFT JOIN attendances a ON a.student_id = ? AND a.date::date = esd.day AND a.deleted_at IS NULL
	),
	attended_seq AS (
		SELECT day, seq, (seq - ROW_NUMBER() OVER (ORDER BY seq ASC)) AS grp
		FROM student_att
		WHERE ok = 1
	),
	islands AS (
		SELECT COUNT(*)::int AS len, MAX(seq)::int AS end_seq, MAX(day)::date AS end_day
		FROM attended_seq
		GROUP BY grp
	),
	max_sd AS (
		SELECT COALESCE(MAX(seq), 0)::int AS max_seq FROM eff_school_days
	),
	latest_island AS (
		SELECT COALESCE(len, 0) AS len, COALESCE(end_seq, 0) AS end_seq, end_day
		FROM islands ORDER BY end_seq DESC LIMIT 1
	)
	SELECT
		CASE WHEN (SELECT max_seq FROM max_sd) > 0 AND (SELECT end_seq FROM latest_island) = (SELECT max_seq FROM max_sd)
			THEN (SELECT len FROM latest_island) ELSE 0 END AS current_streak,
		COALESCE((SELECT MAX(len) FROM islands), 0) AS longest_streak,
		(SELECT max_seq FROM max_sd) AS max_eff_seq,
		COALESCE((SELECT end_seq FROM latest_island), 0) AS top_end_seq,
		CASE WHEN (SELECT max_seq FROM max_sd) > 0
			AND COALESCE((SELECT end_seq FROM latest_island), 0) < (SELECT max_seq FROM max_sd)
			AND (SELECT end_day FROM latest_island) >= ?::date
			THEN COALESCE((SELECT len FROM latest_island), 0) ELSE 0 END AS broke_prior_len`

	if err := r.db.Raw(sql,
		todayStr, cfg.SchoolDayMinCoverage,
		studentID, todayStr,
		todayStr, todayStr,
		cfg.StreakCountsLate, studentID,
		weekAgoStr,
	).Scan(&row).Error; err != nil {
		return StreakEvalResult{}, err
	}

	return StreakEvalResult{
		CurrentStreak:       row.CurrentStreak,
		LongestStreak:       row.LongestStreak,
		StreakBrokeThisWeek: row.BrokePriorLen > 0,
		PriorBrokenStreak:   row.BrokePriorLen,
	}, nil
}

func (r *GORGEngageRepository) GetCalendarTiles(studentID uint, todayLocal time.Time, days int, cfg EngageConfig) ([]CalendarDayTile, error) {
	if days <= 0 {
		days = 56
	}
	start := todayLocal.AddDate(0, 0, -(days - 1))
	startStr := start.Format("2006-01-02")
	endStr := todayLocal.Format("2006-01-02")

	type dbTile struct {
		Day         string
		IsSchoolDay bool
		Status      string
	}
	var rows []dbTile
	sql := `
	WITH active_cnt AS (
		SELECT GREATEST(COUNT(*), 1) AS cnt
		FROM students s
		JOIN users u ON u.id = s.user_id AND u.deleted_at IS NULL AND u.is_active = TRUE
		WHERE s.deleted_at IS NULL
	),
	days AS (
		SELECT gs::date AS day
		FROM generate_series(?::date, ?::date, interval '1 day') gs
	),
	school_days AS (
		SELECT a.date::date AS day
		FROM attendances a, active_cnt ac
		WHERE a.deleted_at IS NULL AND a.date::date BETWEEN ?::date AND ?::date
		GROUP BY a.date::date, ac.cnt
		HAVING COUNT(DISTINCT a.student_id)::float / ac.cnt::float >= ?
	)
	SELECT
		TO_CHAR(d.day, 'YYYY-MM-DD') AS day,
		(sd.day IS NOT NULL) AS is_school_day,
		COALESCE(a.status, '') AS status
	FROM days d
	LEFT JOIN school_days sd ON sd.day = d.day
	LEFT JOIN attendances a ON a.student_id = ? AND a.date::date = d.day AND a.deleted_at IS NULL
	ORDER BY d.day ASC`
	if err := r.db.Raw(sql, startStr, endStr, startStr, endStr, cfg.SchoolDayMinCoverage, studentID).Scan(&rows).Error; err != nil {
		return nil, err
	}

	out := make([]CalendarDayTile, 0, len(rows))
	for _, rw := range rows {
		parsed, _ := time.Parse("2006-01-02", rw.Day)
		st := rw.Status
		if st == "" {
			if rw.Day == endStr && rw.IsSchoolDay {
				st = "pending"
			} else if rw.IsSchoolDay {
				st = "absent"
			} else {
				st = "no_school"
			}
		}
		out = append(out, CalendarDayTile{
			Date:     rw.Day,
			DayLabel: parsed.Format("Mon 02"),
			Status:   st,
		})
	}
	return out, nil
}

func (r *GORGEngageRepository) FindPerfectMonths(studentID uint, todayLocal time.Time, cfg EngageConfig) ([]string, error) {
	todayStr := todayLocal.Format("2006-01-02")
	sql := `
	WITH active_cnt AS (
		SELECT GREATEST(COUNT(*), 1) AS cnt
		FROM students s
		JOIN users u ON u.id = s.user_id AND u.deleted_at IS NULL AND u.is_active = TRUE
		WHERE s.deleted_at IS NULL
	),
	school_days AS (
		SELECT a.date::date AS day
		FROM attendances a, active_cnt ac
		WHERE a.deleted_at IS NULL AND a.date::date < DATE_TRUNC('month', ?::date)
		GROUP BY a.date::date, ac.cnt
		HAVING COUNT(DISTINCT a.student_id)::float / ac.cnt::float >= ?
	)
	SELECT TO_CHAR(sd.day, 'YYYY-MM') AS period_key
	FROM school_days sd
	LEFT JOIN attendances a ON a.student_id = ? AND a.date::date = sd.day AND a.deleted_at IS NULL
	GROUP BY TO_CHAR(sd.day, 'YYYY-MM')
	HAVING COUNT(*) >= 15
	   AND SUM(CASE WHEN a.id IS NOT NULL AND (a.status = 'present' OR (? AND a.status = 'late')) THEN 1 ELSE 0 END) = COUNT(*)
	ORDER BY period_key ASC`

	var months []string
	err := r.db.Raw(sql, todayStr, cfg.SchoolDayMinCoverage, studentID, cfg.StreakCountsLate).Scan(&months).Error
	return months, err
}

func (r *GORGEngageRepository) FindEarlyBirdMonths(studentID uint, nowUTC time.Time, cfg EngageConfig) ([]string, int, error) {
	loc, err := time.LoadLocation(cfg.TimeZone)
	if err != nil {
		loc = time.UTC
	}
	curMonthKey := nowUTC.In(loc).Format("2006-01")

	type row struct {
		MonthKey string
		DaysCnt  int
	}
	var rows []row
	sql := `
	SELECT
		TO_CHAR((check_in_time AT TIME ZONE ?), 'YYYY-MM') AS month_key,
		COUNT(DISTINCT DATE(check_in_time AT TIME ZONE ?))::int AS days_cnt
	FROM attendances
	WHERE deleted_at IS NULL
	  AND student_id = ?
	  AND source = 'qr'
	  AND check_in_time IS NOT NULL
	  AND (
		EXTRACT(HOUR FROM (check_in_time AT TIME ZONE ?)) * 60 +
		EXTRACT(MINUTE FROM (check_in_time AT TIME ZONE ?))
	  ) < ?
	GROUP BY month_key
	ORDER BY month_key ASC`

	if err := r.db.Raw(sql, cfg.TimeZone, cfg.TimeZone, studentID, cfg.TimeZone, cfg.TimeZone, cfg.EarlyBirdMinutes).Scan(&rows).Error; err != nil {
		return nil, 0, err
	}

	var qualified []string
	curMonthCnt := 0
	for _, rw := range rows {
		if rw.MonthKey == curMonthKey {
			curMonthCnt = rw.DaysCnt
		}
		if rw.DaysCnt >= 10 {
			qualified = append(qualified, rw.MonthKey)
		}
	}
	return qualified, curMonthCnt, nil
}

func (r *GORGEngageRepository) EvaluateComeback(studentID uint, todayLocal time.Time, cfg EngageConfig) (ComebackEvalResult, error) {
	rStart := todayLocal.AddDate(0, 0, -29).Format("2006-01-02")
	rEnd := todayLocal.Format("2006-01-02")
	pStart := todayLocal.AddDate(0, 0, -59).Format("2006-01-02")
	pEnd := todayLocal.AddDate(0, 0, -30).Format("2006-01-02")

	var out ComebackEvalResult
	sql := `
	WITH active_cnt AS (
		SELECT GREATEST(COUNT(*), 1) AS cnt
		FROM students s
		JOIN users u ON u.id = s.user_id AND u.deleted_at IS NULL AND u.is_active = TRUE
		WHERE s.deleted_at IS NULL
	),
	school_days AS (
		SELECT a.date::date AS day
		FROM attendances a, active_cnt ac
		WHERE a.deleted_at IS NULL AND a.date::date BETWEEN ?::date AND ?::date
		GROUP BY a.date::date, ac.cnt
		HAVING COUNT(DISTINCT a.student_id)::float / ac.cnt::float >= ?
	),
	joined AS (
		SELECT sd.day,
			CASE WHEN a.id IS NOT NULL AND (a.status = 'present' OR (? AND a.status = 'late')) THEN 1 ELSE 0 END AS ok
		FROM school_days sd
		LEFT JOIN attendances a ON a.student_id = ? AND a.date::date = sd.day AND a.deleted_at IS NULL
	)
	SELECT
		COALESCE(SUM(CASE WHEN day BETWEEN ?::date AND ?::date THEN 1 ELSE 0 END), 0)::int AS prior_school,
		COALESCE(SUM(CASE WHEN day BETWEEN ?::date AND ?::date THEN ok ELSE 0 END), 0)::int AS prior_att,
		COALESCE(SUM(CASE WHEN day BETWEEN ?::date AND ?::date THEN 1 ELSE 0 END), 0)::int AS recent_school,
		COALESCE(SUM(CASE WHEN day BETWEEN ?::date AND ?::date THEN ok ELSE 0 END), 0)::int AS recent_att
	FROM joined`

	if err := r.db.Raw(sql,
		pStart, rEnd, cfg.SchoolDayMinCoverage,
		cfg.StreakCountsLate, studentID,
		pStart, pEnd,
		pStart, pEnd,
		rStart, rEnd,
		rStart, rEnd,
	).Scan(&out).Error; err != nil {
		return out, err
	}

	if out.PriorSchool > 0 && out.RecentSchool > 0 {
		priorPct := float64(out.PriorAtt) * 100.0 / float64(out.PriorSchool)
		recentPct := float64(out.RecentAtt) * 100.0 / float64(out.RecentSchool)
		out.Qualified = priorPct < 75.0 && recentPct >= 90.0
	}
	return out, nil
}

func (r *GORGEngageRepository) FindClassExamPairImprovers(classID uint, todayLocal time.Time) (string, []TopImproverCandidate, error) {
	todayStr := todayLocal.Format("2006-01-02")
	var exams []models.Exam
	err := r.db.Model(&models.Exam{}).
		Where("exams.deleted_at IS NULL AND exams.class_id = ? AND (exams.end_date IS NULL OR exams.end_date::date <= ?::date)", classID, todayStr).
		Where("EXISTS (SELECT 1 FROM results r WHERE r.exam_id = exams.id AND r.deleted_at IS NULL)").
		Order("COALESCE(exams.start_date, exams.created_at) DESC, exams.id DESC").
		Limit(2).
		Find(&exams).Error
	if err != nil || len(exams) < 2 {
		return "", nil, err
	}

	latestID := exams[0].ID
	prevID := exams[1].ID
	periodKey := fmt.Sprintf("exam-%d-to-%d", prevID, latestID)

	type aggRow struct {
		StudentID uint
		PrevAvg   float64
		CurrAvg   float64
	}
	var rows []aggRow
	sql := `
	SELECT
		r.student_id,
		AVG(CASE WHEN r.exam_id = ? THEN (r.marks_obtained / NULLIF(r.full_marks, 0)) * 100.0 END) AS prev_avg,
		AVG(CASE WHEN r.exam_id = ? THEN (r.marks_obtained / NULLIF(r.full_marks, 0)) * 100.0 END) AS curr_avg
	FROM results r
	JOIN students s ON s.id = r.student_id AND s.deleted_at IS NULL AND s.class_id = ?
	WHERE r.deleted_at IS NULL AND r.exam_id IN (?, ?) AND r.full_marks > 0
	GROUP BY r.student_id
	HAVING COUNT(DISTINCT r.exam_id) = 2`
	if err := r.db.Raw(sql, prevID, latestID, classID, prevID, latestID).Scan(&rows).Error; err != nil {
		return "", nil, err
	}

	candidates := make([]TopImproverCandidate, 0, len(rows))
	for _, rw := range rows {
		gain := RoundTo2(rw.CurrAvg - rw.PrevAvg)
		if gain > 0 {
			candidates = append(candidates, TopImproverCandidate{
				StudentID: rw.StudentID,
				PrevAvg:   RoundTo2(rw.PrevAvg),
				CurrAvg:   RoundTo2(rw.CurrAvg),
				Gain:      gain,
			})
		}
	}
	return periodKey, candidates, nil
}

func (r *GORGEngageRepository) AwardBadgeIdempotent(studentID uint, badgeCode, periodKey string, awardedAt time.Time) (bool, error) {
	b := models.StudentBadge{
		StudentID: studentID,
		BadgeCode: badgeCode,
		PeriodKey: periodKey,
		AwardedAt: awardedAt,
	}
	res := r.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "student_id"}, {Name: "badge_code"}, {Name: "period_key"}},
		DoNothing: true,
	}).Create(&b)
	return res.RowsAffected > 0, res.Error
}

func (r *GORGEngageRepository) ListStudentBadges(studentID uint) ([]models.StudentBadge, error) {
	var list []models.StudentBadge
	err := r.db.Where("student_id = ?", studentID).Order("awarded_at DESC, id DESC").Find(&list).Error
	return list, err
}

func (r *GORGEngageRepository) GetBoardOptIn(studentID uint) (bool, error) {
	var row models.StreakBoardOptIn
	err := r.db.Where("student_id = ?", studentID).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	return row.OptedIn, err
}

func (r *GORGEngageRepository) SetBoardOptIn(studentID uint, optedIn bool, now time.Time) error {
	row := models.StreakBoardOptIn{
		StudentID: studentID,
		OptedIn:   optedIn,
		UpdatedAt: now,
	}
	return r.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "student_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"opted_in", "updated_at"}),
	}).Create(&row).Error
}

func (r *GORGEngageRepository) ListClassOptedInStudents(classID uint) ([]models.Student, map[uint]int, error) {
	var students []models.Student
	err := r.db.Preload("User").
		Joins("JOIN streak_board_opt_ins o ON o.student_id = students.id AND o.opted_in = TRUE").
		Joins("JOIN users u ON u.id = students.user_id AND u.deleted_at IS NULL AND u.is_active = TRUE").
		Where("students.deleted_at IS NULL AND students.class_id = ?", classID).
		Find(&students).Error
	if err != nil {
		return nil, nil, err
	}

	type cntRow struct {
		StudentID uint
		Cnt       int
	}
	var cRows []cntRow
	_ = r.db.Raw(`
		SELECT sb.student_id, COUNT(sb.id)::int AS cnt
		FROM student_badges sb
		JOIN students s ON s.id = sb.student_id AND s.deleted_at IS NULL AND s.class_id = ?
		GROUP BY sb.student_id`, classID).Scan(&cRows).Error
	counts := make(map[uint]int, len(cRows))
	for _, c := range cRows {
		counts[c.StudentID] = c.Cnt
	}
	return students, counts, nil
}

func (r *GORGEngageRepository) CountBadgesByType(classID uint, assignedClassIDs []uint) (map[string]int, int, error) {
	type row struct {
		BadgeCode string
		Cnt       int
	}
	q := r.db.Table("student_badges sb").
		Select("sb.badge_code, COUNT(sb.id)::int AS cnt").
		Joins("JOIN students s ON s.id = sb.student_id AND s.deleted_at IS NULL")
	if classID > 0 {
		q = q.Where("s.class_id = ?", classID)
	} else if assignedClassIDs != nil {
		if len(assignedClassIDs) == 0 {
			return map[string]int{}, 0, nil
		}
		q = q.Where("s.class_id IN ?", assignedClassIDs)
	}
	var rows []row
	if err := q.Group("sb.badge_code").Scan(&rows).Error; err != nil {
		return nil, 0, err
	}
	out := make(map[string]int, len(rows))
	total := 0
	for _, rw := range rows {
		out[rw.BadgeCode] = rw.Cnt
		total += rw.Cnt
	}
	return out, total, nil
}

// EngageService manages study streak analytics, lazy/cron badge awards, opt-in boards, and staff overview.
type EngageService struct {
	repo  EngageRepository
	cfg   EngageConfig
	nowFn func() time.Time
}

func NewEngageService(repo EngageRepository, cfg EngageConfig) *EngageService {
	if cfg.TimeZone == "" {
		cfg.TimeZone = "Asia/Dhaka"
	}
	if cfg.SchoolDayMinCoverage <= 0 {
		cfg.SchoolDayMinCoverage = DefaultSchoolDayMinCoverage
	}
	return &EngageService{
		repo:  repo,
		cfg:   cfg,
		nowFn: time.Now,
	}
}

func (s *EngageService) localToday(nowUTC time.Time) time.Time {
	loc, err := time.LoadLocation(s.cfg.TimeZone)
	if err != nil {
		loc = time.UTC
	}
	inLoc := nowUTC.In(loc)
	return time.Date(inLoc.Year(), inLoc.Month(), inLoc.Day(), 0, 0, 0, 0, time.UTC)
}

// SelectTopImproversWithTies returns top 3 positive-gain rankings including any ties at the 3rd cutoff.
func SelectTopImproversWithTies(candidates []TopImproverCandidate) []TopImproverCandidate {
	if len(candidates) == 0 {
		return nil
	}
	filtered := make([]TopImproverCandidate, 0, len(candidates))
	for _, c := range candidates {
		if c.Gain > 0 {
			filtered = append(filtered, c)
		}
	}
	if len(filtered) == 0 {
		return nil
	}
	sort.Slice(filtered, func(i, j int) bool {
		if filtered[i].Gain != filtered[j].Gain {
			return filtered[i].Gain > filtered[j].Gain
		}
		return filtered[i].StudentID < filtered[j].StudentID
	})
	cutoffIdx := 2
	if len(filtered) <= cutoffIdx {
		return filtered
	}
	cutoffGain := filtered[cutoffIdx].Gain
	out := make([]TopImproverCandidate, 0, len(filtered))
	for _, c := range filtered {
		if c.Gain >= cutoffGain {
			out = append(out, c)
		}
	}
	return out
}

func (s *EngageService) evaluateAndAwardStudent(st *models.Student, nowUTC, todayLocal time.Time, includeClassImprovers bool) (StreakEvalResult, int, int, error) {
	streak, err := s.repo.ComputeStudentStreak(st.ID, todayLocal, s.cfg)
	if err != nil {
		return streak, 0, 0, err
	}

	awarded := 0
	if streak.LongestStreak >= 7 {
		if ok, _ := s.repo.AwardBadgeIdempotent(st.ID, BadgeStreak7, "milestone-7", nowUTC); ok {
			awarded++
		}
	}
	if streak.LongestStreak >= 30 {
		if ok, _ := s.repo.AwardBadgeIdempotent(st.ID, BadgeStreak30, "milestone-30", nowUTC); ok {
			awarded++
		}
	}
	if streak.LongestStreak >= 100 {
		if ok, _ := s.repo.AwardBadgeIdempotent(st.ID, BadgeStreak100, "milestone-100", nowUTC); ok {
			awarded++
		}
	}

	if perfectMonths, pErr := s.repo.FindPerfectMonths(st.ID, todayLocal, s.cfg); pErr == nil {
		for _, mk := range perfectMonths {
			if ok, _ := s.repo.AwardBadgeIdempotent(st.ID, BadgePerfectMonth, mk, nowUTC); ok {
				awarded++
			}
		}
	}

	earlyMonths, curMonthQRCount, eErr := s.repo.FindEarlyBirdMonths(st.ID, nowUTC, s.cfg)
	if eErr == nil {
		for _, mk := range earlyMonths {
			if ok, _ := s.repo.AwardBadgeIdempotent(st.ID, BadgeEarlyBird, mk, nowUTC); ok {
				awarded++
			}
		}
	}

	if comebackRes, cErr := s.repo.EvaluateComeback(st.ID, todayLocal, s.cfg); cErr == nil && comebackRes.Qualified {
		loc, _ := time.LoadLocation(s.cfg.TimeZone)
		if loc == nil {
			loc = time.UTC
		}
		mk := nowUTC.In(loc).Format("2006-01")
		if ok, _ := s.repo.AwardBadgeIdempotent(st.ID, BadgeComeback, mk, nowUTC); ok {
			awarded++
		}
	}

	if includeClassImprovers && st.ClassID > 0 {
		if pk, candidates, iErr := s.repo.FindClassExamPairImprovers(st.ClassID, todayLocal); iErr == nil && pk != "" {
			for _, w := range SelectTopImproversWithTies(candidates) {
				if ok, _ := s.repo.AwardBadgeIdempotent(w.StudentID, BadgeTopImprover, pk, nowUTC); ok && w.StudentID == st.ID {
					awarded++
				}
			}
		}
	}

	return streak, curMonthQRCount, awarded, nil
}

// GetMyEngagement lazily computes streaks and awards any newly earned badges for the authenticated student.
func (s *EngageService) GetMyEngagement(userID uint) (*EngageMeResponse, error) {
	st, err := s.repo.GetStudentByUserID(userID)
	if err != nil {
		return nil, err
	}

	nowUTC := s.nowFn().UTC()
	todayLocal := s.localToday(nowUTC)

	streak, qrMonthCnt, _, err := s.evaluateAndAwardStudent(st, nowUTC, todayLocal, true)
	if err != nil {
		return nil, err
	}

	tiles, err := s.repo.GetCalendarTiles(st.ID, todayLocal, 56, s.cfg)
	if err != nil {
		return nil, err
	}
	badgesRaw, err := s.repo.ListStudentBadges(st.ID)
	if err != nil {
		return nil, err
	}
	optedIn, _ := s.repo.GetBoardOptIn(st.ID)

	defMap := make(map[string]BadgeDefinition)
	for _, d := range BadgeCatalog() {
		defMap[d.Code] = d
	}

	earnedViews := make([]EarnedBadgeView, 0, len(badgesRaw))
	earnedSet := make(map[string]bool)
	for _, b := range badgesRaw {
		def := defMap[b.BadgeCode]
		earnedSet[b.BadgeCode] = true
		earnedViews = append(earnedViews, EarnedBadgeView{
			Code:        b.BadgeCode,
			Name:        def.Name,
			Emoji:       def.Emoji,
			Description: def.Description,
			Rule:        def.Rule,
			PeriodKey:   b.PeriodKey,
			AwardedAt:   b.AwardedAt,
		})
	}

	var nextBadge *NextBadgeProgress
	nextMilestones := []struct {
		code   string
		target int
	}{
		{BadgeStreak7, 7},
		{BadgeStreak30, 30},
		{BadgeStreak100, 100},
	}
	for _, m := range nextMilestones {
		if !earnedSet[m.code] {
			def := defMap[m.code]
			rem := m.target - streak.CurrentStreak
			if rem < 0 {
				rem = 0
			}
			pct := (streak.CurrentStreak * 100) / m.target
			if pct > 100 {
				pct = 100
			}
			nextBadge = &NextBadgeProgress{
				Code:      m.code,
				Name:      def.Name,
				Emoji:     def.Emoji,
				Current:   streak.CurrentStreak,
				Target:    m.target,
				Remaining: rem,
				Percent:   pct,
			}
			break
		}
	}

	name := st.RollNumber
	if st.User != nil {
		name = st.User.Name
	}
	clsName := ""
	if st.Class != nil {
		clsName = st.Class.Name
	}

	return &EngageMeResponse{
		StudentID:       st.ID,
		StudentName:     name,
		ClassName:       clsName,
		CurrentStreak:   streak.CurrentStreak,
		LongestStreak:   streak.LongestStreak,
		BoardOptedIn:    optedIn,
		Calendar:        tiles,
		BadgesEarned:    earnedViews,
		NextBadge:       nextBadge,
		MonthlyQRCount:  qrMonthCnt,
		TimeZone:        s.cfg.TimeZone,
		LastEvaluatedAt: nowUTC,
	}, nil
}

func (s *EngageService) GetBadgeCatalogWithStatus(userID uint, role string) ([]BadgeCatalogItemView, error) {
	catalog := BadgeCatalog()
	out := make([]BadgeCatalogItemView, 0, len(catalog))

	if role != models.RoleStudent {
		for _, def := range catalog {
			out = append(out, BadgeCatalogItemView{BadgeDefinition: def})
		}
		return out, nil
	}

	st, err := s.repo.GetStudentByUserID(userID)
	if err != nil {
		return nil, err
	}
	badges, err := s.repo.ListStudentBadges(st.ID)
	if err != nil {
		return nil, err
	}
	byCode := make(map[string][]models.StudentBadge)
	for _, b := range badges {
		byCode[b.BadgeCode] = append(byCode[b.BadgeCode], b)
	}
	for _, def := range catalog {
		list := byCode[def.Code]
		item := BadgeCatalogItemView{
			BadgeDefinition: def,
			Earned:          len(list) > 0,
			EarnedCount:     len(list),
		}
		if len(list) > 0 {
			ts := list[0].AwardedAt
			item.AwardedAt = &ts
		}
		out = append(out, item)
	}
	return out, nil
}

func (s *EngageService) SetBoardOptIn(userID uint, optedIn bool) (bool, error) {
	st, err := s.repo.GetStudentByUserID(userID)
	if err != nil {
		return false, err
	}
	nowUTC := s.nowFn().UTC()
	if err := s.repo.SetBoardOptIn(st.ID, optedIn, nowUTC); err != nil {
		return false, err
	}
	return optedIn, nil
}

// GetClassStreakBoard returns ONLY opted-in same-class students with name, current streak, and badge count.
func (s *EngageService) GetClassStreakBoard(userID uint) (*StreakBoardResponse, error) {
	me, err := s.repo.GetStudentByUserID(userID)
	if err != nil {
		return nil, err
	}
	viewerOpted, _ := s.repo.GetBoardOptIn(me.ID)
	peers, badgeCounts, err := s.repo.ListClassOptedInStudents(me.ClassID)
	if err != nil {
		return nil, err
	}

	nowUTC := s.nowFn().UTC()
	todayLocal := s.localToday(nowUTC)

	entries := make([]StreakBoardEntry, 0, len(peers))
	for _, peer := range peers {
		stRes, _ := s.repo.ComputeStudentStreak(peer.ID, todayLocal, s.cfg)
		name := peer.RollNumber
		if peer.User != nil {
			name = peer.User.Name
		}
		entries = append(entries, StreakBoardEntry{
			StudentID:     peer.ID,
			Name:          name,
			CurrentStreak: stRes.CurrentStreak,
			BadgeCount:    badgeCounts[peer.ID],
			IsMe:          peer.ID == me.ID,
		})
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].CurrentStreak != entries[j].CurrentStreak {
			return entries[i].CurrentStreak > entries[j].CurrentStreak
		}
		if entries[i].BadgeCount != entries[j].BadgeCount {
			return entries[i].BadgeCount > entries[j].BadgeCount
		}
		return entries[i].Name < entries[j].Name
	})
	for i := range entries {
		entries[i].Rank = i + 1
	}

	clsName := ""
	if me.Class != nil {
		clsName = me.Class.Name
	}
	return &StreakBoardResponse{
		ClassID:       me.ClassID,
		ClassName:     clsName,
		ViewerOptedIn: viewerOpted,
		Entries:       entries,
	}, nil
}

func (s *EngageService) GetOverview(role string, userID, classID uint) (*EngageOverviewResponse, error) {
	if role != models.RoleAdmin && role != models.RoleTeacher {
		return nil, ErrEngageForbidden
	}

	classes, err := s.repo.ListClassesForViewer(role, userID)
	if err != nil {
		return nil, err
	}
	var assignedIDs []uint
	if role == models.RoleTeacher {
		assignedIDs = make([]uint, 0, len(classes))
		for _, c := range classes {
			assignedIDs = append(assignedIDs, c.ID)
		}
		if classID > 0 {
			ok, err := s.repo.IsTeacherAssignedToClass(userID, classID)
			if err != nil {
				return nil, err
			}
			if !ok {
				return nil, ErrEngageForbidden
			}
		}
	}

	var students []models.Student
	if classID > 0 {
		students, err = s.repo.ListAllActiveStudents(classID)
	} else if role == models.RoleTeacher {
		for _, cid := range assignedIDs {
			part, _ := s.repo.ListAllActiveStudents(cid)
			students = append(students, part...)
		}
	} else {
		students, err = s.repo.ListAllActiveStudents(0)
	}
	if err != nil {
		return nil, err
	}

	nowUTC := s.nowFn().UTC()
	todayLocal := s.localToday(nowUTC)

	streakSum := 0
	var broke []StreakBrokeItem
	for _, st := range students {
		res, _ := s.repo.ComputeStudentStreak(st.ID, todayLocal, s.cfg)
		streakSum += res.CurrentStreak
		if res.StreakBrokeThisWeek {
			name := st.RollNumber
			if st.User != nil {
				name = st.User.Name
			}
			clsName := ""
			if st.Class != nil {
				clsName = st.Class.Name
			}
			broke = append(broke, StreakBrokeItem{
				StudentID:   st.ID,
				Name:        name,
				RollNumber:  st.RollNumber,
				ClassName:   clsName,
				PriorStreak: res.PriorBrokenStreak,
			})
		}
	}

	avgStreak := 0.0
	if len(students) > 0 {
		avgStreak = RoundTo2(float64(streakSum) / float64(len(students)))
	}

	badgeCounts, totalBadges, err := s.repo.CountBadgesByType(classID, assignedIDs)
	if err != nil {
		return nil, err
	}
	var summaries []BadgeTypeSummary
	for _, def := range BadgeCatalog() {
		summaries = append(summaries, BadgeTypeSummary{
			BadgeCode: def.Code,
			Name:      def.Name,
			Emoji:     def.Emoji,
			Count:     badgeCounts[def.Code],
		})
	}

	return &EngageOverviewResponse{
		ClassID:             classID,
		Classes:             classes,
		TotalStudents:       len(students),
		AverageStreak:       avgStreak,
		TotalBadgesAwarded:  totalBadges,
		BadgesByType:        summaries,
		StreakBrokeCount:    len(broke),
		StreakBrokeStudents: broke,
	}, nil
}

// RecalculateAll runs a full batch badge evaluation across all active students and class exam improvers.
func (s *EngageService) RecalculateAll() (int, int, error) {
	students, err := s.repo.ListAllActiveStudents(0)
	if err != nil {
		return 0, 0, err
	}
	nowUTC := s.nowFn().UTC()
	todayLocal := s.localToday(nowUTC)

	totalNew := 0
	seenClass := make(map[uint]bool)
	for i := range students {
		st := &students[i]
		evalClass := !seenClass[st.ClassID]
		seenClass[st.ClassID] = true
		_, _, awarded, _ := s.evaluateAndAwardStudent(st, nowUTC, todayLocal, evalClass)
		totalNew += awarded
	}
	return len(students), totalNew, nil
}
