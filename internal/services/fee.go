package services

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"log"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/robfig/cron/v3"
	"github.com/user/vidya-pathsala/internal/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrFeeNotFound           = errors.New("fee record not found")
	ErrFeeStructureNotFound  = errors.New("fee structure not found for class")
	ErrFeeInvalidDueDay      = errors.New("due_day must be between 1 and 28")
	ErrFeeInvalidAmount      = errors.New("monthly_amount must be greater than zero")
	ErrFeeInvalidPeriod      = errors.New("invalid month or year")
	ErrFeeForbidden          = errors.New("forbidden: access denied")
	ErrFeeClassRequired      = errors.New("class_id is required")
	ErrInvalidBDPhone        = errors.New("invalid Bangladesh phone number: use 01XXXXXXXXX or +8801XXXXXXXXX")
)

var (
	feeCleanupOnce sync.Once
	feeCleanupCron *cron.Cron
)

// FeeFilter filters admin fee listings cleanly.
type FeeFilter struct {
	ClassID   uint
	SectionID uint
	StudentID uint
	Month     int
	Year      int
	Status    string
	Query     string
	Page      int
	Limit     int
}

// FeeStructureInput updates or creates a class's monthly fee template.
type FeeStructureInput struct {
	ClassID       uint    `json:"class_id"`
	MonthlyAmount float64 `json:"monthly_amount"`
	DueDay        int     `json:"due_day"`
	IsActive      *bool   `json:"is_active"`
}

// GenerateFeesInput parameters for monthly fee generation.
type GenerateFeesInput struct {
	ClassID   uint   `json:"class_id"`
	SectionID uint   `json:"section_id"`
	Month     int    `json:"month"`
	Year      int    `json:"year"`
	Mode      string `json:"mode"` // idempotent | update_unpaid | add_new
}

// GenerateFeesResult reports how many fees were created, updated, vs skipped.
type GenerateFeesResult struct {
	ClassID       uint    `json:"class_id"`
	SectionID     uint    `json:"section_id,omitempty"`
	Month         int     `json:"month"`
	Year          int     `json:"year"`
	MonthlyAmount float64 `json:"monthly_amount"`
	DueDate       string  `json:"due_date"`
	TotalStudents int     `json:"total_students"`
	CreatedCount  int     `json:"created_count"`
	UpdatedCount  int     `json:"updated_count"`
	SkippedCount  int     `json:"skipped_count"`
}

// FeeMonthSummary holds monthly SQL billing & collection totals.
type FeeMonthSummary struct {
	Month          int     `json:"month"`
	Label          string  `json:"label"`
	Billed         float64 `json:"billed"`
	Collected      float64 `json:"collected"`
	Due            float64 `json:"due"`
	CollectionRate float64 `json:"collection_rate"`
}

// FeeAdminSummary summarizes tuition billing for admin dashboard & summary view.
type FeeAdminSummary struct {
	Year            int               `json:"year"`
	TotalInvoices   int               `json:"total_invoices"`
	PaidInvoices    int               `json:"paid_invoices"`
	PartialInvoices int               `json:"partial_invoices"`
	DueInvoices     int               `json:"due_invoices"`
	TotalBilled     float64           `json:"total_billed"`
	TotalCollected  float64           `json:"total_collected"`
	TotalDue        float64           `json:"total_due"`
	CollectionRate  float64           `json:"collection_rate"`
	Monthly         []FeeMonthSummary `json:"monthly"`
}

// StudentFeeView enriches a Fee row with computed outstanding and optional late fine.
type StudentFeeView struct {
	ID          uint       `json:"id"`
	StudentID   uint       `json:"student_id"`
	StudentName string     `json:"student_name,omitempty"`
	RollNumber  string     `json:"roll_number,omitempty"`
	ClassName   string     `json:"class_name,omitempty"`
	SectionName string     `json:"section_name,omitempty"`
	Month       int        `json:"month"`
	MonthLabel  string     `json:"month_label"`
	Year        int        `json:"year"`
	Amount      float64    `json:"amount"`
	PaidAmount  float64    `json:"paid_amount"`
	Outstanding float64    `json:"outstanding"`
	LateFine    float64    `json:"late_fine"`
	IsOverdue   bool       `json:"is_overdue"`
	DueDate     *time.Time `json:"due_date,omitempty"`
	Status      string     `json:"status"`
	PaidAt      *time.Time `json:"paid_at,omitempty"`
}

// FeeListResponse represents paginated admin fee table results.
type FeeListResponse struct {
	Items []StudentFeeView `json:"items"`
	Total int64            `json:"total"`
	Page  int              `json:"page"`
	Limit int              `json:"limit"`
}

