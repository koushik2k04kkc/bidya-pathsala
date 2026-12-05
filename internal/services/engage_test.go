package services

import (
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/user/vidya-pathsala/internal/models"
)

type fakeEngageRepo struct {
	mu           sync.Mutex
	students     map[uint]models.Student
	classes      []models.Class
	teacherCls   map[uint][]uint
	attendances  []models.Attendance
	results      []models.Result
	exams        []models.Exam
	badges       []models.StudentBadge
	optIns       map[uint]bool
	awardCounter int
}

func newFakeEngageRepo() *fakeEngageRepo {
	cls := models.Class{ID: 10, Name: "Class 10"}
	return &fakeEngageRepo{
		classes:    []models.Class{cls},
		students:   make(map[uint]models.Student),
		teacherCls: make(map[uint][]uint),
		optIns:     make(map[uint]bool),
	}
}

func (f *fakeEngageRepo) addStudent(userID, studentID, classID uint, name, roll string) {
	cls := models.Class{ID: classID, Name: fmt.Sprintf("Class %d", classID)}
	f.students[studentID] = models.Student{
		ID: studentID, UserID: userID, ClassID: classID, RollNumber: roll,
		Class: &cls, User: &models.User{ID: userID, Name: name, IsActive: true, Role: models.RoleStudent},
	}
}

func (f *fakeEngageRepo) GetStudentByUserID(uid uint) (*models.Student, error) {
	for _, s := range f.students {
		if s.UserID == uid {
			cp := s
			return &cp, nil
		}
	}
	return nil, ErrStudentNotFound
}

func (f *fakeEngageRepo) ListAllActiveStudents(classID uint) ([]models.Student, error) {
	var out []models.Student
	for _, s := range f.students {
		if classID == 0 || s.ClassID == classID {
			out = append(out, s)
		}
	}
	return out, nil
}

func (f *fakeEngageRepo) ListClassesForViewer(role string, uid uint) ([]models.Class, error) {
	if role == models.RoleAdmin {
		return f.classes, nil
	}
	var out []models.Class
	for _, cid := range f.teacherCls[uid] {
		out = append(out, models.Class{ID: cid, Name: fmt.Sprintf("Class %d", cid)})
	}
	return out, nil
}

func (f *fakeEngageRepo) IsTeacherAssignedToClass(uid, cid uint) (bool, error) {
	for _, id := range f.teacherCls[uid] {
		if id == cid {
			return true, nil
		}
	}
	return false, nil
}

func (f *fakeEngageRepo) schoolDaysUpTo(todayStr string, minCov float64) []string {
	activeCnt := len(f.students)
	if activeCnt == 0 {
		activeCnt = 1
	}
	dayStudents := make(map[string]map[uint]bool)
	for _, a := range f.attendances {
		ds := a.Date.Format("2006-01-02")
		if ds > todayStr {
			continue
		}
		if dayStudents[ds] == nil {
			dayStudents[ds] = make(map[uint]bool)
		}
		dayStudents[ds][a.StudentID] = true
	}
	var out []string
	for ds, m := range dayStudents {
		if float64(len(m))/float64(activeCnt) >= minCov {
			out = append(out, ds)
		}
	}
	sort.Strings(out)
	return out
}

func (f *fakeEngageRepo) studentAttStatus(studentID uint, ds string) (string, bool) {
	for _, a := range f.attendances {
		if a.StudentID == studentID && a.Date.Format("2006-01-02") == ds {
			return a.Status, true
		}
	}
	return "", false
}

func isOkStatus(status string, includeLate bool) bool {
	return status == models.AttendanceStatusPresent || (includeLate && status == models.AttendanceStatusLate)
}

