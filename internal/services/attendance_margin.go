package services

import (
	"encoding/json"
	"errors"
	"math"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/user/vidya-pathsala/internal/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type AttendanceHistoryItem struct {
	Date   string `json:"date"`
	Day    string `json:"day"`
	Status string `json:"status"`
	Source string `json:"source"`
}

type AttendanceMarginResult struct {
	StudentID            uint                    `json:"student_id"`
	StudentName          string                  `json:"student_name"`
	RollNumber           string                  `json:"roll_number"`
	TotalClasses         int                     `json:"total_classes"`
	PresentCount         int                     `json:"present_count"`
	LateCount            int                     `json:"late_count"`
	AbsentCount          int                     `json:"absent_count"`
	AttendedCount        int                     `json:"attended_count"`
	CurrentPercent       float64                 `json:"current_percent"`
	TargetPercent        float64                 `json:"target_percent"`
	Status               string                  `json:"status"` // "safe", "warning", "danger", "no_data"
	CanBunk              int                     `json:"can_bunk"`
	MustAttend           int                     `json:"must_attend"`
	RemainingWorkingDays int                     `json:"remaining_working_days"`
	FutureSafeBunks      int                     `json:"future_safe_bunks"`
	FutureMustAttend     int                     `json:"future_must_attend"`
	HasFaceRegistered    bool                    `json:"has_face_registered"`
	CheckedInToday       bool                    `json:"checked_in_today"`
	Advice               string                  `json:"advice"`
	History              []AttendanceHistoryItem `json:"history"`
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

// CountRemainingWorkingDays counts Sun-Thu working days from tomorrow until endDate.
func CountRemainingWorkingDays(endDate time.Time) int {
	now := time.Now()
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC).AddDate(0, 0, 1)
	end := time.Date(endDate.Year(), endDate.Month(), endDate.Day(), 0, 0, 0, 0, time.UTC)

	if end.Before(start) {
		return 0
	}

	days := 0
	for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
		wd := d.Weekday()
		if wd != time.Friday && wd != time.Saturday {
			days++
		}
	}
	return days
}

// GetStudentAttendanceMargin fetches attendance history and computes current + future margin.
func GetStudentAttendanceMargin(db *gorm.DB, studentID uint, targetPercent float64, endDate time.Time) (*AttendanceMarginResult, error) {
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
	if err := db.Where("student_id = ?", studentID).Order("date DESC").Find(&records).Error; err != nil {
		return nil, err
	}

	todayStr := time.Now().Format("2006-01-02")
	checkedInToday := false

	var present, late, absent int
	history := make([]AttendanceHistoryItem, 0, len(records))

	for _, r := range records {
		dateStr := r.Date.Format("2006-01-02")
		if dateStr == todayStr {
			checkedInToday = true
		}
		switch r.Status {
		case models.AttendanceStatusPresent:
			present++
		case models.AttendanceStatusLate:
			late++
		case models.AttendanceStatusAbsent:
			absent++
		}
		history = append(history, AttendanceHistoryItem{
			Date:   dateStr,
			Day:    r.Date.Weekday().String(),
			Status: r.Status,
			Source: r.Source,
		})
	}

	total := present + late + absent
	attended := present + late
	currentPct, canBunk, mustAttend, status := ComputeMargin(total, attended, targetPercent)

	remaining := CountRemainingWorkingDays(endDate)
	projectedTotal := total + remaining
	minRequired := int(math.Ceil((targetPercent / 100.0) * float64(projectedTotal)))
	futureMustAttend := minRequired - attended
	if futureMustAttend < 0 {
		futureMustAttend = 0
	}
	futureSafeBunks := remaining - futureMustAttend

	var faceCount int64
	db.Model(&models.StudentFace{}).Where("student_id = ?", studentID).Count(&faceCount)

	name := ""
	if student.User != nil {
		name = student.User.Name
	}

	result := &AttendanceMarginResult{
		StudentID:            student.ID,
		StudentName:          name,
		RollNumber:           student.RollNumber,
		TotalClasses:         total,
		PresentCount:         present,
		LateCount:            late,
		AbsentCount:          absent,
		AttendedCount:        attended,
		CurrentPercent:       currentPct,
		TargetPercent:        targetPercent,
		Status:               status,
		CanBunk:              canBunk,
		MustAttend:           mustAttend,
		RemainingWorkingDays: remaining,
		FutureSafeBunks:      futureSafeBunks,
		FutureMustAttend:     futureMustAttend,
		HasFaceRegistered:    faceCount > 0,
		CheckedInToday:       checkedInToday,
		History:              history,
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
func MarkDailyAttendance(db *gorm.DB, studentID uint, date time.Time, status, source string) (*models.Attendance, error) {
	if status != models.AttendanceStatusPresent &&
		status != models.AttendanceStatusAbsent &&
		status != models.AttendanceStatusLate {
		return nil, errors.New("invalid status: must be present, absent, or late")
	}
	if source == "" {
		source = models.AttendanceSourceManual
	}

	normalizedDate := time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, time.UTC)
	now := time.Now()

	record := models.Attendance{
		StudentID:   studentID,
		Date:        normalizedDate,
		Status:      status,
		CheckInTime: &now,
		Source:      source,
	}

	err := db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "student_id"}, {Name: "date"}},
		DoUpdates: clause.AssignmentColumns([]string{"status", "source", "check_in_time", "updated_at"}),
	}).Create(&record).Error

	if err != nil {
		return nil, err
	}
	return &record, nil
}