// FeeTxRepository exposes ACID transactional primitives with row locking.
type FeeTxRepository interface {
	LockPaymentByRef(ref string) (*models.Payment, error)
	LockPaymentByID(id uint) (*models.Payment, error)
	LockFeesByIDs(feeIDs []uint) ([]models.Fee, error)
	SaveFee(fee *models.Fee) error
	CreateFee(fee *models.Fee) error
	FindExistingFee(studentID uint, month, year int) (*models.Fee, error)
	SavePayment(p *models.Payment) error
	GetReceiptByPaymentID(paymentID uint) (*models.Receipt, error)
	LockReceiptByNumber(number string) (*models.Receipt, error)
	CreateReceipt(r *models.Receipt) error
	SaveReceipt(r *models.Receipt) error
	NextReceiptNumber(year int) (string, error)
	CreatePaymentEvent(ev *models.PaymentEvent) error
}

// FeePaymentRepository abstracts database persistence for fees, structures, payments, and receipts.
type FeePaymentRepository interface {
	RunInTransaction(fn func(tx FeeTxRepository) error) error
	GetStudentByUserID(userID uint) (*models.Student, error)
	GetStudentByID(studentID uint) (*models.Student, error)
	ListActiveStudentsByClass(classID, sectionID uint) ([]models.Student, error)
	ListClassesWithSections() ([]models.Class, error)
	ListFeeStructures() ([]models.FeeStructure, error)
	GetFeeStructureByClass(classID uint) (*models.FeeStructure, error)
	UpsertFeeStructure(fs *models.FeeStructure) (*models.FeeStructure, error)
	ListStudentFees(studentID uint) ([]models.Fee, error)
	GetFeesByIDs(ids []uint) ([]models.Fee, error)
	ListFeesFiltered(filter FeeFilter) ([]models.Fee, int64, error)
	QueryFeeSummary(year int) (FeeAdminSummary, error)
	CreatePayment(p *models.Payment) error
	GetPaymentByRef(ref string) (*models.Payment, error)
	ListPaymentsByStudent(studentID uint, limit int) ([]models.Payment, error)
	ListPaymentsAdmin(status, method, query string, page, limit int) ([]models.Payment, int64, error)
	ListReceiptsByStudent(studentID uint) ([]models.Receipt, error)
	GetReceiptByNumber(number string) (*models.Receipt, error)
	GetReceiptByPaymentID(paymentID uint) (*models.Receipt, error)
	CancelOpenPaymentsForFeeSet(studentID uint, feeSetHash string, now time.Time) error
	ExpireOverduePayments(now time.Time) (int64, error)
	CreatePaymentEvent(ev *models.PaymentEvent) error
	ListPaymentEvents(paymentID uint) ([]models.PaymentEvent, error)
}

// GORMFeePaymentRepository implements FeePaymentRepository using PostgreSQL via GORM.
type GORMFeePaymentRepository struct {
	db *gorm.DB
}

func NewGORMFeePaymentRepository(db *gorm.DB) *GORMFeePaymentRepository {
	return &GORMFeePaymentRepository{db: db}
}

type gormFeeTxRepo struct {
	db *gorm.DB
}

func (r *GORMFeePaymentRepository) RunInTransaction(fn func(tx FeeTxRepository) error) error {
	return r.db.Transaction(func(txDB *gorm.DB) error {
		return fn(&gormFeeTxRepo{db: txDB})
	})
}

func (t *gormFeeTxRepo) LockPaymentByRef(ref string) (*models.Payment, error) {
	var p models.Payment
	err := t.db.Clauses(clause.Locking{Strength: "UPDATE"}).
		Preload("Items").
		Preload("Student.User").
		Preload("Student.Class").
		Preload("Student.Section").
		Where("payment_ref = ?", ref).
		First(&p).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrPaymentNotFound
	}
	return &p, err
}

func (t *gormFeeTxRepo) LockPaymentByID(id uint) (*models.Payment, error) {
	var p models.Payment
	err := t.db.Clauses(clause.Locking{Strength: "UPDATE"}).
		Preload("Items").
		Preload("Student.User").
		Preload("Student.Class").
		Preload("Student.Section").
		First(&p, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrPaymentNotFound
	}
	return &p, err
}

func (t *gormFeeTxRepo) LockFeesByIDs(feeIDs []uint) ([]models.Fee, error) {
	if len(feeIDs) == 0 {
		return nil, nil
	}
	sorted := append([]uint(nil), feeIDs...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })

	var fees []models.Fee
	err := t.db.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id IN ? AND deleted_at IS NULL", sorted).
		Order("id ASC").
		Find(&fees).Error
	return fees, err
}

func (t *gormFeeTxRepo) SaveFee(fee *models.Fee) error {
	return t.db.Save(fee).Error
}

