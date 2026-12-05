package services

import (
	"bytes"
	"crypto/hmac"
	crand "crypto/rand"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"math/big"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/robfig/cron/v3"
	"github.com/user/vidya-pathsala/internal/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrFeedbackForbidden        = errors.New("forbidden: access denied")
	ErrFeedbackNotFound         = errors.New("feedback item not found")
	ErrFeedbackInvalidCategory  = errors.New("invalid category: must be teacher, subject, facility, general, or safety")
	ErrFeedbackTargetRequired   = errors.New("target_teacher_id or target_subject_id is required for this category")
	ErrFeedbackInvalidTarget    = errors.New("selected teacher or subject does not belong to your class")
	ErrFeedbackInvalidRating    = errors.New("rating must be between 1 and 5 for teacher or subject feedback")
	ErrFeedbackTextOrRating     = errors.New("feedback text is required (max 1000 characters)")
	ErrFeedbackTextTooLong      = errors.New("feedback text exceeds maximum length of 1000 characters")
	ErrFeedbackInvalidStatus    = errors.New("invalid status: must be new, reviewed, actioned, or hidden")
	ErrFeedbackThrottledWeekly  = errors.New("you have already submitted feedback for this teacher this week")
	ErrFeedbackThrottledDaily   = errors.New("daily anonymous feedback limit reached; please try again tomorrow")
)

var (
	feedbackCleanupOnce sync.Once
	feedbackCleanupCron *cron.Cron
)

type FeedbackTeacherOption struct {
	ID   uint   `json:"id"`
	Name string `json:"name"`
}

type FeedbackSubjectOption struct {
	ID   uint   `json:"id"`
	Name string `json:"name"`
	Code string `json:"code"`
}

type FeedbackLookupsResponse struct {
	Teachers []FeedbackTeacherOption `json:"teachers"`
	Subjects []FeedbackSubjectOption `json:"subjects"`
}

type SubmitFeedbackInput struct {
	Category        string `json:"category"`
	TargetTeacherID *uint  `json:"target_teacher_id"`
	TargetSubjectID *uint  `json:"target_subject_id"`
	Rating          *int   `json:"rating"`
	Text            string `json:"text"`
}

type SubmitFeedbackResult struct {
	Submitted             bool   `json:"submitted"`
	Category              string `json:"category"`
	Message               string `json:"message"`
	UrgentSupportMessage  string `json:"urgent_support_message,omitempty"`
}

type PublishedResponseItem struct {
	Category      string `json:"category"`
	Text          string `json:"text"`
	AdminResponse string `json:"admin_response"`
	Month         string `json:"month"`
}

type TeacherMonthlyRating struct {
	Month     string  `json:"month"`
	Count     int     `json:"count"`
	AvgRating float64 `json:"avg_rating"`
}

type TeacherFeedbackSummary struct {
	TotalCount   int                    `json:"total_count"`
	AvgRating    float64                `json:"avg_rating"`
	MonthlyTrend []TeacherMonthlyRating `json:"monthly_trend"`
}

type TeacherFeedbackComment struct {
	Category string `json:"category"`
	Rating   *int   `json:"rating,omitempty"`
	Text     string `json:"text"`
	Month    string `json:"month"` // month granularity only
}

type TeacherFeedbackCommentsResponse struct {
	ThresholdMet bool                     `json:"threshold_met"`
	TotalCount   int                      `json:"total_count"`
	RequiredMin  int                      `json:"required_min"`
	Message      string                   `json:"message,omitempty"`
	Comments     []TeacherFeedbackComment `json:"comments"`
}

type AdminFeedbackFilter struct {
	Category  string
	Status    string
	Flagged   string
	Urgent    string
	TeacherID uint
	Month     string
	Page      int
	Limit     int
}

type AdminFeedbackItem struct {
	models.Feedback
	TargetTeacherName string `json:"target_teacher_name,omitempty"`
	TargetSubjectName string `json:"target_subject_name,omitempty"`
}

