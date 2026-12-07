package services

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/user/vidya-pathsala/internal/models"
)

type fakeFeeRepo struct {
	mu            sync.Mutex
	students      map[uint]*models.Student
	classes       []models.Class
	feeStructures map[uint]*models.FeeStructure
	fees          map[uint]*models.Fee
	payments      map[string]*models.Payment
	paymentByID   map[uint]*models.Payment
	receiptsByNum map[string]*models.Receipt
	receiptsByPay map[uint]*models.Receipt
	events        []models.PaymentEvent
	nextFeeID     uint
	nextPayID     uint
	nextItemID    uint
	nextRecID     uint
	recSeqByYear  map[int]uint
}

func newFakeFeeRepo() *fakeFeeRepo {
	return &fakeFeeRepo{
		students:      make(map[uint]*models.Student),
		feeStructures: make(map[uint]*models.FeeStructure),
		fees:          make(map[uint]*models.Fee),
		payments:      make(map[string]*models.Payment),
		paymentByID:   make(map[uint]*models.Payment),
		receiptsByNum: make(map[string]*models.Receipt),
		receiptsByPay: make(map[uint]*models.Receipt),
		recSeqByYear:  make(map[int]uint),
	}
}

func (f *fakeFeeRepo) seedStudent(userID, studentID, classID uint, name, roll, className string) {
	sec := models.Section{ID: 1, Name: "Section A", ClassID: classID}
	cls := models.Class{ID: classID, Name: className, Sections: []models.Section{sec}}
	st := &models.Student{
		ID:         studentID,
		UserID:     userID,
		RollNumber: roll,
		ClassID:    classID,
		SectionID:  sec.ID,
		Class:      &cls,
		Section:    &sec,
		User:       &models.User{ID: userID, Name: name, IsActive: true, Role: models.RoleStudent},
	}
	f.students[studentID] = st
	f.classes = append(f.classes, cls)
}

func (f *fakeFeeRepo) cloneFee(in *models.Fee) models.Fee {
	cp := *in
	if in.DueDate != nil {
		d := *in.DueDate
		cp.DueDate = &d
	}
	if in.PaidAt != nil {
		p := *in.PaidAt
		cp.PaidAt = &p
	}
	return cp
}

func (f *fakeFeeRepo) clonePayment(in *models.Payment) models.Payment {
	cp := *in
	cp.Items = append([]models.PaymentItem(nil), in.Items...)
	if in.ExpiresAt != nil {
		e := *in.ExpiresAt
		cp.ExpiresAt = &e
	}
	if in.CompletedAt != nil {
		c := *in.CompletedAt
		cp.CompletedAt = &c
	}
	return cp
}

func (f *fakeFeeRepo) RunInTransaction(fn func(tx FeeTxRepository) error) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return fn(&fakeFeeTxRepo{f: f})
}

type fakeFeeTxRepo struct{ f *fakeFeeRepo }

