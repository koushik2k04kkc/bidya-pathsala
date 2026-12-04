package services

import (
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/user/vidya-pathsala/internal/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// StudentSummary holds lightweight student information for gate check-in responses.
type StudentSummary struct {
	ID        uint   `json:"id"`
	Name      string `json:"name"`
	Roll      string `json:"roll"`
	ClassName string `json:"class_name"`
	Section   string `json:"section"`
	Photo     string `json:"photo"`
}

// CheckInResponse represents the API output of a gate scan.
type CheckInResponse struct {
	Result      string          `json:"result"`
	Status      string          `json:"status"`
	CheckInTime *time.Time      `json:"check_in_time,omitempty"`
	Message     string          `json:"message"`
	Student     *StudentSummary `json:"student,omitempty"`
}

// TodaySummaryItem represents an active student's attendance standing today.
type TodaySummaryItem struct {
	StudentID   uint       `json:"student_id"`
	Name        string     `json:"name"`
	Roll        string     `json:"roll"`
	ClassName   string     `json:"class_name"`
	Section     string     `json:"section"`
	Photo       string     `json:"photo"`
	Status      string     `json:"status"` // present | late | not_arrived
	CheckInTime *time.Time `json:"check_in_time,omitempty"`
}

// TodaySummaryResponse represents aggregate gate metrics for the current day.
type TodaySummaryResponse struct {
	Date       string             `json:"date"`
	Total      int64              `json:"total"`
	Present    int64              `json:"present"`
	Late       int64              `json:"late"`
	NotArrived int64              `json:"not_arrived"`
	List       []TodaySummaryItem `json:"list"`
}

// ClassLookupOption represents class/section filter metadata for ID cards and summaries.
type ClassLookupOption struct {
	ClassID      uint   `json:"class_id"`
	ClassName    string `json:"class_name"`
	SectionID    uint   `json:"section_id"`
	SectionName  string `json:"section_name"`
	StudentCount int64  `json:"student_count"`
}

// GateRepository defines data access methods for gate check-ins and QR management.
type GateRepository interface {
	GetDB() *gorm.DB
	GetStudent(studentID uint) (*models.Student, error)
	GetStudentByUserID(userID uint) (*models.Student, error)
	GetOrCreateStudentQR(studentID uint) (*models.StudentQR, error)
	BumpQRVersion(studentID uint, byUser uint) (*models.StudentQR, error)
	GetAttendance(studentID uint, date time.Time) (*models.Attendance, error)
	CreateAttendanceIfAbsent(att *models.Attendance) (*models.Attendance, bool, error)
	UpdateAbsentToPresent(id uint, newStatus string, checkInTime time.Time) (bool, error)
	CreateScanLog(scanLog *models.GateScanLog) error
	ListTodayCheckIns(date time.Time, classID, sectionID uint) ([]models.Attendance, error)
	CountExpectedStudents(classID, sectionID uint) (int64, error)
	ListStudentsForCards(classID, sectionID uint) ([]models.Student, error)
	GetClassLookups() ([]ClassLookupOption, error)
}

// GORMGateRepository implements GateRepository backed by GORM.
type GORMGateRepository struct {
	db *gorm.DB
}

// NewGORMGateRepository creates a new GORMGateRepository.
func NewGORMGateRepository(db *gorm.DB) *GORMGateRepository {
	return &GORMGateRepository{db: db}
}

func (r *GORMGateRepository) GetDB() *gorm.DB {
	return r.db
}

func (r *GORMGateRepository) GetStudent(studentID uint) (*models.Student, error) {
	if r.db == nil {
		return nil, errors.New("db is nil")
	}
	var student models.Student
	err := r.db.Preload("User").Preload("Class").Preload("Section").First(&student, studentID).Error
	if err != nil {
		return nil, err
	}
	return &student, nil
}

func (r *GORMGateRepository) GetStudentByUserID(userID uint) (*models.Student, error) {
	if r.db == nil {
		return nil, errors.New("db is nil")
	}
	var student models.Student
	err := r.db.Preload("User").Preload("Class").Preload("Section").Where("user_id = ?", userID).First(&student).Error
	if err != nil {
		return nil, err
	}
	return &student, nil
}

func (r *GORMGateRepository) GetOrCreateStudentQR(studentID uint) (*models.StudentQR, error) {
	if r.db == nil {
		return nil, errors.New("db is nil")
	}
	var sqr models.StudentQR
	err := r.db.Where("student_id = ?", studentID).First(&sqr).Error
	if err == nil {
		return &sqr, nil
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		sqr = models.StudentQR{
			StudentID: studentID,
			Version:   1,
		}
		if err := r.db.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "student_id"}},
			DoNothing: true,
		}).Create(&sqr).Error; err != nil {
			return nil, err
		}
		if err := r.db.Where("student_id = ?", studentID).First(&sqr).Error; err != nil {
			return nil, err
		}
		return &sqr, nil
	}
	return nil, err
}