type AdminModerateInput struct {
	Status            *string `json:"status"`
	Flagged           *bool   `json:"flagged"`
	Urgent            *bool   `json:"urgent"`
	AdminNote         *string `json:"admin_note"`
	AdminResponse     *string `json:"admin_response"`
	ResponsePublished *bool   `json:"response_published"`
}

type TeacherStatsAggregate struct {
	TeacherID   uint    `json:"teacher_id"`
	TeacherName string  `json:"teacher_name"`
	Count       int     `json:"count"`
	AvgRating   float64 `json:"avg_rating"`
}

type FeedbackStatsResponse struct {
	Total          int                     `json:"total"`
	UrgentCount    int                     `json:"urgent_count"`
	FlaggedCount   int                     `json:"flagged_count"`
	ByCategory     map[string]int          `json:"by_category"`
	ByStatus       map[string]int          `json:"by_status"`
	TeacherRatings []TeacherStatsAggregate `json:"teacher_ratings"`
}

// FeedbackRepository isolates database interactions for truly anonymous feedback and throttling.
type FeedbackRepository interface {
	GetStudentClassIDByUserID(userID uint) (uint, error)
	GetTeacherIDByUserID(userID uint) (uint, error)
	ListClassTeachers(classID uint) ([]FeedbackTeacherOption, error)
	ListClassSubjects(classID uint) ([]FeedbackSubjectOption, error)
	IsTeacherInClass(teacherID, classID uint) (bool, error)
	IsSubjectInClass(subjectID, classID uint) (bool, error)
	TokenExists(token string) (bool, error)
	InsertThrottleToken(token string, expiresAt time.Time) (bool, error)
	PurgeExpiredThrottleTokens(now time.Time) (int64, error)
	CreateFeedback(fb *models.Feedback) error
	GetFeedbackByID(id uint) (*models.Feedback, error)
	SaveFeedback(fb *models.Feedback) error
	ListPublishedResponses(limit int) ([]models.Feedback, error)
	QueryTeacherSummary(teacherID uint) (TeacherFeedbackSummary, error)
	ListTeacherReviewedComments(teacherID uint) (int, []models.Feedback, error)
	ListAdminFeedback(filter AdminFeedbackFilter) ([]AdminFeedbackItem, int64, error)
	QueryAdminStats() (FeedbackStatsResponse, error)
}

type GORMFeedbackRepository struct {
	db *gorm.DB
}

func NewGORMFeedbackRepository(db *gorm.DB) *GORMFeedbackRepository {
	return &GORMFeedbackRepository{db: db}
}

func (r *GORMFeedbackRepository) GetStudentClassIDByUserID(userID uint) (uint, error) {
	var st models.Student
	err := r.db.Select("id, class_id").Where("user_id = ? AND deleted_at IS NULL", userID).First(&st).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, ErrStudentNotFound
	}
	return st.ClassID, err
}

func (r *GORMFeedbackRepository) GetTeacherIDByUserID(userID uint) (uint, error) {
	var t models.Teacher
	err := r.db.Select("id").Where("user_id = ? AND deleted_at IS NULL", userID).First(&t).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, ErrFeedbackForbidden
	}
	return t.ID, err
}

func (r *GORMFeedbackRepository) ListClassTeachers(classID uint) ([]FeedbackTeacherOption, error) {
	var out []FeedbackTeacherOption
	err := r.db.Table("teachers t").
		Select("DISTINCT t.id, u.name").
		Joins("JOIN teacher_subjects ts ON ts.teacher_id = t.id").
		Joins("JOIN users u ON u.id = t.user_id AND u.deleted_at IS NULL AND u.is_active = TRUE").
		Where("t.deleted_at IS NULL AND ts.class_id = ?", classID).
		Order("u.name ASC").
		Scan(&out).Error
	return out, err
}

func (r *GORMFeedbackRepository) ListClassSubjects(classID uint) ([]FeedbackSubjectOption, error) {
	var out []FeedbackSubjectOption
	err := r.db.Model(&models.Subject{}).
		Select("id, name, code").
		Where("class_id = ? AND deleted_at IS NULL", classID).
		Order("name ASC").
		Scan(&out).Error
	return out, err
}

