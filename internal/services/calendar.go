package services

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/user/vidya-pathsala/internal/models"
	"gorm.io/gorm"
)

type UnifiedCalendarItem struct {
	ID          string `json:"id"`           // e.g. "ev-5", "exam-2", "hol-2026-12-16"
	RawID       uint   `json:"raw_id"`       // DB ID for custom events (0 for holiday/exam)
	Title       string `json:"title"`
	Description string `json:"description"`
	Category    string `json:"category"`     // vacation|final_exam|class_test|quiz|assignment|event
	Date        string `json:"date"`         // YYYY-MM-DD
	EndDate     string `json:"end_date,omitempty"`
	Source      string `json:"source"`       // "custom" | "exam" | "holiday"
	Editable    bool   `json:"editable"`
	ClassID     *uint  `json:"class_id,omitempty"`
}

type UnifiedCalendarResponse struct {
	Year      int                   `json:"year"`
	Month     int                   `json:"month"` // 0 means full year
	Events    []UnifiedCalendarItem `json:"events"`
	HeavyDays map[string]int        `json:"heavy_days"` // date -> count of academic deadlines/exams
}

var validCategories = map[string]bool{
	models.CalendarCategoryVacation:   true,
	models.CalendarCategoryFinalExam:  true,
	models.CalendarCategoryClassTest:  true,
	models.CalendarCategoryQuiz:       true,
	models.CalendarCategoryAssignment: true,
	models.CalendarCategoryEvent:      true,
}

func IsValidCalendarCategory(cat string) bool {
	return validCategories[cat]
}

// GetUnifiedCalendar merges custom events, Exam records, and Bangladesh govt holidays.
func GetUnifiedCalendar(db *gorm.DB, year, month int, category string) (*UnifiedCalendarResponse, error) {
	if year <= 0 {
		year = time.Now().Year()
	}

	var startDate, endDate time.Time
	if month >= 1 && month <= 12 {
		startDate = time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.UTC)
		endDate = startDate.AddDate(0, 1, -1)
	} else {
		month = 0
		startDate = time.Date(year, time.January, 1, 0, 0, 0, 0, time.UTC)
		endDate = time.Date(year, time.December, 31, 0, 0, 0, 0, time.UTC)
	}

	items := make([]UnifiedCalendarItem, 0)

	// 1. Custom CalendarEvents from DB
	var customEvents []models.CalendarEvent
	if err := db.Where("event_date >= ? AND event_date <= ?", startDate, endDate).
		Order("event_date ASC").Find(&customEvents).Error; err != nil {
		return nil, err
	}
	for _, ev := range customEvents {
		endStr := ""
		if ev.EndDate != nil {
			endStr = ev.EndDate.Format("2006-01-02")
		}
		items = append(items, UnifiedCalendarItem{
			ID:          fmt.Sprintf("ev-%d", ev.ID),
			RawID:       ev.ID,
			Title:       ev.Title,
			Description: ev.Description,
			Category:    ev.Category,
			Date:        ev.EventDate.Format("2006-01-02"),
			EndDate:     endStr,
			Source:      "custom",
			Editable:    true,
			ClassID:     ev.ClassID,
		})
	}

	// 2. Auto-merge Exams from DB
	var exams []models.Exam
	if err := db.Where("start_date IS NOT NULL AND start_date >= ? AND start_date <= ?", startDate, endDate).
		Order("start_date ASC").Find(&exams).Error; err == nil {
		for _, ex := range exams {
			cat := models.CalendarCategoryFinalExam
			if ex.Type == models.ExamTypeClassTest {
				cat = models.CalendarCategoryClassTest
			}
			endStr := ""
			if ex.EndDate != nil {
				endStr = ex.EndDate.Format("2006-01-02")
			}
			cid := ex.ClassID
			items = append(items, UnifiedCalendarItem{
				ID:          fmt.Sprintf("exam-%d", ex.ID),
				RawID:       0,
				Title:       ex.Name,
				Description: fmt.Sprintf("Scheduled %s exam (Session %s)", ex.Type, ex.Session),
				Category:    cat,
				Date:        ex.StartDate.Format("2006-01-02"),
				EndDate:     endStr,
				Source:      "exam",
				Editable:    false,
				ClassID:     &cid,
			})
		}
	}

	// 3. Pre-loaded Bangladesh Govt. Holidays for the year
	for _, hol := range getBangladeshHolidays(year) {
		holDate, err := time.Parse("2006-01-02", hol.Date)
		if err != nil {
			continue
		}
		if holDate.Before(startDate) || holDate.After(endDate) {
			continue
		}
		items = append(items, hol)
	}

	// Filter by category if requested
	if category != "" && category != "all" {
		filtered := make([]UnifiedCalendarItem, 0, len(items))
		for _, it := range items {
			if it.Category == category {
				filtered = append(filtered, it)
			}
		}
		items = filtered
	}

	// Sort chronologically
	sort.Slice(items, func(i, j int) bool {
		if items[i].Date == items[j].Date {
			return items[i].Title < items[j].Title
		}
		return items[i].Date < items[j].Date
	})

	// Detect Heavy Days (2+ academic deadlines/exams on the same day)
	workload := make(map[string]int)
	for _, it := range items {
		if it.Category == models.CalendarCategoryFinalExam ||
			it.Category == models.CalendarCategoryClassTest ||
			it.Category == models.CalendarCategoryQuiz ||
			it.Category == models.CalendarCategoryAssignment {
			workload[it.Date]++
		}
	}
	heavyDays := make(map[string]int)
	for d, count := range workload {
		if count >= 2 {
			heavyDays[d] = count
		}
	}

	return &UnifiedCalendarResponse{
		Year:      year,
		Month:     month,
		Events:    items,
		HeavyDays: heavyDays,
	}, nil
}

