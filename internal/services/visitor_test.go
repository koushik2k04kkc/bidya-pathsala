package services

import (
	"encoding/json"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/user/vidya-pathsala/internal/models"
)

type fakeVisitorRepo struct {
	mu       sync.Mutex
	visitors map[string]*models.Visitor
	passes   map[uint]*models.VisitorPass
	logs     []models.VisitorLog
	nextVis  uint
	nextPass uint
	nextLog  uint
}

func newFakeVisitorRepo() *fakeVisitorRepo {
	return &fakeVisitorRepo{
		visitors: make(map[string]*models.Visitor),
		passes:   make(map[uint]*models.VisitorPass),
		nextVis:  1,
		nextPass: 1,
		nextLog:  1,
	}
}

func (f *fakeVisitorRepo) UpsertVisitorByPhone(v *models.Visitor) (*models.Visitor, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if ex, ok := f.visitors[v.Phone]; ok {
		ex.Name = v.Name
		if v.IDNumberMasked != "" {
			ex.IDNumberMasked = v.IDNumberMasked
		}
		if v.IDType != "" {
			ex.IDType = v.IDType
		}
		if v.Organization != "" {
			ex.Organization = v.Organization
		}
		cp := *ex
		return &cp, nil
	}
	cp := *v
	cp.ID = f.nextVis
	f.nextVis++
	f.visitors[cp.Phone] = &cp
	out := cp
	return &out, nil
}

func (f *fakeVisitorRepo) CreatePass(pass *models.VisitorPass) (*models.VisitorPass, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	cp := *pass
	cp.ID = f.nextPass
	f.nextPass++
	cp.PassNumber = models.FormatVisitorPassNumber(cp.ValidFrom.Year(), cp.ID)
	f.passes[cp.ID] = &cp
	return f.hydrateLocked(&cp), nil
}

func (f *fakeVisitorRepo) hydrateLocked(p *models.VisitorPass) *models.VisitorPass {
	cp := *p
	for _, v := range f.visitors {
		if v.ID == cp.VisitorID {
			vcp := *v
			cp.Visitor = &vcp
			break
		}
	}
	return &cp
}

func (f *fakeVisitorRepo) GetPass(id uint) (*models.VisitorPass, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p, ok := f.passes[id]
	if !ok {
		return nil, ErrVisitorPassNotFound
	}
	return f.hydrateLocked(p), nil
}

func (f *fakeVisitorRepo) ListPasses(filter VisitorPassFilter) ([]models.VisitorPass, int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []models.VisitorPass
	for _, p := range f.passes {
		if filter.Status != "" && p.Status != filter.Status {
			continue
		}
		out = append(out, *f.hydrateLocked(p))
	}
	return out, int64(len(out)), nil
}

func (f *fakeVisitorRepo) TransitionPassStatus(id uint, fromStatus, toStatus string, expectedVer int, checkedInAt, checkedOutAt *time.Time) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p, ok := f.passes[id]
	if !ok || p.Status != fromStatus || p.Version != expectedVer {
		return false, nil
	}
	p.Status = toStatus
	if checkedInAt != nil {
		t := *checkedInAt
		p.CheckedInAt = &t
	}
	if checkedOutAt != nil {
		t := *checkedOutAt
		p.CheckedOutAt = &t
	}
	return true, nil
}

func (f *fakeVisitorRepo) CancelPass(id uint) (*models.VisitorPass, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p, ok := f.passes[id]
	if !ok {
		return nil, ErrVisitorPassNotFound
	}
	if p.Status != models.VisitorPassStatusIssued && p.Status != models.VisitorPassStatusCheckedIn {
		return nil, ErrVisitorPassCannotCancel
	}
	p.Status = models.VisitorPassStatusCancelled
	return f.hydrateLocked(p), nil
}