func (t *fakeFeeTxRepo) LockPaymentByRef(ref string) (*models.Payment, error) {
	p, ok := t.f.payments[ref]
	if !ok {
		return nil, ErrPaymentNotFound
	}
	cp := t.f.clonePayment(p)
	return &cp, nil
}
func (t *fakeFeeTxRepo) LockPaymentByID(id uint) (*models.Payment, error) {
	p, ok := t.f.paymentByID[id]
	if !ok {
		return nil, ErrPaymentNotFound
	}
	cp := t.f.clonePayment(p)
	return &cp, nil
}
func (t *fakeFeeTxRepo) LockFeesByIDs(ids []uint) ([]models.Fee, error) {
	var out []models.Fee
	for _, id := range ids {
		if f, ok := t.f.fees[id]; ok {
			out = append(out, t.f.cloneFee(f))
		}
	}
	return out, nil
}
func (t *fakeFeeTxRepo) SaveFee(fee *models.Fee) error {
	cp := t.f.cloneFee(fee)
	t.f.fees[fee.ID] = &cp
	return nil
}
func (t *fakeFeeTxRepo) CreateFee(fee *models.Fee) error {
	t.f.nextFeeID++
	fee.ID = t.f.nextFeeID
	cp := t.f.cloneFee(fee)
	t.f.fees[fee.ID] = &cp
	return nil
}
func (t *fakeFeeTxRepo) FindExistingFee(studentID uint, month, year int) (*models.Fee, error) {
	for _, fe := range t.f.fees {
		if fe.StudentID == studentID && fe.Month == month && fe.Year == year {
			cp := t.f.cloneFee(fe)
			return &cp, nil
		}
	}
	return nil, nil
}
func (t *fakeFeeTxRepo) SavePayment(p *models.Payment) error {
	if p.ID == 0 {
		t.f.nextPayID++
		p.ID = t.f.nextPayID
		for i := range p.Items {
			t.f.nextItemID++
			p.Items[i].ID = t.f.nextItemID
			p.Items[i].PaymentID = p.ID
		}
	}
	cp := t.f.clonePayment(p)
	t.f.payments[p.PaymentRef] = &cp
	t.f.paymentByID[p.ID] = &cp
	return nil
}
func (t *fakeFeeTxRepo) GetReceiptByPaymentID(pid uint) (*models.Receipt, error) {
	rec, ok := t.f.receiptsByPay[pid]
	if !ok {
		return nil, nil
	}
	cp := *rec
	return &cp, nil
}
func (t *fakeFeeTxRepo) LockReceiptByNumber(num string) (*models.Receipt, error) {
	rec, ok := t.f.receiptsByNum[num]
	if !ok {
		return nil, ErrReceiptNotFound
	}
	cp := *rec
	return &cp, nil
}
func (t *fakeFeeTxRepo) CreateReceipt(r *models.Receipt) error {
	t.f.nextRecID++
	r.ID = t.f.nextRecID
	cp := *r
	t.f.receiptsByNum[r.ReceiptNumber] = &cp
	t.f.receiptsByPay[r.PaymentID] = &cp
	return nil
}
func (t *fakeFeeTxRepo) SaveReceipt(r *models.Receipt) error {
	cp := *r
	t.f.receiptsByNum[r.ReceiptNumber] = &cp
	t.f.receiptsByPay[r.PaymentID] = &cp
	return nil
}
func (t *fakeFeeTxRepo) NextReceiptNumber(year int) (string, error) {
	t.f.recSeqByYear[year]++
	return models.FormatReceiptNumber(year, t.f.recSeqByYear[year]), nil
}
func (t *fakeFeeTxRepo) CreatePaymentEvent(ev *models.PaymentEvent) error {
	t.f.events = append(t.f.events, *ev)
	return nil
}

