package services

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/user/vidya-pathsala/internal/models"
)

type fakePeerRepo struct {
	students map[uint]models.Student
	subjects map[uint][]models.Subject // classID -> subjects
	metrics  map[string]StudentSubjectMetric
	profiles map[string]models.TutorProfile // "studentID:subjectID"
	requests map[uint]*models.TutorRequest
	nextReq  uint
}

func newFakePeerRepo() *fakePeerRepo {
	return &fakePeerRepo{
		students: make(map[uint]models.Student),
		subjects: make(map[uint][]models.Subject),
		metrics:  make(map[string]StudentSubjectMetric),
		profiles: make(map[string]models.TutorProfile),
		requests: make(map[uint]*models.TutorRequest),
		nextReq:  1,
	}
}

func (f *fakePeerRepo) mKey(stID, subID uint) string {
	return string(rune(stID+'0')) + ":" + string(rune(subID+'0'))
}

func (f *fakePeerRepo) GetStudentByUserID(uid uint) (*models.Student, error) {
	for _, s := range f.students {
		if s.UserID == uid {
			cp := s
			return &cp, nil
		}
	}
	return nil, ErrPeerStudentNotFound
}

func (f *fakePeerRepo) GetStudentByID(sid uint) (*models.Student, error) {
	s, ok := f.students[sid]
	if !ok {
		return nil, ErrPeerStudentNotFound
	}
	cp := s
	return &cp, nil
}

func (f *fakePeerRepo) GetClassSubjects(cid uint) ([]models.Subject, error) {
	return f.subjects[cid], nil
}

func (f *fakePeerRepo) GetStudentSubjectMetrics(sid uint) ([]StudentSubjectMetric, error) {
	var out []StudentSubjectMetric
	st, ok := f.students[sid]
	if !ok {
		return out, nil
	}
	for _, sub := range f.subjects[st.ClassID] {
		if m, exists := f.metrics[f.mKey(sid, sub.ID)]; exists {
			out = append(out, m)
		}
	}
	return out, nil
}

func (f *fakePeerRepo) GetStudentSubjectMetric(sid, subID uint) (*StudentSubjectMetric, error) {
	m, ok := f.metrics[f.mKey(sid, subID)]
	if !ok {
		return nil, nil
	}
	cp := m
	return &cp, nil
}

func (f *fakePeerRepo) ListStudentProfiles(sid uint) ([]models.TutorProfile, error) {
	var out []models.TutorProfile
	for _, p := range f.profiles {
		if p.StudentID == sid {
			out = append(out, p)
		}
	}
	return out, nil
}

func (f *fakePeerRepo) UpsertTutorProfile(prof *models.TutorProfile) (*models.TutorProfile, error) {
	cp := *prof
	cp.ID = uint(len(f.profiles) + 1)
	f.profiles[f.mKey(cp.StudentID, cp.SubjectID)] = cp
	return &cp, nil
}

func (f *fakePeerRepo) ListEligibleOptedInTutors(classID, subjectID uint, minResults int, strongPct float64) ([]EligibleTutorCandidate, error) {
	var out []EligibleTutorCandidate
	for _, st := range f.students {
		if st.ClassID != classID {
			continue
		}
		if st.User != nil && !st.User.IsActive {
			continue
		}
		p, hasProf := f.profiles[f.mKey(st.ID, subjectID)]
		if !hasProf || !p.OptedIn {
			continue
		}
		m, hasMet := f.metrics[f.mKey(st.ID, subjectID)]
		if !hasMet || m.ResultCount < minResults || m.AvgPercent < strongPct {
			continue
		}
		name := ""
		if st.User != nil {
			name = st.User.Name
		}
		secName := ""
		if st.Section != nil {
			secName = st.Section.Name
		}
		out = append(out, EligibleTutorCandidate{
			TutorStudentID: st.ID,
			Name:           name,
			SectionName:    secName,
			ClassID:        st.ClassID,
			SubjectID:      subjectID,
			SubjectName:    m.SubjectName,
			Note:           p.Note,
			AvailableDays:  p.AvailableDays,
			AvgPercent:     m.AvgPercent,
		})
	}
	return out, nil
}

