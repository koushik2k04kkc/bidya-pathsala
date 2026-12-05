package services

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/user/vidya-pathsala/internal/models"
	"gorm.io/gorm"
)

var (
	ErrVisitorInvalidInput     = errors.New("invalid visitor pass request")
	ErrVisitorPassNotFound     = errors.New("visitor pass not found")
	ErrVisitorPassCannotCancel = errors.New("visitor pass cannot be cancelled in its current status")
	ErrVisitorPassCannotRegen  = errors.New("only issued or checked-in passes can be regenerated")
)

// MaskIDNumber retains ONLY the last 4 characters of an ID document number and masks everything else.
// The full ID number is never persisted or logged anywhere.
func MaskIDNumber(raw string) string {
	cleaned := strings.TrimSpace(raw)
	if cleaned == "" {
		return ""
	}
	cleaned = strings.ReplaceAll(cleaned, " ", "")
	if len(cleaned) <= 4 {
		return "****" + cleaned
	}
	return "****" + cleaned[len(cleaned)-4:]
}

// IssueVisitorPassInput defines request data for issuing a new visitor pass.
type IssueVisitorPassInput struct {
	Name          string     `json:"name"`
	Phone         string     `json:"phone"`
	IDType        string     `json:"id_type"`
	IDNumber      string     `json:"id_number"` // Masked immediately via MaskIDNumber
	Organization  string     `json:"organization"`
	Purpose       string     `json:"purpose"`
	HostType      string     `json:"host_type"` // student | teacher | office
	HostStudentID *uint      `json:"host_student_id"`
	HostTeacherID *uint      `json:"host_teacher_id"`
	HostNote      string     `json:"host_note"`
	ValidFrom     *time.Time `json:"valid_from"`
	ValidUntil    *time.Time `json:"valid_until"`
	ValidHours    int        `json:"valid_hours"`
	IssuedBy      uint       `json:"-"`
}

// VisitorPassFilter configures pagination and filtering for visitor pass history.
type VisitorPassFilter struct {
	Status string
	Search string
	From   *time.Time
	To     *time.Time
	Page   int
	Limit  int
}