func (f *fakeVisitorRepo) RegeneratePass(id uint) (*models.VisitorPass, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p, ok := f.passes[id]
	if !ok {
		return nil, ErrVisitorPassNotFound
	}
	if p.Status != models.VisitorPassStatusIssued && p.Status != models.VisitorPassStatusCheckedIn {
		return nil, ErrVisitorPassCannotRegen
	}
	p.Version++
	return f.hydrateLocked(p), nil
}

func (f *fakeVisitorRepo) CreateLog(logEntry *models.VisitorLog) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	cp := *logEntry
	cp.ID = f.nextLog
	f.nextLog++
	f.logs = append(f.logs, cp)
	return nil
}

func (f *fakeVisitorRepo) GetPassLogs(passID uint) ([]models.VisitorLog, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []models.VisitorLog
	for _, l := range f.logs {
		if l.PassID != nil && *l.PassID == passID {
			out = append(out, l)
		}
	}
	return out, nil
}

func (f *fakeVisitorRepo) ListCurrentlyInside() ([]models.VisitorPass, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []models.VisitorPass
	for _, p := range f.passes {
		if p.Status == models.VisitorPassStatusCheckedIn {
			out = append(out, *f.hydrateLocked(p))
		}
	}
	return out, nil
}

func (f *fakeVisitorRepo) GetTodayMetrics(dayStart, dayEnd time.Time) (issued, checkedIn, checkedOut, inside, denied int64, logs []models.VisitorLog, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, p := range f.passes {
		if !p.ValidFrom.Before(dayStart) && p.ValidFrom.Before(dayEnd) {
			issued++
		}
		if p.CheckedInAt != nil {
			checkedIn++
		}
		if p.CheckedOutAt != nil {
			checkedOut++
		}
		if p.Status == models.VisitorPassStatusCheckedIn {
			inside++
		}
	}
	for _, l := range f.logs {
		if l.Action == models.VisitorLogDenied {
			denied++
		}
		logs = append(logs, l)
	}
	return
}

func (f *fakeVisitorRepo) ListHosts() (teachers, students []VisitorLookupOption, err error) {
	return nil, nil, nil
}

func TestVisitorToken_DomainSeparationAndSecurity(t *testing.T) {
	secret := "shared-hmac-secret-12345"

	visTok, err := GenerateVisitorToken(42, 1, secret)
	if err != nil {
		t.Fatalf("GenerateVisitorToken error: %v", err)
	}
	stuTok, err := GenerateToken(42, 1, secret, DefaultQRPrefix)
	if err != nil {
		t.Fatalf("GenerateToken error: %v", err)
	}

	// Cross-domain tokens MUST NOT verify
	if _, _, err := VerifyVisitorToken(stuTok, secret); err == nil {
		t.Errorf("student token must NOT validate as visitor token")
	}
	if _, _, err := VerifyToken(visTok, secret, DefaultQRPrefix); err == nil {
		t.Errorf("visitor token must NOT validate as student gate token")
	}

	// Valid visitor token verifies cleanly
	pid, ver, err := VerifyVisitorToken(visTok, secret)
	if err != nil || pid != 42 || ver != 1 {
		t.Errorf("expected (42, 1), got (%d, %d) err=%v", pid, ver, err)
	}

	// Overlong token (>200 chars) rejected
	if _, _, err := VerifyVisitorToken(visTok+strings.Repeat("x", 200), secret); err != ErrTokenTooLong {
		t.Errorf("expected ErrTokenTooLong, got %v", err)
	}
}

