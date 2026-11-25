package services

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/user/vidya-pathsala/internal/models"
	"gorm.io/gorm"
)

type mockGateRepo struct {
	sync.Mutex
	students    map[uint]*models.Student
	studentQRs  map[uint]*models.StudentQR
	attendances map[string]*models.Attendance // key: "studentID:YYYY-MM-DD"
	scanLogs    []*models.GateScanLog
	nextAttID   uint
}

func newMockGateRepo() *mockGateRepo {
	return &mockGateRepo{
		students:    make(map[uint]*models.Student),
		studentQRs:  make(map[uint]*models.StudentQR),
		attendances: make(map[string]*models.Attendance),
	}
}

func (m *mockGateRepo) GetDB() *gorm.DB {
	return nil
}

func (m *mockGateRepo) GetStudent(studentID uint) (*models.Student, error) {
	m.Lock()
	defer m.Unlock()
	s, ok := m.students[studentID]
	if !ok {
		return nil, errors.New("student not found")
	}
	return s, nil
}

func (m *mockGateRepo) GetStudentByUserID(userID uint) (*models.Student, error) {
	m.Lock()
	defer m.Unlock()
	for _, s := range m.students {
		if s.UserID == userID {
			return s, nil
		}
	}
	return nil, errors.New("student not found")
}

func (m *mockGateRepo) GetOrCreateStudentQR(studentID uint) (*models.StudentQR, error) {
	m.Lock()
	defer m.Unlock()
	sqr, ok := m.studentQRs[studentID]
	if !ok {
		sqr = &models.StudentQR{
			ID:        uint(len(m.studentQRs) + 1),
			StudentID: studentID,
			Version:   1,
		}
		m.studentQRs[studentID] = sqr
	}
	return sqr, nil
}

func (m *mockGateRepo) BumpQRVersion(studentID uint, byUser uint) (*models.StudentQR, error) {
	m.Lock()
	defer m.Unlock()
	sqr, ok := m.studentQRs[studentID]
	if !ok {
		sqr = &models.StudentQR{
			ID:        uint(len(m.studentQRs) + 1),
			StudentID: studentID,
			Version:   1,
		}
		m.studentQRs[studentID] = sqr
	}
	sqr.Version++
	now := time.Now()
	sqr.RegeneratedAt = &now
	sqr.RegeneratedBy = &byUser
	return sqr, nil
}

func (m *mockGateRepo) GetAttendance(studentID uint, date time.Time) (*models.Attendance, error) {
	m.Lock()
	defer m.Unlock()
	key := fmt.Sprintf("%d:%s", studentID, date.Format("2006-01-02"))
	att, ok := m.attendances[key]
	if !ok {
		return nil, nil
	}
	// Return copy
	copyAtt := *att
	return &copyAtt, nil
}

func (m *mockGateRepo) CreateAttendanceIfAbsent(att *models.Attendance) (*models.Attendance, bool, error) {
	m.Lock()
	defer m.Unlock()
	key := fmt.Sprintf("%d:%s", att.StudentID, att.Date.Format("2006-01-02"))
	if existing, ok := m.attendances[key]; ok {
		copyAtt := *existing
		return &copyAtt, false, nil
	}

	m.nextAttID++
	saved := *att
	saved.ID = m.nextAttID
	m.attendances[key] = &saved
	copyAtt := saved
	return &copyAtt, true, nil
}

func (m *mockGateRepo) UpdateAbsentToPresent(id uint, newStatus string, checkInTime time.Time) (bool, error) {
	m.Lock()
	defer m.Unlock()
	for _, att := range m.attendances {
		if att.ID == id {
			if att.Status == models.AttendanceStatusAbsent {
				att.Status = newStatus
				att.CheckInTime = &checkInTime
				att.Source = models.AttendanceSourceQR
				return true, nil
			}
			return false, nil
		}
	}
	return false, nil
}

func (m *mockGateRepo) CreateScanLog(scanLog *models.GateScanLog) error {
	m.Lock()
	defer m.Unlock()
	m.scanLogs = append(m.scanLogs, scanLog)
	return nil
}

func (m *mockGateRepo) ListTodayCheckIns(date time.Time, classID, sectionID uint) ([]models.Attendance, error) {
	m.Lock()
	defer m.Unlock()
	dateStr := date.Format("2006-01-02")
	var list []models.Attendance
	for _, att := range m.attendances {
		if att.Date.Format("2006-01-02") == dateStr {
			list = append(list, *att)
		}
	}
	return list, nil
}