func (t *gormFeeTxRepo) CreateFee(fee *models.Fee) error {
	return t.db.Create(fee).Error
}

func (t *gormFeeTxRepo) FindExistingFee(studentID uint, month, year int) (*models.Fee, error) {
	var fee models.Fee
	err := t.db.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("student_id = ? AND month = ? AND year = ? AND deleted_at IS NULL", studentID, month, year).
		First(&fee).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &fee, err
}

func (t *gormFeeTxRepo) SavePayment(p *models.Payment) error {
	return t.db.Save(p).Error
}

func (t *gormFeeTxRepo) GetReceiptByPaymentID(paymentID uint) (*models.Receipt, error) {
	var rec models.Receipt
	err := t.db.Preload("Payment.Items").
		Preload("Student.User").
		Preload("Student.Class").
		Preload("Student.Section").
		Where("payment_id = ?", paymentID).
		First(&rec).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &rec, err
}

func (t *gormFeeTxRepo) LockReceiptByNumber(number string) (*models.Receipt, error) {
	var rec models.Receipt
	err := t.db.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("receipt_number = ?", number).
		First(&rec).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrReceiptNotFound
	}
	return &rec, err
}

func (t *gormFeeTxRepo) CreateReceipt(r *models.Receipt) error {
	return t.db.Create(r).Error
}

func (t *gormFeeTxRepo) SaveReceipt(r *models.Receipt) error {
	return t.db.Save(r).Error
}

func (t *gormFeeTxRepo) NextReceiptNumber(year int) (string, error) {
	// Advisory xact lock guarantees conflict-free monotonic receipt sequence per year inside TX
	if err := t.db.Exec("SELECT pg_advisory_xact_lock(?)", int64(7100000+year)).Error; err != nil {
		return "", err
	}
	prefix := fmt.Sprintf("VP-RC-%d-%%", year)
	var maxSeq int64
	err := t.db.Raw(
		`SELECT COALESCE(MAX(CAST(SPLIT_PART(receipt_number, '-', 4) AS INTEGER)), 0) FROM receipts WHERE receipt_number LIKE ?`,
		prefix,
	).Scan(&maxSeq).Error
	if err != nil {
		return "", err
	}
	return models.FormatReceiptNumber(year, uint(maxSeq+1)), nil
}

func (t *gormFeeTxRepo) CreatePaymentEvent(ev *models.PaymentEvent) error {
	return t.db.Create(ev).Error
}

func (r *GORMFeePaymentRepository) GetStudentByUserID(userID uint) (*models.Student, error) {
	var st models.Student
	err := r.db.Preload("User").Preload("Class").Preload("Section").
		Where("user_id = ? AND deleted_at IS NULL", userID).
		First(&st).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrStudentNotFound
	}
	return &st, err
}

func (r *GORMFeePaymentRepository) GetStudentByID(studentID uint) (*models.Student, error) {
	var st models.Student
	err := r.db.Preload("User").Preload("Class").Preload("Section").
		Where("id = ? AND deleted_at IS NULL", studentID).
		First(&st).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrStudentNotFound
	}
	return &st, err
}

func (r *GORMFeePaymentRepository) ListActiveStudentsByClass(classID, sectionID uint) ([]models.Student, error) {
	q := r.db.Preload("User").
		Joins("JOIN users ON users.id = students.user_id AND users.deleted_at IS NULL AND users.is_active = TRUE").
		Where("students.deleted_at IS NULL AND students.class_id = ?", classID)
	if sectionID > 0 {
		q = q.Where("students.section_id = ?", sectionID)
	}
	var out []models.Student
	err := q.Order("students.roll_number ASC, students.id ASC").Find(&out).Error
	return out, err
}

func (r *GORMFeePaymentRepository) ListClassesWithSections() ([]models.Class, error) {
	var classes []models.Class
	err := r.db.Preload("Sections", func(db *gorm.DB) *gorm.DB {
		return db.Order("sections.name ASC")
	}).Where("classes.deleted_at IS NULL").Order("classes.name ASC").Find(&classes).Error
	return classes, err
}

func (r *GORMFeePaymentRepository) ListFeeStructures() ([]models.FeeStructure, error) {
	var list []models.FeeStructure
	err := r.db.Preload("Class").
		Joins("JOIN classes ON classes.id = fee_structures.class_id AND classes.deleted_at IS NULL").
		Order("classes.name ASC").Find(&list).Error
	return list, err
}

func (r *GORMFeePaymentRepository) GetFeeStructureByClass(classID uint) (*models.FeeStructure, error) {
	var fs models.FeeStructure
	err := r.db.Preload("Class").Where("class_id = ?", classID).First(&fs).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrFeeStructureNotFound
	}
	return &fs, err
}