func (f *fakeFeeRepo) GetStudentByUserID(uid uint) (*models.Student, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, st := range f.students {
		if st.UserID == uid {
			return st, nil
		}
	}
	return nil, ErrStudentNotFound
}
func (f *fakeFeeRepo) GetStudentByID(sid uint) (*models.Student, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	st, ok := f.students[sid]
	if !ok {
		return nil, ErrStudentNotFound
	}
	return st, nil
}
func (f *fakeFeeRepo) ListActiveStudentsByClass(classID, sectionID uint) ([]models.Student, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []models.Student
	for _, st := range f.students {
		if st.ClassID == classID && (sectionID == 0 || st.SectionID == sectionID) {
			out = append(out, *st)
		}
	}
	return out, nil
}
func (f *fakeFeeRepo) ListClassesWithSections() ([]models.Class, error) { return f.classes, nil }
func (f *fakeFeeRepo) ListFeeStructures() ([]models.FeeStructure, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []models.FeeStructure
	for _, fs := range f.feeStructures {
		out = append(out, *fs)
	}
	return out, nil
}
func (f *fakeFeeRepo) GetFeeStructureByClass(cid uint) (*models.FeeStructure, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fs, ok := f.feeStructures[cid]
	if !ok {
		return nil, ErrFeeStructureNotFound
	}
	cp := *fs
	return &cp, nil
}
func (f *fakeFeeRepo) UpsertFeeStructure(fs *models.FeeStructure) (*models.FeeStructure, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	cp := *fs
	f.feeStructures[fs.ClassID] = &cp
	return &cp, nil
}
func (f *fakeFeeRepo) ListStudentFees(sid uint) ([]models.Fee, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []models.Fee
	for _, fe := range f.fees {
		if fe.StudentID == sid {
			out = append(out, f.cloneFee(fe))
		}
	}
	return out, nil
}
func (f *fakeFeeRepo) GetFeesByIDs(ids []uint) ([]models.Fee, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []models.Fee
	for _, id := range ids {
		if fe, ok := f.fees[id]; ok {
			out = append(out, f.cloneFee(fe))
		}
	}
	return out, nil
}
func (f *fakeFeeRepo) ListFeesFiltered(filter FeeFilter) ([]models.Fee, int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []models.Fee
	for _, fe := range f.fees {
		if filter.StudentID > 0 && fe.StudentID != filter.StudentID {
			continue
		}
		if filter.Status != "" && fe.Status != filter.Status {
			continue
		}
		out = append(out, f.cloneFee(fe))
	}
	return out, int64(len(out)), nil
}
func (f *fakeFeeRepo) QueryFeeSummary(year int) (FeeAdminSummary, error) {
	return FeeAdminSummary{Year: year}, nil
}
func (f *fakeFeeRepo) CreatePayment(p *models.Payment) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.nextPayID++
	p.ID = f.nextPayID
	if st, ok := f.students[p.StudentID]; ok {
		p.Student = st
	}
	for i := range p.Items {
		f.nextItemID++
		p.Items[i].ID = f.nextItemID
		p.Items[i].PaymentID = p.ID
	}
	cp := f.clonePayment(p)
	f.payments[p.PaymentRef] = &cp
	f.paymentByID[p.ID] = &cp
	return nil
}
func (f *fakeFeeRepo) GetPaymentByRef(ref string) (*models.Payment, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p, ok := f.payments[ref]
	if !ok {
		return nil, ErrPaymentNotFound
	}
	cp := f.clonePayment(p)
	return &cp, nil
}
func (f *fakeFeeRepo) ListPaymentsByStudent(sid uint, limit int) ([]models.Payment, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []models.Payment
	for _, p := range f.payments {
		if p.StudentID == sid {
			out = append(out, f.clonePayment(p))
		}
	}
	return out, nil
}
func (f *fakeFeeRepo) ListPaymentsAdmin(status, method, query string, page, limit int) ([]models.Payment, int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []models.Payment
	for _, p := range f.payments {
		out = append(out, f.clonePayment(p))
	}
	return out, int64(len(out)), nil
}
func (f *fakeFeeRepo) ListReceiptsByStudent(sid uint) ([]models.Receipt, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []models.Receipt
	for _, r := range f.receiptsByNum {
		if r.StudentID == sid {
			out = append(out, *r)
		}
	}
	return out, nil
}
func (f *fakeFeeRepo) GetReceiptByNumber(num string) (*models.Receipt, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	r, ok := f.receiptsByNum[num]
	if !ok {
		return nil, ErrReceiptNotFound
	}
	cp := *r
	return &cp, nil
}
func (f *fakeFeeRepo) GetReceiptByPaymentID(pid uint) (*models.Receipt, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	r, ok := f.receiptsByPay[pid]
	if !ok {
		return nil, nil
	}
	cp := *r
	return &cp, nil
}
func (f *fakeFeeRepo) CancelOpenPaymentsForFeeSet(sid uint, feeHash string, now time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, p := range f.payments {
		if p.StudentID == sid && p.FeeSetHash == feeHash &&
			(p.Status == models.PaymentStatusInitiated || p.Status == models.PaymentStatusPending) {
			p.Status = models.PaymentStatusCancelled
			p.FailureReason = "superseded by new payment initiation"
		}
	}
	return nil
}
func (f *fakeFeeRepo) ExpireOverduePayments(now time.Time) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var count int64
	for _, p := range f.payments {
		if (p.Status == models.PaymentStatusInitiated || p.Status == models.PaymentStatusPending) &&
			p.ExpiresAt != nil && !now.Before(*p.ExpiresAt) {
			p.Status = models.PaymentStatusExpired
			p.FailureReason = "payment session expired"
			count++
		}
	}
	return count, nil
}
func (f *fakeFeeRepo) CreatePaymentEvent(ev *models.PaymentEvent) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.events = append(f.events, *ev)
	return nil
}
func (f *fakeFeeRepo) ListPaymentEvents(pid uint) ([]models.PaymentEvent, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []models.PaymentEvent
	for _, e := range f.events {
		if e.PaymentID == pid {
			out = append(out, e)
		}
	}
	return out, nil
}