func (m *mockGateRepo) CountExpectedStudents(classID, sectionID uint) (int64, error) {
	m.Lock()
	defer m.Unlock()
	var count int64
	for _, s := range m.students {
		if s.User != nil && s.User.IsActive {
			count++
		}
	}
	return count, nil
}

func (m *mockGateRepo) ListStudentsForCards(classID, sectionID uint) ([]models.Student, error) {
	m.Lock()
	defer m.Unlock()
	var list []models.Student
	for _, s := range m.students {
		if s.User != nil && s.User.IsActive {
			list = append(list, *s)
		}
	}
	return list, nil
}

func (m *mockGateRepo) GetClassLookups() ([]ClassLookupOption, error) {
	return []ClassLookupOption{
		{ClassID: 1, ClassName: "Class 10", SectionID: 1, SectionName: "A", StudentCount: 10},
	}, nil
}

func setupTestStudent(repo *mockGateRepo, id uint, name, roll string, active bool) *models.Student {
	s := &models.Student{
		ID:         id,
		UserID:     id * 10,
		RollNumber: roll,
		ClassID:    1,
		SectionID:  1,
		User: &models.User{
			ID:       id * 10,
			Name:     name,
			Email:    fmt.Sprintf("student%d@example.com", id),
			Role:     models.RoleStudent,
			IsActive: active,
		},
		Class:   &models.Class{ID: 1, Name: "Class 10"},
		Section: &models.Section{ID: 1, Name: "A"},
	}
	repo.students[id] = s
	return s
}

func TestGateCheckIn_FirstScanPresent(t *testing.T) {
	repo := newMockGateRepo()
	setupTestStudent(repo, 1, "Tanvir Ahmed", "101", true)

	loc, _ := time.LoadLocation("Asia/Dhaka")
	cfg := GateConfig{
		QRSecret:            "secret-123",
		GateTZ:              "Asia/Dhaka",
		Location:            loc,
		GateLateAfter:       "08:30",
		LateHour:            8,
		LateMinute:          30,
		ScanCooldownSeconds: 0,
		QRPrefix:            "VPQR1:",
	}

	svc := NewGateService(repo, cfg)

	token, err := GenerateToken(1, 1, cfg.QRSecret, cfg.QRPrefix)
	if err != nil {
		t.Fatalf("GenerateToken failed: %v", err)
	}

	// Scan at 08:00 AM (Dhaka time) -> Present
	scanTime := time.Date(2026, 11, 26, 8, 0, 0, 0, loc)
	res, err := svc.CheckIn(token, 999, scanTime, "TestAgent")
	if err != nil {
		t.Fatalf("CheckIn returned error: %v", err)
	}

	if res.Result != models.ScanResultCheckedIn {
		t.Errorf("expected result checked_in, got %s", res.Result)
	}
	if res.Status != models.AttendanceStatusPresent {
		t.Errorf("expected status present, got %s", res.Status)
	}
	if res.CheckInTime == nil || !res.CheckInTime.Equal(scanTime) {
		t.Errorf("expected check in time %v, got %v", scanTime, res.CheckInTime)
	}
}

func TestGateCheckIn_ScanAfterLateCutoff(t *testing.T) {
	repo := newMockGateRepo()
	setupTestStudent(repo, 2, "Sumaiya Akter", "102", true)

	loc, _ := time.LoadLocation("Asia/Dhaka")
	cfg := GateConfig{
		QRSecret:            "secret-123",
		GateTZ:              "Asia/Dhaka",
		Location:            loc,
		GateLateAfter:       "08:30",
		LateHour:            8,
		LateMinute:          30,
		ScanCooldownSeconds: 0,
		QRPrefix:            "VPQR1:",
	}
	svc := NewGateService(repo, cfg)

	token, _ := GenerateToken(2, 1, cfg.QRSecret, cfg.QRPrefix)

	// Scan at 08:45 AM (Dhaka time) -> Late
	scanTime := time.Date(2026, 11, 26, 8, 45, 0, 0, loc)
	res, err := svc.CheckIn(token, 999, scanTime, "TestAgent")
	if err != nil {
		t.Fatalf("CheckIn returned error: %v", err)
	}

	if res.Result != models.ScanResultCheckedIn {
		t.Errorf("expected result checked_in, got %s", res.Result)
	}
	if res.Status != models.AttendanceStatusLate {
		t.Errorf("expected status late, got %s", res.Status)
	}
}