func (r *GORMFeePaymentRepository) UpsertFeeStructure(fs *models.FeeStructure) (*models.FeeStructure, error) {
	err := r.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "class_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"monthly_amount", "due_day", "is_active", "updated_at"}),
	}).Create(fs).Error
	if err != nil {
		return nil, err
	}
	return r.GetFeeStructureByClass(fs.ClassID)
}

func (r *GORMFeePaymentRepository) ListStudentFees(studentID uint) ([]models.Fee, error) {
	var fees []models.Fee
	err := r.db.Where("student_id = ? AND deleted_at IS NULL", studentID).
		Order("year DESC, month DESC, id DESC").
		Find(&fees).Error
	return fees, err
}

func (r *GORMFeePaymentRepository) GetFeesByIDs(ids []uint) ([]models.Fee, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var fees []models.Fee
	err := r.db.Where("id IN ? AND deleted_at IS NULL", ids).Order("id ASC").Find(&fees).Error
	return fees, err
}

func (r *GORMFeePaymentRepository) ListFeesFiltered(filter FeeFilter) ([]models.Fee, int64, error) {
	if filter.Page <= 0 {
		filter.Page = 1
	}
	if filter.Limit <= 0 || filter.Limit > 100 {
		filter.Limit = 25
	}

	q := r.db.Model(&models.Fee{}).
		Joins("JOIN students ON students.id = fees.student_id AND students.deleted_at IS NULL").
		Joins("JOIN users ON users.id = students.user_id AND users.deleted_at IS NULL").
		Where("fees.deleted_at IS NULL")

	if filter.ClassID > 0 {
		q = q.Where("students.class_id = ?", filter.ClassID)
	}
	if filter.SectionID > 0 {
		q = q.Where("students.section_id = ?", filter.SectionID)
	}
	if filter.StudentID > 0 {
		q = q.Where("fees.student_id = ?", filter.StudentID)
	}
	if filter.Month > 0 {
		q = q.Where("fees.month = ?", filter.Month)
	}
	if filter.Year > 0 {
		q = q.Where("fees.year = ?", filter.Year)
	}
	if s := strings.ToLower(strings.TrimSpace(filter.Status)); s != "" {
		q = q.Where("fees.status = ?", s)
	}
	if term := strings.TrimSpace(filter.Query); term != "" {
		like := "%" + term + "%"
		q = q.Where("(users.name ILIKE ? OR students.roll_number ILIKE ?)", like, like)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var fees []models.Fee
	err := q.Preload("Student.User").Preload("Student.Class").Preload("Student.Section").
		Order("fees.year DESC, fees.month DESC, fees.id DESC").
		Offset((filter.Page - 1) * filter.Limit).
		Limit(filter.Limit).
		Find(&fees).Error
	return fees, total, err
}

func (r *GORMFeePaymentRepository) QueryFeeSummary(year int) (FeeAdminSummary, error) {
	summary := FeeAdminSummary{Year: year}
	whereClause := "deleted_at IS NULL"
	var args []interface{}
	if year > 0 {
		whereClause += " AND year = ?"
		args = append(args, year)
	}

	type totalsRow struct {
		TotalInvoices   int
		PaidInvoices    int
		PartialInvoices int
		DueInvoices     int
		TotalBilled     float64
		TotalCollected  float64
	}
	var t totalsRow
	totSQL := `
		SELECT
			COUNT(id) AS total_invoices,
			COALESCE(SUM(CASE WHEN status = 'paid' THEN 1 ELSE 0 END), 0) AS paid_invoices,
			COALESCE(SUM(CASE WHEN status = 'partial' THEN 1 ELSE 0 END), 0) AS partial_invoices,
			COALESCE(SUM(CASE WHEN status = 'due' THEN 1 ELSE 0 END), 0) AS due_invoices,
			COALESCE(SUM(amount), 0) AS total_billed,
			COALESCE(SUM(paid_amount), 0) AS total_collected
		FROM fees WHERE ` + whereClause
	if err := r.db.Raw(totSQL, args...).Scan(&t).Error; err != nil {
		return summary, err
	}

	summary.TotalInvoices = t.TotalInvoices
	summary.PaidInvoices = t.PaidInvoices
	summary.PartialInvoices = t.PartialInvoices
	summary.DueInvoices = t.DueInvoices
	summary.TotalBilled = RoundTo2(t.TotalBilled)
	summary.TotalCollected = RoundTo2(t.TotalCollected)
	summary.TotalDue = RoundTo2(math.Max(0, t.TotalBilled-t.TotalCollected))
	if t.TotalBilled > 0 {
		summary.CollectionRate = RoundTo2(t.TotalCollected * 100.0 / t.TotalBilled)
	}

	type monthRow struct {
		Month     int
		Billed    float64
		Collected float64
	}
	var mRows []monthRow
	monthSQL := `
		SELECT month, COALESCE(SUM(amount), 0) AS billed, COALESCE(SUM(paid_amount), 0) AS collected
		FROM fees WHERE ` + whereClause + `
		GROUP BY month ORDER BY month ASC`
	if err := r.db.Raw(monthSQL, args...).Scan(&mRows).Error; err != nil {
		return summary, err
	}
	for _, mr := range mRows {
		due := RoundTo2(math.Max(0, mr.Billed-mr.Collected))
		rate := 0.0
		if mr.Billed > 0 {
			rate = RoundTo2(mr.Collected * 100.0 / mr.Billed)
		}
		summary.Monthly = append(summary.Monthly, FeeMonthSummary{
			Month:          mr.Month,
			Label:          monthShortLabel(mr.Month),
			Billed:         RoundTo2(mr.Billed),
			Collected:      RoundTo2(mr.Collected),
			Due:            due,
			CollectionRate: rate,
		})
	}
	return summary, nil
}

func (r *GORMFeePaymentRepository) CreatePayment(p *models.Payment) error {
	return r.db.Create(p).Error
}

func (r *GORMFeePaymentRepository) GetPaymentByRef(ref string) (*models.Payment, error) {
	var p models.Payment
	err := r.db.Preload("Items.Fee").
		Preload("Student.User").
		Preload("Student.Class").
		Preload("Student.Section").
		Where("payment_ref = ?", ref).
		First(&p).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrPaymentNotFound
	}
	return &p, err
}

