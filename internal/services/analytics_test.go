package services

import (
	"sync"
	"testing"
	"time"

	"github.com/user/vidya-pathsala/internal/models"
)

type fakeAnalyticsRepo struct {
	classes    map[uint]models.Class
	aggRows    []aggFixtureRow
	prevSess   map[string]string // key "classID:session"
	queryCount int
	mu         sync.Mutex
}

type aggFixtureRow struct {
	Session  string
	ExamType string
	Row      StudentSubjectAggRow
}

func newFakeAnalyticsRepo() *fakeAnalyticsRepo {
	return &fakeAnalyticsRepo{
		classes:  make(map[uint]models.Class),
		prevSess: make(map[string]string),
	}
}

func (f *fakeAnalyticsRepo) GetClass(classID uint) (*models.Class, error) {
	c, ok := f.classes[classID]
	if !ok {
		return nil, ErrMeritClassNotFound
	}
	return &c, nil
}

func (f *fakeAnalyticsRepo) GetStudentSubjectAggregates(classID uint, session, examType string, sectionID uint) ([]StudentSubjectAggRow, error) {
	f.mu.Lock()
	f.queryCount++
	f.mu.Unlock()

	type key struct {
		stID  uint
		subID uint
	}
	merged := make(map[key]StudentSubjectAggRow)
	var order []key

	for _, r := range f.aggRows {
		if r.Session != session {
			continue
		}
		if examType != "" && examType != MeritExamTypeAll && r.ExamType != examType {
			continue
		}
		if sectionID > 0 && r.Row.SectionID != sectionID {
			continue
		}
		k := key{stID: r.Row.StudentID, subID: r.Row.SubjectID}
		if existing, ok := merged[k]; ok {
			existing.TotalMarks += r.Row.TotalMarks
			existing.TotalFull += r.Row.TotalFull
			merged[k] = existing
		} else {
			merged[k] = r.Row
			order = append(order, k)
		}
	}

	out := make([]StudentSubjectAggRow, 0, len(order))
	for _, k := range order {
		out = append(out, merged[k])
	}
	return out, nil
}

func (f *fakeAnalyticsRepo) GetSubjectSQLStats(classID uint, session, examType string, sectionID uint) ([]SubjectSQLAggRow, error) {
	rows, err := f.GetStudentSubjectAggregates(classID, session, examType, sectionID)
	if err != nil {
		return nil, err
	}
	bySub := make(map[uint][]float64)
	subMeta := make(map[uint]StudentSubjectAggRow)
	var order []uint

	for _, r := range rows {
		fm := r.TotalFull
		if fm <= 0 {
			fm = 100
		}
		pct := (r.TotalMarks / fm) * 100.0
		if _, ok := bySub[r.SubjectID]; !ok {
			order = append(order, r.SubjectID)
			subMeta[r.SubjectID] = r
		}
		bySub[r.SubjectID] = append(bySub[r.SubjectID], pct)
	}

	out := make([]SubjectSQLAggRow, 0, len(order))
	for _, subID := range order {
		pcts := bySub[subID]
		meta := subMeta[subID]
		var sum, minP, maxP float64
		fails := 0
		for i, p := range pcts {
			sum += p
			if i == 0 || p < minP {
				minP = p
			}
			if i == 0 || p > maxP {
				maxP = p
			}
			if p < 33.0 {
				fails++
			}
		}
		out = append(out, SubjectSQLAggRow{
			SubjectID:         subID,
			SubjectName:       meta.SubjectName,
			SubjectCode:       meta.SubjectCode,
			Appeared:          len(pcts),
			FailedCount:       fails,
			AvgPercentage:     sum / float64(len(pcts)),
			HighestPercentage: maxP,
			LowestPercentage:  minP,
		})
	}
	return out, nil
}

func (f *fakeAnalyticsRepo) FindPreviousSession(classID uint, currentSession string) (string, error) {
	return f.prevSess[currentSession], nil
}