func (r *GORMFeedbackRepository) IsTeacherInClass(teacherID, classID uint) (bool, error) {
	var cnt int64
	err := r.db.Model(&models.TeacherSubject{}).
		Where("teacher_id = ? AND class_id = ?", teacherID, classID).
		Count(&cnt).Error
	return cnt > 0, err
}

func (r *GORMFeedbackRepository) IsSubjectInClass(subjectID, classID uint) (bool, error) {
	var cnt int64
	err := r.db.Model(&models.Subject{}).
		Where("id = ? AND class_id = ? AND deleted_at IS NULL", subjectID, classID).
		Count(&cnt).Error
	return cnt > 0, err
}

func (r *GORMFeedbackRepository) TokenExists(token string) (bool, error) {
	var cnt int64
	err := r.db.Model(&models.FeedbackThrottle{}).Where("token = ?", token).Count(&cnt).Error
	return cnt > 0, err
}

func (r *GORMFeedbackRepository) InsertThrottleToken(token string, expiresAt time.Time) (bool, error) {
	row := models.FeedbackThrottle{Token: token, ExpiresAt: expiresAt}
	res := r.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "token"}},
		DoNothing: true,
	}).Create(&row)
	return res.RowsAffected > 0, res.Error
}

func (r *GORMFeedbackRepository) PurgeExpiredThrottleTokens(now time.Time) (int64, error) {
	res := r.db.Where("expires_at <= ?", now).Delete(&models.FeedbackThrottle{})
	return res.RowsAffected, res.Error
}

func (r *GORMFeedbackRepository) CreateFeedback(fb *models.Feedback) error {
	return r.db.Create(fb).Error
}

func (r *GORMFeedbackRepository) GetFeedbackByID(id uint) (*models.Feedback, error) {
	var fb models.Feedback
	err := r.db.First(&fb, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrFeedbackNotFound
	}
	return &fb, err
}

func (r *GORMFeedbackRepository) SaveFeedback(fb *models.Feedback) error {
	return r.db.Save(fb).Error
}

func (r *GORMFeedbackRepository) ListPublishedResponses(limit int) ([]models.Feedback, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	var list []models.Feedback
	err := r.db.Where("response_published = TRUE AND status != ?", models.FeedbackStatusHidden).
		Order("created_day DESC, id DESC").
		Limit(limit).
		Find(&list).Error
	return list, err
}

func (r *GORMFeedbackRepository) QueryTeacherSummary(teacherID uint) (TeacherFeedbackSummary, error) {
	var summary TeacherFeedbackSummary
	type agg struct {
		TotalCount int
		AvgRating  float64
	}
	var a agg
	err := r.db.Raw(`
		SELECT COUNT(*)::int AS total_count, COALESCE(AVG(rating), 0)::float AS avg_rating
		FROM feedbacks
		WHERE target_teacher_id = ? AND status IN ('reviewed', 'actioned')`,
		teacherID,
	).Scan(&a).Error
	if err != nil {
		return summary, err
	}
	summary.TotalCount = a.TotalCount
	summary.AvgRating = RoundTo2(a.AvgRating)

	var monthly []TeacherMonthlyRating
	err = r.db.Raw(`
		SELECT TO_CHAR(created_day, 'YYYY-MM') AS month, COUNT(*)::int AS count, COALESCE(AVG(rating), 0)::float AS avg_rating
		FROM feedbacks
		WHERE target_teacher_id = ? AND status IN ('reviewed', 'actioned')
		GROUP BY TO_CHAR(created_day, 'YYYY-MM')
		ORDER BY month ASC`,
		teacherID,
	).Scan(&monthly).Error
	if err != nil {
		return summary, err
	}
	for i := range monthly {
		monthly[i].AvgRating = RoundTo2(monthly[i].AvgRating)
	}
	summary.MonthlyTrend = monthly
	return summary, nil
}

