package handlers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/middleware"
	"github.com/user/vidya-pathsala/internal/models"
	"github.com/user/vidya-pathsala/internal/services"
	"github.com/user/vidya-pathsala/internal/utils"
)

const testFeeSecret = "test-fee-jwt-secret"

type mockFeeRepo struct {
	mu            sync.Mutex
	students      map[uint]*models.Student
	classes       []models.Class
	feeStructures map[uint]*models.FeeStructure
	fees          map[uint]*models.Fee
	payments      map[string]*models.Payment
	paymentByID   map[uint]*models.Payment
	receiptsByNum map[string]*models.Receipt
	receiptsByPay map[uint]*models.Receipt
	nextPayID     uint
	nextRecID     uint
	recSeq        uint
}

func newMockFeeRepo() *mockFeeRepo {
	cls := models.Class{ID: 10, Name: "Class 10", Sections: []models.Section{{ID: 1, Name: "Section A", ClassID: 10}}}
	return &mockFeeRepo{
		classes: []models.Class{cls},
		students: map[uint]*models.Student{
			1: {ID: 1, UserID: 30, RollNumber: "1001", ClassID: 10, SectionID: 1, Class: &cls, User: &models.User{ID: 30, Name: "Rahim Student", Role: models.RoleStudent, IsActive: true}},
			2: {ID: 2, UserID: 31, RollNumber: "1002", ClassID: 10, SectionID: 1, Class: &cls, User: &models.User{ID: 31, Name: "Karim Other", Role: models.RoleStudent, IsActive: true}},
		},
		feeStructures: map[uint]*models.FeeStructure{
			10: {ID: 1, ClassID: 10, MonthlyAmount: 1500, DueDay: 10, IsActive: true, Class: &cls},
		},
		fees: map[uint]*models.Fee{
			1: {ID: 1, StudentID: 1, Month: 1, Year: 2026, Amount: 1500, PaidAmount: 0, Status: models.FeeStatusDue},
			2: {ID: 2, StudentID: 2, Month: 1, Year: 2026, Amount: 1500, PaidAmount: 0, Status: models.FeeStatusDue},
		},
		payments:      make(map[string]*models.Payment),
		paymentByID:   make(map[uint]*models.Payment),
		receiptsByNum: make(map[string]*models.Receipt),
		receiptsByPay: make(map[uint]*models.Receipt),
	}
}

func (m *mockFeeRepo) RunInTransaction(fn func(tx services.FeeTxRepository) error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return fn(&mockFeeTxRepo{m: m})
}

type mockFeeTxRepo struct{ m *mockFeeRepo }

func (t *mockFeeTxRepo) LockPaymentByRef(ref string) (*models.Payment, error) {
	p, ok := t.m.payments[ref]
	if !ok {
		return nil, services.ErrPaymentNotFound
	}
	cp := *p
	return &cp, nil
}
func (t *mockFeeTxRepo) LockPaymentByID(id uint) (*models.Payment, error) {
	p, ok := t.m.paymentByID[id]
	if !ok {
		return nil, services.ErrPaymentNotFound
	}
	cp := *p
	return &cp, nil
}
func (t *mockFeeTxRepo) LockFeesByIDs(ids []uint) ([]models.Fee, error) {
	var out []models.Fee
	for _, id := range ids {
		if f, ok := t.m.fees[id]; ok {
			out = append(out, *f)
		}
	}
	return out, nil
}
func (t *mockFeeTxRepo) SaveFee(f *models.Fee) error { cp := *f; t.m.fees[f.ID] = &cp; return nil }
func (t *mockFeeTxRepo) CreateFee(f *models.Fee) error {
	f.ID = uint(len(t.m.fees) + 10)
	cp := *f
	t.m.fees[f.ID] = &cp
	return nil
}
func (t *mockFeeTxRepo) FindExistingFee(sid uint, m, y int) (*models.Fee, error) {
	for _, f := range t.m.fees {
		if f.StudentID == sid && f.Month == m && f.Year == y {
			cp := *f
			return &cp, nil
		}
	}
	return nil, nil
}
func (t *mockFeeTxRepo) SavePayment(p *models.Payment) error {
	if p.ID == 0 {
		t.m.nextPayID++
		p.ID = t.m.nextPayID
	}
	cp := *p
	t.m.payments[p.PaymentRef] = &cp
	t.m.paymentByID[p.ID] = &cp
	return nil
}
func (t *mockFeeTxRepo) GetReceiptByPaymentID(pid uint) (*models.Receipt, error) {
	r, ok := t.m.receiptsByPay[pid]
	if !ok {
		return nil, nil
	}
	cp := *r
	return &cp, nil
}
func (t *mockFeeTxRepo) LockReceiptByNumber(num string) (*models.Receipt, error) {
	r, ok := t.m.receiptsByNum[num]
	if !ok {
		return nil, services.ErrReceiptNotFound
	}
	cp := *r
	return &cp, nil
}
func (t *mockFeeTxRepo) CreateReceipt(r *models.Receipt) error {
	t.m.nextRecID++
	r.ID = t.m.nextRecID
	cp := *r
	t.m.receiptsByNum[r.ReceiptNumber] = &cp
	t.m.receiptsByPay[r.PaymentID] = &cp
	return nil
}
func (t *mockFeeTxRepo) SaveReceipt(r *models.Receipt) error {
	cp := *r
	t.m.receiptsByNum[r.ReceiptNumber] = &cp
	t.m.receiptsByPay[r.PaymentID] = &cp
	return nil
}
func (t *mockFeeTxRepo) NextReceiptNumber(year int) (string, error) {
	t.m.recSeq++
	return models.FormatReceiptNumber(year, t.m.recSeq), nil
}
func (t *mockFeeTxRepo) CreatePaymentEvent(*models.PaymentEvent) error { return nil }

