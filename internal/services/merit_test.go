package services

import (
	"strings"
	"testing"

	"github.com/user/vidya-pathsala/internal/models"
)

type fakeMeritRepo struct {
	classes         map[uint]models.Class
	subjects        map[uint][]models.Subject
	exams           []models.Exam
	students        map[uint][]models.Student
	results         []models.Result
	teacherClasses  map[uint][]uint // userID -> classIDs
	publications    map[string]*models.MeritPublication
}

func newFakeMeritRepo() *fakeMeritRepo {
	return &fakeMeritRepo{
		classes:        make(map[uint]models.Class),
		subjects:       make(map[uint][]models.Subject),
		students:       make(map[uint][]models.Student),
		teacherClasses: make(map[uint][]uint),
		publications:   make(map[string]*models.MeritPublication),
	}
}

func (f *fakeMeritRepo) pubKey(classID uint, session, examType string) string {
	return session + ":" + examType + ":" + string(rune(classID+'0'))
}

func (f *fakeMeritRepo) ListClassesWithSections() ([]models.Class, error) {
	var out []models.Class
	for _, c := range f.classes {
		out = append(out, c)
	}
	return out, nil
}

func (f *fakeMeritRepo) ListTeacherClasses(userID uint) ([]models.Class, error) {
	var out []models.Class
	for _, cid := range f.teacherClasses[userID] {
		if c, ok := f.classes[cid]; ok {
			out = append(out, c)
		}
	}
	return out, nil
}

func (f *fakeMeritRepo) IsTeacherAssignedToClass(userID, classID uint) (bool, error) {
	for _, cid := range f.teacherClasses[userID] {
		if cid == classID {
			return true, nil
		}
	}
	return false, nil
}

func (f *fakeMeritRepo) ListSessions() ([]string, error) {
	seen := make(map[string]bool)
	var out []string
	for _, e := range f.exams {
		if !seen[e.Session] {
			seen[e.Session] = true
			out = append(out, e.Session)
		}
	}
	return out, nil
}

func (f *fakeMeritRepo) GetClass(classID uint) (*models.Class, error) {
	c, ok := f.classes[classID]
	if !ok {
		return nil, ErrMeritClassNotFound
	}
	return &c, nil
}

func (f *fakeMeritRepo) GetSubjectsByClass(classID uint) ([]models.Subject, error) {
	return f.subjects[classID], nil
}

func (f *fakeMeritRepo) GetExams(classID uint, session, examType string) ([]models.Exam, error) {
	var out []models.Exam
	for _, ex := range f.exams {
		if ex.ClassID == classID && ex.Session == session {
			if examType == "" || examType == MeritExamTypeAll || ex.Type == examType {
				out = append(out, ex)
			}
		}
	}
	return out, nil
}

func (f *fakeMeritRepo) GetStudentsByClass(classID uint) ([]models.Student, error) {
	return f.students[classID], nil
}

func (f *fakeMeritRepo) GetStudentByUserID(userID uint) (*models.Student, error) {
	for _, list := range f.students {
		for i := range list {
			if list[i].UserID == userID {
				st := list[i]
				return &st, nil
			}
		}
	}
	return nil, ErrMeritStudentNotFound
}

func (f *fakeMeritRepo) GetResultsForExams(examIDs []uint) ([]models.Result, error) {
	allowed := make(map[uint]bool, len(examIDs))
	for _, id := range examIDs {
		allowed[id] = true
	}
	var out []models.Result
	for _, r := range f.results {
		if allowed[r.ExamID] {
			out = append(out, r)
		}
	}
	return out, nil
}

func (f *fakeMeritRepo) GetPublication(classID uint, session, examType string) (*models.MeritPublication, error) {
	p := f.publications[f.pubKey(classID, session, examType)]
	return p, nil
}

func (f *fakeMeritRepo) UpsertPublication(pub *models.MeritPublication) (*models.MeritPublication, error) {
	cp := *pub
	if cp.ID == 0 {
		cp.ID = uint(len(f.publications) + 1)
	}
	f.publications[f.pubKey(cp.ClassID, cp.Session, cp.ExamType)] = &cp
	return &cp, nil
}

