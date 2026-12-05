package services

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/user/vidya-pathsala/internal/models"
)

// answerInBasicMode executes deterministic keyword intents backed by real role-scoped tools
// whenever ANTHROPIC_API_KEY is unset or the external API is temporarily unavailable.
func (s *ChatbotService) answerInBasicMode(role string, userID uint, message string) (string, []ChatSuggestion) {
	lower := strings.ToLower(strings.TrimSpace(message))
	const suffix = "\n\n(Note: AI mode is off — answered in basic mode from live school records.)"

	switch role {
	case models.RoleStudent:
		switch {
		case containsAny(lower, "margin", "bunk", "75%", "safe", "bang", "কয়টা", "ক্লাস"):
			raw, isErr := s.ExecuteChatbotTool(role, userID, "get_my_attendance_margin", nil)
			var m struct {
				CurrentPercent float64 `json:"current_percent"`
				CanBunk        int     `json:"can_bunk"`
				MustAttend     int     `json:"must_attend"`
				Advice         string  `json:"advice"`
			}
			if !isErr && json.Unmarshal([]byte(raw), &m) == nil {
				return fmt.Sprintf("Your current attendance is %.2f%%. Can safely miss: %d classes; must attend consecutively: %d. %s%s",
					m.CurrentPercent, m.CanBunk, m.MustAttend, m.Advice, suffix),
					[]ChatSuggestion{{Label: "Open Bunk Margin", Href: "/margin"}}
			}

		case containsAny(lower, "attend", "present", "absent", "hajira", "হাজিরা", "উপস্থিতি"):
			raw, isErr := s.ExecuteChatbotTool(role, userID, "get_my_attendance", map[string]interface{}{"period": "this_month"})
			var att ChatAttendanceStats
			if !isErr && json.Unmarshal([]byte(raw), &att) == nil {
				return fmt.Sprintf("This month: %d day(s) recorded — Present: %d, Late: %d, Absent: %d (Rate: %.2f%%).%s",
					att.TotalDays, att.PresentCount, att.LateCount, att.AbsentCount, att.RatePercent, suffix),
					[]ChatSuggestion{{Label: "Attendance Margin", Href: "/margin"}, {Label: "Study Streaks", Href: "/achievements"}}
			}

		case containsAny(lower, "fee", "due", "pay", "tuition", "baki", "বেতন", "বকেয়া", "টাকা"):
			raw, isErr := s.ExecuteChatbotTool(role, userID, "get_my_fee_dues", nil)
			var dues ChatFeeDuesResult
			if !isErr && json.Unmarshal([]byte(raw), &dues) == nil {
				if dues.PendingCount == 0 {
					return "Good news — you currently have ৳0.00 in pending tuition fees!" + suffix,
						[]ChatSuggestion{{Label: "View Fee History", Href: "/fees"}}
				}
				return fmt.Sprintf("You have %d unpaid/partial invoice(s) totaling ৳%.2f (%s).%s",
					dues.PendingCount, dues.TotalDueBDT, strings.Join(dues.UnpaidMonths, ", "), suffix),
					[]ChatSuggestion{{Label: "Pay Fees Online", Href: "/fees"}}
			}

		case containsAny(lower, "exam", "event", "calendar", "holiday", "পরীক্ষা", "রুটিন"):
			raw, isErr := s.ExecuteChatbotTool(role, userID, "get_upcoming_events", map[string]interface{}{"limit": 4})
			var wrapper struct {
				Events []UnifiedCalendarItem `json:"events"`
			}
			if !isErr && json.Unmarshal([]byte(raw), &wrapper) == nil {
				if len(wrapper.Events) == 0 {
					return "No upcoming exams or school events are currently scheduled on the calendar." + suffix,
						[]ChatSuggestion{{Label: "Open Calendar", Href: "/calendar"}}
				}
				var lines []string
				for _, ev := range wrapper.Events {
					lines = append(lines, fmt.Sprintf("%s: %s (%s)", ev.Date, ev.Title, ev.Category))
				}
				return "Upcoming events: " + strings.Join(lines, "; ") + "." + suffix,
					[]ChatSuggestion{{Label: "Open Calendar", Href: "/calendar"}}
			}

		case containsAny(lower, "result", "gpa", "mark", "grade", "রেজাল্ট", "ফলাফল"):
			raw, isErr := s.ExecuteChatbotTool(role, userID, "get_my_results", nil)
			var wrapper struct {
				Results []ChatResultItem `json:"results"`
			}
			if !isErr && json.Unmarshal([]byte(raw), &wrapper) == nil {
				if len(wrapper.Results) == 0 {
					return "No exam results are recorded for your account yet." + suffix,
						[]ChatSuggestion{{Label: "Grade Forecaster", Href: "/forecast"}}
				}
				var parts []string
				for i, r := range wrapper.Results {
					if i >= 4 {
						break
					}
					parts = append(parts, fmt.Sprintf("%s: %.0f/%.0f (%s)", r.Subject, r.Marks, r.FullMarks, r.Grade))
				}
				return "Latest results: " + strings.Join(parts, "; ") + "." + suffix,
					[]ChatSuggestion{{Label: "Grade Forecaster", Href: "/forecast"}, {Label: "Merit List", Href: "/merit"}}
			}

		case containsAny(lower, "streak", "badge", "achievement", "স্ট্রিক"):
			raw, isErr := s.ExecuteChatbotTool(role, userID, "get_my_streak", nil)
			var st struct {
				Current int `json:"current_streak"`
				Longest int `json:"longest_streak"`
				Badges  int `json:"badges_earned"`
			}
			if !isErr && json.Unmarshal([]byte(raw), &st) == nil {
				return fmt.Sprintf("Your current study streak is %d day(s) (longest: %d) with %d badge(s) earned.%s",
					st.Current, st.Longest, st.Badges, suffix),
					[]ChatSuggestion{{Label: "Study Streaks & Badges", Href: "/achievements"}}
			}
		}

		// Default helpful student response
		return "I can check your attendance, 75% bunk margin, fee dues (৳), exam calendar, results, and study streaks. Try clicking a starter prompt below!" + suffix,
			[]ChatSuggestion{
				{Label: "My Fees", Href: "/fees"},
				{Label: "Bunk Margin", Href: "/margin"},
				{Label: "Study Streaks", Href: "/achievements"},
			}

	case models.RoleTeacher:
		if containsAny(lower, "class", "subject", "assigned") {
			raw, _ := s.ExecuteChatbotTool(role, userID, "get_my_classes", nil)
			return "Assigned classes summary: " + raw + suffix, []ChatSuggestion{{Label: "Academic Calendar", Href: "/calendar"}}
		}
		raw, isErr := s.ExecuteChatbotTool(role, userID, "get_upcoming_events", map[string]interface{}{"limit": 4})
		if !isErr {
			return "Upcoming academic events (basic mode): " + raw + suffix,
				[]ChatSuggestion{{Label: "Feedback Summary", Href: "/feedback"}, {Label: "Result Analytics", Href: "/analytics"}}
		}
		return "I can look up your assigned classes, students in your classes, and upcoming events." + suffix,
			[]ChatSuggestion{{Label: "Academic Calendar", Href: "/calendar"}}

	case models.RoleAdmin:
		if containsAny(lower, "stat", "student", "teacher", "fee", "attendance", "school", "overview") {
			raw, isErr := s.ExecuteChatbotTool(role, userID, "get_school_stats", nil)
			var st ChatSchoolStats
			if !isErr && json.Unmarshal([]byte(raw), &st) == nil {
				return fmt.Sprintf("Live campus stats: %d students, %d teachers, %d classes, %d pending fee invoices, %.1f%% today's attendance.%s",
					st.TotalStudents, st.TotalTeachers, st.TotalClasses, st.DueFeesCount, st.TodayAttendancePct, suffix),
					[]ChatSuggestion{{Label: "Fee Management", Href: "/fees"}, {Label: "Dashboard", Href: "/dashboard"}}
			}
		}
		return "I can inspect live campus stats, look up any student summary, or check upcoming school calendar events." + suffix,
			[]ChatSuggestion{{Label: "Dashboard", Href: "/dashboard"}, {Label: "Fee Management", Href: "/fees"}}
	}

	return "Assistant is unavailable for your role." + suffix, nil
}

func containsAny(s string, needles ...string) bool {
	for _, n := range needles {
		if strings.Contains(s, n) {
			return true
		}
	}
	return false
}