func (f *fakePeerRepo) CountActiveAcceptedByTutors(tutorIDs []uint) (map[uint]int, error) {
	counts := make(map[uint]int)
	allowed := make(map[uint]bool)
	for _, id := range tutorIDs {
		allowed[id] = true
	}
	for _, req := range f.requests {
		if req.Status == models.PeerStatusAccepted && allowed[req.TutorStudentID] {
			counts[req.TutorStudentID]++
		}
	}
	return counts, nil
}

func (f *fakePeerRepo) CountPendingByRequester(reqID uint) (int, error) {
	cnt := 0
	for _, req := range f.requests {
		if req.RequesterID == reqID && req.Status == models.PeerStatusPending {
			cnt++
		}
	}
	return cnt, nil
}

func (f *fakePeerRepo) HasPendingRequest(reqID, tutorID, subID uint) (bool, error) {
	for _, req := range f.requests {
		if req.RequesterID == reqID && req.TutorStudentID == tutorID && req.SubjectID == subID && req.Status == models.PeerStatusPending {
			return true, nil
		}
	}
	return false, nil
}

func (f *fakePeerRepo) CreateRequest(req *models.TutorRequest) (*models.TutorRequest, error) {
	cp := *req
	cp.ID = f.nextReq
	f.nextReq++
	f.hydrate(&cp)
	f.requests[cp.ID] = &cp
	return &cp, nil
}

func (f *fakePeerRepo) hydrate(r *models.TutorRequest) {
	if s, ok := f.students[r.RequesterID]; ok {
		cp := s
		r.Requester = &cp
	}
	if s, ok := f.students[r.TutorStudentID]; ok {
		cp := s
		r.TutorStudent = &cp
	}
	for _, list := range f.subjects {
		for _, sub := range list {
			if sub.ID == r.SubjectID {
				cp := sub
				r.Subject = &cp
			}
		}
	}
}

func (f *fakePeerRepo) GetRequestByID(id uint) (*models.TutorRequest, error) {
	r, ok := f.requests[id]
	if !ok {
		return nil, ErrPeerRequestNotFound
	}
	cp := *r
	f.hydrate(&cp)
	return &cp, nil
}

func (f *fakePeerRepo) UpdateRequest(req *models.TutorRequest) error {
	cp := *req
	f.hydrate(&cp)
	f.requests[req.ID] = &cp
	return nil
}

func (f *fakePeerRepo) ListRequestsForStudent(studentID uint, roleFilter string) ([]models.TutorRequest, error) {
	var out []models.TutorRequest
	for _, r := range f.requests {
		if roleFilter == "incoming" && r.TutorStudentID != studentID {
			continue
		}
		if roleFilter == "outgoing" && r.RequesterID != studentID {
			continue
		}
		if roleFilter == "all" && r.TutorStudentID != studentID && r.RequesterID != studentID {
			continue
		}
		cp := *r
		f.hydrate(&cp)
		out = append(out, cp)
	}
	return out, nil
}

func (f *fakePeerRepo) GetAggregateStats() (*PeerStatsResponse, error) {
	return &PeerStatsResponse{
		TotalOptedInProfiles: int64(len(f.profiles)),
	}, nil
}