func (f *fakeEngageRepo) ComputeStudentStreak(sid uint, todayLocal time.Time, cfg EngageConfig) (StreakEvalResult, error) {
	todayStr := todayLocal.Format("2006-01-02")
	weekAgoStr := todayLocal.AddDate(0, 0, -7).Format("2006-01-02")
	rawSD := f.schoolDaysUpTo(todayStr, cfg.SchoolDayMinCoverage)
	_, hasToday := f.studentAttStatus(sid, todayStr)

	var effSD []string
	for _, ds := range rawSD {
		if ds < todayStr || (ds == todayStr && hasToday) {
			effSD = append(effSD, ds)
		}
	}
	if len(effSD) == 0 {
		return StreakEvalResult{}, nil
	}

	longest := 0
	run := 0
	lastRunEndDay := ""
	lastRunLen := 0
	for _, ds := range effSD {
		st, ok := f.studentAttStatus(sid, ds)
		if ok && isOkStatus(st, cfg.StreakCountsLate) {
			run++
			if run > longest {
				longest = run
			}
			lastRunEndDay = ds
			lastRunLen = run
		} else {
			run = 0
		}
	}
	current := run
	broke := current == 0 && lastRunLen > 0 && lastRunEndDay >= weekAgoStr
	prior := 0
	if broke {
		prior = lastRunLen
	}
	return StreakEvalResult{
		CurrentStreak:       current,
		LongestStreak:       longest,
		StreakBrokeThisWeek: broke,
		PriorBrokenStreak:   prior,
	}, nil
}

func (f *fakeEngageRepo) GetCalendarTiles(sid uint, todayLocal time.Time, days int, cfg EngageConfig) ([]CalendarDayTile, error) {
	sdSet := make(map[string]bool)
	todayStr := todayLocal.Format("2006-01-02")
	for _, ds := range f.schoolDaysUpTo(todayStr, cfg.SchoolDayMinCoverage) {
		sdSet[ds] = true
	}
	var out []CalendarDayTile
	for i := days - 1; i >= 0; i-- {
		d := todayLocal.AddDate(0, 0, -i)
		ds := d.Format("2006-01-02")
		st, ok := f.studentAttStatus(sid, ds)
		if !ok {
			if ds == todayStr && sdSet[ds] {
				st = "pending"
			} else if sdSet[ds] {
				st = "absent"
			} else {
				st = "no_school"
			}
		}
		out = append(out, CalendarDayTile{Date: ds, DayLabel: d.Format("Mon 02"), Status: st})
	}
	return out, nil
}

func (f *fakeEngageRepo) FindPerfectMonths(sid uint, todayLocal time.Time, cfg EngageConfig) ([]string, error) {
	todayStr := todayLocal.Format("2006-01-02")
	curMonth := todayLocal.Format("2006-01")
	byMonth := make(map[string][]string)
	for _, ds := range f.schoolDaysUpTo(todayStr, cfg.SchoolDayMinCoverage) {
		mk := ds[:7]
		if mk >= curMonth {
			continue
		}
		byMonth[mk] = append(byMonth[mk], ds)
	}
	var out []string
	for mk, days := range byMonth {
		if len(days) < 15 {
			continue
		}
		allOK := true
		for _, ds := range days {
			st, ok := f.studentAttStatus(sid, ds)
			if !ok || !isOkStatus(st, cfg.StreakCountsLate) {
				allOK = false
				break
			}
		}
		if allOK {
			out = append(out, mk)
		}
	}
	sort.Strings(out)
	return out, nil
}

func (f *fakeEngageRepo) FindEarlyBirdMonths(sid uint, nowUTC time.Time, cfg EngageConfig) ([]string, int, error) {
	loc, err := time.LoadLocation(cfg.TimeZone)
	if err != nil {
		loc = time.UTC
	}
	curMK := nowUTC.In(loc).Format("2006-01")
	byMonthDay := make(map[string]map[string]bool)
	for _, a := range f.attendances {
		if a.StudentID != sid || a.Source != models.AttendanceSourceQR || a.CheckInTime == nil {
			continue
		}
		localT := a.CheckInTime.In(loc)
		mins := localT.Hour()*60 + localT.Minute()
		if mins < cfg.EarlyBirdMinutes {
			mk := localT.Format("2006-01")
			dk := localT.Format("2006-01-02")
			if byMonthDay[mk] == nil {
				byMonthDay[mk] = make(map[string]bool)
			}
			byMonthDay[mk][dk] = true
		}
	}
	var out []string
	curCnt := len(byMonthDay[curMK])
	for mk, ds := range byMonthDay {
		if len(ds) >= 10 {
			out = append(out, mk)
		}
	}
	sort.Strings(out)
	return out, curCnt, nil
}