func (r *GORMFeePaymentRepository) ListPaymentsByStudent(studentID uint, limit int) ([]models.Payment, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	var list []models.Payment
	err := r.db.Preload("Items").
		Where("student_id = ?", studentID).
		Order("created_at DESC, id DESC").
		Limit(limit).
		Find(&list).Error
	return list, err
}

func (r *GORMFeePaymentRepository) ListPaymentsAdmin(status, method, query string, page, limit int) ([]models.Payment, int64, error) {
	if page <= 0 {
		page = 1
	}
	if limit <= 0 || limit > 100 {
		limit = 25
	}
	q := r.db.Model(&models.Payment{}).
		Joins("JOIN students ON students.id = payments.student_id AND students.deleted_at IS NULL").
		Joins("JOIN users ON users.id = students.user_id AND users.deleted_at IS NULL")
	if status != "" {
		q = q.Where("payments.status = ?", strings.ToLower(strings.TrimSpace(status)))
	}
	if method != "" {
		q = q.Where("payments.method = ?", strings.ToLower(strings.TrimSpace(method)))
	}
	if term := strings.TrimSpace(query); term != "" {
		like := "%" + term + "%"
		q = q.Where("(payments.payment_ref ILIKE ? OR payments.provider_txn_id ILIKE ? OR users.name ILIKE ? OR students.roll_number ILIKE ?)",
			like, like, like, like)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []models.Payment
	err := q.Preload("Items").
		Preload("Student.User").
		Preload("Student.Class").
		Order("payments.created_at DESC, payments.id DESC").
		Offset((page - 1) * limit).
		Limit(limit).
		Find(&list).Error
	return list, total, err
}

func (r *GORMFeePaymentRepository) ListReceiptsByStudent(studentID uint) ([]models.Receipt, error) {
	var list []models.Receipt
	err := r.db.Preload("Payment").
		Where("student_id = ?", studentID).
		Order("issued_at DESC, id DESC").
		Find(&list).Error
	return list, err
}

func (r *GORMFeePaymentRepository) GetReceiptByNumber(number string) (*models.Receipt, error) {
	var rec models.Receipt
	err := r.db.Preload("Payment.Items").
		Preload("Student.User").
		Preload("Student.Class").
		Preload("Student.Section").
		Where("receipt_number = ?", number).
		First(&rec).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrReceiptNotFound
	}
	return &rec, err
}

func (r *GORMFeePaymentRepository) GetReceiptByPaymentID(paymentID uint) (*models.Receipt, error) {
	var rec models.Receipt
	err := r.db.Preload("Payment.Items").
		Preload("Student.User").
		Preload("Student.Class").
		Preload("Student.Section").
		Where("payment_id = ?", paymentID).
		First(&rec).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &rec, err
}