// VisitorPassDTO formats a visitor pass with masked ID details, host display, token, and overstay status.
type VisitorPassDTO struct {
	ID              uint       `json:"id"`
	PassNumber      string     `json:"pass_number"`
	VisitorID       uint       `json:"visitor_id"`
	VisitorName     string     `json:"visitor_name"`
	VisitorPhone    string     `json:"visitor_phone"`
	IDType          string     `json:"id_type"`
	IDNumberMasked  string     `json:"id_number_masked"`
	Organization    string     `json:"organization"`
	Purpose         string     `json:"purpose"`
	HostType        string     `json:"host_type"`
	HostStudentID   *uint      `json:"host_student_id,omitempty"`
	HostTeacherID   *uint      `json:"host_teacher_id,omitempty"`
	HostDisplay     string     `json:"host_display"`
	HostNote        string     `json:"host_note"`
	ValidFrom       time.Time  `json:"valid_from"`
	ValidUntil      time.Time  `json:"valid_until"`
	CheckedInAt     *time.Time `json:"checked_in_at,omitempty"`
	CheckedOutAt    *time.Time `json:"checked_out_at,omitempty"`
	Status          string     `json:"status"`
	Version         int        `json:"version"`
	IssuedBy        uint       `json:"issued_by"`
	Overstay        bool       `json:"overstay"`
	OverstayMinutes int        `json:"overstay_minutes"`
	Token           string     `json:"token,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
}

// VisitorScanResponse captures the outcome of scanning a visitor QR token.
type VisitorScanResponse struct {
	Action  string          `json:"action"` // check_in | check_out | cooldown | denied
	Result  string          `json:"result"` // human status code
	Message string          `json:"message"`
	At      time.Time       `json:"at"`
	Pass    *VisitorPassDTO `json:"pass,omitempty"`
}

// VisitorLogDTO captures a single gate log entry.
type VisitorLogDTO struct {
	ID          uint      `json:"id"`
	PassID      *uint     `json:"pass_id,omitempty"`
	PassNumber  string    `json:"pass_number,omitempty"`
	VisitorName string    `json:"visitor_name,omitempty"`
	Action      string    `json:"action"`
	ScannedBy   uint      `json:"scanned_by"`
	At          time.Time `json:"at"`
	Note        string    `json:"note"`
}

// VisitorTodaySummary provides real-time gate metrics and recent logs for today.
type VisitorTodaySummary struct {
	Date            string          `json:"date"`
	IssuedToday     int64           `json:"issued_today"`
	CheckedInToday  int64           `json:"checked_in_today"`
	CheckedOutToday int64           `json:"checked_out_today"`
	CurrentlyInside int64           `json:"currently_inside"`
	OverstayCount   int64           `json:"overstay_count"`
	DeniedToday     int64           `json:"denied_today"`
	RecentLogs      []VisitorLogDTO `json:"recent_logs"`
}

// VisitorLookupOption represents a selectable host option.
type VisitorLookupOption struct {
	ID    uint   `json:"id"`
	Label string `json:"label"`
}

// VisitorLookupsResponse supplies UI dropdown lookups and active policy bounds.
type VisitorLookupsResponse struct {
	Teachers          []VisitorLookupOption `json:"teachers"`
	Students          []VisitorLookupOption `json:"students"`
	DefaultValidHours int                   `json:"default_valid_hours"`
	MaxStayHours      int                   `json:"max_stay_hours"`
	Timezone          string                `json:"timezone"`
}

// VisitorRepository abstracts persistence for visitor passes and gate scans.
type VisitorRepository interface {
	UpsertVisitorByPhone(v *models.Visitor) (*models.Visitor, error)
	CreatePass(pass *models.VisitorPass) (*models.VisitorPass, error)
	GetPass(id uint) (*models.VisitorPass, error)
	ListPasses(filter VisitorPassFilter) ([]models.VisitorPass, int64, error)
	TransitionPassStatus(id uint, fromStatus, toStatus string, expectedVer int, checkedInAt, checkedOutAt *time.Time) (bool, error)
	CancelPass(id uint) (*models.VisitorPass, error)
	RegeneratePass(id uint) (*models.VisitorPass, error)
	CreateLog(logEntry *models.VisitorLog) error
	GetPassLogs(passID uint) ([]models.VisitorLog, error)
	ListCurrentlyInside() ([]models.VisitorPass, error)
	GetTodayMetrics(dayStart, dayEnd time.Time) (issued, checkedIn, checkedOut, inside, denied int64, logs []models.VisitorLog, err error)
	ListHosts() (teachers, students []VisitorLookupOption, err error)
}

// GORMVisitorRepository implements VisitorRepository using GORM and PostgreSQL.
type GORMVisitorRepository struct {
	db *gorm.DB
}

// NewGORMVisitorRepository creates a GORMVisitorRepository.
func NewGORMVisitorRepository(db *gorm.DB) *GORMVisitorRepository {
	return &GORMVisitorRepository{db: db}
}

func (r *GORMVisitorRepository) UpsertVisitorByPhone(v *models.Visitor) (*models.Visitor, error) {
	if r.db == nil {
		return nil, errors.New("database is nil")
	}
	var existing models.Visitor
	err := r.db.Where("phone = ?", v.Phone).First(&existing).Error
	if err == nil {
		existing.Name = v.Name
		if v.IDType != "" {
			existing.IDType = v.IDType
		}
		if v.IDNumberMasked != "" {
			existing.IDNumberMasked = v.IDNumberMasked
		}
		if v.Organization != "" {
			existing.Organization = v.Organization
		}
		if err := r.db.Save(&existing).Error; err != nil {
			return nil, err
		}
		return &existing, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	if err := r.db.Create(v).Error; err != nil {
		return nil, err
	}
	return v, nil
}

func (r *GORMVisitorRepository) CreatePass(pass *models.VisitorPass) (*models.VisitorPass, error) {
	if r.db == nil {
		return nil, errors.New("database is nil")
	}
	err := r.db.Transaction(func(tx *gorm.DB) error {
		pass.PassNumber = fmt.Sprintf("PENDING-%d", time.Now().UnixNano())
		if err := tx.Create(pass).Error; err != nil {
			return err
		}
		year := pass.ValidFrom.Year()
		if year < 2000 {
			year = time.Now().Year()
		}
		pass.PassNumber = models.FormatVisitorPassNumber(year, pass.ID)
		return tx.Model(pass).Update("pass_number", pass.PassNumber).Error
	})
	if err != nil {
		return nil, err
	}
	return r.GetPass(pass.ID)
}

func (r *GORMVisitorRepository) GetPass(id uint) (*models.VisitorPass, error) {
	if r.db == nil {
		return nil, ErrVisitorPassNotFound
	}
	var pass models.VisitorPass
	err := r.db.Preload("Visitor").
		Preload("HostStudent.User").
		Preload("HostStudent.Class").
		Preload("HostTeacher.User").
		First(&pass, id).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrVisitorPassNotFound
		}
		return nil, err
	}
	return &pass, nil
}

func (r *GORMVisitorRepository) ListPasses(filter VisitorPassFilter) ([]models.VisitorPass, int64, error) {
	if r.db == nil {
		return []models.VisitorPass{}, 0, nil
	}
	if filter.Page <= 0 {
		filter.Page = 1
	}
	if filter.Limit <= 0 || filter.Limit > 100 {
		filter.Limit = 20
	}

	q := r.db.Model(&models.VisitorPass{}).
		Preload("Visitor").
		Preload("HostStudent.User").
		Preload("HostTeacher.User").
		Joins("JOIN visitors ON visitors.id = visitor_passes.visitor_id")

	if filter.Status != "" {
		q = q.Where("visitor_passes.status = ?", filter.Status)
	}
	if filter.Search != "" {
		like := "%" + strings.ToLower(strings.TrimSpace(filter.Search)) + "%"
		q = q.Where("LOWER(visitors.name) LIKE ? OR LOWER(visitors.phone) LIKE ? OR LOWER(visitor_passes.pass_number) LIKE ?", like, like, like)
	}
	if filter.From != nil {
		q = q.Where("visitor_passes.created_at >= ?", *filter.From)
	}
	if filter.To != nil {
		q = q.Where("visitor_passes.created_at <= ?", *filter.To)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var list []models.VisitorPass
	offset := (filter.Page - 1) * filter.Limit
	if err := q.Order("visitor_passes.id DESC").Offset(offset).Limit(filter.Limit).Find(&list).Error; err != nil {
		return nil, 0, err
	}
	return list, total, nil
}

func (r *GORMVisitorRepository) TransitionPassStatus(id uint, fromStatus, toStatus string, expectedVer int, checkedInAt, checkedOutAt *time.Time) (bool, error) {
	if r.db == nil {
		return false, errors.New("database is nil")
	}
	updates := map[string]interface{}{
		"status":     toStatus,
		"updated_at": time.Now().UTC(),
	}
	if checkedInAt != nil {
		updates["checked_in_at"] = *checkedInAt
	}
	if checkedOutAt != nil {
		updates["checked_out_at"] = *checkedOutAt
	}
	res := r.db.Model(&models.VisitorPass{}).
		Where("id = ? AND status = ? AND version = ?", id, fromStatus, expectedVer).
		Updates(updates)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected > 0, nil
}

func (r *GORMVisitorRepository) CancelPass(id uint) (*models.VisitorPass, error) {
	pass, err := r.GetPass(id)
	if err != nil {
		return nil, err
	}
	if pass.Status != models.VisitorPassStatusIssued && pass.Status != models.VisitorPassStatusCheckedIn {
		return nil, ErrVisitorPassCannotCancel
	}
	ok, err := r.TransitionPassStatus(id, pass.Status, models.VisitorPassStatusCancelled, pass.Version, nil, nil)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrVisitorPassCannotCancel
	}
	return r.GetPass(id)
}

func (r *GORMVisitorRepository) RegeneratePass(id uint) (*models.VisitorPass, error) {
	pass, err := r.GetPass(id)
	if err != nil {
		return nil, err
	}
	if pass.Status != models.VisitorPassStatusIssued && pass.Status != models.VisitorPassStatusCheckedIn {
		return nil, ErrVisitorPassCannotRegen
	}
	res := r.db.Model(&models.VisitorPass{}).
		Where("id = ? AND version = ?", id, pass.Version).
		Updates(map[string]interface{}{
			"version":    pass.Version + 1,
			"updated_at": time.Now().UTC(),
		})
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, ErrVisitorPassCannotRegen
	}
	return r.GetPass(id)
}

func (r *GORMVisitorRepository) CreateLog(logEntry *models.VisitorLog) error {
	if r.db == nil {
		return nil
	}
	return r.db.Create(logEntry).Error
}

func (r *GORMVisitorRepository) GetPassLogs(passID uint) ([]models.VisitorLog, error) {
	if r.db == nil {
		return []models.VisitorLog{}, nil
	}
	var logs []models.VisitorLog
	err := r.db.Preload("Pass.Visitor").Where("pass_id = ?", passID).Order("at DESC, id DESC").Find(&logs).Error
	return logs, err
}

func (r *GORMVisitorRepository) ListCurrentlyInside() ([]models.VisitorPass, error) {
	if r.db == nil {
		return []models.VisitorPass{}, nil
	}
	var passes []models.VisitorPass
	err := r.db.Preload("Visitor").
		Preload("HostStudent.User").
		Preload("HostTeacher.User").
		Where("status = ?", models.VisitorPassStatusCheckedIn).
		Order("checked_in_at ASC").
		Find(&passes).Error
	return passes, err
}

func (r *GORMVisitorRepository) GetTodayMetrics(dayStart, dayEnd time.Time) (issued, checkedIn, checkedOut, inside, denied int64, logs []models.VisitorLog, err error) {
	if r.db == nil {
		return 0, 0, 0, 0, 0, []models.VisitorLog{}, nil
	}
	r.db.Model(&models.VisitorPass{}).Where("created_at >= ? AND created_at < ?", dayStart, dayEnd).Count(&issued)
	r.db.Model(&models.VisitorPass{}).Where("checked_in_at >= ? AND checked_in_at < ?", dayStart, dayEnd).Count(&checkedIn)
	r.db.Model(&models.VisitorPass{}).Where("checked_out_at >= ? AND checked_out_at < ?", dayStart, dayEnd).Count(&checkedOut)
	r.db.Model(&models.VisitorPass{}).Where("status = ?", models.VisitorPassStatusCheckedIn).Count(&inside)
	r.db.Model(&models.VisitorLog{}).Where("action = ? AND at >= ? AND at < ?", models.VisitorLogDenied, dayStart, dayEnd).Count(&denied)

	err = r.db.Preload("Pass.Visitor").
		Where("at >= ? AND at < ?", dayStart, dayEnd).
		Order("at DESC, id DESC").
		Limit(25).
		Find(&logs).Error
	return issued, checkedIn, checkedOut, inside, denied, logs, err
}

func (r *GORMVisitorRepository) ListHosts() (teachers, students []VisitorLookupOption, err error) {
	if r.db == nil {
		return nil, nil, nil
	}
	type row struct {
		ID   uint
		Name string
		Extra string
	}
	var tRows []row
	_ = r.db.Table("teachers").
		Select("teachers.id, users.name, teachers.qualification AS extra").
		Joins("JOIN users ON users.id = teachers.user_id AND users.deleted_at IS NULL").
		Where("teachers.deleted_at IS NULL").
		Order("users.name ASC").
		Limit(100).
		Scan(&tRows).Error
	for _, tr := range tRows {
		lbl := tr.Name
		if tr.Extra != "" {
			lbl += " (" + tr.Extra + ")"
		}
		teachers = append(teachers, VisitorLookupOption{ID: tr.ID, Label: lbl})
	}

	var sRows []row
	_ = r.db.Table("students").
		Select("students.id, users.name, CONCAT(classes.name, ' / Roll ', students.roll_number) AS extra").
		Joins("JOIN users ON users.id = students.user_id AND users.deleted_at IS NULL").
		Joins("LEFT JOIN classes ON classes.id = students.class_id").
		Where("students.deleted_at IS NULL").
		Order("students.id ASC").
		Limit(150).
		Scan(&sRows).Error
	for _, sr := range sRows {
		students = append(students, VisitorLookupOption{ID: sr.ID, Label: fmt.Sprintf("%s (%s)", sr.Name, sr.Extra)})
	}
	return teachers, students, nil
}

// VisitorService implements issuing, QR scanning, concurrency locking, overstay checks, and pass management.
type VisitorService struct {
	repo      VisitorRepository
	cfg       VisitorConfig
	locksMu   sync.Mutex
	passLocks map[uint]*sync.Mutex
	coolMu    sync.Mutex
	lastScan  map[uint]time.Time
}

// NewVisitorService creates a VisitorService.
func NewVisitorService(repo VisitorRepository, cfg VisitorConfig) *VisitorService {
	if cfg.Location == nil {
		cfg.Location = DhakaLocation()
	}
	if cfg.DefaultValidHours <= 0 {
		cfg.DefaultValidHours = DefaultVisitorValidHours
	}
	if cfg.MaxStayHours <= 0 {
		cfg.MaxStayHours = DefaultVisitorMaxStayHours
	}
	return &VisitorService{
		repo:      repo,
		cfg:       cfg,
		passLocks: make(map[uint]*sync.Mutex),
		lastScan:  make(map[uint]time.Time),
	}
}

func (s *VisitorService) lockForPass(passID uint) *sync.Mutex {
	s.locksMu.Lock()
	defer s.locksMu.Unlock()
	m, ok := s.passLocks[passID]
	if !ok {
		m = &sync.Mutex{}
		s.passLocks[passID] = m
	}
	return m
}

func (s *VisitorService) ComputeOverstay(pass *models.VisitorPass, refTime time.Time) (bool, int) {
	if pass == nil {
		return false, 0
	}
	maxStayDur := time.Duration(s.cfg.MaxStayHours) * time.Hour

	if pass.Status == models.VisitorPassStatusCheckedIn && pass.CheckedInAt != nil {
		endLimit := pass.ValidUntil
		stayLimit := pass.CheckedInAt.Add(maxStayDur)
		effectiveLimit := endLimit
		if stayLimit.Before(effectiveLimit) {
			effectiveLimit = stayLimit
		}
		if refTime.After(effectiveLimit) {
			return true, int(refTime.Sub(effectiveLimit).Minutes())
		}
	}

	if pass.Status == models.VisitorPassStatusCheckedOut && pass.CheckedInAt != nil && pass.CheckedOutAt != nil {
		endLimit := pass.ValidUntil
		stayLimit := pass.CheckedInAt.Add(maxStayDur)
		effectiveLimit := endLimit
		if stayLimit.Before(effectiveLimit) {
			effectiveLimit = stayLimit
		}
		if pass.CheckedOutAt.After(effectiveLimit) {
			return true, int(pass.CheckedOutAt.Sub(effectiveLimit).Minutes())
		}
	}

	return false, 0
}

func (s *VisitorService) ToPassDTO(pass *models.VisitorPass, includeToken bool, refTime time.Time) VisitorPassDTO {
	dto := VisitorPassDTO{
		ID:           pass.ID,
		PassNumber:   pass.PassNumber,
		VisitorID:    pass.VisitorID,
		Purpose:      pass.Purpose,
		HostType:     pass.HostType,
		HostStudentID: pass.HostStudentID,
		HostTeacherID: pass.HostTeacherID,
		HostNote:     pass.HostNote,
		ValidFrom:    pass.ValidFrom,
		ValidUntil:   pass.ValidUntil,
		CheckedInAt:  pass.CheckedInAt,
		CheckedOutAt: pass.CheckedOutAt,
		Status:       pass.Status,
		Version:      pass.Version,
		IssuedBy:     pass.IssuedBy,
		CreatedAt:    pass.CreatedAt,
	}
	if pass.Visitor != nil {
		dto.VisitorName = pass.Visitor.Name
		dto.VisitorPhone = pass.Visitor.Phone
		dto.IDType = pass.Visitor.IDType
		dto.IDNumberMasked = pass.Visitor.IDNumberMasked
		dto.Organization = pass.Visitor.Organization
	}
	switch pass.HostType {
	case models.VisitorHostStudent:
		if pass.HostStudent != nil && pass.HostStudent.User != nil {
			dto.HostDisplay = fmt.Sprintf("%s (Roll %s)", pass.HostStudent.User.Name, pass.HostStudent.RollNumber)
		} else {
			dto.HostDisplay = "Student Host"
		}
	case models.VisitorHostTeacher:
		if pass.HostTeacher != nil && pass.HostTeacher.User != nil {
			dto.HostDisplay = pass.HostTeacher.User.Name
		} else {
			dto.HostDisplay = "Faculty Host"
		}
	default:
		dto.HostDisplay = "Administration / Office"
	}
	if pass.HostNote != "" && dto.HostType == models.VisitorHostOffice {
		dto.HostDisplay = pass.HostNote
	}

	dto.Overstay, dto.OverstayMinutes = s.ComputeOverstay(pass, refTime)

	if includeToken && pass.ID > 0 {
		if tok, err := GenerateVisitorToken(pass.ID, pass.Version, s.cfg.QRSecret); err == nil {
			dto.Token = tok
		}
	}
	return dto
}

// IssuePass creates or reuses a visitor by phone (masking ID number strictly) and issues a new pass.
func (s *VisitorService) IssuePass(input IssueVisitorPassInput, now time.Time) (*VisitorPassDTO, error) {
	name := strings.TrimSpace(input.Name)
	phone := strings.TrimSpace(input.Phone)
	purpose := strings.TrimSpace(input.Purpose)
	hostType := strings.ToLower(strings.TrimSpace(input.HostType))

	if name == "" || phone == "" || purpose == "" {
		return nil, fmt.Errorf("%w: name, phone, and purpose are required", ErrVisitorInvalidInput)
	}
	if hostType != models.VisitorHostStudent && hostType != models.VisitorHostTeacher && hostType != models.VisitorHostOffice {
		return nil, fmt.Errorf("%w: host_type must be student, teacher, or office", ErrVisitorInvalidInput)
	}
	if hostType == models.VisitorHostStudent && (input.HostStudentID == nil || *input.HostStudentID == 0) {
		return nil, fmt.Errorf("%w: host_student_id is required for student host", ErrVisitorInvalidInput)
	}
	if hostType == models.VisitorHostTeacher && (input.HostTeacherID == nil || *input.HostTeacherID == 0) {
		return nil, fmt.Errorf("%w: host_teacher_id is required for teacher host", ErrVisitorInvalidInput)
	}

	validFrom := now.In(s.cfg.Location)
	if input.ValidFrom != nil && !input.ValidFrom.IsZero() {
		validFrom = input.ValidFrom.In(s.cfg.Location)
	}
	validHours := input.ValidHours
	if validHours <= 0 {
		validHours = s.cfg.DefaultValidHours
	}
	validUntil := validFrom.Add(time.Duration(validHours) * time.Hour)
	if input.ValidUntil != nil && !input.ValidUntil.IsZero() {
		validUntil = input.ValidUntil.In(s.cfg.Location)
	}
	if !validUntil.After(validFrom) {
		return nil, fmt.Errorf("%w: valid_until must be after valid_from", ErrVisitorInvalidInput)
	}

	// Strictly retain only masked last 4 chars; never save or log full raw ID.
	masked := MaskIDNumber(input.IDNumber)
	visitor, err := s.repo.UpsertVisitorByPhone(&models.Visitor{
		Name:           name,
		Phone:          phone,
		IDType:         strings.TrimSpace(input.IDType),
		IDNumberMasked: masked,
		Organization:   strings.TrimSpace(input.Organization),
	})
	if err != nil {
		return nil, err
	}

	pass, err := s.repo.CreatePass(&models.VisitorPass{
		VisitorID:     visitor.ID,
		Purpose:       purpose,
		HostType:      hostType,
		HostStudentID: input.HostStudentID,
		HostTeacherID: input.HostTeacherID,
		HostNote:      strings.TrimSpace(input.HostNote),
		ValidFrom:     validFrom,
		ValidUntil:    validUntil,
		Status:        models.VisitorPassStatusIssued,
		Version:       1,
		IssuedBy:      input.IssuedBy,
	})
	if err != nil {
		return nil, err
	}

	dto := s.ToPassDTO(pass, true, now)
	return &dto, nil
}

// ScanPass handles visitor check-in and check-out transitions with per-pass locking,
// atomic status updates, cooldown protection, and audit logging.
func (s *VisitorService) ScanPass(token string, scannedBy uint, now time.Time) (*VisitorScanResponse, error) {
	passID, tokenVer, err := VerifyVisitorToken(token, s.cfg.QRSecret)
	if err != nil {
		_ = s.repo.CreateLog(&models.VisitorLog{
			Action:    models.VisitorLogDenied,
			ScannedBy: scannedBy,
			At:        now,
			Note:      "Denied: " + err.Error(),
		})
		return &VisitorScanResponse{
			Action:  models.VisitorLogDenied,
			Result:  "invalid_token",
			Message: err.Error(),
			At:      now,
		}, nil
	}

	mu := s.lockForPass(passID)
	mu.Lock()
	defer mu.Unlock()

	pass, err := s.repo.GetPass(passID)
	if err != nil {
		_ = s.repo.CreateLog(&models.VisitorLog{
			Action:    models.VisitorLogDenied,
			ScannedBy: scannedBy,
			At:        now,
			Note:      "Denied: visitor pass not found",
		})
		return &VisitorScanResponse{
			Action:  models.VisitorLogDenied,
			Result:  "not_found",
			Message: "Visitor pass record not found",
			At:      now,
		}, nil
	}

	if pass.Version != tokenVer {
		_ = s.repo.CreateLog(&models.VisitorLog{
			PassID:    &pass.ID,
			Action:    models.VisitorLogDenied,
			ScannedBy: scannedBy,
			At:        now,
			Note:      "Denied: old QR version revoked after regeneration",
		})
		dto := s.ToPassDTO(pass, false, now)
		return &VisitorScanResponse{
			Action:  models.VisitorLogDenied,
			Result:  "revoked_version",
			Message: "This QR code has been replaced. Please present the regenerated pass.",
			At:      now,
			Pass:    &dto,
		}, nil
	}

	switch pass.Status {
	case models.VisitorPassStatusCancelled:
		_ = s.repo.CreateLog(&models.VisitorLog{
			PassID: &pass.ID, Action: models.VisitorLogDenied, ScannedBy: scannedBy, At: now,
			Note: "Denied: pass was cancelled",
		})
		dto := s.ToPassDTO(pass, false, now)
		return &VisitorScanResponse{
			Action: models.VisitorLogDenied, Result: "cancelled", Message: "Pass has been cancelled", At: now, Pass: &dto,
		}, nil

	case models.VisitorPassStatusCheckedOut:
		_ = s.repo.CreateLog(&models.VisitorLog{
			PassID: &pass.ID, Action: models.VisitorLogDenied, ScannedBy: scannedBy, At: now,
			Note: "Denied: visitor already checked out",
		})
		dto := s.ToPassDTO(pass, false, now)
		return &VisitorScanResponse{
			Action: models.VisitorLogDenied, Result: "already_checked_out", Message: "Pass already used and checked out", At: now, Pass: &dto,
		}, nil

	case models.VisitorPassStatusExpired:
		_ = s.repo.CreateLog(&models.VisitorLog{
			PassID: &pass.ID, Action: models.VisitorLogDenied, ScannedBy: scannedBy, At: now,
			Note: "Denied: pass expired",
		})
		dto := s.ToPassDTO(pass, false, now)
		return &VisitorScanResponse{
			Action: models.VisitorLogDenied, Result: "expired", Message: "Visitor pass has expired", At: now, Pass: &dto,
		}, nil

	case models.VisitorPassStatusIssued:
		if now.Before(pass.ValidFrom) {
			_ = s.repo.CreateLog(&models.VisitorLog{
				PassID: &pass.ID, Action: models.VisitorLogDenied, ScannedBy: scannedBy, At: now,
				Note: "Denied: scanned before validity start",
			})
			dto := s.ToPassDTO(pass, false, now)
			return &VisitorScanResponse{
				Action: models.VisitorLogDenied, Result: "not_yet_valid", Message: "Pass is not yet within its valid time window", At: now, Pass: &dto,
			}, nil
		}
		if now.After(pass.ValidUntil) {
			_, _ = s.repo.TransitionPassStatus(pass.ID, models.VisitorPassStatusIssued, models.VisitorPassStatusExpired, pass.Version, nil, nil)
			_ = s.repo.CreateLog(&models.VisitorLog{
				PassID: &pass.ID, Action: models.VisitorLogDenied, ScannedBy: scannedBy, At: now,
				Note: "Denied: pass validity expired",
			})
			pass.Status = models.VisitorPassStatusExpired
			dto := s.ToPassDTO(pass, false, now)
			return &VisitorScanResponse{
				Action: models.VisitorLogDenied, Result: "expired", Message: "Visitor pass validity window has expired", At: now, Pass: &dto,
			}, nil
		}

		// Atomic issued -> checked_in
		ok, err := s.repo.TransitionPassStatus(pass.ID, models.VisitorPassStatusIssued, models.VisitorPassStatusCheckedIn, pass.Version, &now, nil)
		if err != nil {
			return nil, err
		}
		if !ok {
			// Concurrent scan already checked in; treat safely under cooldown
			dto := s.ToPassDTO(pass, false, now)
			return &VisitorScanResponse{
				Action:  "cooldown",
				Result:  "cooldown",
				Message: "Visitor check-in just processed; wait before checkout scan",
				At:      now,
				Pass:    &dto,
			}, nil
		}

		s.coolMu.Lock()
		s.lastScan[pass.ID] = now
		s.coolMu.Unlock()

		_ = s.repo.CreateLog(&models.VisitorLog{
			PassID: &pass.ID, Action: models.VisitorLogCheckIn, ScannedBy: scannedBy, At: now,
			Note: "Checked in cleanly within validity window",
		})
		updated, _ := s.repo.GetPass(pass.ID)
		if updated == nil {
			updated = pass
			updated.Status = models.VisitorPassStatusCheckedIn
			updated.CheckedInAt = &now
		}
		dto := s.ToPassDTO(updated, false, now)
		return &VisitorScanResponse{
			Action:  models.VisitorLogCheckIn,
			Result:  "checked_in",
			Message: fmt.Sprintf("%s checked in (%s)", dto.VisitorName, dto.PassNumber),
			At:      now,
			Pass:    &dto,
		}, nil

	case models.VisitorPassStatusCheckedIn:
		// Guard against double-read immediately converting check-in to check-out
		if s.cfg.CooldownSeconds > 0 {
			s.coolMu.Lock()
			last, hasLast := s.lastScan[pass.ID]
			s.coolMu.Unlock()
			if !hasLast && pass.CheckedInAt != nil {
				last = *pass.CheckedInAt
				hasLast = true
			}
			cooldownDur := time.Duration(s.cfg.CooldownSeconds) * time.Second
			if hasLast && now.Sub(last) < cooldownDur {
				dto := s.ToPassDTO(pass, false, now)
				return &VisitorScanResponse{
					Action:  "cooldown",
					Result:  "cooldown",
					Message: fmt.Sprintf("Duplicate scan ignored (%ds cooldown active to prevent accidental checkout)", s.cfg.CooldownSeconds),
					At:      now,
					Pass:    &dto,
				}, nil
			}
		}

		ok, err := s.repo.TransitionPassStatus(pass.ID, models.VisitorPassStatusCheckedIn, models.VisitorPassStatusCheckedOut, pass.Version, nil, &now)
		if err != nil {
			return nil, err
		}
		if !ok {
			dto := s.ToPassDTO(pass, false, now)
			return &VisitorScanResponse{
				Action: models.VisitorLogDenied, Result: "already_checked_out", Message: "Visitor already checked out", At: now, Pass: &dto,
			}, nil
		}

		s.coolMu.Lock()
		s.lastScan[pass.ID] = now
		s.coolMu.Unlock()

		updated, _ := s.repo.GetPass(pass.ID)
		if updated == nil {
			updated = pass
			updated.Status = models.VisitorPassStatusCheckedOut
			updated.CheckedOutAt = &now
		}
		dto := s.ToPassDTO(updated, false, now)
		note := "Checked out cleanly"
		if dto.Overstay {
			note = fmt.Sprintf("Checked out with overstay (+%d mins)", dto.OverstayMinutes)
		}
		_ = s.repo.CreateLog(&models.VisitorLog{
			PassID: &pass.ID, Action: models.VisitorLogCheckOut, ScannedBy: scannedBy, At: now, Note: note,
		})
		return &VisitorScanResponse{
			Action:  models.VisitorLogCheckOut,
			Result:  "checked_out",
			Message: fmt.Sprintf("%s checked out (%s)", dto.VisitorName, dto.PassNumber),
			At:      now,
			Pass:    &dto,
		}, nil

	default:
		_ = s.repo.CreateLog(&models.VisitorLog{
			PassID: &pass.ID, Action: models.VisitorLogDenied, ScannedBy: scannedBy, At: now,
			Note: "Denied: invalid pass status",
		})
		return &VisitorScanResponse{
			Action: models.VisitorLogDenied, Result: "invalid_status", Message: "Visitor pass is in an invalid status", At: now,
		}, nil
	}
}

func (s *VisitorService) ListPasses(filter VisitorPassFilter, now time.Time) ([]VisitorPassDTO, int64, error) {
	rows, total, err := s.repo.ListPasses(filter)
	if err != nil {
		return nil, 0, err
	}
	out := make([]VisitorPassDTO, 0, len(rows))
	for i := range rows {
		out = append(out, s.ToPassDTO(&rows[i], false, now))
	}
	return out, total, nil
}

func (s *VisitorService) GetPassDetails(id uint, now time.Time) (*VisitorPassDTO, []VisitorLogDTO, error) {
	pass, err := s.repo.GetPass(id)
	if err != nil {
		return nil, nil, err
	}
	dto := s.ToPassDTO(pass, true, now)
	logs, err := s.repo.GetPassLogs(id)
	if err != nil {
		return nil, nil, err
	}
	logDTOs := make([]VisitorLogDTO, 0, len(logs))
	for _, l := range logs {
		logDTOs = append(logDTOs, s.toLogDTO(l))
	}
	return &dto, logDTOs, nil
}

func (s *VisitorService) CancelPass(id uint, now time.Time) (*VisitorPassDTO, error) {
	pass, err := s.repo.CancelPass(id)
	if err != nil {
		return nil, err
	}
	dto := s.ToPassDTO(pass, false, now)
	return &dto, nil
}

func (s *VisitorService) RegeneratePass(id uint, now time.Time) (*VisitorPassDTO, error) {
	pass, err := s.repo.RegeneratePass(id)
	if err != nil {
		return nil, err
	}
	dto := s.ToPassDTO(pass, true, now)
	return &dto, nil
}

func (s *VisitorService) GetPassTokenAndQR(id uint) (string, []byte, error) {
	pass, err := s.repo.GetPass(id)
	if err != nil {
		return "", nil, err
	}
	tok, err := GenerateVisitorToken(pass.ID, pass.Version, s.cfg.QRSecret)
	if err != nil {
		return "", nil, err
	}
	png, err := GenerateQRPNG(tok)
	if err != nil {
		return "", nil, err
	}
	return tok, png, nil
}

func (s *VisitorService) GetPassPDF(id uint, now time.Time) ([]byte, string, error) {
	pass, err := s.repo.GetPass(id)
	if err != nil {
		return nil, "", err
	}
	tok, err := GenerateVisitorToken(pass.ID, pass.Version, s.cfg.QRSecret)
	if err != nil {
		return nil, "", err
	}
	dto := s.ToPassDTO(pass, true, now)
	pdfBytes, err := RenderVisitorPassA6PDF(&dto, tok, s.cfg)
	if err != nil {
		return nil, "", err
	}
	return pdfBytes, fmt.Sprintf("visitor-pass-%s.pdf", dto.PassNumber), nil
}

func (s *VisitorService) ListInside(now time.Time) ([]VisitorPassDTO, error) {
	rows, err := s.repo.ListCurrentlyInside()
	if err != nil {
		return nil, err
	}
	out := make([]VisitorPassDTO, 0, len(rows))
	for i := range rows {
		out = append(out, s.ToPassDTO(&rows[i], false, now))
	}
	return out, nil
}

func (s *VisitorService) GetTodaySummary(now time.Time) (*VisitorTodaySummary, error) {
	loc := s.cfg.Location
	localNow := now.In(loc)
	dayStart := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, loc)
	dayEnd := dayStart.Add(24 * time.Hour)

	issued, checkedIn, checkedOut, inside, denied, logs, err := s.repo.GetTodayMetrics(dayStart, dayEnd)
	if err != nil {
		return nil, err
	}

	insidePasses, err := s.ListInside(now)
	if err != nil {
		return nil, err
	}
	var overstayCnt int64
	for _, p := range insidePasses {
		if p.Overstay {
			overstayCnt++
		}
	}

	logDTOs := make([]VisitorLogDTO, 0, len(logs))
	for _, l := range logs {
		logDTOs = append(logDTOs, s.toLogDTO(l))
	}

	return &VisitorTodaySummary{
		Date:            localNow.Format("2006-01-02"),
		IssuedToday:     issued,
		CheckedInToday:  checkedIn,
		CheckedOutToday: checkedOut,
		CurrentlyInside: inside,
		OverstayCount:   overstayCnt,
		DeniedToday:     denied,
		RecentLogs:      logDTOs,
	}, nil
}

func (s *VisitorService) GetLookups() (*VisitorLookupsResponse, error) {
	teachers, students, err := s.repo.ListHosts()
	if err != nil {
		return nil, err
	}
	return &VisitorLookupsResponse{
		Teachers:          teachers,
		Students:          students,
		DefaultValidHours: s.cfg.DefaultValidHours,
		MaxStayHours:      s.cfg.MaxStayHours,
		Timezone:          s.cfg.GateTZ,
	}, nil
}

func (s *VisitorService) ExportCSV(filter VisitorPassFilter, now time.Time) ([]byte, string, error) {
	filter.Page = 1
	filter.Limit = 100
	rows, _, err := s.ListPasses(filter, now)
	if err != nil {
		return nil, "", err
	}
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	_ = w.Write([]string{
		"Pass Number", "Visitor Name", "Phone", "ID Type", "Masked ID", "Organization",
		"Host Type", "Host", "Purpose", "Valid From", "Valid Until", "Status", "Checked In", "Checked Out", "Overstay",
	})
	for _, p := range rows {
		inStr := ""
		if p.CheckedInAt != nil {
			inStr = p.CheckedInAt.In(s.cfg.Location).Format(time.RFC3339)
		}
		outStr := ""
		if p.CheckedOutAt != nil {
			outStr = p.CheckedOutAt.In(s.cfg.Location).Format(time.RFC3339)
		}
		ovStr := "No"
		if p.Overstay {
			ovStr = fmt.Sprintf("Yes (+%dm)", p.OverstayMinutes)
		}
		_ = w.Write([]string{
			p.PassNumber, csvSafeCell(p.VisitorName), csvSafeCell(p.VisitorPhone), csvSafeCell(p.IDType),
			p.IDNumberMasked, csvSafeCell(p.Organization), p.HostType, csvSafeCell(p.HostDisplay),
			csvSafeCell(p.Purpose), p.ValidFrom.In(s.cfg.Location).Format(time.RFC3339),
			p.ValidUntil.In(s.cfg.Location).Format(time.RFC3339), p.Status, inStr, outStr, ovStr,
		})
	}
	w.Flush()
	return buf.Bytes(), fmt.Sprintf("visitor-passes-%s.csv", now.In(s.cfg.Location).Format("2006-01-02")), nil
}

func (s *VisitorService) toLogDTO(l models.VisitorLog) VisitorLogDTO {
	dto := VisitorLogDTO{
		ID:        l.ID,
		PassID:    l.PassID,
		Action:    l.Action,
		ScannedBy: l.ScannedBy,
		At:        l.At,
		Note:      l.Note,
	}
	if l.Pass != nil {
		dto.PassNumber = l.Pass.PassNumber
		if l.Pass.Visitor != nil {
			dto.VisitorName = l.Pass.Visitor.Name
		}
	}
	return dto
}