func TestAnalyticsService_EdgeCasesTable(t *testing.T) {
	secA := models.Section{ID: 1, Name: "Section A", ClassID: 1}
	secB := models.Section{ID: 2, Name: "Section B", ClassID: 1}
	secC := models.Section{ID: 3, Name: "Section C (Empty)", ClassID: 1}
	cls := models.Class{ID: 1, Name: "Class 10", Sections: []models.Section{secA, secB, secC}}

	tests := []struct {
		name         string
		rows         []aggFixtureRow
		wantHasData  bool
		wantAppeared int
		wantPassed   int
		wantFailed   int
		wantPassRate float64
	}{
		{
			name:         "empty data safe against div zero",
			rows:         nil,
			wantHasData:  false,
			wantAppeared: 0,
			wantPassRate: 0,
		},
		{
			name: "all pass",
			rows: []aggFixtureRow{
				{Session: "2026", ExamType: "final", Row: StudentSubjectAggRow{StudentID: 1, SectionID: 1, SectionName: "Section A", SubjectID: 1, SubjectName: "Math", SubjectCode: "MAT", TotalMarks: 90, TotalFull: 100}},
				{Session: "2026", ExamType: "final", Row: StudentSubjectAggRow{StudentID: 2, SectionID: 2, SectionName: "Section B", SubjectID: 1, SubjectName: "Math", SubjectCode: "MAT", TotalMarks: 75, TotalFull: 100}},
			},
			wantHasData:  true,
			wantAppeared: 2,
			wantPassed:   2,
			wantFailed:   0,
			wantPassRate: 100,
		},
		{
			name: "all fail",
			rows: []aggFixtureRow{
				{Session: "2026", ExamType: "final", Row: StudentSubjectAggRow{StudentID: 1, SectionID: 1, SectionName: "Section A", SubjectID: 1, SubjectName: "Math", SubjectCode: "MAT", TotalMarks: 20, TotalFull: 100}},
				{Session: "2026", ExamType: "final", Row: StudentSubjectAggRow{StudentID: 2, SectionID: 1, SectionName: "Section A", SubjectID: 1, SubjectName: "Math", SubjectCode: "MAT", TotalMarks: 30, TotalFull: 100}},
			},
			wantHasData:  true,
			wantAppeared: 2,
			wantPassed:   0,
			wantFailed:   2,
			wantPassRate: 0,
		},
		{
			name: "single student",
			rows: []aggFixtureRow{
				{Session: "2026", ExamType: "final", Row: StudentSubjectAggRow{StudentID: 1, SectionID: 1, SectionName: "Section A", SubjectID: 1, SubjectName: "Bangla", SubjectCode: "BAN", TotalMarks: 82, TotalFull: 100}},
			},
			wantHasData:  true,
			wantAppeared: 1,
			wantPassed:   1,
			wantFailed:   0,
			wantPassRate: 100,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := newFakeAnalyticsRepo()
			repo.classes[1] = cls
			repo.aggRows = tc.rows
			svc := NewAnalyticsService(repo, NewMeritService(newFakeMeritRepo(), LoadMeritConfig()), LoadAnalyticsConfig())

			ov, err := svc.GetOverview(1, "2026", "final", 0)
			if err != nil {
				t.Fatalf("GetOverview error: %v", err)
			}
			if ov.HasData != tc.wantHasData || ov.NoData == tc.wantHasData || ov.Appeared != tc.wantAppeared || ov.Passed != tc.wantPassed || ov.Failed != tc.wantFailed || ov.PassRate != tc.wantPassRate {
				t.Errorf("overview mismatch: got %+v", ov)
			}

			dist, err := svc.GetDistribution(1, "2026", "final", 0)
			if err != nil {
				t.Fatalf("GetDistribution error: %v", err)
			}
			if dist.HasData != tc.wantHasData || len(dist.GPABuckets) != 7 || len(dist.GradeDistribution) != 7 {
				t.Errorf("distribution mismatch: hasData=%v gpaLen=%d gradeLen=%d", dist.HasData, len(dist.GPABuckets), len(dist.GradeDistribution))
			}

			secs, err := svc.GetSections(1, "2026", "final")
			if err != nil {
				t.Fatalf("GetSections error: %v", err)
			}
			if len(secs.Sections) != 3 || secs.Sections[2].HasData {
				t.Errorf("expected 3 sections with Section C HasData=false, got %+v", secs.Sections)
			}
		})
	}
}