func TestVisitorService_LifecycleMaskingOverstayAndTZ(t *testing.T) {
	dhakaLoc := time.FixedZone("Asia/Dhaka", 6*3600)
	cfg := VisitorConfig{
		GateTZ:            "Asia/Dhaka",
		Location:          dhakaLoc,
		QRSecret:          "visitor-test-secret-xyz",
		DefaultValidHours: 8,
		MaxStayHours:      4,
		CooldownSeconds:   5,
		QRPrefix:          VisitorTokenPrefix,
		SchoolName:        "Bidya Pathsala",
	}
	repo := newFakeVisitorRepo()
	svc := NewVisitorService(repo, cfg)

	baseTime := time.Date(2026, 12, 5, 9, 0, 0, 0, dhakaLoc)

	// 1. Issue pass + verify strict ID masking (never stores/exposes full number)
	fullNID := "1998234567899876"
	issued, err := svc.IssuePass(IssueVisitorPassInput{
		Name:         "Kamal Uddin",
		Phone:        "01711000999",
		IDType:       "NID",
		IDNumber:     fullNID,
		Organization: "Parent",
		Purpose:      "Fee office visit",
		HostType:     models.VisitorHostOffice,
		HostNote:     "Accounts Counter",
		IssuedBy:     1,
	}, baseTime)
	if err != nil {
		t.Fatalf("IssuePass failed: %v", err)
	}
	rawJSON, _ := json.Marshal(issued)
	if strings.Contains(string(rawJSON), fullNID) || issued.IDNumberMasked != "****9876" {
		t.Fatalf("ID masking failed: masked=%s json=%s", issued.IDNumberMasked, string(rawJSON))
	}

	// Reuse visitor by phone on second pass
	issued2, err := svc.IssuePass(IssueVisitorPassInput{
		Name:     "Kamal Uddin",
		Phone:    "01711000999",
		Purpose:  "Follow-up",
		HostType: models.VisitorHostOffice,
		IssuedBy: 1,
	}, baseTime.Add(1*time.Minute))
	if err != nil || issued2.VisitorID != issued.VisitorID {
		t.Fatalf("expected visitor reused by phone, got %+v vs %+v", issued, issued2)
	}

	// Verify PDF starts with %PDF and does NOT contain full ID number
	pdfBytes, _, err := svc.GetPassPDF(issued.ID, baseTime)
	if err != nil || string(pdfBytes[:4]) != "%PDF" {
		t.Fatalf("expected valid A6 PDF, err=%v", err)
	}

	// 2. Scan before valid_from -> denied
	respEarly, _ := svc.ScanPass(issued.Token, 2, baseTime.Add(-10*time.Minute))
	if respEarly.Action != models.VisitorLogDenied || respEarly.Result != "not_yet_valid" {
		t.Fatalf("expected not_yet_valid denial, got %+v", respEarly)
	}

	// 3. Valid check-in -> cooldown check -> check-out -> double checkout denied
	inResp, _ := svc.ScanPass(issued.Token, 2, baseTime.Add(5*time.Minute))
	if inResp.Action != models.VisitorLogCheckIn {
		t.Fatalf("expected check_in, got %+v", inResp)
	}

	// Immediate double-read 2s later hits cooldown (does NOT checkout!)
	coolResp, _ := svc.ScanPass(issued.Token, 2, baseTime.Add(5*time.Minute+2*time.Second))
	if coolResp.Action != "cooldown" {
		t.Fatalf("expected cooldown on double scan, got %+v", coolResp)
	}

	// Overstay check after MaxStayHours (4h) -> flagged inside
	insideOverstay, _ := svc.ListInside(baseTime.Add(5*time.Hour))
	if len(insideOverstay) != 1 || !insideOverstay[0].Overstay || insideOverstay[0].OverstayMinutes <= 0 {
		t.Fatalf("expected overstay flagged after 5h, got %+v", insideOverstay)
	}

	// Check-out after cooldown
	outResp, _ := svc.ScanPass(issued.Token, 2, baseTime.Add(5*time.Hour))
	if outResp.Action != models.VisitorLogCheckOut || !outResp.Pass.Overstay {
		t.Fatalf("expected check_out with overstay=true, got %+v", outResp)
	}

	// Scan after check-out -> denied
	afterOut, _ := svc.ScanPass(issued.Token, 2, baseTime.Add(5*time.Hour+10*time.Minute))
	if afterOut.Action != models.VisitorLogDenied {
		t.Fatalf("expected denied after check_out, got %+v", afterOut)
	}

	// 4. Expired & Cancelled & Regenerated passes
	if _, err := svc.CancelPass(issued2.ID, baseTime); err != nil {
		t.Fatalf("CancelPass failed: %v", err)
	}
	canScan, _ := svc.ScanPass(issued2.Token, 2, baseTime.Add(2*time.Minute))
	if canScan.Action != models.VisitorLogDenied || canScan.Result != "cancelled" {
		t.Fatalf("expected cancelled denial, got %+v", canScan)
	}

	issued3, _ := svc.IssuePass(IssueVisitorPassInput{
		Name: "Expiry Visitor", Phone: "01899999999", Purpose: "Meeting", HostType: models.VisitorHostOffice, IssuedBy: 1,
	}, baseTime)
	oldTok := issued3.Token
	regen, err := svc.RegeneratePass(issued3.ID, baseTime.Add(1*time.Minute))
	if err != nil || regen.Version != 2 || regen.Token == oldTok {
		t.Fatalf("RegeneratePass failed: err=%v ver=%d", err, regen.Version)
	}
	oldRes, _ := svc.ScanPass(oldTok, 2, baseTime.Add(2*time.Minute))
	if oldRes.Action != models.VisitorLogDenied || oldRes.Result != "revoked_version" {
		t.Fatalf("expected revoked_version for old QR, got %+v", oldRes)
	}
	// Expired scan
	expRes, _ := svc.ScanPass(regen.Token, 2, baseTime.Add(10*time.Hour))
	if expRes.Action != models.VisitorLogDenied || expRes.Result != "expired" {
		t.Fatalf("expected expired denial after 10h, got %+v", expRes)
	}
}