func (f *fakeMeritRepo) DeletePublication(classID uint, session, examType string) error {
	delete(f.publications, f.pubKey(classID, session, examType))
	return nil
}

func buildMeritFixtureRepo() *fakeMeritRepo {
	r := newFakeMeritRepo()
	secA := models.Section{ID: 1, Name: "Section A", ClassID: 1}
	secB := models.Section{ID: 2, Name: "Section B", ClassID: 1}
	cls := models.Class{ID: 1, Name: "Class 10", Sections: []models.Section{secA, secB}}
	r.classes[1] = cls

	s1 := models.Subject{ID: 1, Name: "Math", Code: "MAT", ClassID: 1}
	s2 := models.Subject{ID: 2, Name: "English", Code: "ENG", ClassID: 1}
	s3 := models.Subject{ID: 3, Name: "Science", Code: "SCI", ClassID: 1}
	r.subjects[1] = []models.Subject{s1, s2, s3}

	ex := models.Exam{ID: 10, Name: "Final 2026", Type: models.ExamTypeFinal, ClassID: 1, Session: "2026"}
	r.exams = []models.Exam{ex}

	mkStudent := func(id, userID uint, name, roll string, sec models.Section) models.Student {
		return models.Student{
			ID:         id,
			UserID:     userID,
			RollNumber: roll,
			ClassID:    1,
			Class:      &cls,
			SectionID:  sec.ID,
			Section:    &sec,
			User:       &models.User{ID: userID, Name: name, Role: models.RoleStudent, IsActive: true},
		}
	}

	// Rank 1: GPA 5.0 (85+90+95 = 270), Sec A
	st1 := mkStudent(1, 101, "Alice", "101", secA)
	// Tie Rank 2: GPA 4.67 (80+80+75 = 235), Sec B
	st2 := mkStudent(2, 102, "Bob", "102", secB)
	// Tie Rank 2: GPA 4.67 (85+80+70 = 235), Sec B -> Roll 103 >= 102
	st3 := mkStudent(3, 103, "Charlie", "103", secB)
	// Rank 4 (skipped 3!): GPA 4.33 (80+70+70 = 220), Sec A (Sec Rank 2)
	st4 := mkStudent(4, 104, "Dina", "104", secA)
	// Failed: 25 in Math -> excluded from MeritList
	st5 := mkStudent(5, 105, "Emon", "105", secA)
	// Incomplete: missing Science
	st6 := mkStudent(6, 106, "Farah", "106", secB)

	r.students[1] = []models.Student{st1, st2, st3, st4, st5, st6}

	addRes := func(stID uint, sub models.Subject, marks float64) {
		r.results = append(r.results, models.Result{
			StudentID:     stID,
			ExamID:        10,
			Exam:          &ex,
			SubjectID:     sub.ID,
			Subject:       &sub,
			MarksObtained: marks,
			FullMarks:     100,
		})
	}

	// st1: 85 (5), 90 (5), 95 (5) => GPA 5.00, Total 270
	addRes(1, s1, 85); addRes(1, s2, 90); addRes(1, s3, 95)
	// st2: 80 (5), 80 (5), 75 (4) => GPA 4.67, Total 235
	addRes(2, s1, 80); addRes(2, s2, 80); addRes(2, s3, 75)
	// st3: 85 (5), 80 (5), 70 (4) => GPA 4.67, Total 235
	addRes(3, s1, 85); addRes(3, s2, 80); addRes(3, s3, 70)
	// st4: 80 (5), 70 (4), 70 (4) => GPA 4.33, Total 220
	addRes(4, s1, 80); addRes(4, s2, 70); addRes(4, s3, 70)
	// st5: 25 (F), 88, 92 => Failed in Math
	addRes(5, s1, 25); addRes(5, s2, 88); addRes(5, s3, 92)
	// st6: 72, 84, missing Science => Incomplete
	addRes(6, s1, 72); addRes(6, s2, 84)

	return r
}

