package services

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/user/vidya-pathsala/internal/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const maxToolOutputBytes = 3000

var (
	ErrChatbotForbidden       = errors.New("forbidden: AI assistant is unavailable to gate_staff")
	ErrChatbotDisabled        = errors.New("assistant is currently disabled by administrator")
	ErrChatbotInputEmpty      = errors.New("message cannot be empty")
	ErrChatbotInputTooLong    = errors.New("message exceeds maximum character limit")
	ErrChatbotRateMinLimit    = errors.New("you are sending messages too quickly; please wait a moment before sending another")
	ErrChatbotDailyLimit      = errors.New("daily assistant message limit reached; your quota resets tomorrow")
)

type ChatStudentSummaryResult struct {
	StudentID        uint    `json:"student_id"`
	Name             string  `json:"name"`
	RollNumber       string  `json:"roll_number"`
	ClassID          uint    `json:"class_id"`
	ClassName        string  `json:"class_name"`
	SectionName      string  `json:"section_name"`
	AttendanceTotal  int     `json:"attendance_total"`
	AttendanceRate   float64 `json:"attendance_rate"`
	DueFeeCount      int     `json:"due_fee_count"`
	TotalDueBDT      float64 `json:"total_due_bdt"`
	LatestExamAvgPct float64 `json:"latest_exam_avg_pct,omitempty"`
}

type ChatAttendanceStats struct {
	Period       string  `json:"period"`
	TotalDays    int     `json:"total_days"`
	PresentCount int     `json:"present_count"`
	LateCount    int     `json:"late_count"`
	AbsentCount  int     `json:"absent_count"`
	RatePercent  float64 `json:"rate_percent"`
}

type ChatFeeDuesResult struct {
	PendingCount int      `json:"pending_count"`
	OverdueCount int      `json:"overdue_count"`
	TotalDueBDT  float64  `json:"total_due_bdt"`
	UnpaidMonths []string `json:"unpaid_months"`
}

type ChatResultItem struct {
	ExamName   string  `json:"exam_name"`
	Session    string  `json:"session"`
	Subject    string  `json:"subject"`
	Marks      float64 `json:"marks"`
	FullMarks  float64 `json:"full_marks"`
	Grade      string  `json:"grade"`
	GradePoint float64 `json:"grade_point"`
}

type ChatSchoolStats struct {
	TotalStudents      int64   `json:"total_students"`
	TotalTeachers      int64   `json:"total_teachers"`
	TotalClasses       int64   `json:"total_classes"`
	DueFeesCount       int64   `json:"due_fees_count"`
	TodayAttendancePct float64 `json:"today_attendance_pct"`
}

type ChatTeacherClassItem struct {
	ClassID     uint   `json:"class_id"`
	ClassName   string `json:"class_name"`
	SubjectName string `json:"subject_name"`
}

// ChatbotRepository abstracts read-only tool queries and ChatUsage counter persistence.
type ChatbotRepository interface {
	GetUsage(userID uint, day time.Time) (*models.ChatUsage, error)
	IncrementUsage(userID uint, day time.Time, msgDelta, inTokDelta, outTokDelta int) error
	GetUpcomingEvents(limit int, today time.Time) ([]UnifiedCalendarItem, error)
	GetStudentProfileByUserID(userID uint) (*models.Student, error)
	GetStudentAttendance(studentID uint, period string, today time.Time) (*ChatAttendanceStats, error)
	GetStudentMargin(studentID uint, endDate time.Time) (*AttendanceMarginResult, error)
	GetStudentFeeDues(studentID uint, today time.Time) (*ChatFeeDuesResult, error)
	GetStudentResults(studentID uint, session string) ([]ChatResultItem, error)
	GetStudentStreakSummary(userID uint) (int, int, int, error) // current, longest, badgeCount
	GetTeacherClasses(userID uint) ([]ChatTeacherClassItem, []uint, error)
	FindStudents(role string, userID uint, assignedClassIDs []uint, nameQuery string) ([]ChatStudentSummaryResult, error)
	GetStudentSummaryScoped(role string, userID uint, assignedClassIDs []uint, targetStudentID uint) (*ChatStudentSummaryResult, error)
	GetSchoolStats() (*ChatSchoolStats, error)
}