func (r *GORMGateRepository) BumpQRVersion(studentID uint, byUser uint) (*models.StudentQR, error) {
	if r.db == nil {
		return nil, errors.New("db is nil")
	}
	sqr, err := r.GetOrCreateStudentQR(studentID)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	sqr.Version++
	sqr.RegeneratedAt = &now
	sqr.RegeneratedBy = &byUser
	if err := r.db.Save(sqr).Error; err != nil {
		return nil, err
	}
	return sqr, nil
}

func (r *GORMGateRepository) GetAttendance(studentID uint, date time.Time) (*models.Attendance, error) {
	if r.db == nil {
		return nil, errors.New("db is nil")
	}
	var att models.Attendance
	err := r.db.Where("student_id = ? AND date = ?", studentID, date).First(&att).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &att, nil
}

func (r *GORMGateRepository) CreateAttendanceIfAbsent(att *models.Attendance) (*models.Attendance, bool, error) {
	if r.db == nil {
		return nil, false, errors.New("db is nil")
	}
	res := r.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "student_id"}, {Name: "date"}},
		DoNothing: true,
	}).Create(att)
	if res.Error != nil {
		return nil, false, res.Error
	}
	if res.RowsAffected > 0 {
		return att, true, nil
	}
	// Conflict: read existing record
	var existing models.Attendance
	if err := r.db.Where("student_id = ? AND date = ?", att.StudentID, att.Date).First(&existing).Error; err != nil {
		return nil, false, err
	}
	return &existing, false, nil
}

func (r *GORMGateRepository) UpdateAbsentToPresent(id uint, newStatus string, checkInTime time.Time) (bool, error) {
	if r.db == nil {
		return false, errors.New("db is nil")
	}
	now := time.Now()
	res := r.db.Model(&models.Attendance{}).
		Where("id = ? AND status = ?", id, models.AttendanceStatusAbsent).
		Updates(map[string]interface{}{
			"status":        newStatus,
			"check_in_time": checkInTime,
			"source":        models.AttendanceSourceQR,
			"updated_at":    now,
		})
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected > 0, nil
}

func (r *GORMGateRepository) CreateScanLog(scanLog *models.GateScanLog) error {
	if r.db == nil {
		return nil
	}
	return r.db.Create(scanLog).Error
}

func (r *GORMGateRepository) ListTodayCheckIns(date time.Time, classID, sectionID uint) ([]models.Attendance, error) {
	if r.db == nil {
		return nil, nil
	}
	var list []models.Attendance
	q := r.db.Preload("Student.User").Preload("Student.Class").Preload("Student.Section").
		Joins("JOIN students ON students.id = attendances.student_id").
		Where("attendances.date = ?", date)

	if classID > 0 {
		q = q.Where("students.class_id = ?", classID)
	}
	if sectionID > 0 {
		q = q.Where("students.section_id = ?", sectionID)
	}

	err := q.Order("attendances.check_in_time DESC NULLS LAST, attendances.id DESC").Find(&list).Error
	return list, err
}

func (r *GORMGateRepository) CountExpectedStudents(classID, sectionID uint) (int64, error) {
	if r.db == nil {
		return 0, nil
	}
	var count int64
	q := r.db.Model(&models.Student{}).
		Joins("JOIN users ON users.id = students.user_id").
		Where("users.is_active = true")

	if classID > 0 {
		q = q.Where("students.class_id = ?", classID)
	}
	if sectionID > 0 {
		q = q.Where("students.section_id = ?", sectionID)
	}

	err := q.Count(&count).Error
	return count, err
}