func (f *fakeEngageRepo) EvaluateComeback(sid uint, todayLocal time.Time, cfg EngageConfig) (ComebackEvalResult, error) {
	rStart := todayLocal.AddDate(0, 0, -29).Format("2006-01-02")
	rEnd := todayLocal.Format("2006-01-02")
	pStart := todayLocal.AddDate(0, 0, -59).Format("2006-01-02")
	pEnd := todayLocal.AddDate(0, 0, -30).Format("2006-01-02")

	var out ComebackEvalResult
	for _, ds := range f.schoolDaysUpTo(rEnd, cfg.SchoolDayMinCoverage) {
		st, ok := f.studentAttStatus(sid, ds)
		good := ok && isOkStatus(st, cfg.StreakCountsLate)
		if ds >= pStart && ds <= pEnd {
			out.PriorSchool++
			if good {
				out.PriorAtt++
			}
		} else if ds >= rStart && ds <= rEnd {
			out.RecentSchool++
			if good {
				out.RecentAtt++
			}
		}
	}
	if out.PriorSchool > 0 && out.RecentSchool > 0 {
		pPct := float64(out.PriorAtt) * 100.0 / float64(out.PriorSchool)
		rPct := float64(out.RecentAtt) * 100.0 / float64(out.RecentSchool)
		out.Qualified = pPct < 75.0 && rPct >= 90.0
	}
	return out, nil
}

func (f *fakeEngageRepo) FindClassExamPairImprovers(classID uint, todayLocal time.Time) (string, []TopImproverCandidate, error) {
	var classExams []models.Exam
	for _, ex := range f.exams {
		if ex.ClassID == classID {
			classExams = append(classExams, ex)
		}
	}
	if len(classExams) < 2 {
		return "", nil, nil
	}
	sort.Slice(classExams, func(i, j int) bool { return classExams[i].ID > classExams[j].ID })
	currID := classExams[0].ID
	prevID := classExams[1].ID

	type acc struct {
		sum float64
		cnt int
	}
	prevAcc := make(map[uint]*acc)
	currAcc := make(map[uint]*acc)
	for _, r := range f.results {
		if r.FullMarks <= 0 {
			continue
		}
		pct := (r.MarksObtained / r.FullMarks) * 100.0
		if r.ExamID == prevID {
			if prevAcc[r.StudentID] == nil {
				prevAcc[r.StudentID] = &acc{}
			}
			prevAcc[r.StudentID].sum += pct
			prevAcc[r.StudentID].cnt++
		} else if r.ExamID == currID {
			if currAcc[r.StudentID] == nil {
				currAcc[r.StudentID] = &acc{}
			}
			currAcc[r.StudentID].sum += pct
			currAcc[r.StudentID].cnt++
		}
	}
	var out []TopImproverCandidate
	for sid, p := range prevAcc {
		c, ok := currAcc[sid]
		if !ok || p.cnt == 0 || c.cnt == 0 {
			continue
		}
		pAvg := p.sum / float64(p.cnt)
		cAvg := c.sum / float64(c.cnt)
		gain := RoundTo2(cAvg - pAvg)
		if gain > 0 {
			out = append(out, TopImproverCandidate{StudentID: sid, PrevAvg: RoundTo2(pAvg), CurrAvg: RoundTo2(cAvg), Gain: gain})
		}
	}
	return fmt.Sprintf("exam-%d-to-%d", prevID, currID), out, nil
}

func (f *fakeEngageRepo) AwardBadgeIdempotent(sid uint, code, pk string, at time.Time) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, b := range f.badges {
		if b.StudentID == sid && b.BadgeCode == code && b.PeriodKey == pk {
			return false, nil
		}
	}
	f.awardCounter++
	f.badges = append(f.badges, models.StudentBadge{
		ID: uint(f.awardCounter), StudentID: sid, BadgeCode: code, PeriodKey: pk, AwardedAt: at,
	})
	return true, nil
}

func (f *fakeEngageRepo) ListStudentBadges(sid uint) ([]models.StudentBadge, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []models.StudentBadge
	for _, b := range f.badges {
		if b.StudentID == sid {
			out = append(out, b)
		}
	}
	return out, nil
}