func TestAnalyticsService_SubjectsDifficultyTrendAndCache(t *testing.T) {
	secA := models.Section{ID: 1, Name: "Section A", ClassID: 1}
	secB := models.Section{ID: 2, Name: "Section B", ClassID: 1}
	cls := models.Class{ID: 1, Name: "Class 10", Sections: []models.Section{secA, secB}}

	repo := newFakeAnalyticsRepo()
	repo.classes[1] = cls
	repo.prevSess["2026"] = "2025"

	// Uneven sections: 3 in Sec A, 1 in Sec B; Math harder (50% pass) than English (100% pass)
	repo.aggRows = []aggFixtureRow{
		{Session: "2026", ExamType: "class_test", Row: StudentSubjectAggRow{StudentID: 1, SectionID: 1, SectionName: "Section A", SubjectID: 1, SubjectName: "Math", SubjectCode: "MAT", TotalMarks: 70, TotalFull: 100}},
		{Session: "2026", ExamType: "term", Row: StudentSubjectAggRow{StudentID: 1, SectionID: 1, SectionName: "Section A", SubjectID: 1, SubjectName: "Math", SubjectCode: "MAT", TotalMarks: 80, TotalFull: 100}},
		{Session: "2026", ExamType: "final", Row: StudentSubjectAggRow{StudentID: 1, SectionID: 1, SectionName: "Section A", SubjectID: 1, SubjectName: "Math", SubjectCode: "MAT", TotalMarks: 90, TotalFull: 100}},
		{Session: "2026", ExamType: "final", Row: StudentSubjectAggRow{StudentID: 2, SectionID: 1, SectionName: "Section A", SubjectID: 1, SubjectName: "Math", SubjectCode: "MAT", TotalMarks: 25, TotalFull: 100}},
		{Session: "2026", ExamType: "final", Row: StudentSubjectAggRow{StudentID: 1, SectionID: 1, SectionName: "Section A", SubjectID: 2, SubjectName: "English", SubjectCode: "ENG", TotalMarks: 85, TotalFull: 100}},
		{Session: "2026", ExamType: "final", Row: StudentSubjectAggRow{StudentID: 2, SectionID: 1, SectionName: "Section A", SubjectID: 2, SubjectCode: "ENG", SubjectName: "English", TotalMarks: 65, TotalFull: 100}},
		// Student 3 in Sec B missing Math (missing results case)
		{Session: "2026", ExamType: "final", Row: StudentSubjectAggRow{StudentID: 3, SectionID: 2, SectionName: "Section B", SubjectID: 2, SubjectName: "English", SubjectCode: "ENG", TotalMarks: 78, TotalFull: 100}},
		// Previous session 2025
		{Session: "2025", ExamType: "final", Row: StudentSubjectAggRow{StudentID: 10, SectionID: 1, SectionName: "Section A", SubjectID: 1, SubjectName: "Math", SubjectCode: "MAT", TotalMarks: 60, TotalFull: 100}},
	}

	svc := NewAnalyticsService(repo, NewMeritService(newFakeMeritRepo(), LoadMeritConfig()), LoadAnalyticsConfig())

	// Subject ranking: Math (50% pass) must rank difficulty 1 ahead of English (100% pass)
	subs, err := svc.GetSubjects(1, "2026", "final", 0)
	if err != nil {
		t.Fatalf("GetSubjects error: %v", err)
	}
	if len(subs.Subjects) != 2 || subs.Subjects[0].SubjectName != "Math" || subs.Subjects[0].DifficultyRank != 1 {
		t.Fatalf("expected Math as difficulty rank 1, got %+v", subs.Subjects)
	}

	// Trend + previous session comparison
	trend, err := svc.GetTrend(1, "2026", 0)
	if err != nil {
		t.Fatalf("GetTrend error: %v", err)
	}
	if len(trend.ExamTrend) != 3 || trend.ExamTrend[0].ExamType != "class_test" || trend.ExamTrend[2].ExamType != "final" {
		t.Fatalf("unexpected exam trend order: %+v", trend.ExamTrend)
	}
	if !trend.SessionComparison.HasPrevious || trend.SessionComparison.PreviousSession.Session != "2025" {
		t.Fatalf("expected 2025 previous session comparison, got %+v", trend.SessionComparison)
	}

	// Cache verification + expiration
	ov1, _ := svc.GetOverview(1, "2026", "final", 0)
	ov2, _ := svc.GetOverview(1, "2026", "final", 0)
	if ov1.Cached || !ov2.Cached {
		t.Errorf("expected first call Cached=false and second call Cached=true, got %v/%v", ov1.Cached, ov2.Cached)
	}

	// Simulate TTL expiry with custom clock
	now := time.Now()
	svc.cache.nowFn = func() time.Time { return now.Add(65 * time.Second) }
	ov3, _ := svc.GetOverview(1, "2026", "final", 0)
	if ov3.Cached {
		t.Errorf("expected expired cache entry to recompute")
	}
}