func TestGateCheckIn_DuplicateScanKeepsOriginalTime(t *testing.T) {
	repo := newMockGateRepo()
	setupTestStudent(repo, 3, "Rahim", "103", true)

	loc, _ := time.LoadLocation("Asia/Dhaka")
	cfg := GateConfig{
		QRSecret:            "secret-123",
		GateTZ:              "Asia/Dhaka",
		Location:            loc,
		GateLateAfter:       "08:30",
		LateHour:            8,
		LateMinute:          30,
		ScanCooldownSeconds: 0, // disable cooldown cache to test DB duplicate check
		QRPrefix:            "VPQR1:",
	}
	svc := NewGateService(repo, cfg)

	token, _ := GenerateToken(3, 1, cfg.QRSecret, cfg.QRPrefix)

	t1 := time.Date(2026, 11, 26, 8, 5, 0, 0, loc)
	res1, _ := svc.CheckIn(token, 999, t1, "TestAgent")
	if res1.Result != models.ScanResultCheckedIn {
		t.Fatalf("first scan failed: %v", res1.Result)
	}

	// 2nd scan 20 minutes later
	t2 := time.Date(2026, 11, 26, 8, 25, 0, 0, loc)
	res2, _ := svc.CheckIn(token, 999, t2, "TestAgent")

	if res2.Result != models.ScanResultAlreadyCheckedIn {
		t.Errorf("expected result already_checked_in, got %s", res2.Result)
	}
	if res2.CheckInTime == nil || !res2.CheckInTime.Equal(t1) {
		t.Errorf("expected original check in time %v, got %v", t1, res2.CheckInTime)
	}
}

func TestGateCheckIn_AbsentToPresentUpdate(t *testing.T) {
	repo := newMockGateRepo()
	setupTestStudent(repo, 4, "Karim", "104", true)

	loc, _ := time.LoadLocation("Asia/Dhaka")
	cfg := GateConfig{
		QRSecret:            "secret-123",
		GateTZ:              "Asia/Dhaka",
		Location:            loc,
		GateLateAfter:       "08:30",
		LateHour:            8,
		LateMinute:          30,
		ScanCooldownSeconds: 0,
		QRPrefix:            "VPQR1:",
	}
	svc := NewGateService(repo, cfg)

	token, _ := GenerateToken(4, 1, cfg.QRSecret, cfg.QRPrefix)

	// Pre-create absent row for today
	today := time.Date(2026, 11, 26, 0, 0, 0, 0, time.UTC)
	repo.attendances["4:2026-11-26"] = &models.Attendance{
		ID:        100,
		StudentID: 4,
		Date:      today,
		Status:    models.AttendanceStatusAbsent,
		Source:    models.AttendanceSourceManual,
	}

	// Student scans QR at gate at 08:10 AM
	scanTime := time.Date(2026, 11, 26, 8, 10, 0, 0, loc)
	res, err := svc.CheckIn(token, 999, scanTime, "TestAgent")
	if err != nil {
		t.Fatalf("CheckIn returned error: %v", err)
	}

	if res.Result != models.ScanResultUpdatedFromAbsent {
		t.Errorf("expected updated_from_absent, got %s", res.Result)
	}
	if res.Status != models.AttendanceStatusPresent {
		t.Errorf("expected status present, got %s", res.Status)
	}
}

func TestGateCheckIn_InactiveAndUnknownStudents(t *testing.T) {
	repo := newMockGateRepo()
	setupTestStudent(repo, 5, "Inactive Student", "105", false) // User.IsActive = false

	loc, _ := time.LoadLocation("Asia/Dhaka")
	cfg := GateConfig{
		QRSecret:      "secret-123",
		GateTZ:        "Asia/Dhaka",
		Location:      loc,
		GateLateAfter: "08:30",
		QRPrefix:      "VPQR1:",
	}
	svc := NewGateService(repo, cfg)

	// 1. Inactive student
	tokenInactive, _ := GenerateToken(5, 1, cfg.QRSecret, cfg.QRPrefix)
	res1, _ := svc.CheckIn(tokenInactive, 999, time.Now(), "Agent")
	if res1.Result != models.ScanResultInactiveStudent {
		t.Errorf("expected inactive_student, got %s", res1.Result)
	}

	// 2. Unknown student (valid signature, but student 999 does not exist in DB)
	tokenUnknown, _ := GenerateToken(999, 1, cfg.QRSecret, cfg.QRPrefix)
	res2, _ := svc.CheckIn(tokenUnknown, 999, time.Now(), "Agent")
	if res2.Result != models.ScanResultStudentNotFound {
		t.Errorf("expected student_not_found, got %s", res2.Result)
	}
}

