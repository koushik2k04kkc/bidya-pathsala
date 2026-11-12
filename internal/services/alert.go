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

// StudentAttendanceStats contains aggregated attendance numbers for a student.
type StudentAttendanceStats struct {
	StudentID     uint
	StudentName   string
	RollNumber    string
	ClassID       uint
	ClassName     string
	GuardianEmail string
	GuardianPhone string
	TotalDays     int
	PresentDays   int
	Percentage    float64
}

// StudentOverdueFeeAggregate summarizes overdue fees for one student.
type StudentOverdueFeeAggregate struct {
	StudentID     uint
	StudentName   string
	RollNumber    string
	ClassID       uint
	ClassName     string
	GuardianEmail string
	GuardianPhone string
	MonthsList    string
	TotalDue      float64
	FeeCount      int
}

// AlertFilter holds query parameters for filtering alert logs.
type AlertFilter struct {
	Type      string
	Status    string
	Channel   string
	StudentID uint
	From      *time.Time
	To        *time.Time
	Page      int
	Limit     int
}

// AlertStatsSummary holds counts of alerts for dashboard widgets.
type AlertStatsSummary struct {
	TotalToday       int64            `json:"total_today"`
	SentToday        int64            `json:"sent_today"`
	FailedToday      int64            `json:"failed_today"`
	SkippedToday     int64            `json:"skipped_today"`
	ByStatus30Days   map[string]int64 `json:"by_status_30d"`
	ByType30Days     map[string]int64 `json:"by_type_30d"`
	ByChannel30Days  map[string]int64 `json:"by_channel_30d"`
}

// RunSummary represents the outcome of RunAll.
type RunSummary struct {
	Created             int `json:"created"`
	Sent                int `json:"sent"`
	Failed              int `json:"failed"`
	Skipped             int `json:"skipped"`
	DuplicatesPrevented int `json:"duplicates_prevented"`
}

// AlertRepository defines database operations required by the Parent Alert Engine.
type AlertRepository interface {
	GetStudentsWithAttendanceStats(startDate, endDate time.Time, minDays int) ([]StudentAttendanceStats, error)
	GetOverdueFees(beforeDate time.Time) ([]StudentOverdueFeeAggregate, error)
	GetStudent(studentID uint) (*models.Student, error)
	CreateAlertIfNotExists(alert *models.Alert) (created bool, err error)
	UpdateAlert(alert *models.Alert) error
	ListAlerts(filter AlertFilter) (items []models.Alert, total int64, err error)
	GetAlert(id uint) (*models.Alert, error)
	GetPendingOrRetryableAlerts(maxAttempts int) ([]models.Alert, error)
	GetStats(todayStart, thirtyDaysAgo time.Time) (AlertStatsSummary, error)
}

// GORMAlertRepository implements AlertRepository using GORM and PostgreSQL.
type GORMAlertRepository struct {
	db *gorm.DB
}

// NewGORMAlertRepository creates a new GORMAlertRepository.
func NewGORMAlertRepository(db *gorm.DB) *GORMAlertRepository {
	return &GORMAlertRepository{db: db}
}

