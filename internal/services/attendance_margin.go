package services

import (
	"errors"
	"math"
	"time"

	"github.com/user/vidya-pathsala/internal/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type AttendanceMarginResult struct {
	StudentID      uint    `json:"student_id"`
	StudentName    string  `json:"student_name"`
	RollNumber     string  `json:"roll_number"`
	TotalClasses   int     `json:"total_classes"`
	PresentCount   int     `json:"present_count"`
	LateCount      int     `json:"late_count"`
	AbsentCount    int     `json:"absent_count"`
	AttendedCount  int     `json:"attended_count"`
	CurrentPercent float64 `json:"current_percent"`
	TargetPercent  float64 `json:"target_percent"`
	Status         string  `json:"status"` // "safe", "warning", "danger", "no_data"
	CanBunk        int     `json:"can_bunk"`
	MustAttend     int     `json:"must_attend"`
	Advice         string  `json:"advice"`
}

// ComputeMargin calculates bunkable classes or required consecutive classes for a given target %.
func ComputeMargin(total, attended int, targetPercent float64) (currentPct float64, canBunk int, mustAttend int, status string) {
	if targetPercent <= 0 || targetPercent >= 100 {
		targetPercent = 75.0
	}
	if total <= 0 {
		return 0, 0, 0, "no_data"
	}

	currentPct = math.Round((float64(attended)/float64(total))*10000) / 100

	if currentPct >= targetPercent {
		bunk := int(math.Floor((100.0*float64(attended))/targetPercent - float64(total)))
		if bunk < 0 {
			bunk = 0
		}
		if bunk == 0 {
			return currentPct, 0, 0, "warning"
		}
		return currentPct, bunk, 0, "safe"
	}

	needed := int(math.Ceil((targetPercent*float64(total) - 100.0*float64(attended)) / (100.0 - targetPercent)))
	if needed < 0 {
		needed = 0
	}
	return currentPct, 0, needed, "danger"
}

// GetStudentAttendanceMargin fetches a student's attendance records and calculates their margin.
func GetStudentAttendanceMargin(db *gorm.DB, studentID uint, targetPercent float64) (*AttendanceMarginResult, error) {
	if targetPercent <= 0 || targetPercent >= 100 {
		targetPercent = 75.0
	}

	var student models.Student
	if err := db.Preload("User").First(&student, studentID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("student not found")
		}
		return nil, err
	}

	var records []models.Attendance
	if err := db.Where("student_id = ?", studentID).Find(&records).Error; err != nil {
		return nil, err
	}

	var present, late, absent int
	for _, r := range records {
		switch r.Status {
		case models.AttendanceStatusPresent:
			present++
		case models.AttendanceStatusLate:
			late++
		case models.AttendanceStatusAbsent:
			absent++
		}
	}

	total := present + late + absent
	attended := present + late
	currentPct, canBunk, mustAttend, status := ComputeMargin(total, attended, targetPercent)

	name := ""
	if student.User != nil {
		name = student.User.Name
	}

	result := &AttendanceMarginResult{
		StudentID:      student.ID,
		StudentName:    name,
		RollNumber:     student.RollNumber,
		TotalClasses:   total,
		PresentCount:   present,
		LateCount:      late,
		AbsentCount:    absent,
		AttendedCount:  attended,
		CurrentPercent: currentPct,
		TargetPercent:  targetPercent,
		Status:         status,
		CanBunk:        canBunk,
		MustAttend:     mustAttend,
	}

	switch status {
	case "no_data":
		result.Advice = "No attendance records found yet."
	case "safe":
		result.Advice = "You are safely above the threshold."
	case "warning":
		result.Advice = "You are right on the edge—don't miss the next class."
	case "danger":
		result.Advice = "Attendance is below target. Attend consecutive classes to recover."
	}

	return result, nil
}

// MarkDailyAttendance inserts or updates a student's attendance for a specific date.
func MarkDailyAttendance(db *gorm.DB, studentID uint, date time.Time, status string) (*models.Attendance, error) {
	if status != models.AttendanceStatusPresent &&
		status != models.AttendanceStatusAbsent &&
		status != models.AttendanceStatusLate {
		return nil, errors.New("invalid status: must be present, absent, or late")
	}

	normalizedDate := time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, time.UTC)
	now := time.Now()

	record := models.Attendance{
		StudentID:   studentID,
		Date:        normalizedDate,
		Status:      status,
		CheckInTime: &now,
		Source:      models.AttendanceSourceManual,
	}

	err := db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "student_id"}, {Name: "date"}},
		DoUpdates: clause.AssignmentColumns([]string{"status", "check_in_time", "updated_at"}),
	}).Create(&record).Error

	if err != nil {
		return nil, err
	}
	return &record, nil
}