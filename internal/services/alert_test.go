package services

import (
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/user/vidya-pathsala/internal/models"
)

// mockAlertRepo implements AlertRepository in memory for unit testing without a database.
type mockAlertRepo struct {
	mu         sync.Mutex
	students   map[uint]*models.Student
	attStats   []StudentAttendanceStats
	overdue    []StudentOverdueFeeAggregate
	alerts     map[string]*models.Alert // key: dedup_key + ":" + channel
	alertList  []*models.Alert
	nextID     uint
	updateHook func(a *models.Alert)
}

func newMockAlertRepo() *mockAlertRepo {
	return &mockAlertRepo{
		students:  make(map[uint]*models.Student),
		alerts:    make(map[string]*models.Alert),
		alertList: make([]*models.Alert, 0),
		nextID:    1,
	}
}

func (m *mockAlertRepo) GetStudentsWithAttendanceStats(startDate, endDate time.Time, minDays int) ([]StudentAttendanceStats, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []StudentAttendanceStats
	for _, s := range m.attStats {
		if s.TotalDays >= minDays {
			out = append(out, s)
		}
	}
	return out, nil
}

func (m *mockAlertRepo) GetOverdueFees(beforeDate time.Time) ([]StudentOverdueFeeAggregate, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.overdue, nil
}

func (m *mockAlertRepo) GetStudent(studentID uint) (*models.Student, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.students[studentID]
	if !ok {
		return nil, errors.New("student not found")
	}
	return s, nil
}

func (m *mockAlertRepo) CreateAlertIfNotExists(alert *models.Alert) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := fmt.Sprintf("%s:%s", alert.DedupKey, alert.Channel)
	if _, exists := m.alerts[key]; exists {
		return false, nil
	}
	alert.ID = m.nextID
	m.nextID++
	cloned := *alert
	m.alerts[key] = &cloned
	m.alertList = append(m.alertList, &cloned)
	*alert = cloned
	return true, nil
}

func (m *mockAlertRepo) UpdateAlert(alert *models.Alert) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := fmt.Sprintf("%s:%s", alert.DedupKey, alert.Channel)
	if existing, ok := m.alerts[key]; ok {
		*existing = *alert
	}
	for i, a := range m.alertList {
		if a.ID == alert.ID {
			m.alertList[i] = alert
			break
		}
	}
	if m.updateHook != nil {
		m.updateHook(alert)
	}
	return nil
}

func (m *mockAlertRepo) ListAlerts(f AlertFilter) ([]models.Alert, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var filtered []models.Alert
	for _, a := range m.alertList {
		if f.Type != "" && a.Type != f.Type {
			continue
		}
		if f.Status != "" && a.Status != f.Status {
			continue
		}
		if f.Channel != "" && a.Channel != f.Channel {
			continue
		}
		if f.StudentID > 0 && a.StudentID != f.StudentID {
			continue
		}
		filtered = append(filtered, *a)
	}
	return filtered, int64(len(filtered)), nil
}

func (m *mockAlertRepo) GetAlert(id uint) (*models.Alert, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, a := range m.alertList {
		if a.ID == id {
			cloned := *a
			return &cloned, nil
		}
	}
	return nil, errors.New("alert not found")
}

func (m *mockAlertRepo) GetPendingOrRetryableAlerts(maxAttempts int) ([]models.Alert, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []models.Alert
	for _, a := range m.alertList {
		if a.Status == models.AlertStatusPending || (a.Status == models.AlertStatusFailed && a.Attempts < maxAttempts) {
			out = append(out, *a)
		}
	}
	return out, nil
}

func (m *mockAlertRepo) GetStats(todayStart, thirtyDaysAgo time.Time) (AlertStatsSummary, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	summary := AlertStatsSummary{
		ByStatus30Days:  make(map[string]int64),
		ByType30Days:    make(map[string]int64),
		ByChannel30Days: make(map[string]int64),
	}
	for _, a := range m.alertList {
		if a.CreatedAt.After(todayStart) || a.CreatedAt.Equal(todayStart) {
			summary.TotalToday++
			switch a.Status {
			case models.AlertStatusSent:
				summary.SentToday++
			case models.AlertStatusFailed:
				summary.FailedToday++
			case models.AlertStatusSkipped:
				summary.SkippedToday++
			}
		}
		if a.CreatedAt.After(thirtyDaysAgo) || a.CreatedAt.Equal(thirtyDaysAgo) {
			summary.ByStatus30Days[a.Status]++
			summary.ByType30Days[a.Type]++
			summary.ByChannel30Days[a.Channel]++
		}
	}
	return summary, nil
}

