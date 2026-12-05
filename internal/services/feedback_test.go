package services

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/user/vidya-pathsala/internal/models"
)

type fakeFeedbackRepo struct {
	mu             sync.Mutex
	studentClass   map[uint]uint
	teacherUserMap map[uint]uint
	classTeachers  map[uint][]uint
	classSubjects  map[uint][]uint
	throttles      map[string]time.Time
	items          []models.Feedback
	nextID         uint
}

func newFakeFeedbackRepo() *fakeFeedbackRepo {
	return &fakeFeedbackRepo{
		studentClass:   map[uint]uint{101: 10, 102: 10, 103: 10, 104: 10, 105: 10, 106: 10, 107: 9},
		teacherUserMap: map[uint]uint{201: 50, 202: 51},
		classTeachers:  map[uint][]uint{10: {50}, 9: {51}},
		classSubjects:  map[uint][]uint{10: {100}, 9: {200}},
		throttles:      make(map[string]time.Time),
	}
}

func (f *fakeFeedbackRepo) GetStudentClassIDByUserID(uid uint) (uint, error) {
	cid, ok := f.studentClass[uid]
	if !ok {
		return 0, ErrStudentNotFound
	}
	return cid, nil
}
func (f *fakeFeedbackRepo) GetTeacherIDByUserID(uid uint) (uint, error) {
	tid, ok := f.teacherUserMap[uid]
	if !ok {
		return 0, ErrFeedbackForbidden
	}
	return tid, nil
}
func (f *fakeFeedbackRepo) ListClassTeachers(cid uint) ([]FeedbackTeacherOption, error) {
	var out []FeedbackTeacherOption
	for _, tid := range f.classTeachers[cid] {
		out = append(out, FeedbackTeacherOption{ID: tid, Name: fmt.Sprintf("Teacher %d", tid)})
	}
	return out, nil
}
func (f *fakeFeedbackRepo) ListClassSubjects(cid uint) ([]FeedbackSubjectOption, error) {
	var out []FeedbackSubjectOption
	for _, sid := range f.classSubjects[cid] {
		out = append(out, FeedbackSubjectOption{ID: sid, Name: fmt.Sprintf("Subject %d", sid), Code: "SUB"})
	}
	return out, nil
}
func (f *fakeFeedbackRepo) IsTeacherInClass(tid, cid uint) (bool, error) {
	for _, id := range f.classTeachers[cid] {
		if id == tid {
			return true, nil
		}
	}
	return false, nil
}
func (f *fakeFeedbackRepo) IsSubjectInClass(sid, cid uint) (bool, error) {
	for _, id := range f.classSubjects[cid] {
		if id == sid {
			return true, nil
		}
	}
	return false, nil
}
func (f *fakeFeedbackRepo) TokenExists(tok string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, exists := f.throttles[tok]
	return exists, nil
}
func (f *fakeFeedbackRepo) InsertThrottleToken(tok string, exp time.Time) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, exists := f.throttles[tok]; exists {
		return false, nil
	}
	f.throttles[tok] = exp
	return true, nil
}
func (f *fakeFeedbackRepo) PurgeExpiredThrottleTokens(now time.Time) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var cnt int64
	for k, exp := range f.throttles {
		if !exp.After(now) {
			delete(f.throttles, k)
			cnt++
		}
	}
	return cnt, nil
}
func (f *fakeFeedbackRepo) CreateFeedback(fb *models.Feedback) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.nextID++
	fb.ID = f.nextID
	f.items = append(f.items, *fb)
	return nil
}
func (f *fakeFeedbackRepo) GetFeedbackByID(id uint) (*models.Feedback, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := range f.items {
		if f.items[i].ID == id {
			cp := f.items[i]
			return &cp, nil
		}
	}
	return nil, ErrFeedbackNotFound
}
func (f *fakeFeedbackRepo) SaveFeedback(fb *models.Feedback) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := range f.items {
		if f.items[i].ID == fb.ID {
			f.items[i] = *fb
			return nil
		}
	}
	return ErrFeedbackNotFound
}
func (f *fakeFeedbackRepo) ListPublishedResponses(limit int) ([]models.Feedback, error) {
	var out []models.Feedback
	for _, it := range f.items {
		if it.ResponsePublished && it.Status != models.FeedbackStatusHidden {
			out = append(out, it)
		}
	}
	return out, nil
}
func (f *fakeFeedbackRepo) QueryTeacherSummary(tid uint) (TeacherFeedbackSummary, error) {
	var cnt int
	var sum float64
	for _, it := range f.items {
		if it.TargetTeacherID != nil && *it.TargetTeacherID == tid &&
			(it.Status == models.FeedbackStatusReviewed || it.Status == models.FeedbackStatusActioned) {
			cnt++
			if it.Rating != nil {
				sum += float64(*it.Rating)
			}
		}
	}
	avg := 0.0
	if cnt > 0 {
		avg = RoundTo2(sum / float64(cnt))
	}
	return TeacherFeedbackSummary{TotalCount: cnt, AvgRating: avg}, nil
}
func (f *fakeFeedbackRepo) ListTeacherReviewedComments(tid uint) (int, []models.Feedback, error) {
	var out []models.Feedback
	total := 0
	for _, it := range f.items {
		if it.TargetTeacherID != nil && *it.TargetTeacherID == tid &&
			(it.Status == models.FeedbackStatusReviewed || it.Status == models.FeedbackStatusActioned) {
			total++
			if strings.TrimSpace(it.Text) != "" {
				out = append(out, it)
			}
		}
	}
	return total, out, nil
}
func (f *fakeFeedbackRepo) ListAdminFeedback(filter AdminFeedbackFilter) ([]AdminFeedbackItem, int64, error) {
	var out []AdminFeedbackItem
	for _, it := range f.items {
		out = append(out, AdminFeedbackItem{Feedback: it})
	}
	return out, int64(len(out)), nil
}
func (f *fakeFeedbackRepo) QueryAdminStats() (FeedbackStatsResponse, error) {
	return FeedbackStatsResponse{Total: len(f.items)}, nil
}