type GORMChatbotRepository struct {
	db *gorm.DB
}

func NewGORMChatbotRepository(db *gorm.DB) *GORMChatbotRepository {
	return &GORMChatbotRepository{db: db}
}

func (r *GORMChatbotRepository) GetUsage(userID uint, day time.Time) (*models.ChatUsage, error) {
	var u models.ChatUsage
	err := r.db.Where("user_id = ? AND day = ?", userID, day.Format("2006-01-02")).First(&u).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return &models.ChatUsage{UserID: userID, Day: day}, nil
	}
	return &u, err
}

func (r *GORMChatbotRepository) IncrementUsage(userID uint, day time.Time, msgDelta, inTokDelta, outTokDelta int) error {
	row := models.ChatUsage{
		UserID:       userID,
		Day:          day,
		MessageCount: msgDelta,
		InputTokens:  inTokDelta,
		OutputTokens: outTokDelta,
		UpdatedAt:    time.Now().UTC(),
	}
	return r.db.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "user_id"}, {Name: "day"}},
		DoUpdates: clause.Assignments(map[string]interface{}{
			"message_count": gorm.Expr("chat_usages.message_count + ?", msgDelta),
			"input_tokens":  gorm.Expr("chat_usages.input_tokens + ?", inTokDelta),
			"output_tokens": gorm.Expr("chat_usages.output_tokens + ?", outTokDelta),
			"updated_at":    gorm.Expr("NOW()"),
		}),
	}).Create(&row).Error
}

func (r *GORMChatbotRepository) GetUpcomingEvents(limit int, today time.Time) ([]UnifiedCalendarItem, error) {
	cal, err := GetUnifiedCalendar(r.db, today.Year(), 0, "")
	if err != nil {
		return nil, err
	}
	todayStr := today.Format("2006-01-02")
	var out []UnifiedCalendarItem
	for _, ev := range cal.Events {
		if ev.Date >= todayStr {
			out = append(out, ev)
			if len(out) >= limit {
				break
			}
		}
	}
	return out, nil
}

func (r *GORMChatbotRepository) GetStudentProfileByUserID(userID uint) (*models.Student, error) {
	var st models.Student
	err := r.db.Preload("User").Preload("Class").Preload("Section").
		Where("user_id = ? AND deleted_at IS NULL", userID).
		First(&st).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrStudentNotFound
	}
	return &st, err
}

func (r *GORMChatbotRepository) GetStudentAttendance(studentID uint, period string, today time.Time) (*ChatAttendanceStats, error) {
	q := r.db.Table("attendances").Where("student_id = ? AND deleted_at IS NULL", studentID)
	switch period {
	case "this_month":
		first := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC)
		q = q.Where("date >= ?", first)
	case "last_30_days":
		q = q.Where("date >= ?", today.AddDate(0, 0, -30))
	}
	type agg struct {
		Total   int
		Present int
		Late    int
		Absent  int
	}
	var a agg
	err := q.Select(`
		COUNT(*)::int AS total,
		COALESCE(SUM(CASE WHEN status = 'present' THEN 1 ELSE 0 END), 0)::int AS present,
		COALESCE(SUM(CASE WHEN status = 'late' THEN 1 ELSE 0 END), 0)::int AS late,
		COALESCE(SUM(CASE WHEN status = 'absent' THEN 1 ELSE 0 END), 0)::int AS absent
	`).Scan(&a).Error
	if err != nil {
		return nil, err
	}
	rate := 0.0
	if a.Total > 0 {
		rate = RoundTo2(float64(a.Present+a.Late) * 100.0 / float64(a.Total))
	}
	return &ChatAttendanceStats{
		Period:       period,
		TotalDays:    a.Total,
		PresentCount: a.Present,
		LateCount:    a.Late,
		AbsentCount:  a.Absent,
		RatePercent:  rate,
	}, nil
}