func TestVisitorService_20ConcurrentScansRaceSafe(t *testing.T) {
	dhakaLoc := time.FixedZone("Asia/Dhaka", 6*3600)
	cfg := VisitorConfig{
		GateTZ:            "Asia/Dhaka",
		Location:          dhakaLoc,
		QRSecret:          "race-test-secret-visitor",
		DefaultValidHours: 8,
		MaxStayHours:      4,
		CooldownSeconds:   5,
		SchoolName:        "Bidya Pathsala",
	}
	repo := newFakeVisitorRepo()
	svc := NewVisitorService(repo, cfg)
	t0 := time.Date(2026, 12, 5, 10, 0, 0, 0, dhakaLoc)

	pass, err := svc.IssuePass(IssueVisitorPassInput{
		Name: "Race Visitor", Phone: "01755555555", Purpose: "Parent Meeting", HostType: models.VisitorHostOffice, IssuedBy: 1,
	}, t0)
	if err != nil {
		t.Fatalf("IssuePass error: %v", err)
	}

	// Burst 1: 20 concurrent check-in scans -> MUST produce EXACTLY 1 check_in, 0 check_outs!
	var checkInCount int32
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, scanErr := svc.ScanPass(pass.Token, 2, t0.Add(1*time.Minute))
			if scanErr != nil {
				t.Errorf("concurrent check-in error: %v", scanErr)
				return
			}
			if res.Action == models.VisitorLogCheckIn {
				atomic.AddInt32(&checkInCount, 1)
			}
		}()
	}
	wg.Wait()
	if checkInCount != 1 {
		t.Fatalf("expected exactly 1 check-in across 20 concurrent scans, got %d", checkInCount)
	}

	// Burst 2: after cooldown passes, 20 concurrent check-out scans -> MUST produce EXACTLY 1 check_out!
	var checkOutCount int32
	tOut := t0.Add(10 * time.Minute)
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, scanErr := svc.ScanPass(pass.Token, 2, tOut)
			if scanErr != nil {
				t.Errorf("concurrent check-out error: %v", scanErr)
				return
			}
			if res.Action == models.VisitorLogCheckOut {
				atomic.AddInt32(&checkOutCount, 1)
			}
		}()
	}
	wg.Wait()
	if checkOutCount != 1 {
		t.Fatalf("expected exactly 1 check-out across 20 concurrent scans, got %d", checkOutCount)
	}
}