func (r *GORMFeedbackRepository) ListTeacherReviewedComments(teacherID uint) (int, []models.Feedback, error) {
	var total int64
	if err := r.db.Model(&models.Feedback{}).
		Where("target_teacher_id = ? AND status IN ?", teacherID, []string{models.FeedbackStatusReviewed, models.FeedbackStatusActioned}).
		Count(&total).Error; err != nil {
		return 0, nil, err
	}

	var list []models.Feedback
	err := r.db.Select("id, category, rating, text, created_day").
		Where("target_teacher_id = ? AND status IN ? AND TRIM(text) <> ''",
			teacherID, []string{models.FeedbackStatusReviewed, models.FeedbackStatusActioned}).
		Find(&list).Error
	return int(total), list, err
}

func (r *GORMFeedbackRepository) ListAdminFeedback(filter AdminFeedbackFilter) ([]AdminFeedbackItem, int64, error) {
	if filter.Page <= 0 {
		filter.Page = 1
	}
	if filter.Limit <= 0 || filter.Limit > 200 {
		filter.Limit = 25
	}

	q := r.db.Table("feedbacks fb").
		Select(`fb.*, COALESCE(u.name, '') AS target_teacher_name, COALESCE(sub.name, '') AS target_subject_name`).
		Joins("LEFT JOIN teachers t ON t.id = fb.target_teacher_id").
		Joins("LEFT JOIN users u ON u.id = t.user_id").
		Joins("LEFT JOIN subjects sub ON sub.id = fb.target_subject_id")

	if filter.Category != "" {
		q = q.Where("fb.category = ?", filter.Category)
	}
	if filter.Status != "" {
		q = q.Where("fb.status = ?", filter.Status)
	}
	if filter.Flagged == "true" {
		q = q.Where("fb.flagged = TRUE")
	} else if filter.Flagged == "false" {
		q = q.Where("fb.flagged = FALSE")
	}
	if filter.Urgent == "true" {
		q = q.Where("fb.urgent = TRUE")
	} else if filter.Urgent == "false" {
		q = q.Where("fb.urgent = FALSE")
	}
	if filter.TeacherID > 0 {
		q = q.Where("fb.target_teacher_id = ?", filter.TeacherID)
	}
	if filter.Month != "" {
		q = q.Where("TO_CHAR(fb.created_day, 'YYYY-MM') = ?", filter.Month)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var rows []AdminFeedbackItem
	err := q.Order("fb.urgent DESC, fb.created_day DESC, fb.id DESC").
		Offset((filter.Page - 1) * filter.Limit).
		Limit(filter.Limit).
		Scan(&rows).Error
	return rows, total, err
}

func (r *GORMFeedbackRepository) QueryAdminStats() (FeedbackStatsResponse, error) {
	stats := FeedbackStatsResponse{
		ByCategory: make(map[string]int),
		ByStatus:   make(map[string]int),
	}
	type countsRow struct {
		Total        int
		UrgentCount  int
		FlaggedCount int
	}
	var cr countsRow
	if err := r.db.Raw(`
		SELECT
			COUNT(*)::int AS total,
			COALESCE(SUM(CASE WHEN urgent THEN 1 ELSE 0 END), 0)::int AS urgent_count,
			COALESCE(SUM(CASE WHEN flagged THEN 1 ELSE 0 END), 0)::int AS flagged_count
		FROM feedbacks`).Scan(&cr).Error; err != nil {
		return stats, err
	}
	stats.Total = cr.Total
	stats.UrgentCount = cr.UrgentCount
	stats.FlaggedCount = cr.FlaggedCount

	type kvRow struct {
		Key string
		Cnt int
	}
	var cats []kvRow
	_ = r.db.Raw(`SELECT category AS key, COUNT(*)::int AS cnt FROM feedbacks GROUP BY category`).Scan(&cats).Error
	for _, c := range cats {
		stats.ByCategory[c.Key] = c.Cnt
	}
	var sts []kvRow
	_ = r.db.Raw(`SELECT status AS key, COUNT(*)::int AS cnt FROM feedbacks GROUP BY status`).Scan(&sts).Error
	for _, s := range sts {
		stats.ByStatus[s.Key] = s.Cnt
	}

	var tRows []TeacherStatsAggregate
	_ = r.db.Raw(`
		SELECT
			fb.target_teacher_id AS teacher_id,
			COALESCE(u.name, 'Unknown Teacher') AS teacher_name,
			COUNT(*)::int AS count,
			COALESCE(AVG(fb.rating), 0)::float AS avg_rating
		FROM feedbacks fb
		JOIN teachers t ON t.id = fb.target_teacher_id
		JOIN users u ON u.id = t.user_id
		WHERE fb.target_teacher_id IS NOT NULL AND fb.rating IS NOT NULL AND fb.status != 'hidden'
		GROUP BY fb.target_teacher_id, u.name
		ORDER BY count DESC, avg_rating DESC`).Scan(&tRows).Error
	for i := range tRows {
		tRows[i].AvgRating = RoundTo2(tRows[i].AvgRating)
	}
	stats.TeacherRatings = tRows
	return stats, nil
}

// FeedbackService implements truly anonymous submission, unlinkable HMAC throttling, moderation, and anonymity thresholds.
type FeedbackService struct {
	repo  FeedbackRepository
	cfg   FeedbackConfig
	nowFn func() time.Time
}

func NewFeedbackService(repo FeedbackRepository, cfg FeedbackConfig) *FeedbackService {
	if cfg.MinResponses <= 0 {
		cfg.MinResponses = DefaultFeedbackMinResponses
	}
	if cfg.MaxPerDay <= 0 {
		cfg.MaxPerDay = DefaultFeedbackMaxPerDay
	}
	if cfg.MaxTextChars <= 0 {
		cfg.MaxTextChars = DefaultFeedbackMaxChars
	}
	if cfg.TimeZone == "" {
		cfg.TimeZone = "Asia/Dhaka"
	}
	return &FeedbackService{
		repo:  repo,
		cfg:   cfg,
		nowFn: time.Now,
	}
}

func ComputeFeedbackThrottleToken(secret string, userID uint, scope, period string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(fmt.Sprintf("%d|%s|%s", userID, scope, period)))
	return hex.EncodeToString(mac.Sum(nil))
}

