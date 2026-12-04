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

type ScoredCandidate struct {
	Teacher         models.Teacher
	MatchScore      int
	MatchReason     string
	MonthExtraCount int
	TotalExtraCount int
}

type AutoAssignResult struct {
	Assignment    *models.ProxyAssignment
	TopCandidates []ScoredCandidate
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

	activeStatuses := []string{
		models.ProxyStatusAssigned,
		models.ProxyStatusPending,
		models.ProxyStatusNotified,
		models.ProxyStatusAccepted,
	}

	var totalRows []countRow
	if err := s.db.Model(&models.ProxyAssignment{}).
		Select("proxy_teacher_id, COUNT(*) AS count").
		Where("status IN ?", activeStatuses).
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
		Where("proxy_date >= ? AND proxy_date < ? AND status IN ?", startMonth, nextMonth, activeStatuses).
		Group("proxy_teacher_id").
		Scan(&monthRows).Error; err != nil {
		return nil, nil, err
	}
	for _, r := range monthRows {
		monthCounts[r.ProxyTeacherID] = r.Count
	}

	return monthCounts, totalCounts, nil
}

func (s *ProxyService) teacherMatchesSubject(teacherID uint, subjectID *uint) bool {
	if subjectID == nil || *subjectID == 0 {
		return false
	}
	var count int64
	s.db.Model(&models.ProxyAssignment{}).
		Where("proxy_teacher_id = ? AND subject_id = ? AND status = ?", teacherID, *subjectID, models.ProxyStatusAccepted).
		Count(&count)
	return count > 0
}

func (s *ProxyService) FindRankedProxyCandidates(proxyDate time.Time, period int, absentTeacherID uint, subjectID *uint, excludeIDs []uint) ([]ScoredCandidate, error) {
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
		Where("proxy_date >= ? AND proxy_date < ? AND period_number = ? AND status NOT IN ?",
			startDay, endDay, period, []string{models.ProxyStatusCancelled, models.ProxyStatusDeclined}).
		Pluck("proxy_teacher_id", &busyIDs).Error
	if err != nil {
		return nil, err
	}

	blocked := make(map[uint]bool, len(busyIDs)+len(excludeIDs)+1)
	blocked[absentTeacherID] = true
	for _, id := range busyIDs {
		blocked[id] = true
	}
	for _, id := range excludeIDs {
		blocked[id] = true
	}

	monthCounts, totalCounts, err := s.getExtraClassCounts(proxyDate)
	if err != nil {
		return nil, err
	}

	var candidates []ScoredCandidate
	for i := range teachers {
		t := teachers[i]
		if blocked[t.ID] {
			continue
		}

		score := 20
		reason := "Free slot"

		if s.teacherMatchesSubject(t.ID, subjectID) {
			score += 50
			reason += " + Subject match"
		}

		workloadScore := 30 - (monthCounts[t.ID] * 5)
		if workloadScore < 0 {
			workloadScore = 0
		}
		score += workloadScore
		reason += fmt.Sprintf(" + %d proxies this month", monthCounts[t.ID])

		candidates = append(candidates, ScoredCandidate{
			Teacher:         t,
			MatchScore:      score,
			MatchReason:     reason,
			MonthExtraCount: monthCounts[t.ID],
			TotalExtraCount: totalCounts[t.ID],
		})
	}

	if len(candidates) == 0 {
		return nil, errors.New("no free teacher available for this period")
	}

	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].MatchScore != candidates[j].MatchScore {
			return candidates[i].MatchScore > candidates[j].MatchScore
		}
		if candidates[i].MonthExtraCount != candidates[j].MonthExtraCount {
			return candidates[i].MonthExtraCount < candidates[j].MonthExtraCount
		}
		return candidates[i].Teacher.ID < candidates[j].Teacher.ID
	})

	return candidates, nil
}

func (s *ProxyService) AutoAssignProxy(req AutoAssignRequest) (*AutoAssignResult, error) {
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

	candidates, err := s.FindRankedProxyCandidates(req.ProxyDate, req.PeriodNumber, req.AbsentTeacherID, req.SubjectID, nil)
	if err != nil {
		return nil, err
	}

	best := candidates[0]
	now := time.Now()
	assignment := &models.ProxyAssignment{
		AbsentTeacherID: req.AbsentTeacherID,
		ProxyTeacherID:  best.Teacher.ID,
		ClassID:         req.ClassID,
		SubjectID:       req.SubjectID,
		ProxyDate:       req.ProxyDate,
		PeriodNumber:    req.PeriodNumber,
		Reason:          req.Reason,
		Status:          models.ProxyStatusPending,
		MatchScore:      best.MatchScore,
		MatchReason:     best.MatchReason,
		NotifiedAt:      &now,
		CreatedBy:       req.CreatedBy,
	}

	if err := s.db.Create(assignment).Error; err != nil {
		return nil, err
	}

	msg := fmt.Sprintf("Proxy request (%d%% match): %s, please cover Period %d on %s (Absent: %s).",
		best.MatchScore, teacherDisplayName(best.Teacher), req.PeriodNumber, req.ProxyDate.Format("2006-01-02"), teacherDisplayName(absentTeacher))

	_ = s.db.Create(&models.ProxyNotification{
		ProxyAssignmentID: assignment.ID,
		RecipientID:       best.Teacher.ID,
		RecipientRole:     "proxy_teacher",
		Channel:           "in_app",
		Message:           msg,
	}).Error

	topN := candidates
	if len(topN) > 3 {
		topN = topN[:3]
	}

	return &AutoAssignResult{
		Assignment:    assignment,
		TopCandidates: topN,
	}, nil
}

