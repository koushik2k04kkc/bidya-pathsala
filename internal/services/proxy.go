package services

import (
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/user/vidya-pathsala/internal/models"
	"gorm.io/gorm"
)

type ProxyService struct {
	db *gorm.DB
}

type AutoAssignRequest struct {
	AbsentTeacherID uint
	ClassID         *uint
	SubjectID       *uint
	ProxyDate       time.Time
	PeriodNumber    int
	Reason          string
	CreatedBy       uint
}

type TeacherWorkload struct {
	Teacher         models.Teacher
	MonthExtraCount int
	TotalExtraCount int
}

type ProxyOverview struct {
	Assignments      []models.ProxyAssignment
	Notifications    []models.ProxyNotification
	Teachers         []models.Teacher
	Classes          []models.Class
	Subjects         []models.Subject
	TeacherWorkloads []TeacherWorkload
}

func NewProxyService(db *gorm.DB) *ProxyService {
	return &ProxyService{db: db}
}

func teacherDisplayName(t models.Teacher) string {
	if t.User != nil && t.User.Name != "" {
		return t.User.Name
	}
	return fmt.Sprintf("Teacher #%d", t.ID)
}

func (s *ProxyService) getExtraClassCounts(refDate time.Time) (monthCounts map[uint]int, totalCounts map[uint]int, err error) {
	monthCounts = make(map[uint]int)
	totalCounts = make(map[uint]int)

	type countRow struct {
		ProxyTeacherID uint
		Count          int
	}

	var totalRows []countRow
	if err := s.db.Model(&models.ProxyAssignment{}).
		Select("proxy_teacher_id, COUNT(*) AS count").
		Where("status != ?", models.ProxyStatusCancelled).
		Group("proxy_teacher_id").
		Scan(&totalRows).Error; err != nil {
		return nil, nil, err
	}
	for _, r := range totalRows {
		totalCounts[r.ProxyTeacherID] = r.Count
	}

	startMonth := time.Date(refDate.Year(), refDate.Month(), 1, 0, 0, 0, 0, refDate.Location())
	nextMonth := startMonth.AddDate(0, 1, 0)

	var monthRows []countRow
	if err := s.db.Model(&models.ProxyAssignment{}).
		Select("proxy_teacher_id, COUNT(*) AS count").
		Where("proxy_date >= ? AND proxy_date < ? AND status != ?", startMonth, nextMonth, models.ProxyStatusCancelled).
		Group("proxy_teacher_id").
		Scan(&monthRows).Error; err != nil {
		return nil, nil, err
	}
	for _, r := range monthRows {
		monthCounts[r.ProxyTeacherID] = r.Count
	}

	return monthCounts, totalCounts, nil
}

func (s *ProxyService) FindAvailableProxyTeacher(proxyDate time.Time, period int, absentTeacherID uint) (*models.Teacher, error) {
	var teachers []models.Teacher
	if err := s.db.Preload("User").Order("id ASC").Find(&teachers).Error; err != nil {
		return nil, err
	}
	if len(teachers) == 0 {
		return nil, errors.New("no teachers available in system")
	}

	var busyIDs []uint
	startDay := time.Date(proxyDate.Year(), proxyDate.Month(), proxyDate.Day(), 0, 0, 0, 0, proxyDate.Location())
	endDay := startDay.Add(24 * time.Hour)

	err := s.db.Model(&models.ProxyAssignment{}).
		Where("proxy_date >= ? AND proxy_date < ? AND period_number = ? AND status != ?",
			startDay, endDay, period, models.ProxyStatusCancelled).
		Pluck("proxy_teacher_id", &busyIDs).Error
	if err != nil {
		return nil, err
	}

	busyMap := make(map[uint]bool, len(busyIDs)+1)
	busyMap[absentTeacherID] = true
	for _, id := range busyIDs {
		busyMap[id] = true
	}

	monthCounts, totalCounts, err := s.getExtraClassCounts(proxyDate)
	if err != nil {
		return nil, err
	}

	var candidates []TeacherWorkload
	for i := range teachers {
		if !busyMap[teachers[i].ID] {
			candidates = append(candidates, TeacherWorkload{
				Teacher:         teachers[i],
				MonthExtraCount: monthCounts[teachers[i].ID],
				TotalExtraCount: totalCounts[teachers[i].ID],
			})
		}
	}

	if len(candidates) == 0 {
		return nil, errors.New("no free teacher available for this period")
	}

	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].MonthExtraCount != candidates[j].MonthExtraCount {
			return candidates[i].MonthExtraCount < candidates[j].MonthExtraCount
		}
		if candidates[i].TotalExtraCount != candidates[j].TotalExtraCount {
			return candidates[i].TotalExtraCount < candidates[j].TotalExtraCount
		}
		return candidates[i].Teacher.ID < candidates[j].Teacher.ID
	})

	chosen := candidates[0].Teacher
	return &chosen, nil
}