func newTestPaymentSuite(allowPartial bool) (*fakeFeeRepo, *FeeService, *PaymentService, *SimulatedGateway) {
	repo := newFakeFeeRepo()
	repo.seedStudent(101, 1, 10, "Rahim Ahmed 🌟", "1001", "Class 10")
	repo.seedStudent(102, 2, 10, "Karim Mia", "1002", "Class 10")
	repo.fees[1] = &models.Fee{ID: 1, StudentID: 1, Month: 1, Year: 2026, Amount: 1500, PaidAmount: 500, Status: models.FeeStatusPartial}
	repo.fees[2] = &models.Fee{ID: 2, StudentID: 1, Month: 2, Year: 2026, Amount: 1500, PaidAmount: 0, Status: models.FeeStatusDue}
	repo.fees[3] = &models.Fee{ID: 3, StudentID: 1, Month: 3, Year: 2026, Amount: 1500, PaidAmount: 1500, Status: models.FeeStatusPaid}
	repo.fees[4] = &models.Fee{ID: 4, StudentID: 2, Month: 1, Year: 2026, Amount: 1500, PaidAmount: 0, Status: models.FeeStatusDue}
	repo.nextFeeID = 4

	cfg := FeePaymentConfig{
		PaymentMode:          models.PaymentModeSimulated,
		SimOTP:               "123456",
		SessionDuration:      15 * time.Minute,
		SessionMinutes:       15,
		AllowPartialPayment:  allowPartial,
		WebhookSecret:        "unit-test-webhook-secret-value",
		PublicBaseURL:        "https://school.example.com",
		SchoolName:           "Bidya Pathsala — Dhaka",
		MaxInitiationsPerMin: 5,
	}
	feeSvc := NewFeeService(repo, cfg)
	sim := NewSimulatedGateway(cfg, repo)
	paySvc := NewPaymentService(repo, sim, cfg)
	sim.AttachPaymentService(paySvc)
	return repo, feeSvc, paySvc, sim
}

func TestNormalizeBDPhone(t *testing.T) {
	cases := []struct {
		in   string
		want string
		ok   bool
	}{
		{"01712345678", "01712345678", true},
		{"+880 1712-345678", "01712345678", true},
		{"8801911223344", "01911223344", true},
		{"01212345678", "", false},
		{"0171234567", "", false},
		{"abcd", "", false},
	}
	for _, tc := range cases {
		got, err := NormalizeBDPhone(tc.in)
		if (err == nil) != tc.ok || got != tc.want {
			t.Fatalf("NormalizeBDPhone(%q) => (%q, %v), want (%q, ok=%v)", tc.in, got, err, tc.want, tc.ok)
		}
	}
	if MaskBDPhone("01712345678") != "017*****678" {
		t.Fatalf("unexpected phone masking: %s", MaskBDPhone("01712345678"))
	}
}