// mockFailingNotifier can simulate transient or permanent delivery failures.
type mockFailingNotifier struct {
	channel     string
	mu          sync.Mutex
	failCount   int
	totalCalls  int
	failMessage string
}

func (m *mockFailingNotifier) Channel() string {
	return m.channel
}

func (m *mockFailingNotifier) Send(to, subject, body string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.totalCalls++
	if m.failCount > 0 {
		m.failCount--
		return errors.New(m.failMessage)
	}
	return nil
}

func TestAlertEngineScenarios(t *testing.T) {
	now := time.Date(2026, 11, 12, 9, 0, 0, 0, DhakaLocation())

	t.Run("attendance threshold: 75% no alert, 74.9% triggers alert", func(t *testing.T) {
		repo := newMockAlertRepo()
		repo.attStats = []StudentAttendanceStats{
			{StudentID: 1, StudentName: "Student A", RollNumber: "101", ClassName: "Class 9", GuardianEmail: "parent.a@example.com", GuardianPhone: "01711111111", TotalDays: 20, PresentDays: 15, Percentage: 75.0},
			{StudentID: 2, StudentName: "Student B", RollNumber: "102", ClassName: "Class 9", GuardianEmail: "parent.b@example.com", GuardianPhone: "01722222222", TotalDays: 200, PresentDays: 149, Percentage: 74.5},
		}

		cfg := LoadAlertConfig()
		emailNotif := NewLogNotifier(models.AlertChannelEmail)
		smsNotif := NewLogNotifier(models.AlertChannelSMS)
		svc := NewAlertService(repo, cfg, emailNotif, smsNotif)

		created, _, dups, err := svc.RunAttendanceCheck(now)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if dups != 0 {
			t.Errorf("expected 0 dups on initial run, got %d", dups)
		}
		// Student 1 (75%) should NOT trigger alert.
		// Student 2 (74.5%) should trigger 2 alerts (1 email + 1 sms).
		if created != 2 {
			t.Errorf("expected 2 created alerts (1 student * 2 channels), got %d", created)
		}

		alerts, _, _ := repo.ListAlerts(AlertFilter{StudentID: 1})
		if len(alerts) != 0 {
			t.Errorf("expected 0 alerts for 75%% attendance, got %d", len(alerts))
		}

		alertsB, _, _ := repo.ListAlerts(AlertFilter{StudentID: 2})
		if len(alertsB) != 2 {
			t.Errorf("expected 2 alerts for 74.5%% attendance, got %d", len(alertsB))
		}
	})

	t.Run("too few records (< min school days) is ignored", func(t *testing.T) {
		repo := newMockAlertRepo()
		repo.attStats = []StudentAttendanceStats{
			{StudentID: 3, StudentName: "Student C", RollNumber: "103", ClassName: "Class 9", GuardianEmail: "parent.c@example.com", GuardianPhone: "01733333333", TotalDays: 4, PresentDays: 1, Percentage: 25.0},
		}

		cfg := LoadAlertConfig()
		cfg.MinSchoolDaysForAlert = 5
		svc := NewAlertService(repo, cfg, NewLogNotifier(models.AlertChannelEmail), NewLogNotifier(models.AlertChannelSMS))

		created, _, _, err := svc.RunAttendanceCheck(now)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if created != 0 {
			t.Errorf("expected 0 alerts for student with only 4 records, got %d", created)
		}
	})

	t.Run("no records generates zero alerts", func(t *testing.T) {
		repo := newMockAlertRepo()
		repo.attStats = nil
		cfg := LoadAlertConfig()
		svc := NewAlertService(repo, cfg, NewLogNotifier(models.AlertChannelEmail), NewLogNotifier(models.AlertChannelSMS))

		created, _, _, err := svc.RunAttendanceCheck(now)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if created != 0 {
			t.Errorf("expected 0 alerts for empty attendance, got %d", created)
		}
	})

	t.Run("duplicate prevention: second run on the same day creates zero new alerts", func(t *testing.T) {
		repo := newMockAlertRepo()
		repo.attStats = []StudentAttendanceStats{
			{StudentID: 4, StudentName: "Student D", RollNumber: "104", ClassName: "Class 9", GuardianEmail: "parent.d@example.com", GuardianPhone: "01744444444", TotalDays: 10, PresentDays: 5, Percentage: 50.0},
		}
		cfg := LoadAlertConfig()
		svc := NewAlertService(repo, cfg, NewLogNotifier(models.AlertChannelEmail), NewLogNotifier(models.AlertChannelSMS))

		created1, _, dups1, _ := svc.RunAttendanceCheck(now)
		if created1 != 2 || dups1 != 0 {
			t.Fatalf("run 1: expected created=2 dups=0, got created=%d dups=%d", created1, dups1)
		}

		created2, _, dups2, _ := svc.RunAttendanceCheck(now)
		if created2 != 0 || dups2 != 2 {
			t.Errorf("run 2: expected created=0 dups=2, got created=%d dups=%d", created2, dups2)
		}
	})

	t.Run("fee checks: multiple overdue fees are combined into one daily alert per student", func(t *testing.T) {
		repo := newMockAlertRepo()
		repo.overdue = []StudentOverdueFeeAggregate{
			{StudentID: 5, StudentName: "Student E", RollNumber: "105", ClassName: "Class 9", GuardianEmail: "parent.e@example.com", GuardianPhone: "01755555555", MonthsList: "Jan 2026, Feb 2026", TotalDue: 2500, FeeCount: 2},
		}
		cfg := LoadAlertConfig()
		svc := NewAlertService(repo, cfg, NewLogNotifier(models.AlertChannelEmail), NewLogNotifier(models.AlertChannelSMS))

		created, _, dups, err := svc.RunFeeCheck(now)
		if err != nil {
			t.Fatalf("unexpected fee check error: %v", err)
		}
		if created != 2 || dups != 0 {
			t.Errorf("expected 2 created (1 email, 1 sms) and 0 dups, got created=%d dups=%d", created, dups)
		}

		// Running again same day gives 0 new alerts
		c2, _, d2, _ := svc.RunFeeCheck(now)
		if c2 != 0 || d2 != 2 {
			t.Errorf("expected 0 new and 2 dups prevented, got created=%d dups=%d", c2, d2)
		}
	})

	t.Run("missing or invalid contacts are saved with status=skipped and error_msg", func(t *testing.T) {
		repo := newMockAlertRepo()
		repo.attStats = []StudentAttendanceStats{
			{
				StudentID:     6,
				StudentName:   "Student F",
				RollNumber:    "106",
				ClassName:     "Class 9",
				GuardianEmail: "",             // Missing email
				GuardianPhone: "invalid-phone", // Invalid BD phone
				TotalDays:     10,
				PresentDays:   3,
				Percentage:    30.0,
			},
		}
		cfg := LoadAlertConfig()
		emailNotif := NewLogNotifier(models.AlertChannelEmail)
		smsNotif := NewLogNotifier(models.AlertChannelSMS)
		svc := NewAlertService(repo, cfg, emailNotif, smsNotif)

		created, skipped, _, err := svc.RunAttendanceCheck(now)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if created != 2 || skipped != 2 {
			t.Fatalf("expected 2 alerts created and 2 skipped, got created=%d skipped=%d", created, skipped)
		}

		alerts, _, _ := repo.ListAlerts(AlertFilter{StudentID: 6})
		for _, a := range alerts {
			if a.Status != models.AlertStatusSkipped {
				t.Errorf("channel %s: expected status=skipped, got %s", a.Channel, a.Status)
			}
			if a.ErrorMsg == "" {
				t.Errorf("channel %s: expected error message for skipped contact, got empty", a.Channel)
			}
		}

		// DeliverPending should skip them without sending
		sent, failed, err := svc.DeliverPending()
		if err != nil {
			t.Fatalf("deliver error: %v", err)
		}
		if sent != 0 || failed != 0 {
			t.Errorf("expected sent=0 failed=0, got sent=%d failed=%d", sent, failed)
		}
	})

	t.Run("notifier failure and retry up to max attempts", func(t *testing.T) {
		repo := newMockAlertRepo()
		repo.attStats = []StudentAttendanceStats{
			{
				StudentID:     7,
				StudentName:   "Student G",
				RollNumber:    "107",
				ClassName:     "Class 9",
				GuardianEmail: "parent.g@example.com",
				GuardianPhone: "01777777777",
				TotalDays:     10,
				PresentDays:   2,
				Percentage:    20.0,
			},
		}
		cfg := LoadAlertConfig()
		cfg.AlertMaxAttempts = 3

		failingEmail := &mockFailingNotifier{
			channel:     models.AlertChannelEmail,
			failCount:   2, // will fail 2 times then succeed on 3rd attempt
			failMessage: "simulated SMTP network timeout",
		}
		okSMS := NewLogNotifier(models.AlertChannelSMS)
		svc := NewAlertService(repo, cfg, failingEmail, okSMS)

		// 1. Run check -> creates 1 email (pending) + 1 sms (pending)
		svc.RunAttendanceCheck(now)

		// 2. Deliver Attempt 1: SMS succeeds, Email fails
		sent1, failed1, _ := svc.DeliverPending()
		if sent1 != 1 || failed1 != 1 {
			t.Errorf("attempt 1: expected sent=1 failed=1, got sent=%d failed=%d", sent1, failed1)
		}

		// Check email alert status in repo
		alerts, _, _ := repo.ListAlerts(AlertFilter{StudentID: 7, Channel: models.AlertChannelEmail})
		if len(alerts) != 1 || alerts[0].Status != models.AlertStatusFailed || alerts[0].Attempts != 1 {
			t.Fatalf("expected 1 failed email alert with attempts=1, got %+v", alerts)
		}

		// 3. Deliver Attempt 2: Email fails again (failCount was 2, now 0)
		sent2, failed2, _ := svc.DeliverPending()
		if sent2 != 0 || failed2 != 1 {
			t.Errorf("attempt 2: expected sent=0 failed=1, got sent=%d failed=%d", sent2, failed2)
		}

		// 4. Deliver Attempt 3: Email succeeds on 3rd attempt
		sent3, failed3, _ := svc.DeliverPending()
		if sent3 != 1 || failed3 != 0 {
			t.Errorf("attempt 3: expected sent=1 failed=0, got sent=%d failed=%d", sent3, failed3)
		}

		alertsFinal, _, _ := repo.ListAlerts(AlertFilter{StudentID: 7, Channel: models.AlertChannelEmail})
		if alertsFinal[0].Status != models.AlertStatusSent || alertsFinal[0].Attempts != 3 || alertsFinal[0].SentAt == nil {
			t.Errorf("expected final email status=sent with attempts=3, got %+v", alertsFinal[0])
		}
	})

	t.Run("max attempts reached: alerts are not retried beyond AlertMaxAttempts", func(t *testing.T) {
		repo := newMockAlertRepo()
		repo.attStats = []StudentAttendanceStats{
			{StudentID: 8, StudentName: "Student H", RollNumber: "108", ClassName: "Class 9", GuardianEmail: "parent.h@example.com", GuardianPhone: "01788888888", TotalDays: 10, PresentDays: 1, Percentage: 10.0},
		}
		cfg := LoadAlertConfig()
		cfg.AlertMaxAttempts = 2

		failingEmail := &mockFailingNotifier{
			channel:     models.AlertChannelEmail,
			failCount:   999, // always fails
			failMessage: "permanent auth failure",
		}
		svc := NewAlertService(repo, cfg, failingEmail, NewLogNotifier(models.AlertChannelSMS))

		svc.RunAttendanceCheck(now)

		// Attempt 1
		svc.DeliverPending()
		// Attempt 2
		svc.DeliverPending()

		// Attempt 3: email alert should have attempts=2 which is not < AlertMaxAttempts (2), so it is skipped from retry queue
		sent, failed, _ := svc.DeliverPending()
		if sent != 0 || failed != 0 {
			t.Errorf("attempt 3: expected 0 deliveries because max attempts reached, got sent=%d failed=%d", sent, failed)
		}
	})

	t.Run("RunAll full integration summary", func(t *testing.T) {
		repo := newMockAlertRepo()
		repo.attStats = []StudentAttendanceStats{
			{StudentID: 9, StudentName: "Student I", RollNumber: "109", ClassName: "Class 9", GuardianEmail: "parent.i@example.com", GuardianPhone: "01799999999", TotalDays: 20, PresentDays: 10, Percentage: 50.0},
		}
		repo.overdue = []StudentOverdueFeeAggregate{
			{StudentID: 9, StudentName: "Student I", RollNumber: "109", ClassName: "Class 9", GuardianEmail: "parent.i@example.com", GuardianPhone: "01799999999", MonthsList: "Oct 2026", TotalDue: 1200, FeeCount: 1},
		}
		cfg := LoadAlertConfig()
		svc := NewAlertService(repo, cfg, NewLogNotifier(models.AlertChannelEmail), NewLogNotifier(models.AlertChannelSMS))

		summary, err := svc.RunAll(now)
		if err != nil {
			t.Fatalf("RunAll error: %v", err)
		}
		// 1 student has low attendance (2 alerts) + overdue fee (2 alerts) = 4 created, 4 sent
		if summary.Created != 4 || summary.Sent != 4 || summary.DuplicatesPrevented != 0 {
			t.Errorf("unexpected summary on 1st run: %+v", summary)
		}

		// 2nd run same day
		summary2, err := svc.RunAll(now)
		if err != nil {
			t.Fatalf("RunAll 2nd error: %v", err)
		}
		if summary2.Created != 0 || summary2.DuplicatesPrevented != 4 {
			t.Errorf("unexpected summary on 2nd run: %+v", summary2)
		}
	})
}