func (m *mockFeeRepo) GetStudentByUserID(uid uint) (*models.Student, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, s := range m.students {
		if s.UserID == uid {
			return s, nil
		}
	}
	return nil, services.ErrStudentNotFound
}
func (m *mockFeeRepo) GetStudentByID(sid uint) (*models.Student, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.students[sid]
	if !ok {
		return nil, services.ErrStudentNotFound
	}
	return s, nil
}
func (m *mockFeeRepo) ListActiveStudentsByClass(cid, secID uint) ([]models.Student, error) {
	var out []models.Student
	for _, s := range m.students {
		if s.ClassID == cid {
			out = append(out, *s)
		}
	}
	return out, nil
}
func (m *mockFeeRepo) ListClassesWithSections() ([]models.Class, error) { return m.classes, nil }
func (m *mockFeeRepo) ListFeeStructures() ([]models.FeeStructure, error) {
	return []models.FeeStructure{*m.feeStructures[10]}, nil
}
func (m *mockFeeRepo) GetFeeStructureByClass(cid uint) (*models.FeeStructure, error) {
	fs, ok := m.feeStructures[cid]
	if !ok {
		return nil, services.ErrFeeStructureNotFound
	}
	return fs, nil
}
func (m *mockFeeRepo) UpsertFeeStructure(fs *models.FeeStructure) (*models.FeeStructure, error) {
	m.feeStructures[fs.ClassID] = fs
	return fs, nil
}
func (m *mockFeeRepo) ListStudentFees(sid uint) ([]models.Fee, error) {
	var out []models.Fee
	for _, f := range m.fees {
		if f.StudentID == sid {
			out = append(out, *f)
		}
	}
	return out, nil
}
func (m *mockFeeRepo) GetFeesByIDs(ids []uint) ([]models.Fee, error) {
	var out []models.Fee
	for _, id := range ids {
		if f, ok := m.fees[id]; ok {
			out = append(out, *f)
		}
	}
	return out, nil
}
func (m *mockFeeRepo) ListFeesFiltered(services.FeeFilter) ([]models.Fee, int64, error) {
	return nil, 0, nil
}
func (m *mockFeeRepo) QueryFeeSummary(y int) (services.FeeAdminSummary, error) {
	return services.FeeAdminSummary{Year: y}, nil
}
func (m *mockFeeRepo) CreatePayment(p *models.Payment) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.nextPayID++
	p.ID = m.nextPayID
	cp := *p
	m.payments[p.PaymentRef] = &cp
	m.paymentByID[p.ID] = &cp
	return nil
}
func (m *mockFeeRepo) GetPaymentByRef(ref string) (*models.Payment, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.payments[ref]
	if !ok {
		return nil, services.ErrPaymentNotFound
	}
	cp := *p
	return &cp, nil
}
func (m *mockFeeRepo) ListPaymentsByStudent(sid uint, l int) ([]models.Payment, error) {
	return nil, nil
}
func (m *mockFeeRepo) ListPaymentsAdmin(s, mt, q string, p, l int) ([]models.Payment, int64, error) {
	return nil, 0, nil
}
func (m *mockFeeRepo) ListReceiptsByStudent(sid uint) ([]models.Receipt, error) { return nil, nil }
func (m *mockFeeRepo) GetReceiptByNumber(num string) (*models.Receipt, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.receiptsByNum[num]
	if !ok {
		return nil, services.ErrReceiptNotFound
	}
	cp := *r
	return &cp, nil
}
func (m *mockFeeRepo) GetReceiptByPaymentID(pid uint) (*models.Receipt, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.receiptsByPay[pid]
	if !ok {
		return nil, nil
	}
	cp := *r
	return &cp, nil
}
func (m *mockFeeRepo) CancelOpenPaymentsForFeeSet(uint, string, time.Time) error { return nil }
func (m *mockFeeRepo) ExpireOverduePayments(time.Time) (int64, error)            { return 0, nil }
func (m *mockFeeRepo) CreatePaymentEvent(*models.PaymentEvent) error             { return nil }
func (m *mockFeeRepo) ListPaymentEvents(uint) ([]models.PaymentEvent, error)     { return nil, nil }