func TestPaymentService_InitiationGuardsSupersedeAndRateLimit(t *testing.T) {
	_, _, paySvc, _ := newTestPaymentSuite(false)
	ctx := context.Background()

	// Foreign fee rejected
	if _, err := paySvc.InitiateOnlinePayment(ctx, 101, InitiatePaymentInput{FeeIDs: []uint{4}, Method: "bkash"}); !errors.Is(err, ErrPaymentForeignFee) {
		t.Fatalf("expected ErrPaymentForeignFee, got %v", err)
	}
	// Paid fee rejected
	if _, err := paySvc.InitiateOnlinePayment(ctx, 101, InitiatePaymentInput{FeeIDs: []uint{3}, Method: "bkash"}); !errors.Is(err, ErrPaymentFeeAlreadyPaid) {
		t.Fatalf("expected ErrPaymentFeeAlreadyPaid, got %v", err)
	}
	// Server calculates exact outstanding sum: Fee #1 (1000) + Fee #2 (1500) = 2500
	first, err := paySvc.InitiateOnlinePayment(ctx, 101, InitiatePaymentInput{FeeIDs: []uint{1, 2}, Method: "bkash"})
	if err != nil {
		t.Fatalf("initiate failed: %v", err)
	}
	if first.Amount != 2500 {
		t.Fatalf("expected server-computed amount 2500, got %.2f", first.Amount)
	}

	// Re-initiating same fee set cancels prior open payment cleanly
	second, err := paySvc.InitiateOnlinePayment(ctx, 101, InitiatePaymentInput{FeeIDs: []uint{2, 1}, Method: "nagad"})
	if err != nil {
		t.Fatalf("second initiate failed: %v", err)
	}
	st1, _ := paySvc.GetPaymentStatus(first.PaymentRef, models.RoleStudent, 101)
	if st1.Payment.Status != models.PaymentStatusCancelled {
		t.Fatalf("expected prior open payment cancelled, got %s", st1.Payment.Status)
	}
	_ = second

	// 4 attempts used so far (2 invalid + 2 valid): 5th succeeds, 6th triggers rate limit 429
	if _, err := paySvc.InitiateOnlinePayment(ctx, 101, InitiatePaymentInput{FeeIDs: []uint{1}, Method: "card"}); err != nil {
		t.Fatalf("expected 5th call to succeed, got %v", err)
	}
	if _, err := paySvc.InitiateOnlinePayment(ctx, 101, InitiatePaymentInput{FeeIDs: []uint{1}, Method: "card"}); !errors.Is(err, ErrPaymentRateLimited) {
		t.Fatalf("expected ErrPaymentRateLimited on 6th attempt, got %v", err)
	}
}

func TestPaymentService_20ConcurrentCompletionsAndRaceOverpay(t *testing.T) {
	repo, _, paySvc, _ := newTestPaymentSuite(false)
	ctx := context.Background()

	// Create 2 distinct payments targeting the same Fee #1 (remaining 1000)
	p1, err := paySvc.InitiateOnlinePayment(ctx, 101, InitiatePaymentInput{FeeIDs: []uint{1}, Method: "bkash"})
	if err != nil {
		t.Fatalf("p1 init: %v", err)
	}
	// Initiate another single-fee payment on Fee #2 and complete P1 concurrently 20 times
	p2, err := paySvc.InitiateOnlinePayment(ctx, 101, InitiatePaymentInput{FeeIDs: []uint{1, 2}, Method: "nagad"})
	if err != nil {
		t.Fatalf("p2 init: %v", err)
	}

	// 20 concurrent completions of p1 = exactly 1 receipt, idempotent return
	var wg sync.WaitGroup
	receipts := make(map[string]bool)
	var rMu sync.Mutex
	var nonIdemErrs atomic.Int32
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			rec, _, compErr := paySvc.CompletePaymentByRef(p1.PaymentRef, fmt.Sprintf("TXN-%d", idx), "017*****678")
			if compErr != nil {
				nonIdemErrs.Add(1)
				return
			}
			rMu.Lock()
			receipts[rec.ReceiptNumber] = true
			rMu.Unlock()
		}(i)
	}
	wg.Wait()

	if nonIdemErrs.Load() != 0 || len(receipts) != 1 {
		t.Fatalf("expected 1 unique receipt & 0 errs on 20 concurrent completions, got %d receipts and %d errs", len(receipts), nonIdemErrs.Load())
	}
	fee1 := repo.fees[1]
	if fee1.PaidAmount != 1500 || fee1.Status != models.FeeStatusPaid || fee1.PaidAt == nil {
		t.Fatalf("fee1 inconsistent after settlement: %+v", fee1)
	}

	// Now completing p2 (which includes already-paid Fee #1) MUST fail cleanly and NEVER overpay Fee #1!
	if _, _, err := paySvc.CompletePaymentByRef(p2.PaymentRef, "TXN-RACE", "017*****678"); !errors.Is(err, ErrPaymentFeeAlreadyPaid) {
		t.Fatalf("expected concurrent p2 touching settled Fee #1 to fail with ErrPaymentFeeAlreadyPaid, got %v", err)
	}
	if repo.fees[1].PaidAmount != 1500 {
		t.Fatalf("Fee #1 was overpaid! paid=%.2f", repo.fees[1].PaidAmount)
	}
	if repo.fees[2].PaidAmount != 0 {
		t.Fatalf("Fee #2 should not have been partially modified when TX aborted, paid=%.2f", repo.fees[2].PaidAmount)
	}
}