func TestFeedbackModel_StrictSchemaAnonymity(t *testing.T) {
	rt := reflect.TypeOf(models.Feedback{})
	forbidden := []string{"user", "student", "class", "ip", "agent", "createdat", "updatedat", "deletedat"}
	for i := 0; i < rt.NumField(); i++ {
		name := strings.ToLower(rt.Field(i).Name)
		for _, bad := range forbidden {
			if strings.Contains(name, bad) {
				t.Fatalf("Feedback schema privacy violation: forbidden field %q found", rt.Field(i).Name)
			}
		}
	}
	// FeedbackThrottle must never carry FeedbackID
	tr := reflect.TypeOf(models.FeedbackThrottle{})
	for i := 0; i < tr.NumField(); i++ {
		if strings.Contains(strings.ToLower(tr.Field(i).Name), "feedback") {
			t.Fatalf("FeedbackThrottle cannot link to feedback: %s", tr.Field(i).Name)
		}
	}
}

func TestFeedbackService_ValidationLimitsThresholdModerationAndSafety(t *testing.T) {
	repo := newFakeFeedbackRepo()
	cfg := FeedbackConfig{
		MinResponses:    5,
		MaxPerDay:       5,
		MaxTextChars:    1000,
		ThrottleSecret:  "test-throttle-secret",
		AbusiveKeywords: []string{"stupid"},
		UrgentKeywords:  []string{"bully", "self-harm"},
		TimeZone:        "Asia/Dhaka",
	}
	svc := NewFeedbackService(repo, cfg)
	svc.nowFn = func() time.Time { return time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC) }

	// 1. Target outside student's class denied
	foreignTeacher := uint(51)
	r4 := 4
	if _, err := svc.SubmitAnonymous(101, SubmitFeedbackInput{
		Category: models.FeedbackCategoryTeacher, TargetTeacherID: &foreignTeacher, Rating: &r4, Text: "test",
	}); !errors.Is(err, ErrFeedbackInvalidTarget) {
		t.Fatalf("expected ErrFeedbackInvalidTarget, got %v", err)
	}

	// 2. Weekly per-teacher limit
	myTeacher := uint(50)
	if _, err := svc.SubmitAnonymous(101, SubmitFeedbackInput{
		Category: models.FeedbackCategoryTeacher, TargetTeacherID: &myTeacher, Rating: &r4, Text: "<script>alert(1)</script> Great math class",
	}); err != nil {
		t.Fatalf("first teacher feedback failed: %v", err)
	}
	if _, err := svc.SubmitAnonymous(101, SubmitFeedbackInput{
		Category: models.FeedbackCategoryTeacher, TargetTeacherID: &myTeacher, Rating: &r4, Text: "Second attempt same week",
	}); !errors.Is(err, ErrFeedbackThrottledWeekly) {
		t.Fatalf("expected weekly teacher throttle 429, got %v", err)
	}

	// 3. Keyword flagging + urgent support + daily quota 5/day
	for i := 0; i < 4; i++ {
		cat := models.FeedbackCategoryFacility
		txt := fmt.Sprintf("Library fan #%d needs repair", i)
		if i == 0 {
			txt = "Someone is threatening to bully juniors (stupid behavior)"
		}
		res, err := svc.SubmitAnonymous(101, SubmitFeedbackInput{Category: cat, Text: txt})
		if err != nil {
			t.Fatalf("daily submission %d failed: %v", i+2, err)
		}
		if i == 0 && res.UrgentSupportMessage == "" {
			t.Fatalf("expected urgent support message on safety keyword")
		}
	}
	if !repo.items[1].Flagged || !repo.items[1].Urgent {
		t.Fatalf("expected item 2 flagged & urgent, got %+v", repo.items[1])
	}
	// 6th submission same day -> 429
	if _, err := svc.SubmitAnonymous(101, SubmitFeedbackInput{
		Category: models.FeedbackCategoryGeneral, Text: "6th submission today",
	}); !errors.Is(err, ErrFeedbackThrottledDaily) {
		t.Fatalf("expected daily limit ErrFeedbackThrottledDaily, got %v", err)
	}

	// Verify CreatedDay has ZERO time-of-day component
	if repo.items[0].CreatedDay.Hour() != 0 || repo.items[0].CreatedDay.Minute() != 0 || repo.items[0].CreatedDay.Second() != 0 {
		t.Fatalf("CreatedDay contains exact time precision: %v", repo.items[0].CreatedDay)
	}

	// 4. Teacher moderation gating & threshold=5
	// Before admin review: summary sees 0 responses!
	sumBefore, _ := svc.GetTeacherSummary(201)
	if sumBefore.TotalCount != 0 {
		t.Fatalf("teacher must see 0 unreviewed feedback, got %d", sumBefore.TotalCount)
	}
	// Add 4 more teacher feedback entries from students 102..105 + review ALL 5
	for uid := uint(102); uid <= 105; uid++ {
		r5 := 5
		_, err := svc.SubmitAnonymous(uid, SubmitFeedbackInput{
			Category: models.FeedbackCategoryTeacher, TargetTeacherID: &myTeacher, Rating: &r5, Text: fmt.Sprintf("Comment %d", uid),
		})
		if err != nil {
			t.Fatalf("student %d feedback failed: %v", uid, err)
		}
	}
	// Moderate 4 as reviewed -> STILL below threshold 5!
	revStatus := models.FeedbackStatusReviewed
	for i := range repo.items {
		if repo.items[i].TargetTeacherID != nil {
			_, _ = svc.ModerateFeedback(repo.items[i].ID, AdminModerateInput{Status: &revStatus})
		}
	}
	// Hide 1 temporarily so only 4 reviewed remain -> threshold not met!
	hidStatus := models.FeedbackStatusHidden
	_, _ = svc.ModerateFeedback(repo.items[0].ID, AdminModerateInput{Status: &hidStatus})
	cmtsUnder, _ := svc.GetTeacherComments(201)
	if cmtsUnder.ThresholdMet || len(cmtsUnder.Comments) != 0 || !strings.Contains(cmtsUnder.Message, "Not enough responses") {
		t.Fatalf("expected threshold block at 4 reviewed, got %+v", cmtsUnder)
	}
	// Un-hide so 5 reviewed -> threshold met! Verify month granularity ONLY ("2026-12", no day "2026-12-05")
	_, _ = svc.ModerateFeedback(repo.items[0].ID, AdminModerateInput{Status: &revStatus})
	cmtsOver, _ := svc.GetTeacherComments(201)
	if !cmtsOver.ThresholdMet || len(cmtsOver.Comments) != 5 {
		t.Fatalf("expected 5 shuffled comments when threshold met, got %+v", cmtsOver)
	}
	for _, c := range cmtsOver.Comments {
		if len(c.Month) != 7 {
			t.Fatalf("expected YYYY-MM month granularity only, got %q", c.Month)
		}
	}
}