// GetStudentsWithAttendanceStats calculates attendance stats for all students with at least minDays.
func (r *GORMAlertRepository) GetStudentsWithAttendanceStats(startDate, endDate time.Time, minDays int) ([]StudentAttendanceStats, error) {
	type rawStat struct {
		StudentID     uint
		StudentName   string
		RollNumber    string
		ClassID       uint
		ClassName     string
		GuardianEmail string
		GuardianPhone string
		TotalDays     int
		PresentDays   int
	}

	var raws []rawStat
	err := r.db.Table("attendances").
		Select(`
			attendances.student_id,
			users.name AS student_name,
			students.roll_number,
			students.class_id,
			classes.name AS class_name,
			students.guardian_email,
			students.guardian_phone,
			COUNT(attendances.id) AS total_days,
			SUM(CASE WHEN attendances.status IN ('present', 'late') THEN 1 ELSE 0 END) AS present_days
		`).
		Joins("JOIN students ON students.id = attendances.student_id AND students.deleted_at IS NULL").
		Joins("JOIN users ON users.id = students.user_id AND users.deleted_at IS NULL").
		Joins("JOIN classes ON classes.id = students.class_id AND classes.deleted_at IS NULL").
		Where("attendances.deleted_at IS NULL").
		Where("attendances.date >= ? AND attendances.date <= ?", startDate, endDate).
		Group("attendances.student_id, users.name, students.roll_number, students.class_id, classes.name, students.guardian_email, students.guardian_phone").
		Having("COUNT(attendances.id) >= ?", minDays).
		Scan(&raws).Error

	if err != nil {
		return nil, err
	}

	out := make([]StudentAttendanceStats, 0, len(raws))
	for _, raw := range raws {
		pct := 0.0
		if raw.TotalDays > 0 {
			pct = (float64(raw.PresentDays) / float64(raw.TotalDays)) * 100.0
		}
		out = append(out, StudentAttendanceStats{
			StudentID:     raw.StudentID,
			StudentName:   raw.StudentName,
			RollNumber:    raw.RollNumber,
			ClassID:       raw.ClassID,
			ClassName:     raw.ClassName,
			GuardianEmail: raw.GuardianEmail,
			GuardianPhone: raw.GuardianPhone,
			TotalDays:     raw.TotalDays,
			PresentDays:   raw.PresentDays,
			Percentage:    pct,
		})
	}

	return out, nil
}

// GetOverdueFees groups overdue fees per student.
func (r *GORMAlertRepository) GetOverdueFees(beforeDate time.Time) ([]StudentOverdueFeeAggregate, error) {
	type rawFee struct {
		StudentID     uint
		StudentName   string
		RollNumber    string
		ClassID       uint
		ClassName     string
		GuardianEmail string
		GuardianPhone string
		Month         int
		Year          int
		Amount        float64
		PaidAmount    float64
	}

	var raws []rawFee
	err := r.db.Table("fees").
		Select(`
			fees.student_id,
			users.name AS student_name,
			students.roll_number,
			students.class_id,
			classes.name AS class_name,
			students.guardian_email,
			students.guardian_phone,
			fees.month,
			fees.year,
			fees.amount,
			fees.paid_amount
		`).
		Joins("JOIN students ON students.id = fees.student_id AND students.deleted_at IS NULL").
		Joins("JOIN users ON users.id = students.user_id AND users.deleted_at IS NULL").
		Joins("JOIN classes ON classes.id = students.class_id AND classes.deleted_at IS NULL").
		Where("fees.deleted_at IS NULL").
		Where("fees.status != ?", models.FeeStatusPaid).
		Where("fees.due_date IS NOT NULL AND fees.due_date < ?", beforeDate).
		Order("fees.student_id ASC, fees.year ASC, fees.month ASC").
		Scan(&raws).Error

	if err != nil {
		return nil, err
	}

	// Group fees by student
	monthNames := []string{
		"", "Jan", "Feb", "Mar", "Apr", "May", "Jun",
		"Jul", "Aug", "Sep", "Oct", "Nov", "Dec",
	}

	type studentAcc struct {
		StudentID     uint
		StudentName   string
		RollNumber    string
		ClassID       uint
		ClassName     string
		GuardianEmail string
		GuardianPhone string
		Months        []string
		TotalDue      float64
		Count         int
	}

	accMap := make(map[uint]*studentAcc)
	var orderedIDs []uint

	for _, rf := range raws {
		acc, exists := accMap[rf.StudentID]
		if !exists {
			acc = &studentAcc{
				StudentID:     rf.StudentID,
				StudentName:   rf.StudentName,
				RollNumber:    rf.RollNumber,
				ClassID:       rf.ClassID,
				ClassName:     rf.ClassName,
				GuardianEmail: rf.GuardianEmail,
				GuardianPhone: rf.GuardianPhone,
			}
			accMap[rf.StudentID] = acc
			orderedIDs = append(orderedIDs, rf.StudentID)
		}

		mName := fmt.Sprintf("%d/%d", rf.Month, rf.Year)
		if rf.Month >= 1 && rf.Month <= 12 {
			mName = fmt.Sprintf("%s %d", monthNames[rf.Month], rf.Year)
		}
		acc.Months = append(acc.Months, mName)
		due := rf.Amount - rf.PaidAmount
		if due > 0 {
			acc.TotalDue += due
		}
		acc.Count++
	}

	out := make([]StudentOverdueFeeAggregate, 0, len(orderedIDs))
	for _, sid := range orderedIDs {
		acc := accMap[sid]
		out = append(out, StudentOverdueFeeAggregate{
			StudentID:     acc.StudentID,
			StudentName:   acc.StudentName,
			RollNumber:    acc.RollNumber,
			ClassID:       acc.ClassID,
			ClassName:     acc.ClassName,
			GuardianEmail: acc.GuardianEmail,
			GuardianPhone: acc.GuardianPhone,
			MonthsList:    strings.Join(acc.Months, ", "),
			TotalDue:      acc.TotalDue,
			FeeCount:      acc.Count,
		})
	}

	return out, nil
}