func (s *FeedbackService) localNow() time.Time {
	loc, err := time.LoadLocation(s.cfg.TimeZone)
	if err != nil {
		loc = time.UTC
	}
	return s.nowFn().In(loc)
}

func (s *FeedbackService) GetStudentLookups(userID uint) (*FeedbackLookupsResponse, error) {
	classID, err := s.repo.GetStudentClassIDByUserID(userID)
	if err != nil {
		return nil, err
	}
	teachers, err := s.repo.ListClassTeachers(classID)
	if err != nil {
		return nil, err
	}
	subjects, err := s.repo.ListClassSubjects(classID)
	if err != nil {
		return nil, err
	}
	return &FeedbackLookupsResponse{Teachers: teachers, Subjects: subjects}, nil
}

func (s *FeedbackService) screenText(category, text string) (flagged, urgent bool) {
	lower := strings.ToLower(text)
	for _, kw := range s.cfg.AbusiveKeywords {
		if kw != "" && strings.Contains(lower, kw) {
			flagged = true
			break
		}
	}
	if category == models.FeedbackCategorySafety {
		urgent = true
	}
	for _, kw := range s.cfg.UrgentKeywords {
		if kw != "" && strings.Contains(lower, kw) {
			urgent = true
			break
		}
	}
	return flagged, urgent
}