func (r *GORMGateRepository) ListStudentsForCards(classID, sectionID uint) ([]models.Student, error) {
	if r.db == nil {
		return nil, nil
	}
	var students []models.Student
	q := r.db.Preload("User").Preload("Class").Preload("Section").
		Joins("JOIN users ON users.id = students.user_id").
		Where("users.is_active = true")

	if classID > 0 {
		q = q.Where("students.class_id = ?", classID)
	}
	if sectionID > 0 {
		q = q.Where("students.section_id = ?", sectionID)
	}

	err := q.Order("students.class_id ASC, students.section_id ASC, students.roll_number ASC, students.id ASC").Find(&students).Error
	return students, err
}

func (r *GORMGateRepository) GetClassLookups() ([]ClassLookupOption, error) {
	if r.db == nil {
		return nil, nil
	}
	type resultRow struct {
		ClassID      uint
		ClassName    string
		SectionID    uint
		SectionName  string
		StudentCount int64
	}

	var rows []resultRow
	err := r.db.Table("students").
		Select("classes.id as class_id, classes.name as class_name, sections.id as section_id, sections.name as section_name, count(students.id) as student_count").
		Joins("JOIN classes ON classes.id = students.class_id").
		Joins("JOIN sections ON sections.id = students.section_id").
		Joins("JOIN users ON users.id = students.user_id").
		Where("users.is_active = true AND students.deleted_at IS NULL").
		Group("classes.id, classes.name, sections.id, sections.name").
		Order("classes.name ASC, sections.name ASC").
		Scan(&rows).Error

	if err != nil {
		return nil, err
	}

	var options []ClassLookupOption
	for _, row := range rows {
		options = append(options, ClassLookupOption{
			ClassID:      row.ClassID,
			ClassName:    row.ClassName,
			SectionID:    row.SectionID,
			SectionName:  row.SectionName,
			StudentCount: row.StudentCount,
		})
	}
	return options, nil
}

// ArrivalAlertFunc represents the signature for dispatching parent arrival alerts.
type ArrivalAlertFunc func(db *gorm.DB, studentID uint, arrivedAt time.Time) error

type cooldownEntry struct {
	response  CheckInResponse
	expiresAt time.Time
}

// GateService encapsulates all gate scanning and ID card business logic.
type GateService struct {
	repo       GateRepository
	cfg        GateConfig
	alertFn    ArrivalAlertFunc
	cooldownMu sync.Mutex
	cooldowns  map[uint]cooldownEntry
}

// NewGateService creates a new GateService.
func NewGateService(repo GateRepository, cfg GateConfig) *GateService {
	return &GateService{
		repo:      repo,
		cfg:       cfg,
		alertFn:   SendArrivalAlert,
		cooldowns: make(map[uint]cooldownEntry),
	}
}

// SetAlertFunc allows overriding the arrival alert callback (e.g. for testing).
func (s *GateService) SetAlertFunc(fn ArrivalAlertFunc) {
	s.alertFn = fn
}