func (r *GORMChatbotRepository) GetStudentMargin(studentID uint, endDate time.Time) (*AttendanceMarginResult, error) {
	return GetStudentAttendanceMargin(r.db, studentID, 75.0, endDate)
}

func (r *GORMChatbotRepository) GetStudentFeeDues(studentID uint, today time.Time) (*ChatFeeDuesResult, error) {
	var fees []models.Fee
	if err := r.db.Where("student_id = ? AND status != ? AND deleted_at IS NULL", studentID, models.FeeStatusPaid).
		Order("year ASC, month ASC").Find(&fees).Error; err != nil {
		return nil, err
	}
	out := &ChatFeeDuesResult{}
	for _, f := range fees {
		rem := RoundTo2(f.Amount - f.PaidAmount)
		if rem <= 0.009 {
			continue
		}
		out.PendingCount++
		out.TotalDueBDT += rem
		if f.DueDate != nil && today.After(*f.DueDate) {
			out.OverdueCount++
		}
		out.UnpaidMonths = append(out.UnpaidMonths, fmt.Sprintf("%s %d (৳%.0f)", monthShortLabel(f.Month), f.Year, rem))
	}
	out.TotalDueBDT = RoundTo2(out.TotalDueBDT)
	return out, nil
}

func (r *GORMChatbotRepository) GetStudentResults(studentID uint, session string) ([]ChatResultItem, error) {
	type row struct {
		ExamName   string
		Session    string
		Subject    string
		Marks      float64
		FullMarks  float64
		Grade      string
		GradePoint float64
	}
	q := r.db.Table("results res").
		Select(`e.name AS exam_name, e.session, sub.name AS subject, res.marks_obtained AS marks, res.full_marks, res.grade, res.grade_point`).
		Joins("JOIN exams e ON e.id = res.exam_id AND e.deleted_at IS NULL").
		Joins("JOIN subjects sub ON sub.id = res.subject_id AND sub.deleted_at IS NULL").
		Where("res.student_id = ? AND res.deleted_at IS NULL", studentID)
	if session != "" {
		q = q.Where("e.session = ?", session)
	}
	var rows []row
	if err := q.Order("e.id DESC, sub.name ASC").Limit(25).Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]ChatResultItem, 0, len(rows))
	for _, rw := range rows {
		out = append(out, ChatResultItem{
			ExamName: rw.ExamName, Session: rw.Session, Subject: rw.Subject,
			Marks: rw.Marks, FullMarks: rw.FullMarks, Grade: rw.Grade, GradePoint: rw.GradePoint,
		})
	}
	return out, nil
}

func (r *GORMChatbotRepository) GetStudentStreakSummary(userID uint) (int, int, int, error) {
	engageSvc := NewEngageService(NewGORGEngageRepository(r.db), LoadEngageConfig())
	me, err := engageSvc.GetMyEngagement(userID)
	if err != nil {
		return 0, 0, 0, err
	}
	return me.CurrentStreak, me.LongestStreak, len(me.BadgesEarned), nil
}

func (r *GORMChatbotRepository) GetTeacherClasses(userID uint) ([]ChatTeacherClassItem, []uint, error) {
	var rows []ChatTeacherClassItem
	err := r.db.Table("teacher_subjects ts").
		Select("c.id AS class_id, c.name AS class_name, COALESCE(sub.name, '') AS subject_name").
		Joins("JOIN teachers t ON t.id = ts.teacher_id AND t.deleted_at IS NULL").
		Joins("JOIN classes c ON c.id = ts.class_id AND c.deleted_at IS NULL").
		Joins("LEFT JOIN subjects sub ON sub.id = ts.subject_id AND sub.deleted_at IS NULL").
		Where("t.user_id = ?", userID).
		Order("c.name ASC").
		Scan(&rows).Error
	if err != nil {
		return nil, nil, err
	}
	seen := make(map[uint]bool)
	var ids []uint
	for _, rw := range rows {
		if !seen[rw.ClassID] {
			seen[rw.ClassID] = true
			ids = append(ids, rw.ClassID)
		}
	}
	return rows, ids, nil
}