func (r *GORMFeePaymentRepository) CancelOpenPaymentsForFeeSet(studentID uint, feeSetHash string, now time.Time) error {
	var open []models.Payment
	err := r.db.Where("student_id = ? AND fee_set_hash = ? AND status IN ?",
		studentID, feeSetHash, []string{models.PaymentStatusInitiated, models.PaymentStatusPending}).
		Find(&open).Error
	if err != nil {
		return err
	}
	for i := range open {
		res := r.db.Model(&models.Payment{}).
			Where("id = ? AND status IN ?", open[i].ID, []string{models.PaymentStatusInitiated, models.PaymentStatusPending}).
			Updates(map[string]interface{}{
				"status":         models.PaymentStatusCancelled,
				"failure_reason": "superseded by new payment initiation",
				"updated_at":     now,
			})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected > 0 {
			_ = r.CreatePaymentEvent(&models.PaymentEvent{
				PaymentID: open[i].ID,
				Event:     "cancelled",
				Detail:    "Superseded by newer initiation",
				At:        now,
			})
		}
	}
	return nil
}

func (r *GORMFeePaymentRepository) ExpireOverduePayments(now time.Time) (int64, error) {
	res := r.db.Model(&models.Payment{}).
		Where("status IN ? AND expires_at IS NOT NULL AND expires_at <= ?",
			[]string{models.PaymentStatusInitiated, models.PaymentStatusPending}, now).
		Updates(map[string]interface{}{
			"status":         models.PaymentStatusExpired,
			"failure_reason": "payment session expired",
			"updated_at":     now,
		})
	return res.RowsAffected, res.Error
}

func (r *GORMFeePaymentRepository) CreatePaymentEvent(ev *models.PaymentEvent) error {
	return r.db.Create(ev).Error
}

func (r *GORMFeePaymentRepository) ListPaymentEvents(paymentID uint) ([]models.PaymentEvent, error) {
	var events []models.PaymentEvent
	err := r.db.Where("payment_id = ?", paymentID).Order("at ASC, id ASC").Find(&events).Error
	return events, err
}

// FeeService handles fee structure management, billing generation, student ledger queries, and CSV export.
type FeeService struct {
	repo  FeePaymentRepository
	cfg   FeePaymentConfig
	nowFn func() time.Time
}

func NewFeeService(repo FeePaymentRepository, cfg FeePaymentConfig) *FeeService {
	return &FeeService{
		repo:  repo,
		cfg:   cfg,
		nowFn: time.Now,
	}
}

// ComputeFeeStanding determines outstanding balance, late fine (optional), and formatted view.
func (s *FeeService) ComputeFeeStanding(f models.Fee, now time.Time) StudentFeeView {
	outstanding := RoundTo2(math.Max(0, f.Amount-f.PaidAmount))
	if f.Status == models.FeeStatusPaid {
		outstanding = 0
	}

	isOverdue := false
	lateFine := 0.0
	if outstanding > 0.009 && f.DueDate != nil {
		dueDay := time.Date(f.DueDate.Year(), f.DueDate.Month(), f.DueDate.Day(), 23, 59, 59, 0, time.UTC)
		today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
		if today.After(*f.DueDate) {
			isOverdue = true
			if s.cfg.LateFinePerDay > 0 {
				daysLate := int(today.Sub(dueDay.Truncate(24*time.Hour)).Hours() / 24)
				if daysLate > 0 {
					lateFine = RoundTo2(float64(daysLate) * s.cfg.LateFinePerDay)
				}
			}
		}
	}

	v := StudentFeeView{
		ID:          f.ID,
		StudentID:   f.StudentID,
		Month:       f.Month,
		MonthLabel:  fmt.Sprintf("%s %d", monthShortLabel(f.Month), f.Year),
		Year:        f.Year,
		Amount:      RoundTo2(f.Amount),
		PaidAmount:  RoundTo2(f.PaidAmount),
		Outstanding: outstanding,
		LateFine:    lateFine,
		IsOverdue:   isOverdue,
		DueDate:     f.DueDate,
		Status:      f.Status,
		PaidAt:      f.PaidAt,
	}
	if f.Student != nil {
		v.RollNumber = f.Student.RollNumber
		if f.Student.User != nil {
			v.StudentName = f.Student.User.Name
		}
		if f.Student.Class != nil {
			v.ClassName = f.Student.Class.Name
		}
		if f.Student.Section != nil {
			v.SectionName = f.Student.Section.Name
		}
	}
	return v
}

func (s *FeeService) GetMyFees(userID uint) (*models.Student, []StudentFeeView, float64, error) {
	st, err := s.repo.GetStudentByUserID(userID)
	if err != nil {
		return nil, nil, 0, err
	}
	fees, err := s.repo.ListStudentFees(st.ID)
	if err != nil {
		return nil, nil, 0, err
	}
	now := s.nowFn()
	var views []StudentFeeView
	totalDue := 0.0
	for _, f := range fees {
		v := s.ComputeFeeStanding(f, now)
		totalDue += v.Outstanding
		views = append(views, v)
	}
	return st, views, RoundTo2(totalDue), nil
}