func buildPeerTestFixture() (*fakePeerRepo, *PeerService) {
	repo := newFakePeerRepo()
	secA := models.Section{ID: 1, Name: "Section A", ClassID: 1}
	c1 := models.Class{ID: 1, Name: "Class 10"}
	c2 := models.Class{ID: 2, Name: "Class 9"}
	math1 := models.Subject{ID: 1, Name: "Mathematics", Code: "MAT10", ClassID: 1}
	eng1 := models.Subject{ID: 2, Name: "English", Code: "ENG10", ClassID: 1}
	math2 := models.Subject{ID: 3, Name: "Mathematics 9", Code: "MAT9", ClassID: 2}
	repo.subjects[1] = []models.Subject{math1, eng1}
	repo.subjects[2] = []models.Subject{math2}

	mkSt := func(id, uid, cid uint, name string) models.Student {
		cls := &c1
		if cid == 2 {
			cls = &c2
		}
		return models.Student{
			ID: id, UserID: uid, ClassID: cid, Class: cls, SectionID: 1, Section: &secA,
			User: &models.User{ID: uid, Name: name, IsActive: true},
		}
	}

	// Student 1 (user 101): weak in Math (42%)
	repo.students[1] = mkSt(1, 101, 1, "Weak Requester")
	// Student 2 (user 102): eligible opted-in Math tutor (92%, 2 results)
	repo.students[2] = mkSt(2, 102, 1, "Strong Tutor Two")
	// Student 3 (user 103): eligible Math tutor (85%, 2 results) but opted OUT initially
	repo.students[3] = mkSt(3, 103, 1, "OptedOut Tutor")
	// Student 4 (user 104): only 1 result of 95% (fails MIN_RESULTS=2)
	repo.students[4] = mkSt(4, 104, 1, "OneResult Student")
	// Student 5 (user 105): Class 9 strong student (same class rule excludes!)
	repo.students[5] = mkSt(5, 105, 2, "OtherClass Tutor")
	// Student 6 (user 106): No results at all
	repo.students[6] = mkSt(6, 106, 1, "NoData Student")

	repo.metrics[repo.mKey(1, 1)] = StudentSubjectMetric{SubjectID: 1, SubjectName: "Mathematics", ResultCount: 2, AvgPercent: 42.0}
	repo.metrics[repo.mKey(1, 2)] = StudentSubjectMetric{SubjectID: 2, SubjectName: "English", ResultCount: 2, AvgPercent: 72.0}
	repo.metrics[repo.mKey(2, 1)] = StudentSubjectMetric{SubjectID: 1, SubjectName: "Mathematics", ResultCount: 2, AvgPercent: 92.0}
	repo.metrics[repo.mKey(3, 1)] = StudentSubjectMetric{SubjectID: 1, SubjectName: "Mathematics", ResultCount: 2, AvgPercent: 85.0}
	repo.metrics[repo.mKey(4, 1)] = StudentSubjectMetric{SubjectID: 1, SubjectName: "Mathematics", ResultCount: 1, AvgPercent: 95.0}
	repo.metrics[repo.mKey(5, 3)] = StudentSubjectMetric{SubjectID: 3, SubjectName: "Mathematics 9", ResultCount: 2, AvgPercent: 96.0}

	repo.profiles[repo.mKey(2, 1)] = models.TutorProfile{StudentID: 2, SubjectID: 1, OptedIn: true, AvailableDays: "Sun, Tue", Note: "Happy to help"}
	repo.profiles[repo.mKey(3, 1)] = models.TutorProfile{StudentID: 3, SubjectID: 1, OptedIn: false}

	return repo, NewPeerService(repo, LoadPeerConfig())
}

