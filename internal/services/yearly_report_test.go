package services

import (
	"bytes"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/user/vidya-pathsala/internal/models"
)

type fakeYearlyRepo struct {
	mu           sync.Mutex
	sessions     []string
	snapshots    []models.YearlyReport
	nextID       uint
	classesBySes map[string][]models.Class
	pubKeysBySes map[string][]PublishedMeritKey
	enrollment   map[string][]EnrollmentClassSectionRow // key "start-end" or "*"
	attOverall   map[string]AttendanceOverallRow
	attMonths    map[string][]AttendanceMonthRow
	attClass     map[string][]AttendanceClassRow
	attBelow     map[string][]AttendanceBelow75Row
	feeTotals    map[string]FeeTotalsRow
	feeMonths    map[string][]FeeMonthRow
	feeDueCount  map[string]int
	feeDueList   map[string][]FeeDueStudentRow
	alerts       map[string][]AlertAggRow
	visitors     map[string]VisitorAggRow
	queryCalls   int
}

func newFakeYearlyRepo() *fakeYearlyRepo {
	return &fakeYearlyRepo{
		nextID:       1,
		classesBySes: make(map[string][]models.Class),
		pubKeysBySes: make(map[string][]PublishedMeritKey),
		enrollment:   make(map[string][]EnrollmentClassSectionRow),
		attOverall:   make(map[string]AttendanceOverallRow),
		attMonths:    make(map[string][]AttendanceMonthRow),
		attClass:     make(map[string][]AttendanceClassRow),
		attBelow:     make(map[string][]AttendanceBelow75Row),
		feeTotals:    make(map[string]FeeTotalsRow),
		feeMonths:    make(map[string][]FeeMonthRow),
		feeDueCount:  make(map[string]int),
		feeDueList:   make(map[string][]FeeDueStudentRow),
		alerts:       make(map[string][]AlertAggRow),
		visitors:     make(map[string]VisitorAggRow),
	}
}

func yearKey(startYear, endYear int) string {
	return fmt.Sprintf("%d-%d", startYear, endYear)
}

func (f *fakeYearlyRepo) GetDistinctSessions() ([]string, error) {
	return f.sessions, nil
}

func (f *fakeYearlyRepo) GetLatestSnapshot(session string) (*models.YearlyReport, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := len(f.snapshots) - 1; i >= 0; i-- {
		if f.snapshots[i].Session == session {
			cp := f.snapshots[i]
			return &cp, nil
		}
	}
	return nil, nil
}

func (f *fakeYearlyRepo) GetSnapshotByID(id uint) (*models.YearlyReport, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, s := range f.snapshots {
		if s.ID == id {
			cp := s
			return &cp, nil
		}
	}
	return nil, ErrYearlyReportNotFound
}

func (f *fakeYearlyRepo) SaveSnapshot(report *models.YearlyReport) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	report.ID = f.nextID
	f.nextID++
	f.snapshots = append(f.snapshots, *report)
	return nil
}

func (f *fakeYearlyRepo) ListSnapshots(limit int) ([]models.YearlyReport, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []models.YearlyReport
	for i := len(f.snapshots) - 1; i >= 0 && len(out) < limit; i-- {
		out = append(out, f.snapshots[i])
	}
	return out, nil
}

func (f *fakeYearlyRepo) ListClassesInSession(session string) ([]models.Class, error) {
	return f.classesBySes[session], nil
}

func (f *fakeYearlyRepo) ListPublishedMeritKeys(session string) ([]PublishedMeritKey, error) {
	return f.pubKeysBySes[session], nil
}

func (f *fakeYearlyRepo) GetEnrollmentAggs(endYear int, startYear int) ([]EnrollmentClassSectionRow, error) {
	f.mu.Lock()
	f.queryCalls++
	f.mu.Unlock()
	return f.enrollment[yearKey(startYear, endYear)], nil
}

func (f *fakeYearlyRepo) GetAttendanceAggs(startDate, endDate time.Time, tz string, threshold float64) (AttendanceOverallRow, []AttendanceMonthRow, []AttendanceClassRow, []AttendanceBelow75Row, error) {
	k := yearKey(startDate.Year(), endDate.Year())
	return f.attOverall[k], f.attMonths[k], f.attClass[k], f.attBelow[k], nil
}