func (s *FeeService) ListFeeStructures() ([]models.FeeStructure, []models.Class, error) {
	structures, err := s.repo.ListFeeStructures()
	if err != nil {
		return nil, nil, err
	}
	classes, err := s.repo.ListClassesWithSections()
	if err != nil {
		return nil, nil, err
	}
	return structures, classes, nil
}

func (s *FeeService) UpsertFeeStructure(input FeeStructureInput) (*models.FeeStructure, error) {
	if input.ClassID == 0 {
		return nil, ErrFeeClassRequired
	}
	if input.MonthlyAmount <= 0 || math.IsNaN(input.MonthlyAmount) || math.IsInf(input.MonthlyAmount, 0) {
		return nil, ErrFeeInvalidAmount
	}
	if input.DueDay < 1 || input.DueDay > 28 {
		return nil, ErrFeeInvalidDueDay
	}
	active := true
	if input.IsActive != nil {
		active = *input.IsActive
	}
	fs := &models.FeeStructure{
		ClassID:       input.ClassID,
		MonthlyAmount: RoundTo2(input.MonthlyAmount),
		DueDay:        input.DueDay,
		IsActive:      active,
	}
	return s.repo.UpsertFeeStructure(fs)
}

// GenerateMonthlyFees creates due fee records for every active student in the class/section inside one transaction,
// skipping students who already have a fee row for that month & year (idempotent).
func (s *FeeService) GenerateMonthlyFees(in GenerateFeesInput) (*GenerateFeesResult, error) {
	if in.ClassID == 0 {
		return nil, ErrFeeClassRequired
	}
	if in.Month < 1 || in.Month > 12 || in.Year < 2000 || in.Year > 2100 {
		return nil, ErrFeeInvalidPeriod
	}

	fs, err := s.repo.GetFeeStructureByClass(in.ClassID)
	if err != nil {
		return nil, err
	}
	if !fs.IsActive || fs.MonthlyAmount <= 0 {
		return nil, fmt.Errorf("%w: fee structure is inactive or amount <= 0", ErrFeeInvalidAmount)
	}

	students, err := s.repo.ListActiveStudentsByClass(in.ClassID, in.SectionID)
	if err != nil {
		return nil, err
	}

	dueDay := fs.DueDay
	if dueDay < 1 {
		dueDay = 10
	} else if dueDay > 28 {
		dueDay = 28
	}
	dueDate := time.Date(in.Year, time.Month(in.Month), dueDay, 0, 0, 0, 0, time.UTC)

	res := &GenerateFeesResult{
		ClassID:       in.ClassID,
		SectionID:     in.SectionID,
		Month:         in.Month,
		Year:          in.Year,
		MonthlyAmount: fs.MonthlyAmount,
		DueDate:       dueDate.Format("2006-01-02"),
		TotalStudents: len(students),
	}

	mode := strings.ToLower(strings.TrimSpace(in.Mode))
	if err := s.repo.RunInTransaction(func(tx FeeTxRepository) error {
		for _, st := range students {
			if mode != "add_new" {
				existing, err := tx.FindExistingFee(st.ID, in.Month, in.Year)
				if err != nil {
					return err
				}
				if existing != nil {
					if mode == "update_unpaid" && existing.Status == models.FeeStatusDue && existing.PaidAmount == 0 {
						dueMatch := existing.DueDate != nil && existing.DueDate.UTC().Format("2006-01-02") == dueDate.Format("2006-01-02")
						if RoundTo2(existing.Amount) != RoundTo2(fs.MonthlyAmount) || !dueMatch {
							dueCopy := dueDate
							existing.Amount = fs.MonthlyAmount
							existing.DueDate = &dueCopy
							if err := tx.SaveFee(existing); err != nil {
								return err
							}
							res.UpdatedCount++
							continue
						}
					}
					res.SkippedCount++
					continue
				}
			}
			dueCopy := dueDate
			f := &models.Fee{
				StudentID:  st.ID,
				Month:      in.Month,
				Year:       in.Year,
				Amount:     fs.MonthlyAmount,
				PaidAmount: 0,
				DueDate:    &dueCopy,
				Status:     models.FeeStatusDue,
			}
			if err := tx.CreateFee(f); err != nil {
				return err
			}
			res.CreatedCount++
		}
		return nil
	}); err != nil {
		return nil, err
	}

	return res, nil
}

func (s *FeeService) ListFees(filter FeeFilter) (*FeeListResponse, error) {
	if filter.Page <= 0 {
		filter.Page = 1
	}
	if filter.Limit <= 0 || filter.Limit > 100 {
		filter.Limit = 25
	}
	rows, total, err := s.repo.ListFeesFiltered(filter)
	if err != nil {
		return nil, err
	}
	now := s.nowFn()
	items := make([]StudentFeeView, 0, len(rows))
	for _, f := range rows {
		items = append(items, s.ComputeFeeStanding(f, now))
	}
	return &FeeListResponse{
		Items: items,
		Total: total,
		Page:  filter.Page,
		Limit: filter.Limit,
	}, nil
}