func (f *fakeEngageRepo) GetBoardOptIn(sid uint) (bool, error) { return f.optIns[sid], nil }
func (f *fakeEngageRepo) SetBoardOptIn(sid uint, opt bool, _ time.Time) error {
	f.optIns[sid] = opt
	return nil
}
func (f *fakeEngageRepo) ListClassOptedInStudents(classID uint) ([]models.Student, map[uint]int, error) {
	var out []models.Student
	counts := make(map[uint]int)
	for _, s := range f.students {
		if s.ClassID == classID && f.optIns[s.ID] {
			out = append(out, s)
			for _, b := range f.badges {
				if b.StudentID == s.ID {
					counts[s.ID]++
				}
			}
		}
	}
	return out, counts, nil
}
func (f *fakeEngageRepo) CountBadgesByType(uint, []uint) (map[string]int, int, error) {
	m := make(map[string]int)
	for _, b := range f.badges {
		m[b.BadgeCode]++
	}
	return m, len(f.badges), nil
}

func TestEngageService_StreaksWeekendsLateMissingTodayEdgeAndTimezone(t *testing.T) {
	repo := newFakeEngageRepo()
	repo.addStudent(101, 1, 10, "Amina", "101")
	repo.addStudent(102, 2, 10, "Bilal", "102")
	repo.addStudent(103, 3, 10, "Champa", "103")
	repo.addStudent(104, 4, 10, "Dihan", "104")

	// School days Dec 1, 2, 3, 4, 6 (Dec 5 is Friday holiday with only 1/4 = 25% coverage < 30%)
	markAll := func(day string, stMap map[uint]string) {
		d, _ := time.Parse("2006-01-02", day)
		for sid, st := range stMap {
			repo.attendances = append(repo.attendances, models.Attendance{StudentID: sid, Date: d, Status: st})
		}
	}
	// Historical 3-day island Nov 10-12 (broken on Nov 13)
	for _, day := range []string{"2026-11-10", "2026-11-11", "2026-11-12"} {
		markAll(day, map[uint]string{1: "present", 2: "present", 3: "present"})
	}
	markAll("2026-11-13", map[uint]string{1: "absent", 2: "present", 3: "present"})

	// Current run across holiday Dec 5: Dec 1 present, Dec 2 late, Dec 3 present, Dec 4 present, Dec 5 holiday (only st 2 = 25%)
	markAll("2026-12-01", map[uint]string{1: "present", 2: "present", 3: "present"})
	markAll("2026-12-02", map[uint]string{1: "late", 2: "present", 3: "present"})
	markAll("2026-12-03", map[uint]string{1: "present", 2: "present", 3: "absent"})
	markAll("2026-12-04", map[uint]string{1: "present", 2: "present", 3: "present"})
	markAll("2026-12-05", map[uint]string{2: "present"}) // 1/4 = 25% < 30% -> skipped holiday!
	// Dec 6 is today in Dhaka (2026-12-05T18:30Z -> 2026-12-06 00:30+06:00!): Student 2,3,4 marked -> school day, Student 1 NOT marked yet!
	markAll("2026-12-06", map[uint]string{2: "present", 3: "present", 4: "present"})

	svc := NewEngageService(repo, EngageConfig{
		SchoolDayMinCoverage: 0.30,
		StreakCountsLate:     true,
		EarlyBirdMinutes:     8 * 60,
		TimeZone:             "Asia/Dhaka",
	})
	// 23:30 UTC on Dec 5 is 05:30 AM Dec 6 in Asia/Dhaka!
	svc.nowFn = func() time.Time { return time.Date(2026, 12, 5, 23, 30, 0, 0, time.UTC) }

	me, err := svc.GetMyEngagement(101)
	if err != nil {
		t.Fatalf("GetMyEngagement failed: %v", err)
	}
	// Student 1 attended Dec 1-4 (Dec 5 skipped holiday; Dec 6 not marked yet -> evaluated up to Dec 4 -> streak=4!)
	if me.CurrentStreak != 4 || me.LongestStreak != 4 {
		t.Fatalf("expected current=4 longest=4 (holiday skipped, late counted, today unmarked safe), got current=%d longest=%d", me.CurrentStreak, me.LongestStreak)
	}
	// Student 3 attended Nov 10-13 + Dec 1-2 (6 school days total across holiday), broke Dec 3 (absent), then Dec 4 & 6 = 2
	me3, _ := svc.GetMyEngagement(103)
	if me3.CurrentStreak != 2 || me3.LongestStreak != 6 {
		t.Fatalf("expected student 3 current=2 longest=6 (absent Dec 3 broke streak), got %d / %d", me3.CurrentStreak, me3.LongestStreak)
	}
	// Student 4 has MISSING rows on Dec 1-4 and ONLY Dec 6 present -> streak=1 (missing rows broke streak!)
	me4, _ := svc.GetMyEngagement(104)
	if me4.CurrentStreak != 1 {
		t.Fatalf("expected student 4 current=1 due to missing rows on school days, got %d", me4.CurrentStreak)
	}

	// STREAK_COUNTS_LATE=false breaks Student 1 on Dec 2 -> current = 2 (Dec 3,4)
	svcNoLate := NewEngageService(repo, EngageConfig{SchoolDayMinCoverage: 0.30, StreakCountsLate: false, TimeZone: "Asia/Dhaka"})
	svcNoLate.nowFn = svc.nowFn
	meNoLate, _ := svcNoLate.GetMyEngagement(101)
	if meNoLate.CurrentStreak != 2 {
		t.Fatalf("expected current=2 when STREAK_COUNTS_LATE=false, got %d", meNoLate.CurrentStreak)
	}
}