// CheckIn processes a gate scan attempt, updates attendance, applies cooldowns, and dispatches parent alerts.
func (s *GateService) CheckIn(token string, scannedBy uint, now time.Time, userAgent string) (*CheckInResponse, error) {
	tokenHint := GetTokenHint(token)

	// 1. Verify token signature and format
	studentID, tokenVersion, err := VerifyToken(token, s.cfg.QRSecret, s.cfg.QRPrefix)
	if err != nil {
		s.logScan(nil, scannedBy, models.ScanResultInvalidToken, tokenHint, now, userAgent)
		msg := "Invalid QR code token: " + err.Error()
		if strings.Contains(token, "/verify/") {
			msg = "This is a Transcript/Certificate verification QR code, not a Student Gate ID Card QR. Please scan the Student ID Card from /gate/cards."
		}
		return &CheckInResponse{
			Result:  models.ScanResultInvalidToken,
			Message: msg,
		}, nil
	}

	// 2. Fetch student and verify active status
	student, err := s.repo.GetStudent(studentID)
	if err != nil {
		s.logScan(&studentID, scannedBy, models.ScanResultStudentNotFound, tokenHint, now, userAgent)
		return &CheckInResponse{
			Result:  models.ScanResultStudentNotFound,
			Message: "Student record not found",
		}, nil
	}

	if student.User == nil || !student.User.IsActive || student.DeletedAt.Valid {
		s.logScan(&studentID, scannedBy, models.ScanResultInactiveStudent, tokenHint, now, userAgent)
		return &CheckInResponse{
			Result:  models.ScanResultInactiveStudent,
			Message: "Student account is inactive or disabled",
		}, nil
	}

	// 3. Check card version against active StudentQR
	sqr, err := s.repo.GetOrCreateStudentQR(studentID)
	if err != nil {
		return nil, fmt.Errorf("failed to retrieve student QR version: %w", err)
	}
	if sqr.Version != tokenVersion {
		s.logScan(&studentID, scannedBy, models.ScanResultRevokedCard, tokenHint, now, userAgent)
		return &CheckInResponse{
			Result:  models.ScanResultRevokedCard,
			Message: fmt.Sprintf("Card has been revoked (token version %d superseded by active version %d)", tokenVersion, sqr.Version),
		}, nil
	}

	// 4. Gate hours enforcement check
	if !s.cfg.IsGateOpen(now) {
		s.logScan(&studentID, scannedBy, models.ScanResultGateClosed, tokenHint, now, userAgent)
		return &CheckInResponse{
			Result:  models.ScanResultGateClosed,
			Message: fmt.Sprintf("Gate is currently closed (Hours: %s to %s %s)", s.cfg.GateOpenFrom, s.cfg.GateOpenUntil, s.cfg.GateTZ),
		}, nil
	}

	// 5. Cooldown check
	s.cooldownMu.Lock()
	if entry, exists := s.cooldowns[studentID]; exists {
		if now.Before(entry.expiresAt) {
			s.cooldownMu.Unlock()
			// Return cached response without touching DB or scan log
			return &entry.response, nil
		}
		delete(s.cooldowns, studentID)
	}
	s.cooldownMu.Unlock()

	// 6. Compute today's date in GateTZ and attendance status
	todayDate := s.cfg.TodayDate(now)
	attendanceStatus := models.AttendanceStatusPresent
	if s.cfg.IsLate(now) {
		attendanceStatus = models.AttendanceStatusLate
	}

	studentSummary := &StudentSummary{
		ID:        student.ID,
		Roll:      student.RollNumber,
		Photo:     student.Photo,
	}
	if student.User != nil {
		studentSummary.Name = student.User.Name
	}
	if student.Class != nil {
		studentSummary.ClassName = student.Class.Name
	}
	if student.Section != nil {
		studentSummary.Section = student.Section.Name
	}

	// Check existing attendance row
	existing, err := s.repo.GetAttendance(studentID, todayDate)
	if err != nil {
		return nil, fmt.Errorf("failed to check attendance: %w", err)
	}

	var response CheckInResponse

	if existing == nil {
		// No attendance row today: insert atomically
		newAtt := &models.Attendance{
			StudentID:   studentID,
			Date:        todayDate,
			Status:      attendanceStatus,
			CheckInTime: &now,
			Source:      models.AttendanceSourceQR,
		}

		att, created, err := s.repo.CreateAttendanceIfAbsent(newAtt)
		if err != nil {
			return nil, fmt.Errorf("failed to create attendance: %w", err)
		}

		if created {
			// First scan today
			msg := fmt.Sprintf("Checked in successfully as %s", strings.ToUpper(attendanceStatus))
			response = CheckInResponse{
				Result:      models.ScanResultCheckedIn,
				Status:      attendanceStatus,
				CheckInTime: &now,
				Message:     msg,
				Student:     studentSummary,
			}
			s.triggerArrivalAlert(studentID, now)
			s.logScan(&studentID, scannedBy, models.ScanResultCheckedIn, tokenHint, now, userAgent)
		} else {
			// Race condition: another concurrent scan created the row
			msg := fmt.Sprintf("Already checked in at %s", formatTimeOnly(att.CheckInTime, s.cfg.Location))
			response = CheckInResponse{
				Result:      models.ScanResultAlreadyCheckedIn,
				Status:      att.Status,
				CheckInTime: att.CheckInTime,
				Message:     msg,
				Student:     studentSummary,
			}
			s.logScan(&studentID, scannedBy, models.ScanResultAlreadyCheckedIn, tokenHint, now, userAgent)
		}
	} else if existing.Status == models.AttendanceStatusAbsent {
		// Row exists with status 'absent' -> update atomically
		updated, err := s.repo.UpdateAbsentToPresent(existing.ID, attendanceStatus, now)
		if err != nil {
			return nil, fmt.Errorf("failed to update attendance from absent: %w", err)
		}

		if updated {
			msg := fmt.Sprintf("Attendance updated from absent to %s", strings.ToUpper(attendanceStatus))
			response = CheckInResponse{
				Result:      models.ScanResultUpdatedFromAbsent,
				Status:      attendanceStatus,
				CheckInTime: &now,
				Message:     msg,
				Student:     studentSummary,
			}
			s.triggerArrivalAlert(studentID, now)
			s.logScan(&studentID, scannedBy, models.ScanResultUpdatedFromAbsent, tokenHint, now, userAgent)
		} else {
			// Concurrent scan already updated it
			reloaded, _ := s.repo.GetAttendance(studentID, todayDate)
			var cTime *time.Time
			status := attendanceStatus
			if reloaded != nil {
				cTime = reloaded.CheckInTime
				status = reloaded.Status
			}
			response = CheckInResponse{
				Result:      models.ScanResultAlreadyCheckedIn,
				Status:      status,
				CheckInTime: cTime,
				Message:     fmt.Sprintf("Already checked in at %s", formatTimeOnly(cTime, s.cfg.Location)),
				Student:     studentSummary,
			}
			s.logScan(&studentID, scannedBy, models.ScanResultAlreadyCheckedIn, tokenHint, now, userAgent)
		}
	} else {
		// Already present or late
		msg := fmt.Sprintf("Already checked in at %s", formatTimeOnly(existing.CheckInTime, s.cfg.Location))
		response = CheckInResponse{
			Result:      models.ScanResultAlreadyCheckedIn,
			Status:      existing.Status,
			CheckInTime: existing.CheckInTime,
			Message:     msg,
			Student:     studentSummary,
		}
		s.logScan(&studentID, scannedBy, models.ScanResultAlreadyCheckedIn, tokenHint, now, userAgent)
	}

	// Update cooldown cache if cooldown > 0
	if s.cfg.ScanCooldownSeconds > 0 {
		s.cooldownMu.Lock()
		s.cooldowns[studentID] = cooldownEntry{
			response:  response,
			expiresAt: now.Add(time.Duration(s.cfg.ScanCooldownSeconds) * time.Second),
		}
		s.cooldownMu.Unlock()
	}

	return &response, nil
}