func CreateCalendarEvent(db *gorm.DB, ev *models.CalendarEvent) error {
	if strings.TrimSpace(ev.Title) == "" {
		return errors.New("title is required")
	}
	if !IsValidCalendarCategory(ev.Category) {
		return errors.New("invalid category")
	}
	return db.Create(ev).Error
}

func UpdateCalendarEvent(db *gorm.DB, id uint, title, description, category string, eventDate time.Time, endDate *time.Time) (*models.CalendarEvent, error) {
	var ev models.CalendarEvent
	if err := db.First(&ev, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("event not found")
		}
		return nil, err
	}
	if strings.TrimSpace(title) != "" {
		ev.Title = title
	}
	ev.Description = description
	if category != "" {
		if !IsValidCalendarCategory(category) {
			return nil, errors.New("invalid category")
		}
		ev.Category = category
	}
	ev.EventDate = eventDate
	ev.EndDate = endDate

	if err := db.Save(&ev).Error; err != nil {
		return nil, err
	}
	return &ev, nil
}

func DeleteCalendarEvent(db *gorm.DB, id uint) error {
	res := db.Delete(&models.CalendarEvent{}, id)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return errors.New("event not found")
	}
	return nil
}

// BuildICSExport generates a standard .ics calendar string for Google/Apple Calendar import.
func BuildICSExport(items []UnifiedCalendarItem) string {
	var b strings.Builder
	b.WriteString("BEGIN:VCALENDAR\r\n")
	b.WriteString("VERSION:2.0\r\n")
	b.WriteString("PRODID:-//Bidya Pathsala//Unified Academic Calendar//EN\r\n")
	for _, it := range items {
		d, err := time.Parse("2006-01-02", it.Date)
		if err != nil {
			continue
		}
		dtStart := d.Format("20060102")
		dtEnd := d.AddDate(0, 0, 1).Format("20060102")
		b.WriteString("BEGIN:VEVENT\r\n")
		b.WriteString(fmt.Sprintf("UID:%s@bidyapathsala\r\n", it.ID))
		b.WriteString(fmt.Sprintf("DTSTART;VALUE=DATE:%s\r\n", dtStart))
		b.WriteString(fmt.Sprintf("DTEND;VALUE=DATE:%s\r\n", dtEnd))
		b.WriteString(fmt.Sprintf("SUMMARY:[%s] %s\r\n", strings.ToUpper(it.Category), it.Title))
		if it.Description != "" {
			b.WriteString(fmt.Sprintf("DESCRIPTION:%s\r\n", strings.ReplaceAll(it.Description, "\n", " ")))
		}
		b.WriteString("END:VEVENT\r\n")
	}
	b.WriteString("END:VCALENDAR\r\n")
	return b.String()
}

func getBangladeshHolidays(year int) []UnifiedCalendarItem {
	fixed := []struct {
		md    string
		title string
		desc  string
	}{
		{"02-21", "Shaheed Day & Int'l Mother Language Day", "Bangladesh Public Holiday"},
		{"03-26", "Independence & National Day", "Bangladesh Public Holiday"},
		{"04-14", "Pahela Baishakh (Bengali New Year)", "Bangladesh Public Holiday"},
		{"05-01", "May Day (International Workers' Day)", "Bangladesh Public Holiday"},
		{"08-05", "July Mass Uprising Day", "Bangladesh Public Holiday"},
		{"12-16", "Victory Day (Bijoy Dibosh)", "Bangladesh Public Holiday"},
		{"12-25", "Christmas Day", "Bangladesh Public Holiday"},
	}

	out := make([]UnifiedCalendarItem, 0, len(fixed))
	for _, h := range fixed {
		dateStr := fmt.Sprintf("%d-%s", year, h.md)
		out = append(out, UnifiedCalendarItem{
			ID:          "hol-" + dateStr,
			RawID:       0,
			Title:       h.title,
			Description: h.desc,
			Category:    models.CalendarCategoryVacation,
			Date:        dateStr,
			Source:      "holiday",
			Editable:    false,
		})
	}
	return out
}