func (r *GORMChatbotRepository) FindStudents(role string, userID uint, assignedClassIDs []uint, nameQuery string) ([]ChatStudentSummaryResult, error) {
	q := r.db.Table("students s").
		Select("s.id AS student_id, u.name, s.roll_number, s.class_id, COALESCE(c.name, '') AS class_name, COALESCE(sec.name, '') AS section_name").
		Joins("JOIN users u ON u.id = s.user_id AND u.deleted_at IS NULL AND u.is_active = TRUE").
		Joins("LEFT JOIN classes c ON c.id = s.class_id AND c.deleted_at IS NULL").
		Joins("LEFT JOIN sections sec ON sec.id = s.section_id AND sec.deleted_at IS NULL").
		Where("s.deleted_at IS NULL")

	if role == models.RoleTeacher {
		if len(assignedClassIDs) == 0 {
			return nil, nil
		}
		q = q.Where("s.class_id IN ?", assignedClassIDs)
	}
	if term := strings.TrimSpace(nameQuery); term != "" {
		like := "%" + term + "%"
		q = q.Where("(u.name ILIKE ? OR s.roll_number ILIKE ?)", like, like)
	}
	var out []ChatStudentSummaryResult
	err := q.Order("u.name ASC").Limit(10).Scan(&out).Error
	return out, err
}

func (r *GORMChatbotRepository) GetStudentSummaryScoped(role string, userID uint, assignedClassIDs []uint, targetStudentID uint) (*ChatStudentSummaryResult, error) {
	var st models.Student
	if err := r.db.Preload("User").Preload("Class").Preload("Section").
		Where("id = ? AND deleted_at IS NULL", targetStudentID).First(&st).Error; err != nil {
		return nil, ErrStudentNotFound
	}
	if role == models.RoleTeacher {
		allowed := false
		for _, cid := range assignedClassIDs {
			if cid == st.ClassID {
				allowed = true
				break
			}
		}
		if !allowed {
			return nil, ErrChatbotForbidden
		}
	}

	res := &ChatStudentSummaryResult{
		StudentID:  st.ID,
		RollNumber: st.RollNumber,
		ClassID:    st.ClassID,
	}
	if st.User != nil {
		res.Name = st.User.Name
	}
	if st.Class != nil {
		res.ClassName = st.Class.Name
	}
	if st.Section != nil {
		res.SectionName = st.Section.Name
	}
	if att, err := r.GetStudentAttendance(st.ID, "all", time.Now().UTC()); err == nil {
		res.AttendanceTotal = att.TotalDays
		res.AttendanceRate = att.RatePercent
	}
	if dues, err := r.GetStudentFeeDues(st.ID, time.Now().UTC()); err == nil {
		res.DueFeeCount = dues.PendingCount
		res.TotalDueBDT = dues.TotalDueBDT
	}
	return res, nil
}

func (r *GORMChatbotRepository) GetSchoolStats() (*ChatSchoolStats, error) {
	var st ChatSchoolStats
	r.db.Model(&models.Student{}).Count(&st.TotalStudents)
	r.db.Model(&models.Teacher{}).Count(&st.TotalTeachers)
	r.db.Model(&models.Class{}).Count(&st.TotalClasses)
	r.db.Model(&models.Fee{}).Where("status IN ?", []string{models.FeeStatusDue, models.FeeStatusPartial}).Count(&st.DueFeesCount)

	var totalToday, presentToday int64
	todayStr := time.Now().Format("2006-01-02")
	r.db.Model(&models.Attendance{}).Where("date = ?", todayStr).Count(&totalToday)
	r.db.Model(&models.Attendance{}).Where("date = ? AND status IN ?", todayStr, []string{models.AttendanceStatusPresent, models.AttendanceStatusLate}).Count(&presentToday)
	if totalToday > 0 {
		st.TodayAttendancePct = RoundTo2(float64(presentToday) * 100.0 / float64(totalToday))
	}
	return &st, nil
}