// RegenerateQR increments a student's card version, invalidating previously printed cards.
func (s *GateService) RegenerateQR(studentID uint, byUser uint) (*models.StudentQR, string, error) {
	student, err := s.repo.GetStudent(studentID)
	if err != nil {
		return nil, "", fmt.Errorf("student not found: %w", err)
	}

	sqr, err := s.repo.BumpQRVersion(student.ID, byUser)
	if err != nil {
		return nil, "", fmt.Errorf("failed to bump QR version: %w", err)
	}

	token, err := GenerateToken(student.ID, sqr.Version, s.cfg.QRSecret, s.cfg.QRPrefix)
	if err != nil {
		return nil, "", fmt.Errorf("failed to generate new QR token: %w", err)
	}

	return sqr, token, nil
}

// GetStudentToken retrieves the active signed QR token for a student.
func (s *GateService) GetStudentToken(studentID uint) (string, error) {
	student, err := s.repo.GetStudent(studentID)
	if err != nil {
		return "", fmt.Errorf("student not found: %w", err)
	}
	sqr, err := s.repo.GetOrCreateStudentQR(student.ID)
	if err != nil {
		return "", fmt.Errorf("failed to retrieve student QR: %w", err)
	}
	return GenerateToken(student.ID, sqr.Version, s.cfg.QRSecret, s.cfg.QRPrefix)
}