func TestEngageService_AllBadgesIdempotencyAndBoardPrivacy(t *testing.T) {
	repo := newFakeEngageRepo()
	for i := uint(1); i <= 5; i++ {
		repo.addStudent(100+i, i, 10, fmt.Sprintf("Student %d", i), fmt.Sprintf("R%d", i))
	}

	// Seed 16 closed-month school days in Nov 2026:
	// Student 1 attends ALL 16, has 10 QR check-ins before 08:00 Dhaka (01:45 UTC = 07:45 Dhaka), + 7+ day streak!
	// Student 2 attends 15 of 16 (1 gap -> NO perfect_month!)
	dhakaLoc, _ := time.LoadLocation("Asia/Dhaka")
	for day := 1; day <= 16; day++ {
		d := time.Date(2026, 11, day, 0, 0, 0, 0, time.UTC)
		earlyTS := time.Date(2026, 11, day, 7, 45, 0, 0, dhakaLoc).UTC()
		repo.attendances = append(repo.attendances,
			models.Attendance{StudentID: 1, Date: d, Status: "present", Source: models.AttendanceSourceQR, CheckInTime: &earlyTS},
			models.Attendance{StudentID: 3, Date: d, Status: "present"},
		)
		if day != 10 {
			repo.attendances = append(repo.attendances, models.Attendance{StudentID: 2, Date: d, Status: "present"})
		} else {
			repo.attendances = append(repo.attendances, models.Attendance{StudentID: 2, Date: d, Status: "absent"})
		}
	}

	// Comeback data for Student 4:
	// Prior 30d window (Nov 7..Dec 6 -30 = Nov 7..Nov 6 etc.): let today = 2026-12-05 -> prior = Oct 7..Nov 5, recent = Nov 6..Dec 5
	for day := 10; day <= 19; day++ {
		d := time.Date(2026, 10, day, 0, 0, 0, 0, time.UTC) // 10 school days in Oct: Student 4 absent 5, present 5 -> 50% (<75%)
		st4 := "present"
		if day <= 15 {
			st4 = "absent"
		}
		repo.attendances = append(repo.attendances,
			models.Attendance{StudentID: 1, Date: d, Status: "present"},
			models.Attendance{StudentID: 2, Date: d, Status: "present"},
			models.Attendance{StudentID: 4, Date: d, Status: st4},
		)
	}
	for day := 6; day <= 16; day++ {
		d := time.Date(2026, 11, day, 0, 0, 0, 0, time.UTC) // Student 4 present all 11 school days in recent window -> 100% (>=90%)
		repo.attendances = append(repo.attendances, models.Attendance{StudentID: 4, Date: d, Status: "present"})
	}

	// Exams & Results for Top Improver (with tie at 3rd rank! St1 +20, St2 +15, St3 +10, St4 +10 -> top 4 qualify; St5 missing exam1 -> excluded)
	repo.exams = []models.Exam{
		{ID: 1, ClassID: 10, Name: "Term 1", Type: "term", Session: "2026"},
		{ID: 2, ClassID: 10, Name: "Final", Type: "final", Session: "2026"},
	}
	repo.results = []models.Result{
		{StudentID: 1, ExamID: 1, SubjectID: 1, MarksObtained: 60, FullMarks: 100},
		{StudentID: 1, ExamID: 2, SubjectID: 1, MarksObtained: 80, FullMarks: 100}, // +20
		{StudentID: 2, ExamID: 1, SubjectID: 1, MarksObtained: 60, FullMarks: 100},
		{StudentID: 2, ExamID: 2, SubjectID: 1, MarksObtained: 75, FullMarks: 100}, // +15
		{StudentID: 3, ExamID: 1, SubjectID: 1, MarksObtained: 60, FullMarks: 100},
		{StudentID: 3, ExamID: 2, SubjectID: 1, MarksObtained: 70, FullMarks: 100}, // +10 tie
		{StudentID: 4, ExamID: 1, SubjectID: 1, MarksObtained: 60, FullMarks: 100},
		{StudentID: 4, ExamID: 2, SubjectID: 1, MarksObtained: 70, FullMarks: 100}, // +10 tie
		{StudentID: 5, ExamID: 2, SubjectID: 1, MarksObtained: 99, FullMarks: 100}, // missing Exam 1!
	}

	svc := NewEngageService(repo, EngageConfig{
		SchoolDayMinCoverage: 0.30,
		StreakCountsLate:     true,
		EarlyBirdMinutes:     8 * 60,
		TimeZone:             "Asia/Dhaka",
	})
	svc.nowFn = func() time.Time { return time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC) }

	// Run Recalculate twice -> badges awarded once idempotently
	_, awarded1, _ := svc.RecalculateAll()
	_, awarded2, _ := svc.RecalculateAll()
	if awarded1 == 0 || awarded2 != 0 {
		t.Fatalf("expected idempotent 2nd run to award 0 new badges, got run1=%d run2=%d", awarded1, awarded2)
	}

	me1, _ := svc.GetMyEngagement(101)
	hasBadge := func(me *EngageMeResponse, code string) bool {
		for _, b := range me.BadgesEarned {
			if b.Code == code {
				return true
			}
		}
		return false
	}
	if !hasBadge(me1, BadgeStreak7) || !hasBadge(me1, BadgePerfectMonth) || !hasBadge(me1, BadgeEarlyBird) || !hasBadge(me1, BadgeTopImprover) {
		t.Fatalf("Student 1 missing expected badges: %+v", me1.BadgesEarned)
	}
	me2, _ := svc.GetMyEngagement(102)
	if hasBadge(me2, BadgePerfectMonth) {
		t.Fatalf("Student 2 with gap on Nov 10 should NOT get perfect_month")
	}
	me4, _ := svc.GetMyEngagement(104)
	if !hasBadge(me4, BadgeComeback) || !hasBadge(me4, BadgeTopImprover) {
		t.Fatalf("Student 4 expected comeback & tied top_improver: %+v", me4.BadgesEarned)
	}
	me5, _ := svc.GetMyEngagement(105)
	if hasBadge(me5, BadgeTopImprover) {
		t.Fatalf("Student 5 missing exam 1 must NOT get top_improver")
	}

	// Board privacy check: struct fields and JSON NEVER contain marks, absences, or percentages
	rt := reflect.TypeOf(StreakBoardEntry{})
	for i := 0; i < rt.NumField(); i++ {
		fn := strings.ToLower(rt.Field(i).Name)
		if strings.Contains(fn, "mark") || strings.Contains(fn, "percent") || strings.Contains(fn, "absen") {
			t.Fatalf("privacy violation in StreakBoardEntry field: %s", rt.Field(i).Name)
		}
	}
	_, _ = svc.SetBoardOptIn(101, true)
	board, _ := svc.GetClassStreakBoard(102)
	if len(board.Entries) != 1 || board.Entries[0].StudentID != 1 {
		t.Fatalf("expected only opted-in student 1 on board, got %+v", board.Entries)
	}
	rawJSON, _ := json.Marshal(board)
	if strings.Contains(strings.ToLower(string(rawJSON)), "marks") || strings.Contains(strings.ToLower(string(rawJSON)), "absence") {
		t.Fatalf("board JSON leaked restricted fields: %s", string(rawJSON))
	}
}