// GetStudent fetches a single student with user and class relationships.
func (r *GORMAlertRepository) GetStudent(studentID uint) (*models.Student, error) {
	var s models.Student
	if err := r.db.Preload("User").Preload("Class").First(&s, studentID).Error; err != nil {
		return nil, err
	}
	return &s, nil
}

// CreateAlertIfNotExists attempts to insert an alert, ignoring duplicates on (DedupKey, Channel).
func (r *GORMAlertRepository) CreateAlertIfNotExists(alert *models.Alert) (bool, error) {
	result := r.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "dedup_key"}, {Name: "channel"}},
		DoNothing: true,
	}).Create(alert)

	if result.Error != nil {
		return false, result.Error
	}
	return result.RowsAffected > 0, nil
}

// UpdateAlert updates mutable fields of an alert.
func (r *GORMAlertRepository) UpdateAlert(alert *models.Alert) error {
	return r.db.Model(alert).Select("status", "error_msg", "attempts", "sent_at", "recipient", "subject", "message").Updates(alert).Error
}

// ListAlerts fetches paginated alert logs with student and class preloaded.
func (r *GORMAlertRepository) ListAlerts(f AlertFilter) ([]models.Alert, int64, error) {
	query := r.db.Model(&models.Alert{}).
		Preload("Student").
		Preload("Student.User").
		Preload("Student.Class")

	if f.Type != "" {
		query = query.Where("alerts.type = ?", f.Type)
	}
	if f.Status != "" {
		query = query.Where("alerts.status = ?", f.Status)
	}
	if f.Channel != "" {
		query = query.Where("alerts.channel = ?", f.Channel)
	}
	if f.StudentID > 0 {
		query = query.Where("alerts.student_id = ?", f.StudentID)
	}
	if f.From != nil {
		query = query.Where("alerts.created_at >= ?", *f.From)
	}
	if f.To != nil {
		query = query.Where("alerts.created_at <= ?", *f.To)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	limit := f.Limit
	if limit <= 0 {
		limit = 20
	} else if limit > 100 {
		limit = 100
	}

	page := f.Page
	if page <= 0 {
		page = 1
	}
	offset := (page - 1) * limit

	var items []models.Alert
	err := query.Order("alerts.created_at DESC, alerts.id DESC").Limit(limit).Offset(offset).Find(&items).Error
	if err != nil {
		return nil, 0, err
	}

	return items, total, nil
}

// GetAlert retrieves a single alert by ID with preloaded associations.
func (r *GORMAlertRepository) GetAlert(id uint) (*models.Alert, error) {
	var a models.Alert
	err := r.db.Preload("Student").Preload("Student.User").Preload("Student.Class").First(&a, id).Error
	if err != nil {
		return nil, err
	}
	return &a, nil
}

// GetPendingOrRetryableAlerts finds alerts needing delivery.
func (r *GORMAlertRepository) GetPendingOrRetryableAlerts(maxAttempts int) ([]models.Alert, error) {
	var items []models.Alert
	err := r.db.Where("status = ? OR (status = ? AND attempts < ?)", models.AlertStatusPending, models.AlertStatusFailed, maxAttempts).
		Order("id ASC").
		Find(&items).Error
	if err != nil {
		return nil, err
	}
	return items, nil
}

// GetStats returns aggregated counts of alerts for today and the last 30 days.
func (r *GORMAlertRepository) GetStats(todayStart, thirtyDaysAgo time.Time) (AlertStatsSummary, error) {
	var summary AlertStatsSummary
	summary.ByStatus30Days = make(map[string]int64)
	summary.ByType30Days = make(map[string]int64)
	summary.ByChannel30Days = make(map[string]int64)

	// Counts today
	_ = r.db.Model(&models.Alert{}).Where("created_at >= ?", todayStart).Count(&summary.TotalToday)
	_ = r.db.Model(&models.Alert{}).Where("created_at >= ? AND status = ?", todayStart, models.AlertStatusSent).Count(&summary.SentToday)
	_ = r.db.Model(&models.Alert{}).Where("created_at >= ? AND status = ?", todayStart, models.AlertStatusFailed).Count(&summary.FailedToday)
	_ = r.db.Model(&models.Alert{}).Where("created_at >= ? AND status = ?", todayStart, models.AlertStatusSkipped).Count(&summary.SkippedToday)

	// 30 days grouping by status
	type groupCount struct {
		Key   string
		Count int64
	}
	var statusGroups []groupCount
	_ = r.db.Model(&models.Alert{}).
		Select("status AS key, COUNT(*) AS count").
		Where("created_at >= ?", thirtyDaysAgo).
		Group("status").
		Scan(&statusGroups)
	for _, g := range statusGroups {
		summary.ByStatus30Days[g.Key] = g.Count
	}

	// 30 days grouping by type
	var typeGroups []groupCount
	_ = r.db.Model(&models.Alert{}).
		Select("type AS key, COUNT(*) AS count").
		Where("created_at >= ?", thirtyDaysAgo).
		Group("type").
		Scan(&typeGroups)
	for _, g := range typeGroups {
		summary.ByType30Days[g.Key] = g.Count
	}

	// 30 days grouping by channel
	var channelGroups []groupCount
	_ = r.db.Model(&models.Alert{}).
		Select("channel AS key, COUNT(*) AS count").
		Where("created_at >= ?", thirtyDaysAgo).
		Group("channel").
		Scan(&channelGroups)
	for _, g := range channelGroups {
		summary.ByChannel30Days[g.Key] = g.Count
	}

	return summary, nil
}

// --- AlertService (Business Logic) ---

// AlertService orchestrates attendance checks, overdue fee alerts, deduplication, and deliveries.
type AlertService struct {
	repo       AlertRepository
	cfg        AlertConfig
	emailNotif Notifier
	smsNotif   Notifier
}

// NewAlertService constructs an AlertService with its repository, configuration, and notifiers.
func NewAlertService(repo AlertRepository, cfg AlertConfig, emailNotif, smsNotif Notifier) *AlertService {
	return &AlertService{
		repo:       repo,
		cfg:        cfg,
		emailNotif: emailNotif,
		smsNotif:   smsNotif,
	}
}

// Config returns the active AlertConfig.
func (s *AlertService) Config() AlertConfig {
	return s.cfg
}

// Repository returns the underlying AlertRepository.
func (s *AlertService) Repository() AlertRepository {
	return s.repo
}

// RunAttendanceCheck scans all students for attendance below the configured threshold
// over the last ATTENDANCE_WINDOW_DAYS and creates email and SMS alerts.
func (s *AlertService) RunAttendanceCheck(now time.Time) (createdCount, skippedCount, dupsCount int, err error) {
	loc := DhakaLocation()
	dhakaNow := now.In(loc)
	dateKey := dhakaNow.Format("2006-01-02")

	endDate := time.Date(dhakaNow.Year(), dhakaNow.Month(), dhakaNow.Day(), 23, 59, 59, 0, loc)
	startDate := endDate.AddDate(0, 0, -s.cfg.AttendanceWindowDays)

	stats, err := s.repo.GetStudentsWithAttendanceStats(startDate, endDate, s.cfg.MinSchoolDaysForAlert)
	if err != nil {
		return 0, 0, 0, fmt.Errorf("failed to fetch attendance stats: %w", err)
	}

	for _, st := range stats {
		if st.Percentage >= s.cfg.AttendanceThresholdPercent {
			continue
		}

		content := RenderLowAttendanceAlert(s.cfg, st.StudentName, st.ClassName, st.RollNumber, st.Percentage)
		dedupBase := fmt.Sprintf("low_attendance:%d:%s", st.StudentID, dateKey)

		// Create Email Alert
		emailCreated, emailSkipped, emailDup, err := s.prepareAndSaveAlert(
			st.StudentID, models.AlertTypeLowAttendance, models.AlertChannelEmail,
			st.GuardianEmail, content.Subject, content.EmailBody, dedupBase, now,
		)
		if err != nil {
			return createdCount, skippedCount, dupsCount, err
		}
		if emailCreated {
			createdCount++
			if emailSkipped {
				skippedCount++
			}
		} else if emailDup {
			dupsCount++
		}

		// Create SMS Alert
		smsCreated, smsSkipped, smsDup, err := s.prepareAndSaveAlert(
			st.StudentID, models.AlertTypeLowAttendance, models.AlertChannelSMS,
			st.GuardianPhone, content.Subject, content.SMSBody, dedupBase, now,
		)
		if err != nil {
			return createdCount, skippedCount, dupsCount, err
		}
		if smsCreated {
			createdCount++
			if smsSkipped {
				skippedCount++
			}
		} else if smsDup {
			dupsCount++
		}
	}

	return createdCount, skippedCount, dupsCount, nil
}

// RunFeeCheck finds overdue fees past grace days and creates combined daily alerts per student.
func (s *AlertService) RunFeeCheck(now time.Time) (createdCount, skippedCount, dupsCount int, err error) {
	loc := DhakaLocation()
	dhakaNow := now.In(loc)
	dateKey := dhakaNow.Format("2006-01-02")

	todayMidnight := time.Date(dhakaNow.Year(), dhakaNow.Month(), dhakaNow.Day(), 0, 0, 0, 0, loc)
	cutoffDate := todayMidnight.AddDate(0, 0, -s.cfg.FeeOverdueGraceDays)

	aggregates, err := s.repo.GetOverdueFees(cutoffDate)
	if err != nil {
		return 0, 0, 0, fmt.Errorf("failed to fetch overdue fees: %w", err)
	}

	for _, agg := range aggregates {
		content := RenderOverdueFeeAlert(s.cfg, agg.StudentName, agg.ClassName, agg.RollNumber, agg.MonthsList, agg.TotalDue)
		dedupBase := fmt.Sprintf("overdue_fee:%d:%s", agg.StudentID, dateKey)

		// Email Alert
		emailCreated, emailSkipped, emailDup, err := s.prepareAndSaveAlert(
			agg.StudentID, models.AlertTypeOverdueFee, models.AlertChannelEmail,
			agg.GuardianEmail, content.Subject, content.EmailBody, dedupBase, now,
		)
		if err != nil {
			return createdCount, skippedCount, dupsCount, err
		}
		if emailCreated {
			createdCount++
			if emailSkipped {
				skippedCount++
			}
		} else if emailDup {
			dupsCount++
		}

		// SMS Alert
		smsCreated, smsSkipped, smsDup, err := s.prepareAndSaveAlert(
			agg.StudentID, models.AlertTypeOverdueFee, models.AlertChannelSMS,
			agg.GuardianPhone, content.Subject, content.SMSBody, dedupBase, now,
		)
		if err != nil {
			return createdCount, skippedCount, dupsCount, err
		}
		if smsCreated {
			createdCount++
			if smsSkipped {
				skippedCount++
			}
		} else if smsDup {
			dupsCount++
		}
	}

	return createdCount, skippedCount, dupsCount, nil
}

// prepareAndSaveAlert validates contact info, marks status as skipped if invalid,
// and saves the alert via CreateAlertIfNotExists.
func (s *AlertService) prepareAndSaveAlert(
	studentID uint,
	alertType, channel, rawRecipient, subject, message, dedupKey string,
	now time.Time,
) (created bool, skipped bool, dup bool, err error) {
	status := models.AlertStatusPending
	errorMsg := ""
	finalRecipient := strings.TrimSpace(rawRecipient)
	isSkipped := false

	if channel == models.AlertChannelEmail {
		valEmail, valErr := ValidateEmail(finalRecipient)
		if valErr != nil {
			status = models.AlertStatusSkipped
			errorMsg = valErr.Error()
			isSkipped = true
		} else {
			finalRecipient = valEmail
		}
	} else if channel == models.AlertChannelSMS {
		valPhone, valErr := NormalizeAndValidateBDPhone(finalRecipient)
		if valErr != nil {
			status = models.AlertStatusSkipped
			errorMsg = valErr.Error()
			isSkipped = true
		} else {
			finalRecipient = valPhone
		}
	}

	alert := &models.Alert{
		StudentID: studentID,
		Type:      alertType,
		Channel:   channel,
		Recipient: finalRecipient,
		Subject:   subject,
		Message:   message,
		Status:    status,
		ErrorMsg:  errorMsg,
		Attempts:  0,
		DedupKey:  dedupKey,
		CreatedAt: now,
		UpdatedAt: now,
	}

	wasCreated, err := s.repo.CreateAlertIfNotExists(alert)
	if err != nil {
		return false, false, false, err
	}
	if !wasCreated {
		return false, false, true, nil
	}
	return true, isSkipped, false, nil
}

// DeliverPending sends pending alerts and retries failed ones up to ALERT_MAX_ATTEMPTS.
func (s *AlertService) DeliverPending() (sent, failed int, err error) {
	alerts, err := s.repo.GetPendingOrRetryableAlerts(s.cfg.AlertMaxAttempts)
	if err != nil {
		return 0, 0, fmt.Errorf("failed to load pending alerts: %w", err)
	}

	for i := range alerts {
		a := &alerts[i]
		if a.Status == models.AlertStatusSkipped {
			continue
		}

		var notif Notifier
		if a.Channel == models.AlertChannelEmail {
			notif = s.emailNotif
		} else if a.Channel == models.AlertChannelSMS {
			notif = s.smsNotif
		}

		if notif == nil {
			a.Status = models.AlertStatusFailed
			a.ErrorMsg = fmt.Sprintf("no notifier configured for channel %s", a.Channel)
			a.Attempts++
			_ = s.repo.UpdateAlert(a)
			failed++
			continue
		}

		sendErr := notif.Send(a.Recipient, a.Subject, a.Message)
		now := time.Now()
		a.Attempts++
		a.UpdatedAt = now

		if sendErr != nil {
			a.Status = models.AlertStatusFailed
			a.ErrorMsg = sendErr.Error()
			failed++
		} else {
			a.Status = models.AlertStatusSent
			a.SentAt = &now
			a.ErrorMsg = ""
			sent++
		}

		if updateErr := s.repo.UpdateAlert(a); updateErr != nil {
			// Log but don't abort loop
		}
	}

	return sent, failed, nil
}

// DeliverSingle attempts immediate delivery of a single alert (used by Resend and Arrival hook).
func (s *AlertService) DeliverSingle(alert *models.Alert) error {
	if alert.Status == models.AlertStatusSkipped {
		return nil
	}

	var notif Notifier
	if alert.Channel == models.AlertChannelEmail {
		notif = s.emailNotif
	} else if alert.Channel == models.AlertChannelSMS {
		notif = s.smsNotif
	}

	if notif == nil {
		alert.Status = models.AlertStatusFailed
		alert.ErrorMsg = fmt.Sprintf("no notifier configured for channel %s", alert.Channel)
		alert.Attempts++
		_ = s.repo.UpdateAlert(alert)
		return errors.New(alert.ErrorMsg)
	}

	sendErr := notif.Send(alert.Recipient, alert.Subject, alert.Message)
	now := time.Now()
	alert.Attempts++
	alert.UpdatedAt = now

	if sendErr != nil {
		alert.Status = models.AlertStatusFailed
		alert.ErrorMsg = sendErr.Error()
		_ = s.repo.UpdateAlert(alert)
		return sendErr
	}

	alert.Status = models.AlertStatusSent
	alert.SentAt = &now
	alert.ErrorMsg = ""
	return s.repo.UpdateAlert(alert)
}

// RunAll executes attendance check, fee check, and pending deliveries.
func (s *AlertService) RunAll(now time.Time) (RunSummary, error) {
	var summary RunSummary

	attCreated, attSkipped, attDups, err := s.RunAttendanceCheck(now)
	if err != nil {
		return summary, fmt.Errorf("attendance check failed: %w", err)
	}

	feeCreated, feeSkipped, feeDups, err := s.RunFeeCheck(now)
	if err != nil {
		return summary, fmt.Errorf("fee check failed: %w", err)
	}

	summary.Created = attCreated + feeCreated
	summary.Skipped = attSkipped + feeSkipped
	summary.DuplicatesPrevented = attDups + feeDups

	sent, failed, err := s.DeliverPending()
	if err != nil {
		return summary, fmt.Errorf("delivery failed: %w", err)
	}

	summary.Sent = sent
	summary.Failed = failed

	return summary, nil
}

// ResendAlert re-queues and immediately delivers a failed or skipped alert.
func (s *AlertService) ResendAlert(alertID uint, force bool) (*models.Alert, error) {
	alert, err := s.repo.GetAlert(alertID)
	if err != nil {
		return nil, err
	}

	if alert.Status == models.AlertStatusSent && !force {
		return nil, errors.New("alert has already been sent (use force=true to override)")
	}

	// Revalidate contact if it was previously skipped
	if alert.Channel == models.AlertChannelEmail {
		val, valErr := ValidateEmail(alert.Recipient)
		if valErr != nil {
			alert.Status = models.AlertStatusSkipped
			alert.ErrorMsg = valErr.Error()
			_ = s.repo.UpdateAlert(alert)
			return alert, nil
		}
		alert.Recipient = val
	} else if alert.Channel == models.AlertChannelSMS {
		val, valErr := NormalizeAndValidateBDPhone(alert.Recipient)
		if valErr != nil {
			alert.Status = models.AlertStatusSkipped
			alert.ErrorMsg = valErr.Error()
			_ = s.repo.UpdateAlert(alert)
			return alert, nil
		}
		alert.Recipient = val
	}

	alert.Status = models.AlertStatusPending
	alert.ErrorMsg = ""
	_ = s.DeliverSingle(alert)
	return alert, nil
}

// Helper sorting
func sortAlertsDesc(items []models.Alert) {
	sort.Slice(items, func(i, j int) bool {
		if items[i].CreatedAt.Equal(items[j].CreatedAt) {
			return items[i].ID > items[j].ID
		}
		return items[i].CreatedAt.After(items[j].CreatedAt)
	})
}