func TestGateCheckIn_GateClosedWhenEnforced(t *testing.T) {
	repo := newMockGateRepo()
	setupTestStudent(repo, 6, "Night Owl", "106", true)

	loc, _ := time.LoadLocation("Asia/Dhaka")
	cfg := GateConfig{
		QRSecret:          "secret-123",
		GateTZ:            "Asia/Dhaka",
		Location:          loc,
		GateHoursEnforced: true,
		GateOpenFrom:      "05:00",
		OpenHour:          5,
		OpenMinute:        0,
		GateOpenUntil:     "16:00",
		CloseHour:         16,
		CloseMinute:       0,
		QRPrefix:          "VPQR1:",
	}
	svc := NewGateService(repo, cfg)

	token, _ := GenerateToken(6, 1, cfg.QRSecret, cfg.QRPrefix)

	// Scan at 03:00 AM (Gate closed)
	nightScan := time.Date(2026, 11, 26, 3, 0, 0, 0, loc)
	res, _ := svc.CheckIn(token, 999, nightScan, "Agent")
	if res.Result != models.ScanResultGateClosed {
		t.Errorf("expected gate_closed, got %s", res.Result)
	}
}

func TestGateCheckIn_TimezoneEdgeCase(t *testing.T) {
	repo := newMockGateRepo()
	setupTestStudent(repo, 7, "TZ Tester", "107", true)

	loc, _ := time.LoadLocation("Asia/Dhaka")
	cfg := GateConfig{
		QRSecret:      "secret-123",
		GateTZ:        "Asia/Dhaka",
		Location:      loc,
		GateLateAfter: "08:30",
		LateHour:      8,
		LateMinute:    30,
		QRPrefix:      "VPQR1:",
	}
	svc := NewGateService(repo, cfg)

	token, _ := GenerateToken(7, 1, cfg.QRSecret, cfg.QRPrefix)

	// 23:30 UTC on Nov 25 is 05:30 AM on Nov 26 in Dhaka (+06:00)
	utcTime := time.Date(2026, 11, 25, 23, 30, 0, 0, time.UTC)

	res, err := svc.CheckIn(token, 999, utcTime, "Agent")
	if err != nil {
		t.Fatalf("CheckIn failed: %v", err)
	}
	if res.Result != models.ScanResultCheckedIn {
		t.Errorf("expected checked_in, got %s", res.Result)
	}

	// Verify attendance date is 2026-11-26
	key := "7:2026-11-26"
	att, err := repo.GetAttendance(7, time.Date(2026, 11, 26, 0, 0, 0, 0, time.UTC))
	if err != nil || att == nil {
		t.Fatalf("expected attendance row with key %s, but not found", key)
	}
}