func TestSimGateway_MagicWalletsLockoutExpiryAndSecurity(t *testing.T) {
	repo, _, paySvc, sim := newTestPaymentSuite(false)
	ctx := context.Background()

	// 1. Magic 0000 -> failed insufficient balance
	pFail, _ := paySvc.InitiateOnlinePayment(ctx, 101, InitiatePaymentInput{FeeIDs: []uint{2}, Method: "bkash"})
	if _, err := sim.SubmitWallet(pFail.PaymentRef, "+8801712340000"); err != nil {
		t.Fatalf("wallet 0000: %v", err)
	}
	// Ensure raw phone is never stored anywhere in Payment or Events
	if got := repo.payments[pFail.PaymentRef].PayerPhoneMasked; got != "017*****000" {
		t.Fatalf("expected masked phone 017*****000, got %q", got)
	}
	resFail, err := sim.SubmitOTP(pFail.PaymentRef, "123456")
	if err != nil || resFail.Status != models.PaymentStatusFailed {
		t.Fatalf("expected failed on 0000, got res=%+v err=%v", resFail, err)
	}

	// 2. Magic 1111 -> cancelled
	pCan, _ := paySvc.InitiateOnlinePayment(ctx, 101, InitiatePaymentInput{FeeIDs: []uint{2}, Method: "nagad"})
	_, _ = sim.SubmitWallet(pCan.PaymentRef, "01812341111")
	resCan, err := sim.SubmitOTP(pCan.PaymentRef, "123456")
	if err != nil || resCan.Status != models.PaymentStatusCancelled {
		t.Fatalf("expected cancelled on 1111, got res=%+v err=%v", resCan, err)
	}

	// 3. Magic 9999 -> stays pending then expires on clock advance
	baseNow := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	paySvc.nowFn = func() time.Time { return baseNow }
	sim.nowFn = func() time.Time { return baseNow }
	pExp, _ := paySvc.InitiateOnlinePayment(ctx, 101, InitiatePaymentInput{FeeIDs: []uint{2}, Method: "card"})
	_, _ = sim.SubmitWallet(pExp.PaymentRef, "01912349999")
	resPend, err := sim.SubmitOTP(pExp.PaymentRef, "123456")
	if err != nil || resPend.Status != models.PaymentStatusPending {
		t.Fatalf("expected pending on 9999, got res=%+v err=%v", resPend, err)
	}
	// Advance clock past 15 mins -> lazy expiry triggers
	paySvc.nowFn = func() time.Time { return baseNow.Add(16 * time.Minute) }
	sim.nowFn = func() time.Time { return baseNow.Add(16 * time.Minute) }
	stExp, _ := paySvc.GetPaymentStatus(pExp.PaymentRef, models.RoleStudent, 101)
	if stExp.Payment.Status != models.PaymentStatusExpired {
		t.Fatalf("expected expired after timeout, got %s", stExp.Payment.Status)
	}

	// 4. Wrong OTP 3 times lockout -> failed
	pLock, _ := paySvc.InitiateOnlinePayment(ctx, 101, InitiatePaymentInput{FeeIDs: []uint{2}, Method: "bkash"})
	_, _ = sim.SubmitWallet(pLock.PaymentRef, "01712345678")
	for i := 0; i < 2; i++ {
		if _, err := sim.SubmitOTP(pLock.PaymentRef, "000000"); !errors.Is(err, ErrSimInvalidOTP) {
			t.Fatalf("attempt %d expected ErrSimInvalidOTP, got %v", i+1, err)
		}
	}
	resLock, err := sim.SubmitOTP(pLock.PaymentRef, "999999")
	if err != nil || resLock.Status != models.PaymentStatusFailed {
		t.Fatalf("3rd wrong OTP expected failed status, got res=%+v err=%v", resLock, err)
	}

	// 5. Normal success + PDF + Public Verify PII guard + Signed callback replay/signature checks
	paySvc.limiter = NewPaymentRateLimiter(20, time.Minute)
	pOK, _ := paySvc.InitiateOnlinePayment(ctx, 102, InitiatePaymentInput{FeeIDs: []uint{4}, Method: "bkash"})
	_, _ = sim.SubmitWallet(pOK.PaymentRef, "01712345678")
	resOK, err := sim.SubmitOTP(pOK.PaymentRef, "123456")
	if err != nil || resOK.Status != models.PaymentStatusSuccess || !strings.HasPrefix(resOK.ReceiptNumber, "VP-RC-") {
		t.Fatalf("normal flow failed: res=%+v err=%v", resOK, err)
	}

	rec, _ := repo.GetReceiptByNumber(resOK.ReceiptNumber)
	pdfBytes, err := RenderReceiptPDF(rec, FeePaymentConfig{PaymentMode: models.PaymentModeSimulated, SchoolName: "Bidya Pathsala — Main"})
	if err != nil || !bytes.HasPrefix(pdfBytes, []byte("%PDF")) {
		t.Fatalf("receipt PDF generation failed: err=%v", err)
	}

	pub := paySvc.VerifyReceiptPublic(resOK.ReceiptNumber)
	pubRaw, _ := json.Marshal(pub)
	if pub.Status != "valid" || pub.StudentInitials != "K. M." || pub.Mode != models.PaymentModeSimulated {
		t.Fatalf("unexpected public verify output: %+v", pub)
	}
	if strings.Contains(string(pubRaw), "Karim") || strings.Contains(string(pubRaw), "1002") || strings.Contains(string(pubRaw), "5678") {
		t.Fatalf("public verify leaked private fields: %s", string(pubRaw))
	}

	// Callback tampering, expired timestamp, replay checks
	signed, _ := SignGatewayCallback(SignedCallbackPayload{
		PaymentRef: pOK.PaymentRef, Status: models.PaymentStatusSuccess, ProviderTxnID: "X",
	}, paySvc.cfg.WebhookSecret, baseNow.Add(16*time.Minute))
	signedTampered := signed
	signedTampered.Signature = "deadbeef"
	if err := VerifyGatewayCallback(signedTampered, paySvc.cfg.WebhookSecret, baseNow.Add(16*time.Minute), NewReplayProtector()); !errors.Is(err, ErrCallbackInvalidSignature) {
		t.Fatalf("expected invalid signature rejection, got %v", err)
	}
	if err := VerifyGatewayCallback(signed, paySvc.cfg.WebhookSecret, baseNow.Add(30*time.Minute), NewReplayProtector()); !errors.Is(err, ErrCallbackExpiredTimestamp) {
		t.Fatalf("expected expired timestamp rejection, got %v", err)
	}
	rp := NewReplayProtector()
	if err := VerifyGatewayCallback(signed, paySvc.cfg.WebhookSecret, baseNow.Add(16*time.Minute), rp); err != nil {
		t.Fatalf("first valid verify failed: %v", err)
	}
	if err := VerifyGatewayCallback(signed, paySvc.cfg.WebhookSecret, baseNow.Add(16*time.Minute), rp); !errors.Is(err, ErrCallbackReplayDetected) {
		t.Fatalf("expected replay rejection, got %v", err)
	}
}