// TodaySummary computes counts and attendee listings for today in GateTZ.
func (s *GateService) TodaySummary(classID, sectionID uint, now time.Time) (*TodaySummaryResponse, error) {
	todayDate := s.cfg.TodayDate(now)

	students, err := s.repo.ListStudentsForCards(classID, sectionID)
	if err != nil {
		return nil, fmt.Errorf("failed to list students: %w", err)
	}

	attendances, err := s.repo.ListTodayCheckIns(todayDate, classID, sectionID)
	if err != nil {
		return nil, fmt.Errorf("failed to list attendances: %w", err)
	}

	attMap := make(map[uint]models.Attendance)
	for _, a := range attendances {
		attMap[a.StudentID] = a
	}

	var presentCount int64
	var lateCount int64
	var notArrivedCount int64
	var items []TodaySummaryItem

	for _, st := range students {
		name := ""
		if st.User != nil {
			name = st.User.Name
		}
		cName := ""
		if st.Class != nil {
			cName = st.Class.Name
		}
		sName := ""
		if st.Section != nil {
			sName = st.Section.Name
		}

		if att, exists := attMap[st.ID]; exists {
			switch att.Status {
			case models.AttendanceStatusPresent:
				presentCount++
				items = append(items, TodaySummaryItem{
					StudentID:   st.ID,
					Name:        name,
					Roll:        st.RollNumber,
					ClassName:   cName,
					Section:     sName,
					Photo:       st.Photo,
					Status:      models.AttendanceStatusPresent,
					CheckInTime: att.CheckInTime,
				})
			case models.AttendanceStatusLate:
				lateCount++
				items = append(items, TodaySummaryItem{
					StudentID:   st.ID,
					Name:        name,
					Roll:        st.RollNumber,
					ClassName:   cName,
					Section:     sName,
					Photo:       st.Photo,
					Status:      models.AttendanceStatusLate,
					CheckInTime: att.CheckInTime,
				})
			default:
				notArrivedCount++
				items = append(items, TodaySummaryItem{
					StudentID: st.ID,
					Name:      name,
					Roll:      st.RollNumber,
					ClassName: cName,
					Section:   sName,
					Photo:     st.Photo,
					Status:    "not_arrived",
				})
			}
		} else {
			notArrivedCount++
			items = append(items, TodaySummaryItem{
				StudentID: st.ID,
				Name:      name,
				Roll:      st.RollNumber,
				ClassName: cName,
				Section:   sName,
				Photo:     st.Photo,
				Status:    "not_arrived",
			})
		}
	}

	return &TodaySummaryResponse{
		Date:       todayDate.Format("2006-01-02"),
		Total:      int64(len(students)),
		Present:    presentCount,
		Late:       lateCount,
		NotArrived: notArrivedCount,
		List:       items,
	}, nil
}

// GetLookups returns class/section options for card generation and dashboard filters.
func (s *GateService) GetLookups() ([]ClassLookupOption, error) {
	return s.repo.GetClassLookups()
}

// GetStudentByUserID returns a student by their linked user ID.
func (s *GateService) GetStudentByUserID(userID uint) (*models.Student, error) {
	return s.repo.GetStudentByUserID(userID)
}

// GetStudent returns a student by ID.
func (s *GateService) GetStudent(studentID uint) (*models.Student, error) {
	return s.repo.GetStudent(studentID)
}

// GetRepo returns the underlying GateRepository.
func (s *GateService) GetRepo() GateRepository {
	return s.repo
}

// GetConfig returns the GateConfig.
func (s *GateService) GetConfig() GateConfig {
	return s.cfg
}

// GetOrCreateStudentQR retrieves or initializes the StudentQR for a student.
func (s *GateService) GetOrCreateStudentQR(studentID uint) (*models.StudentQR, error) {
	return s.repo.GetOrCreateStudentQR(studentID)
}

// ListStudentsForCards lists active students matching class and section filters.
func (s *GateService) ListStudentsForCards(classID, sectionID uint) ([]models.Student, error) {
	return s.repo.ListStudentsForCards(classID, sectionID)
}

func (s *GateService) triggerArrivalAlert(studentID uint, arrivedAt time.Time) {
	if s.alertFn == nil {
		return
	}
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[Gate] Panic recovered in arrival alert dispatch: %v\n", r)
		}
	}()

	db := s.repo.GetDB()
	if err := s.alertFn(db, studentID, arrivedAt); err != nil {
		log.Printf("[Gate] Warning: Failed to dispatch arrival alert for student %d: %v\n", studentID, err)
	}
}

func (s *GateService) logScan(studentID *uint, scannedBy uint, result, hint string, scannedAt time.Time, userAgent string) {
	scanLog := &models.GateScanLog{
		StudentID: studentID,
		ScannedBy: scannedBy,
		Result:    result,
		TokenHint: hint,
		ScannedAt: scannedAt,
		UserAgent: userAgent,
	}
	_ = s.repo.CreateScanLog(scanLog)
}

func formatTimeOnly(t *time.Time, loc *time.Location) string {
	if t == nil {
		return "-"
	}
	return t.In(loc).Format("03:04:05 PM")
}