// AllowedToolsForRole returns Anthropic tool schemas scoped to the caller role.
func AllowedToolsForRole(role string) []AnthropicToolDef {
	emptyProps := map[string]interface{}{"type": "object", "properties": map[string]interface{}{}}
	base := []AnthropicToolDef{
		{Name: "get_school_info", Description: "Get Vidya Pathsala school name, contact, grading scale, and currency info.", InputSchema: emptyProps},
		{
			Name: "get_upcoming_events", Description: "Get upcoming school exams, holidays, and calendar events.",
			InputSchema: map[string]interface{}{
				"type":       "object",
				"properties": map[string]interface{}{"limit": map[string]interface{}{"type": "integer"}},
			},
		},
	}

	switch role {
	case models.RoleStudent:
		return append(base,
			AnthropicToolDef{Name: "get_my_profile", Description: "Get the signed-in student's profile.", InputSchema: emptyProps},
			AnthropicToolDef{
				Name: "get_my_attendance", Description: "Get the signed-in student's attendance counts and rate.",
				InputSchema: map[string]interface{}{
					"type":       "object",
					"properties": map[string]interface{}{"period": map[string]interface{}{"type": "string", "enum": []string{"this_month", "last_30_days", "all"}}},
				},
			},
			AnthropicToolDef{Name: "get_my_attendance_margin", Description: "Calculate safe bunks or classes needed for 75% attendance.", InputSchema: emptyProps},
			AnthropicToolDef{Name: "get_my_fee_dues", Description: "Check the signed-in student's due fees in BDT.", InputSchema: emptyProps},
			AnthropicToolDef{
				Name: "get_my_results", Description: "Fetch the signed-in student's exam marks and grades.",
				InputSchema: map[string]interface{}{
					"type":       "object",
					"properties": map[string]interface{}{"session": map[string]interface{}{"type": "string"}},
				},
			},
			AnthropicToolDef{Name: "get_my_streak", Description: "Check the signed-in student's study streak and badge count.", InputSchema: emptyProps},
		)
	case models.RoleTeacher:
		return append(base,
			AnthropicToolDef{Name: "get_my_classes", Description: "List classes and subjects assigned to the signed-in teacher.", InputSchema: emptyProps},
			AnthropicToolDef{
				Name: "find_student", Description: "Find students by name or roll within the teacher's assigned classes.",
				InputSchema: map[string]interface{}{
					"type":       "object",
					"properties": map[string]interface{}{"name": map[string]interface{}{"type": "string"}},
					"required":   []string{"name"},
				},
			},
			AnthropicToolDef{
				Name: "get_student_summary", Description: "Get summary metrics for a student in the teacher's assigned class.",
				InputSchema: map[string]interface{}{
					"type":       "object",
					"properties": map[string]interface{}{"student_id": map[string]interface{}{"type": "integer"}},
					"required":   []string{"student_id"},
				},
			},
		)
	case models.RoleAdmin:
		return append(base,
			AnthropicToolDef{Name: "get_school_stats", Description: "Get live school-wide KPI totals.", InputSchema: emptyProps},
			AnthropicToolDef{
				Name: "find_student", Description: "Search any student by name or roll number.",
				InputSchema: map[string]interface{}{
					"type":       "object",
					"properties": map[string]interface{}{"name": map[string]interface{}{"type": "string"}},
					"required":   []string{"name"},
				},
			},
			AnthropicToolDef{
				Name: "get_student_summary", Description: "Get full student summary by student_id.",
				InputSchema: map[string]interface{}{
					"type":       "object",
					"properties": map[string]interface{}{"student_id": map[string]interface{}{"type": "integer"}},
					"required":   []string{"student_id"},
				},
			},
		)
	default:
		return nil
	}
}

func isToolAllowedForRole(role, toolName string) bool {
	for _, t := range AllowedToolsForRole(role) {
		if t.Name == toolName {
			return true
		}
	}
	return false
}