func (s *FeeService) GetSummary(year int) (FeeAdminSummary, error) {
	if year <= 0 {
		year = s.nowFn().Year()
	}
	return s.repo.QueryFeeSummary(year)
}

func (s *FeeService) ExportFeesCSV(filter FeeFilter) ([]byte, string, error) {
	filter.Page = 1
	filter.Limit = 1000
	res, err := s.ListFees(filter)
	if err != nil {
		return nil, "", err
	}

	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	_ = w.Write([]string{"Fee ID", "Student Name", "Roll", "Class", "Section", "Month", "Year", "Amount (BDT)", "Paid (BDT)", "Due (BDT)", "Status", "Due Date"})
	for _, it := range res.Items {
		dueStr := ""
		if it.DueDate != nil {
			dueStr = it.DueDate.Format("2006-01-02")
		}
		_ = w.Write([]string{
			strconv.FormatUint(uint64(it.ID), 10),
			csvSafeCell(it.StudentName),
			csvSafeCell(it.RollNumber),
			csvSafeCell(it.ClassName),
			csvSafeCell(it.SectionName),
			strconv.Itoa(it.Month),
			strconv.Itoa(it.Year),
			fmt.Sprintf("%.2f", it.Amount),
			fmt.Sprintf("%.2f", it.PaidAmount),
			fmt.Sprintf("%.2f", it.Outstanding),
			it.Status,
			dueStr,
		})
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, "", err
	}
	return buf.Bytes(), fmt.Sprintf("fees-export-%s.csv", s.nowFn().Format("20060102")), nil
}

// NormalizeBDPhone accepts 01XXXXXXXXX or +8801XXXXXXXXX / 8801XXXXXXXXX and normalizes to 01XXXXXXXXX.
func NormalizeBDPhone(raw string) (string, error) {
	clean := strings.TrimSpace(raw)
	clean = strings.NewReplacer(" ", "", "-", "", "(", "", ")", "").Replace(clean)
	if strings.HasPrefix(clean, "+880") {
		clean = "0" + strings.TrimPrefix(clean, "+880")
	} else if strings.HasPrefix(clean, "880") && len(clean) == 13 {
		clean = "0" + strings.TrimPrefix(clean, "880")
	}
	if len(clean) != 11 || !strings.HasPrefix(clean, "01") || clean[2] < '3' || clean[2] > '9' {
		return "", ErrInvalidBDPhone
	}
	for i := 0; i < len(clean); i++ {
		if clean[i] < '0' || clean[i] > '9' {
			return "", ErrInvalidBDPhone
		}
	}
	return clean, nil
}

// MaskBDPhone reveals only the prefix "01X" and final 3 digits (e.g. "017*****678").
func MaskBDPhone(normalized string) string {
	if len(normalized) < 6 {
		return "****"
	}
	return normalized[:3] + "*****" + normalized[len(normalized)-3:]
}

// StudentInitials extracts anonymized initials (e.g. "Rahim Ahmed" -> "R. A.") for public receipt verify.
func StudentInitials(name string) string {
	parts := strings.Fields(strings.TrimSpace(name))
	if len(parts) == 0 {
		return ""
	}
	var out []string
	for _, p := range parts {
		runes := []rune(p)
		if len(runes) > 0 {
			out = append(out, strings.ToUpper(string(runes[0]))+".")
		}
	}
	return strings.Join(out, " ")
}

// StartFeeCleanupScheduler launches a safe periodic cleanup expiring timed-out payment sessions.
func StartFeeCleanupScheduler(db *gorm.DB) {
	if db == nil {
		return
	}
	feeCleanupOnce.Do(func() {
		loc, err := time.LoadLocation("Asia/Dhaka")
		if err != nil {
			loc = time.UTC
		}
		repo := NewGORMFeePaymentRepository(db)
		feeCleanupCron = cron.New(
			cron.WithLocation(loc),
			cron.WithChain(cron.SkipIfStillRunning(cron.DefaultLogger), cron.Recover(cron.DefaultLogger)),
		)
		_, addErr := feeCleanupCron.AddFunc("*/5 * * * *", func() {
			_, _ = repo.ExpireOverduePayments(time.Now().UTC())
		})
		if addErr != nil {
			log.Printf("[Payments] Failed registering payment cleanup cron: %v", addErr)
			return
		}
		feeCleanupCron.Start()
		log.Println("[Payments] Session expiration cleanup scheduler started (*/5 * * * * Asia/Dhaka)")
	})
}