func TestPeerService_EligibilityPrivacyAndOptIn(t *testing.T) {
	_, svc := buildPeerTestFixture()

	// 1. Weak student sees ONLY their weak subject
	me, err := svc.GetMe(101)
	if err != nil {
		t.Fatalf("GetMe failed: %v", err)
	}
	if len(me.WeakSubjects) != 1 || me.WeakSubjects[0].SubjectID != 1 {
		t.Fatalf("expected Mathematics as weak subject, got %+v", me.WeakSubjects)
	}

	// 2. Student with no data
	meNoData, err := svc.GetMe(106)
	if err != nil || len(meNoData.WeakSubjects) != 0 || len(meNoData.EligibleSubjects) != 0 {
		t.Fatalf("unexpected GetMe for no-data student: %+v err=%v", meNoData, err)
	}

	// 3. Ineligible student (only 1 result) cannot opt-in
	if _, err := svc.UpdateProfile(104, UpdateTutorProfileInput{SubjectID: 1, OptedIn: true}); err != ErrPeerIneligibleTutor {
		t.Fatalf("expected ErrPeerIneligibleTutor, got %v", err)
	}

	// 4. Suggestions contain ONLY opted-in same-class eligible tutor, with NO marks/percentage fields!
	suggestions, err := svc.GetSuggestions(101, 1)
	if err != nil {
		t.Fatalf("GetSuggestions error: %v", err)
	}
	if len(suggestions) != 1 || suggestions[0].TutorStudentID != 2 {
		t.Fatalf("expected 1 suggestion (tutor 2), got %+v", suggestions)
	}
	rawJSON, _ := json.Marshal(suggestions)
	if strings.Contains(string(rawJSON), "92") || strings.Contains(string(rawJSON), "percent") || strings.Contains(string(rawJSON), "marks") {
		t.Errorf("privacy breach: suggestion JSON leaked score data: %s", string(rawJSON))
	}
}