// HaversineDistance returns distance in meters between two coordinates.
func HaversineDistance(lat1, lon1, lat2, lon2 float64) float64 {
	const R = 6371000
	dLat := (lat2 - lat1) * math.Pi / 180
	dLon := (lon2 - lon1) * math.Pi / 180
	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(lat1*math.Pi/180)*math.Cos(lat2*math.Pi/180)*
			math.Sin(dLon/2)*math.Sin(dLon/2)
	c := 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
	return R * c
}

// VerifyLocationAndWiFi checks Geofencing (Haversine) and School Wi-Fi IP whitelist.
func VerifyLocationAndWiFi(lat, lng float64, clientIP string) (locOK bool, wifiOK bool, distMeters float64) {
	schoolLat := parseEnvFloat("SCHOOL_LAT", 24.9172)
	schoolLng := parseEnvFloat("SCHOOL_LNG", 91.8319)
	maxRadius := parseEnvFloat("SCHOOL_RADIUS_METERS", 500.0)

	distMeters = math.Round(HaversineDistance(lat, lng, schoolLat, schoolLng)*100) / 100
	locOK = distMeters <= maxRadius

	allowedRaw := os.Getenv("SCHOOL_ALLOWED_IPS")
	if allowedRaw == "" {
		allowedRaw = "127.0.0.1,::1,192.168.0.0/16"
	}

	ip := net.ParseIP(clientIP)
	for _, entry := range strings.Split(allowedRaw, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		if strings.Contains(entry, "/") {
			if _, cidr, err := net.ParseCIDR(entry); err == nil && ip != nil && cidr.Contains(ip) {
				wifiOK = true
				break
			}
		} else if clientIP == entry {
			wifiOK = true
			break
		}
	}

	return locOK, wifiOK, distMeters
}

// RegisterStudentFace saves or updates a student's 128-d face descriptor.
func RegisterStudentFace(db *gorm.DB, studentID uint, descriptor []float64) error {
	if len(descriptor) != 128 {
		return errors.New("face descriptor must contain 128 values")
	}
	raw, err := json.Marshal(descriptor)
	if err != nil {
		return err
	}

	face := models.StudentFace{
		StudentID:  studentID,
		Descriptor: string(raw),
	}
	return db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "student_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"descriptor", "updated_at"}),
	}).Create(&face).Error
}

// EuclideanDistance computes distance between two 128-d face descriptors.
func EuclideanDistance(a, b []float64) (float64, error) {
	if len(a) != len(b) || len(a) == 0 {
		return 0, errors.New("invalid face descriptor length")
	}
	var sum float64
	for i := range a {
		diff := a[i] - b[i]
		sum += diff * diff
	}
	return math.Sqrt(sum), nil
}

// VerifyAndCheckInFace runs all 3 checkpoints, blocks duplicate check-ins for today, and marks attendance present.
func VerifyAndCheckInFace(db *gorm.DB, studentID uint, descriptor []float64, lat, lng float64, clientIP string) (*models.Attendance, float64, error) {
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)

	var existingCount int64
	db.Model(&models.Attendance{}).Where("student_id = ? AND date = ?", studentID, today).Count(&existingCount)
	if existingCount > 0 {
		return nil, 0, errors.New("attendance already marked for today")
	}

	locOK, wifiOK, _ := VerifyLocationAndWiFi(lat, lng, clientIP)
	if !locOK {
		return nil, 0, errors.New("location check failed: you are outside school area")
	}
	if !wifiOK {
		return nil, 0, errors.New("network check failed: please connect to school Wi-Fi")
	}

	var stored models.StudentFace
	if err := db.Where("student_id = ?", studentID).First(&stored).Error; err != nil {
		return nil, 0, errors.New("face not registered yet")
	}

	var savedDesc []float64
	if err := json.Unmarshal([]byte(stored.Descriptor), &savedDesc); err != nil {
		return nil, 0, errors.New("corrupted face data in database")
	}

	dist, err := EuclideanDistance(savedDesc, descriptor)
	if err != nil {
		return nil, 0, err
	}
	if dist >= 0.50 {
		return nil, dist, errors.New("face did not match registered profile")
	}

	record, err := MarkDailyAttendance(db, studentID, now, models.AttendanceStatusPresent, models.AttendanceSourceFace)
	return record, math.Round(dist*1000) / 1000, err
}

func parseEnvFloat(key string, fallback float64) float64 {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	val, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return fallback
	}
	return val
}