func (s *ProxyService) RespondToProxy(assignmentID uint, action string) (*models.ProxyAssignment, error) {
	var current models.ProxyAssignment
	if err := s.db.First(&current, assignmentID).Error; err != nil {
		return nil, errors.New("proxy assignment not found")
	}

	if action == "accept" {
		if err := s.db.Model(&current).Update("status", models.ProxyStatusAccepted).Error; err != nil {
			return nil, err
		}
		current.Status = models.ProxyStatusAccepted

		_ = s.db.Create(&models.ProxyNotification{
			ProxyAssignmentID: current.ID,
			RecipientID:       current.AbsentTeacherID,
			RecipientRole:     "absent_teacher",
			Channel:           "in_app",
			Message:           fmt.Sprintf("Proxy confirmed for Period %d on %s.", current.PeriodNumber, current.ProxyDate.Format("2006-01-02")),
		}).Error

		return &current, nil
	}

	if action != "decline" {
		return nil, errors.New("invalid action: must be accept or decline")
	}

	if err := s.db.Model(&current).Update("status", models.ProxyStatusDeclined).Error; err != nil {
		return nil, err
	}

	startDay := time.Date(current.ProxyDate.Year(), current.ProxyDate.Month(), current.ProxyDate.Day(), 0, 0, 0, 0, current.ProxyDate.Location())
	endDay := startDay.Add(24 * time.Hour)

	var declinedIDs []uint
	_ = s.db.Model(&models.ProxyAssignment{}).
		Where("absent_teacher_id = ? AND proxy_date >= ? AND proxy_date < ? AND period_number = ? AND status = ?",
			current.AbsentTeacherID, startDay, endDay, current.PeriodNumber, models.ProxyStatusDeclined).
		Pluck("proxy_teacher_id", &declinedIDs).Error

	// Tier 1 Fallback: Next best teacher
	candidates, err := s.FindRankedProxyCandidates(current.ProxyDate, current.PeriodNumber, current.AbsentTeacherID, current.SubjectID, declinedIDs)
	if err == nil && len(candidates) > 0 {
		nextBest := candidates[0]
		now := time.Now()
		nextAssignment := &models.ProxyAssignment{
			AbsentTeacherID: current.AbsentTeacherID,
			ProxyTeacherID:  nextBest.Teacher.ID,
			ClassID:         current.ClassID,
			SubjectID:       current.SubjectID,
			ProxyDate:       current.ProxyDate,
			PeriodNumber:    current.PeriodNumber,
			Reason:          current.Reason,
			Status:          models.ProxyStatusPending,
			MatchScore:      nextBest.MatchScore,
			MatchReason:     "Auto-fallback: " + nextBest.MatchReason,
			NotifiedAt:      &now,
			CreatedBy:       current.CreatedBy,
		}
		if err := s.db.Create(nextAssignment).Error; err != nil {
			return nil, err
		}

		_ = s.db.Create(&models.ProxyNotification{
			ProxyAssignmentID: nextAssignment.ID,
			RecipientID:       nextBest.Teacher.ID,
			RecipientRole:     "proxy_teacher",
			Channel:           "in_app",
			Message:           fmt.Sprintf("Auto-fallback proxy request (%d%% match) for Period %d on %s.", nextBest.MatchScore, current.PeriodNumber, current.ProxyDate.Format("2006-01-02")),
		}).Error

		return nextAssignment, nil
	}

	// Tier 2 Fallback: Auto Section Merge
	var mergeTarget models.Class
	mergeQuery := s.db.Model(&models.Class{}).Order("id ASC")
	if current.ClassID != nil {
		mergeQuery = mergeQuery.Where("id != ?", *current.ClassID)
	}
	if err := mergeQuery.First(&mergeTarget).Error; err == nil {
		targetID := mergeTarget.ID
		_ = s.db.Model(&current).Updates(map[string]interface{}{
			"status":               models.ProxyStatusMerged,
			"merged_with_class_id": &targetID,
			"match_reason":         fmt.Sprintf("All teachers declined; auto-merged with Class #%d", targetID),
		}).Error
		current.Status = models.ProxyStatusMerged
		current.MergedWithClassID = &targetID

		_ = s.db.Create(&models.ProxyNotification{
			ProxyAssignmentID: current.ID,
			RecipientID:       current.CreatedBy,
			RecipientRole:     "admin",
			Channel:           "in_app",
			Message:           fmt.Sprintf("Auto Section Merge: Period %d on %s merged with Class #%d (all free teachers declined).", current.PeriodNumber, current.ProxyDate.Format("2006-01-02"), targetID),
		}).Error

		return &current, nil
	}

	// Tier 3 Fallback: Escalate to Admin
	_ = s.db.Model(&current).Updates(map[string]interface{}{
		"status":       models.ProxyStatusEscalated,
		"match_reason": "All teachers declined and no section available to merge",
	}).Error
	current.Status = models.ProxyStatusEscalated

	_ = s.db.Create(&models.ProxyNotification{
		ProxyAssignmentID: current.ID,
		RecipientID:       current.CreatedBy,
		RecipientRole:     "admin",
		Channel:           "in_app",
		Message:           fmt.Sprintf("URGENT: Period %d on %s needs manual action (all teachers declined).", current.PeriodNumber, current.ProxyDate.Format("2006-01-02")),
	}).Error

	return &current, nil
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