func TestGateCheckIn_Concurrency20Goroutines(t *testing.T) {
	repo := newMockGateRepo()
	setupTestStudent(repo, 8, "Concurrent Student", "108", true)

	loc, _ := time.LoadLocation("Asia/Dhaka")
	cfg := GateConfig{
		QRSecret:            "secret-123",
		GateTZ:              "Asia/Dhaka",
		Location:            loc,
		GateLateAfter:       "08:30",
		LateHour:            8,
		LateMinute:          30,
		ScanCooldownSeconds: 0, // disable cooldown to stress concurrency logic
		QRPrefix:            "VPQR1:",
	}
	svc := NewGateService(repo, cfg)

	var alertCount int32
	svc.SetAlertFunc(func(db *gorm.DB, studentID uint, arrivedAt time.Time) error {
		atomic.AddInt32(&alertCount, 1)
		return nil
	})

	token, _ := GenerateToken(8, 1, cfg.QRSecret, cfg.QRPrefix)
	scanTime := time.Date(2026, 11, 26, 8, 15, 0, 0, loc)

	const goroutines = 20
	var wg sync.WaitGroup
	results := make([]*CheckInResponse, goroutines)
	errorsList := make([]error, goroutines)

	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			res, err := svc.CheckIn(token, 999, scanTime, "ConcurrentAgent")
			results[idx] = res
			errorsList[idx] = err
		}(i)
	}
	wg.Wait()

	for i, err := range errorsList {
		if err != nil {
			t.Fatalf("goroutine %d failed: %v", i, err)
		}
	}

	var checkedInCount int
	var alreadyCheckedInCount int

	for _, res := range results {
		if res.Result == models.ScanResultCheckedIn {
			checkedInCount++
		} else if res.Result == models.ScanResultAlreadyCheckedIn {
			alreadyCheckedInCount++
		} else {
			t.Errorf("unexpected result: %s", res.Result)
		}
	}

	if checkedInCount != 1 {
		t.Errorf("expected exactly 1 checked_in result, got %d", checkedInCount)
	}
	if alreadyCheckedInCount != goroutines-1 {
		t.Errorf("expected %d already_checked_in results, got %d", goroutines-1, alreadyCheckedInCount)
	}

	// Verify attendance row count in repo
	if len(repo.attendances) != 1 {
		t.Errorf("expected exactly 1 attendance row in DB, got %d", len(repo.attendances))
	}

	// Verify alert was called exactly once
	if atomic.LoadInt32(&alertCount) != 1 {
		t.Errorf("expected exactly 1 arrival alert dispatched, got %d", atomic.LoadInt32(&alertCount))
	}
}

func TestGateCheckIn_AlertFailureDoesNotBreakCheckIn(t *testing.T) {
	repo := newMockGateRepo()
	setupTestStudent(repo, 9, "Alert Fail Student", "109", true)

	loc, _ := time.LoadLocation("Asia/Dhaka")
	cfg := GateConfig{
		QRSecret:      "secret-123",
		GateTZ:        "Asia/Dhaka",
		Location:      loc,
		GateLateAfter: "08:30",
		LateHour:      8,
		LateMinute:    30,
		QRPrefix:      "VPQR1:",
	}
	svc := NewGateService(repo, cfg)

	// Inject failing / panicking alert function
	svc.SetAlertFunc(func(db *gorm.DB, studentID uint, arrivedAt time.Time) error {
		panic("simulated alert crash!")
	})

	token, _ := GenerateToken(9, 1, cfg.QRSecret, cfg.QRPrefix)
	res, err := svc.CheckIn(token, 999, time.Now(), "Agent")
	if err != nil {
		t.Fatalf("CheckIn returned error when alert panicked: %v", err)
	}
	if res.Result != models.ScanResultCheckedIn {
		t.Errorf("expected checked_in even if alert panics, got %s", res.Result)
	}
}

func TestGateCheckIn_RegenerateQR(t *testing.T) {
	repo := newMockGateRepo()
	setupTestStudent(repo, 10, "Regen Student", "110", true)

	loc, _ := time.LoadLocation("Asia/Dhaka")
	cfg := GateConfig{
		QRSecret:      "secret-123",
		GateTZ:        "Asia/Dhaka",
		Location:      loc,
		GateLateAfter: "08:30",
		QRPrefix:      "VPQR1:",
	}
	svc := NewGateService(repo, cfg)

	// Initial token with version 1
	oldToken, _ := GenerateToken(10, 1, cfg.QRSecret, cfg.QRPrefix)

	// Admin regenerates QR (bumping version to 2)
	sqr, newToken, err := svc.RegenerateQR(10, 1)
	if err != nil {
		t.Fatalf("RegenerateQR failed: %v", err)
	}
	if sqr.Version != 2 {
		t.Errorf("expected bumped version 2, got %d", sqr.Version)
	}

	// Old token should be rejected with revoked_card
	resOld, _ := svc.CheckIn(oldToken, 999, time.Now(), "Agent")
	if resOld.Result != models.ScanResultRevokedCard {
		t.Errorf("expected revoked_card for old token, got %s", resOld.Result)
	}

	// New token should work
	resNew, err := svc.CheckIn(newToken, 999, time.Now(), "Agent")
	if err != nil {
		t.Fatalf("CheckIn with new token failed: %v", err)
	}
	if resNew.Result != models.ScanResultCheckedIn {
		t.Errorf("expected checked_in for new token, got %s", resNew.Result)
	}
}