func (f *fakeYearlyRepo) GetFeeAggs(startYear, endYear int) (FeeTotalsRow, []FeeMonthRow, int, []FeeDueStudentRow, error) {
	k := yearKey(startYear, endYear)
	return f.feeTotals[k], f.feeMonths[k], f.feeDueCount[k], f.feeDueList[k], nil
}

func (f *fakeYearlyRepo) GetAlertAggs(startDate, endDate time.Time) ([]AlertAggRow, error) {
	return f.alerts[yearKey(startDate.Year(), endDate.Year())], nil
}

func (f *fakeYearlyRepo) GetVisitorAggs(startDate, endDate time.Time, now time.Time, maxStayHours int) (VisitorAggRow, error) {
	return f.visitors[yearKey(startDate.Year(), endDate.Year())], nil
}

func TestYearlyReportService_EmptyPartialAndFullPublishedToppers(t *testing.T) {
	meritRepo := newFakeMeritRepo()
	secA := models.Section{ID: 1, Name: "Section A", ClassID: 10}
	secB := models.Section{ID: 2, Name: "Section A", ClassID: 9}
	meritRepo.classes[10] = models.Class{ID: 10, Name: "Class 10", Sections: []models.Section{secA}}
	meritRepo.classes[9] = models.Class{ID: 9, Name: "Class 9", Sections: []models.Section{secB}}
	meritRepo.subjects[10] = []models.Subject{{ID: 101, Name: "Mathematics", Code: "MAT", ClassID: 10}}
	meritRepo.subjects[9] = []models.Subject{{ID: 102, Name: "Science", Code: "SCI", ClassID: 9}}
	meritRepo.exams = []models.Exam{
		{ID: 1, Name: "Final 2026", Type: models.ExamTypeFinal, ClassID: 10, Session: "2026"},
		{ID: 2, Name: "Final 2026", Type: models.ExamTypeFinal, ClassID: 9, Session: "2026"},
	}
	meritRepo.students[10] = []models.Student{
		{ID: 1, RollNumber: "1001", ClassID: 10, SectionID: 1, Section: &secA, User: &models.User{Name: "Topper Rahim 🌟", IsActive: true}},
	}
	meritRepo.students[9] = []models.Student{
		{ID: 2, RollNumber: "9001", ClassID: 9, SectionID: 2, Section: &secB, User: &models.User{Name: "Secret Unpublished Student", IsActive: true}},
	}
	meritRepo.results = []models.Result{
		{StudentID: 1, ExamID: 1, SubjectID: 101, MarksObtained: 92, FullMarks: 100},
		{StudentID: 2, ExamID: 2, SubjectID: 102, MarksObtained: 95, FullMarks: 100},
	}
	// Publish ONLY Class 10, leave Class 9 unpublished
	pubAt := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	meritRepo.publications["2026:final:"+string(rune(10+'0'))] = &models.MeritPublication{
		ID: 1, ClassID: 10, Session: "2026", ExamType: models.ExamTypeFinal, PublishedAt: pubAt,
	}

	meritSvc := NewMeritService(meritRepo, LoadMeritConfig())

	analyticsRepo := newFakeAnalyticsRepo()
	analyticsRepo.classes[10] = meritRepo.classes[10]
	analyticsRepo.classes[9] = meritRepo.classes[9]
	analyticsRepo.aggRows = []aggFixtureRow{
		{
			Session: "2026", ExamType: models.ExamTypeFinal,
			Row: StudentSubjectAggRow{
				StudentID: 1, SectionID: 1, SectionName: "Section A", SubjectID: 101, SubjectName: "Mathematics", SubjectCode: "MAT", TotalMarks: 92, TotalFull: 100,
			},
		},
		{
			Session: "2026", ExamType: models.ExamTypeFinal,
			Row: StudentSubjectAggRow{
				StudentID: 2, SectionID: 2, SectionName: "Section A", SubjectID: 102, SubjectName: "Science", SubjectCode: "SCI", TotalMarks: 95, TotalFull: 100,
			},
		},
	}
	analyticsSvc := NewAnalyticsService(analyticsRepo, meritSvc, LoadAnalyticsConfig())

	repo := newFakeYearlyRepo()
	repo.sessions = []string{"2026", "2025"}
	repo.classesBySes["2026"] = []models.Class{meritRepo.classes[10], meritRepo.classes[9]}
	repo.pubKeysBySes["2026"] = []PublishedMeritKey{{ClassID: 10, ExamType: models.ExamTypeFinal}}

	repo.enrollment["2026-2026"] = []EnrollmentClassSectionRow{
		{ClassID: 10, ClassName: "Class 10", SectionID: 1, SectionName: "Section A", Total: 2, MaleCount: 1, FemaleCount: 1, NewAdmissions: 1},
		{ClassID: 9, ClassName: "Class 9", SectionID: 2, SectionName: "Section A", Total: 1, MaleCount: 0, FemaleCount: 1, NewAdmissions: 0},
	}
	avgSec := 8*3600 + 30*60.0 // 08:30 AM
	repo.attOverall["2026-2026"] = AttendanceOverallRow{
		TotalRecords: 3, PresentCount: 2, LateCount: 0, AbsentCount: 1, QRCheckInCount: 2, AvgQRArrival: &avgSec,
	}
	repo.attMonths["2026-2026"] = []AttendanceMonthRow{{Year: 2026, Month: 11, Total: 3, Present: 2, Absent: 1}}
	repo.attClass["2026-2026"] = []AttendanceClassRow{{ClassID: 10, ClassName: "Class 10", TotalRecords: 3, PresentOrLat: 2}}
	repo.attBelow["2026-2026"] = []AttendanceBelow75Row{{StudentID: 2, Name: "Absent Kid", RollNumber: "9001", ClassName: "Class 9", TotalDays: 3, PresentDays: 2}}

	// Partial data session 2025 (attendance & fees only)
	repo.attOverall["2025-2025"] = AttendanceOverallRow{TotalRecords: 10, PresentCount: 9, AbsentCount: 1}
	repo.feeTotals["2025-2025"] = FeeTotalsRow{TotalInvoices: 4, PaidInvoices: 3, DueInvoices: 1, TotalBilled: 1000, TotalCollected: 750}

	// Fees & Comms for 2026
	repo.feeTotals["2026-2026"] = FeeTotalsRow{TotalInvoices: 3, PaidInvoices: 2, PartialInvoices: 1, TotalBilled: 300, TotalCollected: 200}
	repo.feeMonths["2026-2026"] = []FeeMonthRow{{Month: 11, Billed: 300, Collected: 200}}
	repo.feeDueCount["2026-2026"] = 1
	repo.feeDueList["2026-2026"] = []FeeDueStudentRow{{StudentID: 2, Name: "Due Kid", RollNumber: "9001", ClassName: "Class 9", Billed: 100, Paid: 0, Due: 100}}
	repo.alerts["2026-2026"] = []AlertAggRow{{Type: models.AlertTypeLowAttendance, Status: models.AlertStatusSent, Count: 4}}
	repo.visitors["2026-2026"] = VisitorAggRow{TotalPasses: 5, CheckedInCount: 4, CheckedOutCount: 3, OverstayCount: 1, DeniedScans: 2}

	svc := NewYearlyReportService(repo, meritSvc, analyticsSvc, YearlyReportConfig{
		CacheTTL:            60 * time.Second,
		AttendanceThreshold: 75,
		SchoolName:          "Bidya Pathsala — Main",
		PrincipalName:       "Dr. Rahman",
	})
	baseTime := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	svc.nowFn = func() time.Time { return baseTime }

	// 1. Empty session
	emptyRep, err := svc.GetReport("2099", false, 1)
	if err != nil {
		t.Fatalf("empty session failed: %v", err)
	}
	if !emptyRep.EmptyReport || emptyRep.Enrollment.HasData || emptyRep.Attendance.HasData || emptyRep.Academics.HasData || emptyRep.Fees.HasData || emptyRep.CommsSafety.HasData {
		t.Fatalf("expected completely empty report for 2099, got %+v", emptyRep)
	}
	if len(emptyRep.Highlights) != 0 {
		t.Fatalf("expected 0 highlights for empty report, got %v", emptyRep.Highlights)
	}
	emptyPDF, err := RenderYearlyReportPDF(emptyRep)
	if err != nil || !bytes.HasPrefix(emptyPDF, []byte("%PDF")) {
		t.Fatalf("empty PDF failed or invalid prefix: err=%v len=%d", err, len(emptyPDF))
	}

	// 2. Partial session (2025)
	partRep, err := svc.GetReport("2025", false, 1)
	if err != nil {
		t.Fatalf("partial session failed: %v", err)
	}
	if partRep.EmptyReport || partRep.Enrollment.HasData || partRep.Academics.HasData || partRep.CommsSafety.HasData {
		t.Fatalf("expected enrollment/academics/comms false in partial 2025")
	}
	if !partRep.Attendance.HasData || !partRep.Fees.HasData || partRep.Attendance.SchoolAverageRate != 90 || partRep.Fees.CollectionRate != 75 {
		t.Fatalf("expected attendance 90%% & fees 75%% in partial 2025, got att=%+v fees=%+v", partRep.Attendance, partRep.Fees)
	}
	partPDF, err := RenderYearlyReportPDF(partRep)
	if err != nil || !bytes.HasPrefix(partPDF, []byte("%PDF")) {
		t.Fatalf("partial PDF failed: %v", err)
	}

	// 3. Full session (2026) — verify rounding, published toppers filter, QR avg time, highlights
	fullRep, err := svc.GetReport("2026", false, 1)
	if err != nil {
		t.Fatalf("full session failed: %v", err)
	}
	if fullRep.Attendance.SchoolAverageRate != 66.67 {
		t.Fatalf("expected rounded attendance 66.67, got %v", fullRep.Attendance.SchoolAverageRate)
	}
	if fullRep.Attendance.QRAvgArrivalTime != "08:30 AM" {
		t.Fatalf("expected QR avg arrival 08:30 AM, got %q", fullRep.Attendance.QRAvgArrivalTime)
	}
	if fullRep.Fees.CollectionRate != 66.67 {
		t.Fatalf("expected rounded fee collection rate 66.67, got %v", fullRep.Fees.CollectionRate)
	}
	if len(fullRep.Academics.PublishedToppers) != 1 || fullRep.Academics.PublishedToppers[0].ClassID != 10 {
		t.Fatalf("expected ONLY published Class 10 topper (no unpublished Class 9), got %+v", fullRep.Academics.PublishedToppers)
	}
	if len(fullRep.Highlights) < 5 || len(fullRep.Highlights) > 8 {
		t.Fatalf("expected 5-8 real highlights, got %d: %v", len(fullRep.Highlights), fullRep.Highlights)
	}
	joinedHighlights := strings.Join(fullRep.Highlights, "\n")
	if !strings.Contains(joinedHighlights, "66.67%") || !strings.Contains(joinedHighlights, "08:30 AM") || !strings.Contains(joinedHighlights, "Topper Rahim") {
		t.Fatalf("highlights missing real metrics: %s", joinedHighlights)
	}
	if strings.Contains(joinedHighlights, "Secret Unpublished Student") {
		t.Fatalf("unpublished student leaked into highlights!")
	}

	// Verify PDF starts with %PDF and handles Unicode cleanly
	fullPDF, err := RenderYearlyReportPDF(fullRep)
	if err != nil || !bytes.HasPrefix(fullPDF, []byte("%PDF")) {
		t.Fatalf("full PDF failed: err=%v len=%d", err, len(fullPDF))
	}

	// 4. Snapshot cache reuse within 1 min vs force=true vs expired >1 min
	callsBefore := repo.queryCalls
	cachedRep, err := svc.GetReport("2026", false, 1)
	if err != nil {
		t.Fatalf("cached call failed: %v", err)
	}
	if !cachedRep.Cached || cachedRep.ReportID != fullRep.ReportID || repo.queryCalls != callsBefore {
		t.Fatalf("expected cached snapshot #%d without re-querying, got cached=%v id=%d calls=%d/%d",
			fullRep.ReportID, cachedRep.Cached, cachedRep.ReportID, repo.queryCalls, callsBefore)
	}

	forcedRep, err := svc.GetReport("2026", true, 1)
	if err != nil {
		t.Fatalf("forced regeneration failed: %v", err)
	}
	if forcedRep.Cached || forcedRep.ReportID == fullRep.ReportID {
		t.Fatalf("expected fresh snapshot on force=true, got cached=%v id=%d", forcedRep.Cached, forcedRep.ReportID)
	}

	// Advance clock beyond 60s TTL -> regenerates fresh snapshot
	svc.nowFn = func() time.Time { return baseTime.Add(65 * time.Second) }
	expiredRep, err := svc.GetReport("2026", false, 1)
	if err != nil {
		t.Fatalf("post-TTL regeneration failed: %v", err)
	}
	if expiredRep.Cached || expiredRep.ReportID == forcedRep.ReportID {
		t.Fatalf("expected fresh snapshot after TTL expiry")
	}
}