func TestMeritService_RankingTiesFailedIncomplete(t *testing.T) {
	repo := buildMeritFixtureRepo()
	cfg := MeritConfig{FailedExcludedFromMerit: true, FailMakesGPAZero: true, ToppersCount: 3}
	svc := NewMeritService(repo, cfg)

	res, err := svc.GetMeritList(1, "2026", "final", 0)
	if err != nil {
		t.Fatalf("GetMeritList error: %v", err)
	}

	if len(res.MeritList) != 4 {
		t.Fatalf("expected 4 ranked entries, got %d", len(res.MeritList))
	}
	if len(res.FailedList) != 1 || res.FailedList[0].RollNumber != "105" {
		t.Fatalf("expected 1 failed student (roll 105), got %+v", res.FailedList)
	}
	if len(res.IncompleteList) != 1 || res.IncompleteList[0].RollNumber != "106" {
		t.Fatalf("expected 1 incomplete student (roll 106), got %+v", res.IncompleteList)
	}
	if len(res.IncompleteList[0].MissingSubjects) != 1 || res.IncompleteList[0].MissingSubjects[0] != "Science" {
		t.Fatalf("expected Science in missing subjects, got %+v", res.IncompleteList[0].MissingSubjects)
	}

	// Competition ranking 1, 2, 2, 4
	expectedRanks := []struct {
		roll      string
		classRank int
		secRank   int
		isTie     bool
		gpa       float64
	}{
		{"101", 1, 1, false, 5.00},
		{"102", 2, 1, true, 4.67},
		{"103", 2, 1, true, 4.67},
		{"104", 4, 2, false, 4.33},
	}

	for i, exp := range expectedRanks {
		got := res.MeritList[i]
		if got.RollNumber != exp.roll || got.ClassRank != exp.classRank || got.SectionRank != exp.secRank || got.IsTie != exp.isTie || got.GPA != exp.gpa {
			t.Errorf("row %d mismatch: got %+v, want %+v", i, got, exp)
		}
	}

	// Subject highest: Math should have tie between 101 and 103 (85)
	if len(res.SubjectHighest) != 3 {
		t.Fatalf("expected 3 subject highest entries, got %d", len(res.SubjectHighest))
	}
	if res.SubjectHighest[0].SubjectName != "Math" || !res.SubjectHighest[0].IsTie || len(res.SubjectHighest[0].Scorers) != 2 {
		t.Errorf("expected Math tie with 2 scorers, got %+v", res.SubjectHighest[0])
	}
}