func TestPeerService_RequestsPrivacyActorsAndLimits(t *testing.T) {
	repo, svc := buildPeerTestFixture()

	// Opt-in tutor 3 as well so we can test pending limits / overload
	if _, err := svc.UpdateProfile(103, UpdateTutorProfileInput{SubjectID: 1, OptedIn: true}); err != nil {
		t.Fatalf("opt-in failed: %v", err)
	}

	// Self-request forbidden
	if _, err := svc.CreateRequest(101, CreatePeerRequestInput{TutorStudentID: 1, SubjectID: 1}); err != ErrPeerSelfRequest {
		t.Fatalf("expected ErrPeerSelfRequest, got %v", err)
	}

	// Different class forbidden
	if _, err := svc.CreateRequest(101, CreatePeerRequestInput{TutorStudentID: 5, SubjectID: 1}); err != ErrPeerDifferentClass {
		t.Fatalf("expected ErrPeerDifferentClass, got %v", err)
	}

	// Message > 300 chars blocked
	if _, err := svc.CreateRequest(101, CreatePeerRequestInput{TutorStudentID: 2, SubjectID: 1, Message: strings.Repeat("a", 301)}); err != ErrPeerMessageTooLong {
		t.Fatalf("expected ErrPeerMessageTooLong, got %v", err)
	}

	// Valid request created
	created, err := svc.CreateRequest(101, CreatePeerRequestInput{TutorStudentID: 2, SubjectID: 1, Message: "Need help with algebra"})
	if err != nil {
		t.Fatalf("CreateRequest failed: %v", err)
	}

	// Duplicate pending blocked
	if _, err := svc.CreateRequest(101, CreatePeerRequestInput{TutorStudentID: 2, SubjectID: 1}); err != ErrPeerDuplicatePending {
		t.Fatalf("expected ErrPeerDuplicatePending, got %v", err)
	}

	// Pending incoming request MUST mask requester name to tutor!
	incoming, err := svc.ListRequests(102, "incoming")
	if err != nil || len(incoming) != 1 {
		t.Fatalf("expected 1 incoming request, got %v (%+v)", err, incoming)
	}
	if incoming[0].IdentityVisible || strings.Contains(incoming[0].CounterpartName, "Weak Requester") {
		t.Fatalf("privacy violation: requester identity visible before accept: %+v", incoming[0])
	}

	// Wrong actor tests: requester cannot accept
	if _, err := svc.TransitionRequest(101, created.ID, "accept"); err != ErrPeerForbiddenActor {
		t.Fatalf("expected ErrPeerForbiddenActor for requester accepting, got %v", err)
	}
	// Tutor cannot cancel requester's request
	if _, err := svc.TransitionRequest(102, created.ID, "cancel"); err != ErrPeerForbiddenActor {
		t.Fatalf("expected ErrPeerForbiddenActor for tutor cancelling, got %v", err)
	}

	// Tutor accepts -> NOW requester identity is revealed!
	accepted, err := svc.TransitionRequest(102, created.ID, "accept")
	if err != nil {
		t.Fatalf("accept failed: %v", err)
	}
	if !accepted.IdentityVisible || accepted.CounterpartName != "Weak Requester" {
		t.Fatalf("expected requester name revealed after accept, got %+v", accepted)
	}

	// Overload check: give tutor 2 two more accepted requests (total 3 accepted)
	repo.students[7] = models.Student{ID: 7, UserID: 107, ClassID: 1}
	repo.students[8] = models.Student{ID: 8, UserID: 108, ClassID: 1}
	_, _ = svc.CreateRequest(107, CreatePeerRequestInput{TutorStudentID: 2, SubjectID: 1})
	_, _ = svc.TransitionRequest(102, 2, "accept")
	_, _ = svc.CreateRequest(108, CreatePeerRequestInput{TutorStudentID: 2, SubjectID: 1})
	_, _ = svc.TransitionRequest(102, 3, "accept")

	// Overloaded tutor 2 must now be hidden from suggestions for student 101!
	suggestions, _ := svc.GetSuggestions(101, 1)
	for _, sg := range suggestions {
		if sg.TutorStudentID == 2 {
			t.Fatalf("overloaded tutor 2 should be hidden at 3 active sessions")
		}
	}

	// Pending limit (max 3): create 3 pending requests from student 101 (to tutor 3 on subj 1; add extra eligible tutors)
	repo.metrics[repo.mKey(4, 1)] = StudentSubjectMetric{SubjectID: 1, SubjectName: "Mathematics", ResultCount: 2, AvgPercent: 91.0}
	repo.profiles[repo.mKey(4, 1)] = models.TutorProfile{StudentID: 4, SubjectID: 1, OptedIn: true}
	repo.students[9] = models.Student{ID: 9, UserID: 109, ClassID: 1, User: &models.User{ID: 109, Name: "Tutor 9", IsActive: true}}
	repo.metrics[repo.mKey(9, 1)] = StudentSubjectMetric{SubjectID: 1, SubjectName: "Mathematics", ResultCount: 2, AvgPercent: 88.0}
	repo.profiles[repo.mKey(9, 1)] = models.TutorProfile{StudentID: 9, SubjectID: 1, OptedIn: true}
	repo.students[10] = models.Student{ID: 10, UserID: 110, ClassID: 1, User: &models.User{ID: 110, Name: "Tutor 10", IsActive: true}}
	repo.metrics[repo.mKey(10, 1)] = StudentSubjectMetric{SubjectID: 1, SubjectName: "Mathematics", ResultCount: 2, AvgPercent: 89.0}
	repo.profiles[repo.mKey(10, 1)] = models.TutorProfile{StudentID: 10, SubjectID: 1, OptedIn: true}

	if _, err := svc.CreateRequest(101, CreatePeerRequestInput{TutorStudentID: 3, SubjectID: 1}); err != nil {
		t.Fatalf("pending 1 failed: %v", err)
	}
	if _, err := svc.CreateRequest(101, CreatePeerRequestInput{TutorStudentID: 4, SubjectID: 1}); err != nil {
		t.Fatalf("pending 2 failed: %v", err)
	}
	if _, err := svc.CreateRequest(101, CreatePeerRequestInput{TutorStudentID: 9, SubjectID: 1}); err != nil {
		t.Fatalf("pending 3 failed: %v", err)
	}
	if _, err := svc.CreateRequest(101, CreatePeerRequestInput{TutorStudentID: 10, SubjectID: 1}); err == nil || !strings.Contains(err.Error(), "limit") {
		t.Fatalf("expected ErrPeerPendingLimit on 4th pending request, got %v", err)
	}
}