// SubmitAnonymous accepts student feedback, validates target belongs to the student's class,
// enforces unlinkable HMAC rate limits, and discards student identity before persisting date-only Feedback.
func (s *FeedbackService) SubmitAnonymous(userID uint, in SubmitFeedbackInput) (*SubmitFeedbackResult, error) {
	cat := strings.ToLower(strings.TrimSpace(in.Category))
	switch cat {
	case models.FeedbackCategoryTeacher, models.FeedbackCategorySubject,
		models.FeedbackCategoryFacility, models.FeedbackCategoryGeneral, models.FeedbackCategorySafety:
	default:
		return nil, ErrFeedbackInvalidCategory
	}

	text := strings.TrimSpace(in.Text)
	if utf8.RuneCountInString(text) > s.cfg.MaxTextChars {
		return nil, ErrFeedbackTextTooLong
	}

	classID, err := s.repo.GetStudentClassIDByUserID(userID)
	if err != nil {
		return nil, err
	}

	var targetTeacherID, targetSubjectID *uint
	var rating *int

	if cat == models.FeedbackCategoryTeacher {
		if in.TargetTeacherID == nil || *in.TargetTeacherID == 0 {
			return nil, ErrFeedbackTargetRequired
		}
		if in.Rating == nil || *in.Rating < 1 || *in.Rating > 5 {
			return nil, ErrFeedbackInvalidRating
		}
		ok, err := s.repo.IsTeacherInClass(*in.TargetTeacherID, classID)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, ErrFeedbackInvalidTarget
		}
		tid := *in.TargetTeacherID
		rt := *in.Rating
		targetTeacherID = &tid
		rating = &rt
	} else if cat == models.FeedbackCategorySubject {
		if in.TargetSubjectID == nil || *in.TargetSubjectID == 0 {
			return nil, ErrFeedbackTargetRequired
		}
		if in.Rating == nil || *in.Rating < 1 || *in.Rating > 5 {
			return nil, ErrFeedbackInvalidRating
		}
		ok, err := s.repo.IsSubjectInClass(*in.TargetSubjectID, classID)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, ErrFeedbackInvalidTarget
		}
		sid := *in.TargetSubjectID
		rt := *in.Rating
		targetSubjectID = &sid
		rating = &rt
	} else {
		// facility | general | safety: no rating, text required
		if text == "" {
			return nil, ErrFeedbackTextOrRating
		}
	}

	if rating == nil && text == "" {
		return nil, ErrFeedbackTextOrRating
	}

	// Unlinkable HMAC-SHA256 throttling (identity never linked to Feedback row)
	nowLoc := s.localNow()
	nowUTC := s.nowFn().UTC()
	dayKey := nowLoc.Format("2006-01-02")

	// Check weekly limit per teacher first (without burning a daily slot if blocked)
	var weeklyTok string
	if targetTeacherID != nil {
		isoYear, isoWeek := nowLoc.ISOWeek()
		weekKey := fmt.Sprintf("%d-W%02d", isoYear, isoWeek)
		weeklyTok = ComputeFeedbackThrottleToken(s.cfg.ThrottleSecret, userID, fmt.Sprintf("teacher:%d", *targetTeacherID), weekKey)
		exists, err := s.repo.TokenExists(weeklyTok)
		if err != nil {
			return nil, err
		}
		if exists {
			return nil, ErrFeedbackThrottledWeekly
		}
	}

	// Check daily quota (slots 1..MaxPerDay)
	var freeDailyTok string
	for slot := 1; slot <= s.cfg.MaxPerDay; slot++ {
		tok := ComputeFeedbackThrottleToken(s.cfg.ThrottleSecret, userID, fmt.Sprintf("daily#%d", slot), dayKey)
		exists, err := s.repo.TokenExists(tok)
		if err != nil {
			return nil, err
		}
		if !exists {
			freeDailyTok = tok
			break
		}
	}
	if freeDailyTok == "" {
		return nil, ErrFeedbackThrottledDaily
	}

	// Commit throttle tokens atomically now that both checks succeeded
	if ok, err := s.repo.InsertThrottleToken(freeDailyTok, nowUTC.Add(48*time.Hour)); err != nil {
		return nil, err
	} else if !ok {
		return nil, ErrFeedbackThrottledDaily
	}
	if weeklyTok != "" {
		if ok, err := s.repo.InsertThrottleToken(weeklyTok, nowUTC.Add(8*24*time.Hour)); err != nil {
			return nil, err
		} else if !ok {
			return nil, ErrFeedbackThrottledWeekly
		}
	}

	flagged, urgent := s.screenText(cat, text)
	createdDay := time.Date(nowLoc.Year(), nowLoc.Month(), nowLoc.Day(), 0, 0, 0, 0, time.UTC)

	fb := &models.Feedback{
		Category:        cat,
		TargetTeacherID: targetTeacherID,
		TargetSubjectID: targetSubjectID,
		Rating:          rating,
		Text:            text,
		Status:          models.FeedbackStatusNew,
		Flagged:         flagged,
		Urgent:          urgent,
		CreatedDay:      createdDay,
	}
	if err := s.repo.CreateFeedback(fb); err != nil {
		return nil, err
	}

	res := &SubmitFeedbackResult{
		Submitted: true,
		Category:  cat,
		Message:   "Thank you. Your feedback has been submitted anonymously without any user or timestamp link.",
	}
	if urgent {
		res.UrgentSupportMessage = "Because you shared a safety or urgent concern, please consider speaking directly with a trusted teacher, parent/guardian, or school counselor if you need immediate support."
	}
	return res, nil
}