func (s *ProxyService) AutoAssignProxy(req AutoAssignRequest) (*models.ProxyAssignment, error) {
	if req.AbsentTeacherID == 0 {
		return nil, errors.New("absent teacher is required")
	}
	if req.PeriodNumber < 1 || req.PeriodNumber > 10 {
		return nil, errors.New("period number must be between 1 and 10")
	}

	var absentTeacher models.Teacher
	if err := s.db.Preload("User").First(&absentTeacher, req.AbsentTeacherID).Error; err != nil {
		return nil, errors.New("absent teacher not found")
	}

	proxyTeacher, err := s.FindAvailableProxyTeacher(req.ProxyDate, req.PeriodNumber, req.AbsentTeacherID)
	if err != nil {
		return nil, err
	}

	now := time.Now()
	assignment := &models.ProxyAssignment{
		AbsentTeacherID: req.AbsentTeacherID,
		ProxyTeacherID:  proxyTeacher.ID,
		ClassID:         req.ClassID,
		SubjectID:       req.SubjectID,
		ProxyDate:       req.ProxyDate,
		PeriodNumber:    req.PeriodNumber,
		Reason:          req.Reason,
		Status:          models.ProxyStatusNotified,
		NotifiedAt:      &now,
		CreatedBy:       req.CreatedBy,
	}

	if err := s.db.Create(assignment).Error; err != nil {
		return nil, err
	}

	msg := fmt.Sprintf("Proxy assigned: %s will cover Period %d on %s (Absent: %s).",
		teacherDisplayName(*proxyTeacher), req.PeriodNumber, req.ProxyDate.Format("2006-01-02"), teacherDisplayName(absentTeacher))

	notif := models.ProxyNotification{
		ProxyAssignmentID: assignment.ID,
		RecipientID:       proxyTeacher.ID,
		RecipientRole:     "proxy_teacher",
		Channel:           "in_app",
		Message:           msg,
	}
	_ = s.db.Create(&notif).Error

	return assignment, nil
}

func (s *ProxyService) GetOverview(dateFilter string) (*ProxyOverview, error) {
	overview := &ProxyOverview{}

	refDate := time.Now()
	query := s.db.Model(&models.ProxyAssignment{}).Order("proxy_date DESC, period_number ASC, id DESC")
	if dateFilter != "" {
		if parsed, err := time.Parse("2006-01-02", dateFilter); err == nil {
			refDate = parsed
			startDay := time.Date(parsed.Year(), parsed.Month(), parsed.Day(), 0, 0, 0, 0, parsed.Location())
			endDay := startDay.Add(24 * time.Hour)
			query = query.Where("proxy_date >= ? AND proxy_date < ?", startDay, endDay)
		}
	}

	if err := query.Find(&overview.Assignments).Error; err != nil {
		return nil, err
	}
	if err := s.db.Order("id DESC").Limit(25).Find(&overview.Notifications).Error; err != nil {
		return nil, err
	}
	_ = s.db.Preload("User").Order("id ASC").Find(&overview.Teachers).Error
	_ = s.db.Order("id ASC").Find(&overview.Classes).Error
	_ = s.db.Order("id ASC").Find(&overview.Subjects).Error

	monthCounts, totalCounts, err := s.getExtraClassCounts(refDate)
	if err == nil {
		for _, t := range overview.Teachers {
			overview.TeacherWorkloads = append(overview.TeacherWorkloads, TeacherWorkload{
				Teacher:         t,
				MonthExtraCount: monthCounts[t.ID],
				TotalExtraCount: totalCounts[t.ID],
			})
		}
	}

	return overview, nil
}

func (s *ProxyService) CancelAssignment(id uint) error {
	res := s.db.Model(&models.ProxyAssignment{}).
		Where("id = ?", id).
		Update("status", models.ProxyStatusCancelled)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return errors.New("proxy assignment not found")
	}
	return nil
}

func (s *ProxyService) MarkNotificationRead(id uint) error {
	return s.db.Model(&models.ProxyNotification{}).
		Where("id = ?", id).
		Update("is_read", true).Error
}