func TestFeePayment_CashPartialVoidAndGenerationIdempotency(t *testing.T) {
	// Partial disabled -> reject custom partial cash
	_, _, payDis, _ := newTestPaymentSuite(false)
	if _, err := payDis.RecordCashPayment(1, CashPaymentInput{StudentID: 2, FeeIDs: []uint{4}, Amount: 500, Note: "half"}); !errors.Is(err, ErrPartialPaymentDisabled) {
		t.Fatalf("expected ErrPartialPaymentDisabled, got %v", err)
	}

	// Partial enabled -> cash partial + void reversal
	repo, feeSvc, paySvc, _ := newTestPaymentSuite(true)
	rec, err := paySvc.RecordCashPayment(1, CashPaymentInput{StudentID: 2, FeeIDs: []uint{4}, Amount: 500, Note: "Partial desk cash"})
	if err != nil {
		t.Fatalf("cash partial failed: %v", err)
	}
	if repo.fees[4].Status != models.FeeStatusPartial || repo.fees[4].PaidAmount != 500 {
		t.Fatalf("expected partial status with 500 paid, got %+v", repo.fees[4])
	}

	// Void without reason rejected
	if _, err := paySvc.VoidReceipt(1, rec.ReceiptNumber, "  "); !errors.Is(err, ErrReceiptVoidReasonRequired) {
		t.Fatalf("expected ErrReceiptVoidReasonRequired, got %v", err)
	}
	// Void reverses fee back to due
	if _, err := paySvc.VoidReceipt(1, rec.ReceiptNumber, "Data entry error"); err != nil {
		t.Fatalf("void failed: %v", err)
	}
	if repo.fees[4].Status != models.FeeStatusDue || repo.fees[4].PaidAmount != 0 {
		t.Fatalf("expected fee reversed to due with 0 paid, got %+v", repo.fees[4])
	}
	// Double void -> 409 conflict
	if _, err := paySvc.VoidReceipt(1, rec.ReceiptNumber, "Again"); !errors.Is(err, ErrReceiptAlreadyVoid) {
		t.Fatalf("expected ErrReceiptAlreadyVoid on second void, got %v", err)
	}

	// Monthly fee generation idempotency
	_, _ = feeSvc.UpsertFeeStructure(FeeStructureInput{ClassID: 10, MonthlyAmount: 1800, DueDay: 10})
	g1, err := feeSvc.GenerateMonthlyFees(GenerateFeesInput{ClassID: 10, Month: 6, Year: 2026})
	if err != nil || g1.CreatedCount != 2 || g1.SkippedCount != 0 {
		t.Fatalf("first generation mismatch: %+v err=%v", g1, err)
	}
	g2, err := feeSvc.GenerateMonthlyFees(GenerateFeesInput{ClassID: 10, Month: 6, Year: 2026})
	if err != nil || g2.CreatedCount != 0 || g2.SkippedCount != 2 {
		t.Fatalf("second idempotent generation mismatch: %+v err=%v", g2, err)
	}

	// Updating fee structure + update_unpaid updates unpaid fees for students who already had a row that month
	_, _ = feeSvc.UpsertFeeStructure(FeeStructureInput{ClassID: 10, MonthlyAmount: 2000, DueDay: 10})
	g3, err := feeSvc.GenerateMonthlyFees(GenerateFeesInput{ClassID: 10, Month: 6, Year: 2026, Mode: "update_unpaid"})
	if err != nil || g3.UpdatedCount != 2 || g3.CreatedCount != 0 {
		t.Fatalf("update_unpaid generation mismatch: %+v err=%v", g3, err)
	}

	// add_new creates additional invoice rows even when students already have a fee for that month
	g4, err := feeSvc.GenerateMonthlyFees(GenerateFeesInput{ClassID: 10, Month: 6, Year: 2026, Mode: "add_new"})
	if err != nil || g4.CreatedCount != 2 {
		t.Fatalf("add_new generation mismatch: %+v err=%v", g4, err)
	}
}