func (s *FeedbackService) ListPublishedResponses() ([]PublishedResponseItem, error) {
	rows, err := s.repo.ListPublishedResponses(50)
	if err != nil {
		return nil, err
	}
	out := make([]PublishedResponseItem, 0, len(rows))
	for _, r := range rows {
		out = append(out, PublishedResponseItem{
			Category:      r.Category,
			Text:          r.Text,
			AdminResponse: r.AdminResponse,
			Month:         r.CreatedDay.Format("2006-01"),
		})
	}
	return out, nil
}

func (s *FeedbackService) GetTeacherSummary(userID uint) (*TeacherFeedbackSummary, error) {
	tid, err := s.repo.GetTeacherIDByUserID(userID)
	if err != nil {
		return nil, err
	}
	sum, err := s.repo.QueryTeacherSummary(tid)
	if err != nil {
		return nil, err
	}
	return &sum, nil
}

// GetTeacherComments enforces FEEDBACK_MIN_RESPONSES=5 anonymity threshold, strips day precision to month only,
// and cryptographically shuffles comment order.
func (s *FeedbackService) GetTeacherComments(userID uint) (*TeacherFeedbackCommentsResponse, error) {
	tid, err := s.repo.GetTeacherIDByUserID(userID)
	if err != nil {
		return nil, err
	}
	total, rows, err := s.repo.ListTeacherReviewedComments(tid)
	if err != nil {
		return nil, err
	}
	if total < s.cfg.MinResponses {
		return &TeacherFeedbackCommentsResponse{
			ThresholdMet: false,
			TotalCount:   total,
			RequiredMin:  s.cfg.MinResponses,
			Message:      "Not enough responses yet to protect anonymity",
			Comments:     []TeacherFeedbackComment{},
		}, nil
	}

	out := make([]TeacherFeedbackComment, 0, len(rows))
	for _, rw := range rows {
		out = append(out, TeacherFeedbackComment{
			Category: rw.Category,
			Rating:   rw.Rating,
			Text:     rw.Text,
			Month:    rw.CreatedDay.Format("2006-01"),
		})
	}
	shuffleCommentsCrypto(out)
	return &TeacherFeedbackCommentsResponse{
		ThresholdMet: true,
		TotalCount:   total,
		RequiredMin:  s.cfg.MinResponses,
		Comments:     out,
	}, nil
}

func shuffleCommentsCrypto(items []TeacherFeedbackComment) {
	for i := len(items) - 1; i > 0; i-- {
		nBig, err := crand.Int(crand.Reader, big.NewInt(int64(i+1)))
		if err != nil {
			continue
		}
		j := int(nBig.Int64())
		items[i], items[j] = items[j], items[i]
	}
}