// ExecuteChatbotTool runs a read-only tool strictly scoped to the JWT userID and role.
// SECURITY: Student tools completely ignore any student_id supplied in model input.
func (s *ChatbotService) ExecuteChatbotTool(role string, jwtUserID uint, name string, input map[string]interface{}) (string, bool) {
	if !isToolAllowedForRole(role, name) {
		return marshalCappedToolJSON(map[string]string{"error": fmt.Sprintf("forbidden: tool %q is not allowed for role %q", name, role)}), true
	}

	nowToday := s.localToday()
	switch name {
	case "get_school_info":
		return marshalCappedToolJSON(map[string]interface{}{
			"school_name":   s.cfg.SchoolName,
			"address":       s.cfg.SchoolAddress,
			"phone":         s.cfg.SchoolPhone,
			"currency":      "BDT (৳)",
			"grading_scale": "5.0 GPA (80+ A+/5.0, 70+ A/4.0, 60+ A-/3.5, 50+ B/3.0, 40+ C/2.0, 33+ D/1.0, <33 F/0.0)",
		}), false

	case "get_upcoming_events":
		limit := readInputInt(input, "limit", 5, 1, 10)
		events, err := s.repo.GetUpcomingEvents(limit, nowToday)
		if err != nil {
			return marshalCappedToolJSON(map[string]string{"error": "unable to fetch events"}), true
		}
		return marshalCappedToolJSON(map[string]interface{}{"events": events}), false

	case "get_my_profile":
		// Strictly resolved from jwtUserID; ignores any input arguments
		st, err := s.repo.GetStudentProfileByUserID(jwtUserID)
		if err != nil {
			return marshalCappedToolJSON(map[string]string{"error": "student profile not found"}), true
		}
		clsName, secName, uName := "", "", ""
		if st.User != nil {
			uName = st.User.Name
		}
		if st.Class != nil {
			clsName = st.Class.Name
		}
		if st.Section != nil {
			secName = st.Section.Name
		}
		return marshalCappedToolJSON(map[string]interface{}{
			"student_id": st.ID, "name": uName, "roll_number": st.RollNumber,
			"class": clsName, "section": secName,
		}), false

	case "get_my_attendance":
		st, err := s.repo.GetStudentProfileByUserID(jwtUserID)
		if err != nil {
			return marshalCappedToolJSON(map[string]string{"error": "student profile not found"}), true
		}
		period := readInputString(input, "period", "this_month")
		att, err := s.repo.GetStudentAttendance(st.ID, period, nowToday)
		if err != nil {
			return marshalCappedToolJSON(map[string]string{"error": "unable to fetch attendance"}), true
		}
		return marshalCappedToolJSON(att), false

	case "get_my_attendance_margin":
		st, err := s.repo.GetStudentProfileByUserID(jwtUserID)
		if err != nil {
			return marshalCappedToolJSON(map[string]string{"error": "student profile not found"}), true
		}
		endOfYear := time.Date(nowToday.Year(), 12, 31, 0, 0, 0, 0, time.UTC)
		m, err := s.repo.GetStudentMargin(st.ID, endOfYear)
		if err != nil {
			return marshalCappedToolJSON(map[string]string{"error": "unable to compute attendance margin"}), true
		}
		return marshalCappedToolJSON(map[string]interface{}{
			"current_percent":    m.CurrentPercent,
			"target_percent":     m.TargetPercent,
			"status":             m.Status,
			"can_bunk":           m.CanBunk,
			"must_attend":        m.MustAttend,
			"total_classes":      m.TotalClasses,
			"attended_count":     m.AttendedCount,
			"remaining_workdays": m.RemainingWorkingDays,
			"advice":             m.Advice,
		}), false

	case "get_my_fee_dues":
		st, err := s.repo.GetStudentProfileByUserID(jwtUserID)
		if err != nil {
			return marshalCappedToolJSON(map[string]string{"error": "student profile not found"}), true
		}
		dues, err := s.repo.GetStudentFeeDues(st.ID, nowToday)
		if err != nil {
			return marshalCappedToolJSON(map[string]string{"error": "unable to load fee dues"}), true
		}
		return marshalCappedToolJSON(dues), false

	case "get_my_results":
		st, err := s.repo.GetStudentProfileByUserID(jwtUserID)
		if err != nil {
			return marshalCappedToolJSON(map[string]string{"error": "student profile not found"}), true
		}
		session := readInputString(input, "session", "")
		res, err := s.repo.GetStudentResults(st.ID, session)
		if err != nil {
			return marshalCappedToolJSON(map[string]string{"error": "unable to fetch results"}), true
		}
		return marshalCappedToolJSON(map[string]interface{}{"results": res}), false

	case "get_my_streak":
		cur, longest, badgeCnt, err := s.repo.GetStudentStreakSummary(jwtUserID)
		if err != nil {
			return marshalCappedToolJSON(map[string]string{"error": "unable to load streak"}), true
		}
		return marshalCappedToolJSON(map[string]interface{}{
			"current_streak": cur,
			"longest_streak": longest,
			"badges_earned":  badgeCnt,
		}), false

	case "get_my_classes":
		classes, _, err := s.repo.GetTeacherClasses(jwtUserID)
		if err != nil {
			return marshalCappedToolJSON(map[string]string{"error": "unable to load teacher classes"}), true
		}
		return marshalCappedToolJSON(map[string]interface{}{"classes": classes}), false

	case "find_student":
		q := readInputString(input, "name", "")
		var assigned []uint
		if role == models.RoleTeacher {
			_, assigned, _ = s.repo.GetTeacherClasses(jwtUserID)
		}
		list, err := s.repo.FindStudents(role, jwtUserID, assigned, q)
		if err != nil {
			return marshalCappedToolJSON(map[string]string{"error": "student search failed"}), true
		}
		return marshalCappedToolJSON(map[string]interface{}{"students": list}), false

	case "get_student_summary":
		sid := uint(readInputInt(input, "student_id", 0, 1, 10000000))
		if sid == 0 {
			return marshalCappedToolJSON(map[string]string{"error": "student_id must be a positive integer"}), true
		}
		var assigned []uint
		if role == models.RoleTeacher {
			_, assigned, _ = s.repo.GetTeacherClasses(jwtUserID)
		}
		summary, err := s.repo.GetStudentSummaryScoped(role, jwtUserID, assigned, sid)
		if err != nil {
			if errors.Is(err, ErrChatbotForbidden) {
				return marshalCappedToolJSON(map[string]string{"error": "forbidden: student is outside your assigned classes"}), true
			}
			return marshalCappedToolJSON(map[string]string{"error": "student not found"}), true
		}
		return marshalCappedToolJSON(summary), false

	case "get_school_stats":
		stats, err := s.repo.GetSchoolStats()
		if err != nil {
			return marshalCappedToolJSON(map[string]string{"error": "unable to fetch school stats"}), true
		}
		return marshalCappedToolJSON(stats), false
	}

	return marshalCappedToolJSON(map[string]string{"error": "unknown tool"}), true
}

func marshalCappedToolJSON(v interface{}) string {
	b, err := json.Marshal(v)
	if err != nil {
		return `{"error":"serialization failed"}`
	}
	if len(b) > maxToolOutputBytes {
		return string(b[:maxToolOutputBytes-40]) + `..."truncated":true}`
	}
	return string(b)
}

func readInputString(m map[string]interface{}, key, def string) string {
	if m == nil {
		return def
	}
	if v, ok := m[key]; ok {
		if s, ok := v.(string); ok {
			return strings.TrimSpace(s)
		}
	}
	return def
}

func readInputInt(m map[string]interface{}, key string, def, min, max int) int {
	if m == nil {
		return def
	}
	v, ok := m[key]
	if !ok {
		return def
	}
	val := def
	switch t := v.(type) {
	case float64:
		val = int(t)
	case int:
		val = t
	case int64:
		val = int(t)
	}
	if val < min || val > max {
		return def
	}
	return val
}