func TestFeePaymentHandlers_RoutesAndRoleMatrix(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()

	repo := newMockFeeRepo()
	cfg := services.FeePaymentConfig{
		PaymentMode:          models.PaymentModeSimulated,
		SimOTP:               "123456",
		SessionDuration:      15 * time.Minute,
		WebhookSecret:        "handler-test-secret",
		PublicBaseURL:        "http://localhost:8080",
		MaxInitiationsPerMin: 5,
	}
	feeSvc := services.NewFeeService(repo, cfg)
	sim := services.NewSimulatedGateway(cfg, repo)
	paySvc := services.NewPaymentService(repo, sim, cfg)
	sim.AttachPaymentService(paySvc)

	fh := NewFeeHandler(feeSvc, cfg)
	ph := NewPaymentHandler(paySvc, sim, cfg)

	// Verify exact route tree from routes/fees.go compiles cleanly without Gin radix conflicts
	r.GET("/api/receipts/verify/:number", ph.VerifyReceiptJSON)
	r.POST("/api/pay-sim/:ref/wallet", ph.SimSubmitWallet)
	r.POST("/api/pay-sim/:ref/otp", ph.SimSubmitOTP)
	r.POST("/api/pay-sim/:ref/cancel", ph.SimCancel)

	api := r.Group("/api", middleware.AuthRequired(testFeeSecret))
	stGroup := api.Group("", middleware.RequireRole(models.RoleStudent))
	stGroup.GET("/fees/mine", fh.GetMine)
	stGroup.POST("/payments", ph.Initiate)
	stGroup.GET("/payments/mine", ph.ListMine)
	stGroup.GET("/receipts/mine", ph.ListMyReceipts)

	admGroup := api.Group("", middleware.RequireRole(models.RoleAdmin))
	admGroup.GET("/fees/summary", fh.GetSummary)
	admGroup.POST("/payments/cash", ph.RecordCash)
	admGroup.GET("/payments", ph.ListAdmin)

	both := api.Group("", middleware.RequireRole(models.RoleAdmin, models.RoleStudent))
	both.GET("/payments/:ref", ph.GetByRef)
	both.GET("/receipts/:number/pdf", ph.GetReceiptPDF)
	admGroup.POST("/receipts/:number/void", ph.VoidReceipt)

	adminTok, _ := utils.GenerateToken(1, models.RoleAdmin, testFeeSecret, 1)
	teacherTok, _ := utils.GenerateToken(20, models.RoleTeacher, testFeeSecret, 1)
	studentTok, _ := utils.GenerateToken(30, models.RoleStudent, testFeeSecret, 1)
	otherStudentTok, _ := utils.GenerateToken(31, models.RoleStudent, testFeeSecret, 1)
	gateTok, _ := utils.GenerateToken(40, models.RoleGateStaff, testFeeSecret, 1)

	doReq := func(method, path, body, tok string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		if tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}

	// Teacher and gate_staff always 403 on fee endpoints
	if rec := doReq("GET", "/api/fees/mine", "", teacherTok); rec.Code != http.StatusForbidden {
		t.Fatalf("teacher /fees/mine expected 403, got %d", rec.Code)
	}
	if rec := doReq("GET", "/api/fees/summary", "", gateTok); rec.Code != http.StatusForbidden {
		t.Fatalf("gate_staff /fees/summary expected 403, got %d", rec.Code)
	}

	// Student sees own fees -> 200
	if rec := doReq("GET", "/api/fees/mine", "", studentTok); rec.Code != http.StatusOK {
		t.Fatalf("student /fees/mine expected 200, got %d body=%s", rec.Code, rec.Body.String())
	}

	// Student tries to pay foreign fee -> 403
	if rec := doReq("POST", "/api/payments", `{"fee_ids":[2],"method":"bkash"}`, studentTok); rec.Code != http.StatusForbidden {
		t.Fatalf("foreign fee expected 403, got %d", rec.Code)
	}

	// Student initiates own payment -> 201 + PAY- ref
	initRec := doReq("POST", "/api/payments", `{"fee_ids":[1],"method":"bkash"}`, studentTok)
	if initRec.Code != http.StatusCreated {
		t.Fatalf("initiate expected 201, got %d body=%s", initRec.Code, initRec.Body.String())
	}
	var initBody services.InitiatePaymentResult
	_ = json.Unmarshal(initRec.Body.Bytes(), &initBody)

	// Other student cannot read payment status -> 403
	if rec := doReq("GET", "/api/payments/"+initBody.PaymentRef, "", otherStudentTok); rec.Code != http.StatusForbidden {
		t.Fatalf("foreign payment read expected 403, got %d", rec.Code)
	}

	// Simulator flow without JWT: wallet -> otp -> success
	if rec := doReq("POST", fmt.Sprintf("/api/pay-sim/%s/wallet", initBody.PaymentRef), `{"phone":"+8801712345678"}`, ""); rec.Code != http.StatusOK {
		t.Fatalf("sim wallet expected 200, got %d body=%s", rec.Code, rec.Body.String())
	}
	otpRec := doReq("POST", fmt.Sprintf("/api/pay-sim/%s/otp", initBody.PaymentRef), `{"otp":"123456"}`, "")
	if otpRec.Code != http.StatusOK {
		t.Fatalf("sim otp expected 200, got %d body=%s", otpRec.Code, otpRec.Body.String())
	}
	var otpBody services.SimStepResult
	_ = json.Unmarshal(otpRec.Body.Bytes(), &otpBody)

	// Public receipt verify -> 200 valid, zero auth, zero PII
	pubRec := doReq("GET", "/api/receipts/verify/"+otpBody.ReceiptNumber, "", "")
	if pubRec.Code != http.StatusOK {
		t.Fatalf("public verify expected 200, got %d", pubRec.Code)
	}
	if strings.Contains(pubRec.Body.String(), "Rahim") {
		t.Fatalf("public verify leaked full name: %s", pubRec.Body.String())
	}

	// Missing receipt verify -> 404 JSON
	if rec := doReq("GET", "/api/receipts/verify/VP-RC-2026-999999", "", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown receipt verify expected 404, got %d", rec.Code)
	}

	// Owner downloads PDF -> 200 application/pdf; foreign student gets 403
	if rec := doReq("GET", "/api/receipts/"+otpBody.ReceiptNumber+"/pdf", "", otherStudentTok); rec.Code != http.StatusForbidden {
		t.Fatalf("foreign PDF expected 403, got %d", rec.Code)
	}
	pdfRec := doReq("GET", "/api/receipts/"+otpBody.ReceiptNumber+"/pdf", "", studentTok)
	if pdfRec.Code != http.StatusOK || !bytes.HasPrefix(pdfRec.Body.Bytes(), []byte("%PDF")) {
		t.Fatalf("owner receipt PDF failed: status=%d", pdfRec.Code)
	}

	// Admin void requires reason (400), succeeds (200), double void returns 409
	if rec := doReq("POST", "/api/receipts/"+otpBody.ReceiptNumber+"/void", `{"reason":""}`, adminTok); rec.Code != http.StatusBadRequest {
		t.Fatalf("void without reason expected 400, got %d", rec.Code)
	}
	if rec := doReq("POST", "/api/receipts/"+otpBody.ReceiptNumber+"/void", `{"reason":"refund"}`, adminTok); rec.Code != http.StatusOK {
		t.Fatalf("void expected 200, got %d body=%s", rec.Code, rec.Body.String())
	}
	if rec := doReq("POST", "/api/receipts/"+otpBody.ReceiptNumber+"/void", `{"reason":"again"}`, adminTok); rec.Code != http.StatusConflict {
		t.Fatalf("double void expected 409, got %d", rec.Code)
	}

	// Rate limit 429 check on handler
	for i := 0; i < 4; i++ {
		_ = doReq("POST", "/api/payments", `{"fee_ids":[1],"method":"card"}`, studentTok)
	}
	if rec := doReq("POST", "/api/payments", `{"fee_ids":[1],"method":"card"}`, studentTok); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 rate limit on 6th initiation, got %d body=%s", rec.Code, rec.Body.String())
	}
}