func (s *FeedbackService) ListAdminFeedback(filter AdminFeedbackFilter) ([]AdminFeedbackItem, int64, error) {
	return s.repo.ListAdminFeedback(filter)
}

func (s *FeedbackService) ModerateFeedback(id uint, in AdminModerateInput) (*models.Feedback, error) {
	fb, err := s.repo.GetFeedbackByID(id)
	if err != nil {
		return nil, err
	}
	if in.Status != nil {
		st := strings.ToLower(strings.TrimSpace(*in.Status))
		switch st {
		case models.FeedbackStatusNew, models.FeedbackStatusReviewed, models.FeedbackStatusActioned, models.FeedbackStatusHidden:
			fb.Status = st
		default:
			return nil, ErrFeedbackInvalidStatus
		}
	}
	if in.Flagged != nil {
		fb.Flagged = *in.Flagged
	}
	if in.Urgent != nil {
		fb.Urgent = *in.Urgent
	}
	if in.AdminNote != nil {
		fb.AdminNote = strings.TrimSpace(*in.AdminNote)
	}
	if in.AdminResponse != nil {
		fb.AdminResponse = strings.TrimSpace(*in.AdminResponse)
	}
	if in.ResponsePublished != nil {
		fb.ResponsePublished = *in.ResponsePublished
	}
	if err := s.repo.SaveFeedback(fb); err != nil {
		return nil, err
	}
	return fb, nil
}

func (s *FeedbackService) GetAdminStats() (FeedbackStatsResponse, error) {
	return s.repo.QueryAdminStats()
}

func (s *FeedbackService) ExportAdminCSV(filter AdminFeedbackFilter) ([]byte, string, error) {
	filter.Page = 1
	filter.Limit = 200
	rows, _, err := s.repo.ListAdminFeedback(filter)
	if err != nil {
		return nil, "", err
	}

	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	_ = w.Write([]string{"ID", "CreatedDay", "Category", "TargetTeacher", "TargetSubject", "Rating", "Status", "Flagged", "Urgent", "Text", "AdminResponse", "ResponsePublished"})
	for _, r := range rows {
		rateStr := ""
		if r.Rating != nil {
			rateStr = strconv.Itoa(*r.Rating)
		}
		_ = w.Write([]string{
			strconv.FormatUint(uint64(r.ID), 10),
			r.CreatedDay.Format("2006-01-02"), // strictly date granularity only
			r.Category,
			csvSafeCell(r.TargetTeacherName),
			csvSafeCell(r.TargetSubjectName),
			rateStr,
			r.Status,
			strconv.FormatBool(r.Flagged),
			strconv.FormatBool(r.Urgent),
			csvSafeCell(r.Text),
			csvSafeCell(r.AdminResponse),
			strconv.FormatBool(r.ResponsePublished),
		})
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, "", err
	}
	return buf.Bytes(), fmt.Sprintf("feedback-export-%s.csv", s.localNow().Format("20060102")), nil
}

// StartFeedbackCleanupScheduler purges expired throttle tokens daily via sync.Once.
func StartFeedbackCleanupScheduler(db *gorm.DB) {
	if db == nil {
		return
	}
	feedbackCleanupOnce.Do(func() {
		loc, err := time.LoadLocation("Asia/Dhaka")
		if err != nil {
			loc = time.UTC
		}
		repo := NewGORMFeedbackRepository(db)
		feedbackCleanupCron = cron.New(
			cron.WithLocation(loc),
			cron.WithChain(cron.SkipIfStillRunning(cron.DefaultLogger), cron.Recover(cron.DefaultLogger)),
		)
		_, addErr := feedbackCleanupCron.AddFunc(DefaultFeedbackCleanupCron, func() {
			_, _ = repo.PurgeExpiredThrottleTokens(time.Now().UTC())
		})
		if addErr != nil {
			log.Printf("[FeedbackCleanup] Invalid cron schedule: %v", addErr)
			return
		}
		feedbackCleanupCron.Start()
		log.Println("[FeedbackCleanup] Daily expired throttle token purge scheduler started")
	})
}