func TestMeritService_SectionFilterKeepsClassRank(t *testing.T) {
	repo := buildMeritFixtureRepo()
	svc := NewMeritService(repo, MeritConfig{FailedExcludedFromMerit: true, FailMakesGPAZero: true, ToppersCount: 3})

	// Filter to Section A (id=1): Alice (class rank 1, sec rank 1) & Dina (class rank 4, sec rank 2)
	res, err := svc.GetMeritList(1, "2026", "final", 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(res.MeritList) != 2 {
		t.Fatalf("expected 2 ranked students in Section A, got %d", len(res.MeritList))
	}
	if res.MeritList[1].RollNumber != "104" || res.MeritList[1].ClassRank != 4 || res.MeritList[1].SectionRank != 2 {
		t.Fatalf("expected Dina to retain ClassRank=4 and SectionRank=2, got %+v", res.MeritList[1])
	}
}

func TestMeritService_EdgeCasesTable(t *testing.T) {
	tests := []struct {
		name           string
		setup          func() *fakeMeritRepo
		wantRanked     int
		wantFailed     int
		wantIncomplete int
		wantHasData    bool
	}{
		{
			name: "empty class with no exams/results",
			setup: func() *fakeMeritRepo {
				r := newFakeMeritRepo()
				r.classes[1] = models.Class{ID: 1, Name: "Class 1"}
				return r
			},
			wantRanked:     0,
			wantFailed:     0,
			wantIncomplete: 0,
			wantHasData:    false,
		},
		{
			name: "single student passing",
			setup: func() *fakeMeritRepo {
				r := newFakeMeritRepo()
				sec := models.Section{ID: 1, Name: "Section A", ClassID: 1}
				r.classes[1] = models.Class{ID: 1, Name: "Class 1", Sections: []models.Section{sec}}
				sub := models.Subject{ID: 1, Name: "Bangla", ClassID: 1}
				r.subjects[1] = []models.Subject{sub}
				ex := models.Exam{ID: 1, Name: "Final", Type: models.ExamTypeFinal, ClassID: 1, Session: "2026"}
				r.exams = []models.Exam{ex}
				r.students[1] = []models.Student{{
					ID: 1, UserID: 10, RollNumber: "1", ClassID: 1, SectionID: 1, Section: &sec,
					User: &models.User{ID: 10, Name: "Solo", IsActive: true},
				}}
				r.results = []models.Result{{StudentID: 1, ExamID: 1, SubjectID: 1, Subject: &sub, Exam: &ex, MarksObtained: 84, FullMarks: 100}}
				return r
			},
			wantRanked:     1,
			wantFailed:     0,
			wantIncomplete: 0,
			wantHasData:    true,
		},
		{
			name: "all students failed",
			setup: func() *fakeMeritRepo {
				r := newFakeMeritRepo()
				sec := models.Section{ID: 1, Name: "Section A", ClassID: 1}
				r.classes[1] = models.Class{ID: 1, Name: "Class 1", Sections: []models.Section{sec}}
				sub := models.Subject{ID: 1, Name: "Bangla", ClassID: 1}
				r.subjects[1] = []models.Subject{sub}
				ex := models.Exam{ID: 1, Name: "Final", Type: models.ExamTypeFinal, ClassID: 1, Session: "2026"}
				r.exams = []models.Exam{ex}
				r.students[1] = []models.Student{
					{ID: 1, UserID: 10, RollNumber: "1", ClassID: 1, SectionID: 1, Section: &sec, User: &models.User{ID: 10, Name: "S1", IsActive: true}},
					{ID: 2, UserID: 11, RollNumber: "2", ClassID: 1, SectionID: 1, Section: &sec, User: &models.User{ID: 11, Name: "S2", IsActive: true}},
				}
				r.results = []models.Result{
					{StudentID: 1, ExamID: 1, SubjectID: 1, Subject: &sub, Exam: &ex, MarksObtained: 20, FullMarks: 100},
					{StudentID: 2, ExamID: 1, SubjectID: 1, Subject: &sub, Exam: &ex, MarksObtained: 30, FullMarks: 100},
				}
				return r
			},
			wantRanked:     0,
			wantFailed:     2,
			wantIncomplete: 0,
			wantHasData:    true,
		},
		{
			name: "tie breaks by GPA then Total then Roll",
			setup: func() *fakeMeritRepo {
				r := newFakeMeritRepo()
				sec := models.Section{ID: 1, Name: "Section A", ClassID: 1}
				r.classes[1] = models.Class{ID: 1, Name: "Class 1", Sections: []models.Section{sec}}
				sub1 := models.Subject{ID: 1, Name: "Sub1", ClassID: 1}
				sub2 := models.Subject{ID: 2, Name: "Sub2", ClassID: 1}
				r.subjects[1] = []models.Subject{sub1, sub2}
				ex := models.Exam{ID: 1, Name: "Final", Type: models.ExamTypeFinal, ClassID: 1, Session: "2026"}
				r.exams = []models.Exam{ex}
				r.students[1] = []models.Student{
					// Roll 2: GPA 4.5, Total 155
					{ID: 1, UserID: 10, RollNumber: "2", ClassID: 1, SectionID: 1, Section: &sec, User: &models.User{ID: 10, Name: "Roll2", IsActive: true}},
					// Roll 10: GPA 4.5, Total 165 -> wins rank 1 over Roll 2 because Total higher!
					{ID: 2, UserID: 11, RollNumber: "10", ClassID: 1, SectionID: 1, Section: &sec, User: &models.User{ID: 11, Name: "Roll10", IsActive: true}},
				}
				r.results = []models.Result{
					{StudentID: 1, ExamID: 1, SubjectID: 1, Subject: &sub1, Exam: &ex, MarksObtained: 80, FullMarks: 100},
					{StudentID: 1, ExamID: 1, SubjectID: 2, Subject: &sub2, Exam: &ex, MarksObtained: 75, FullMarks: 100},
					{StudentID: 2, ExamID: 1, SubjectID: 1, Subject: &sub1, Exam: &ex, MarksObtained: 86, FullMarks: 100},
					{StudentID: 2, ExamID: 1, SubjectID: 2, Subject: &sub2, Exam: &ex, MarksObtained: 79, FullMarks: 100},
				}
				return r
			},
			wantRanked:     2,
			wantFailed:     0,
			wantIncomplete: 0,
			wantHasData:    true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			svc := NewMeritService(tc.setup(), MeritConfig{FailedExcludedFromMerit: true, FailMakesGPAZero: true, ToppersCount: 3})
			res, err := svc.GetMeritList(1, "2026", "final", 0)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(res.MeritList) != tc.wantRanked || len(res.FailedList) != tc.wantFailed || len(res.IncompleteList) != tc.wantIncomplete || res.Summary.HasData != tc.wantHasData {
				t.Errorf("got (%d,%d,%d,hasData=%v), want (%d,%d,%d,hasData=%v)",
					len(res.MeritList), len(res.FailedList), len(res.IncompleteList), res.Summary.HasData,
					tc.wantRanked, tc.wantFailed, tc.wantIncomplete, tc.wantHasData)
			}
			if tc.name == "tie breaks by GPA then Total then Roll" && res.MeritList[0].RollNumber != "10" {
				t.Errorf("expected roll 10 with total 165 to rank first, got %s", res.MeritList[0].RollNumber)
			}
		})
	}
}

func TestMeritService_RoundingAndPublicationAndExports(t *testing.T) {
	if RoundTo2(83.333333) != 83.33 || RoundTo2(66.6666) != 66.67 {
		t.Fatalf("RoundTo2 precision mismatch")
	}

	repo := buildMeritFixtureRepo()
	svc := NewMeritService(repo, MeritConfig{FailedExcludedFromMerit: true, FailMakesGPAZero: true, ToppersCount: 3})

	// Before publish -> unpublished hidden
	if _, err := svc.GetStudentMine(101, "2026", "final"); err != ErrMeritNotPublished {
		t.Fatalf("expected ErrMeritNotPublished, got %v", err)
	}

	// Publish
	if _, err := svc.PublishMerit(1, "2026", "final", 1); err != nil {
		t.Fatalf("PublishMerit error: %v", err)
	}

	mine, err := svc.GetStudentMine(102, "2026", "final")
	if err != nil {
		t.Fatalf("GetStudentMine error: %v", err)
	}
	if mine.ClassRank != 2 || !mine.IsTie || mine.TotalRanked != 4 {
		t.Fatalf("unexpected GetStudentMine payload: %+v", mine)
	}

	// CSV export
	csvBytes, csvName, err := svc.ExportMeritCSV(1, "2026", "final", 0)
	if err != nil || !strings.HasSuffix(csvName, ".csv") || !strings.Contains(string(csvBytes), "Alice") {
		t.Fatalf("unexpected CSV export: err=%v name=%s", err, csvName)
	}

	// PDF export
	pdfBytes, pdfName, err := svc.ExportMeritPDF(1, "2026", "final", 0)
	if err != nil || !strings.HasSuffix(pdfName, ".pdf") || len(pdfBytes) < 500 || string(pdfBytes[:4]) != "%PDF" {
		t.Fatalf("unexpected PDF export: err=%v name=%s len=%d", err, pdfName, len(pdfBytes))
	}

	// Unpublish hides again
	if err := svc.UnpublishMerit(1, "2026", "final"); err != nil {
		t.Fatalf("UnpublishMerit error: %v", err)
	}
	if _, err := svc.GetStudentMine(101, "2026", "final"); err != ErrMeritNotPublished {
		t.Fatalf("expected ErrMeritNotPublished after unpublish, got %v", err)
	}
}
