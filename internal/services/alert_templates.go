package services

import (
	"fmt"
	"strings"
	"time"
)

// AlertMessageContent holds rendered subject and bodies for email and SMS.
type AlertMessageContent struct {
	Subject   string
	EmailBody string
	SMSBody   string
}

// RenderLowAttendanceAlert formats polite English or Bengali notifications for low attendance.
func RenderLowAttendanceAlert(cfg AlertConfig, studentName, className, roll string, pct float64) AlertMessageContent {
	school := cfg.SchoolName
	if school == "" {
		school = DefaultSchoolName
	}
	classDisplay := fallbackDash(className)
	rollDisplay := fallbackDash(roll)

	if cfg.AlertLang == "bn" {
		subject := fmt.Sprintf("[%s] উপস্থিতি সতর্কতা: %s", school, studentName)
		emailBody := fmt.Sprintf(
			"সম্মানিত অভিভাবক,\n\n"+
				"%s (%s, রোল: %s)-এর গত %d দিনের উপস্থিতি %.1f%%, যা নির্ধারিত %.0f%% এর নিচে।\n"+
				"অনুগ্রহ করে শিক্ষার্থীর নিয়মিত উপস্থিতি নিশ্চিত করুন এবং প্রয়োজনে শ্রেণিশিক্ষকের সাথে যোগাযোগ করুন।\n\n"+
				"ধন্যবাদান্তে,\n%s",
			studentName, classDisplay, rollDisplay, cfg.AttendanceWindowDays, pct, cfg.AttendanceThresholdPercent, school,
		)
		smsBody := fmt.Sprintf(
			"%s: %s (%s, রোল %s) এর উপস্থিতি %.1f%% (<%.0f%%)। নিয়মিত উপস্থিতি নিশ্চিত করুন।",
			school, shortenName(studentName, 24), classDisplay, rollDisplay, pct, cfg.AttendanceThresholdPercent,
		)
		return AlertMessageContent{Subject: subject, EmailBody: emailBody, SMSBody: smsBody}
	}

	subject := fmt.Sprintf("[%s] Low Attendance Alert: %s", school, studentName)
	emailBody := fmt.Sprintf(
		"Dear Parent/Guardian,\n\n"+
			"This is to inform you that %s (%s, Roll: %s) currently has an attendance rate of %.1f%% over the last %d days, "+
			"which is below the required minimum of %.0f%%.\n\n"+
			"Kindly ensure regular school attendance or contact the school office if there are any concerns.\n\n"+
			"Regards,\n%s",
		studentName, classDisplay, rollDisplay, pct, cfg.AttendanceWindowDays, cfg.AttendanceThresholdPercent, school,
	)
	smsBody := fmt.Sprintf(
		"%s: %s (%s, R:%s) attendance is %.1f%% (below %.0f%%). Please ensure regular attendance.",
		shortenName(school, 20), shortenName(studentName, 24), classDisplay, rollDisplay, pct, cfg.AttendanceThresholdPercent,
	)
	smsBody = clampSMS(smsBody, 160)
	return AlertMessageContent{Subject: subject, EmailBody: emailBody, SMSBody: smsBody}
}

// RenderOverdueFeeAlert formats polite English or Bengali notifications for combined overdue fees.
func RenderOverdueFeeAlert(cfg AlertConfig, studentName, className, roll string, monthsList string, totalDue float64) AlertMessageContent {
	school := cfg.SchoolName
	if school == "" {
		school = DefaultSchoolName
	}
	classDisplay := fallbackDash(className)
	rollDisplay := fallbackDash(roll)

	if cfg.AlertLang == "bn" {
		subject := fmt.Sprintf("[%s] বকেয়া ফি বিজ্ঞপ্তি: %s", school, studentName)
		emailBody := fmt.Sprintf(
			"সম্মানিত অভিভাবক,\n\n"+
				"%s (%s, রোল: %s)-এর %s মাসের মোট %.2f টাকা স্কুল ফি বকেয়া রয়েছে।\n"+
				"অনুগ্রহ করে দ্রুত বকেয়া ফি পরিশোধ করার জন্য অনুরোধ করা হলো।\n\n"+
				"ধন্যবাদান্তে,\n%s",
			studentName, classDisplay, rollDisplay, monthsList, totalDue, school,
		)
		smsBody := fmt.Sprintf(
			"%s: %s (%s, রোল %s) এর %s মাসের মোট %.0f টাকা ফি বকেয়া। অনুগ্রহ করে পরিশোধ করুন।",
			school, shortenName(studentName, 22), classDisplay, rollDisplay, monthsList, totalDue,
		)
		return AlertMessageContent{Subject: subject, EmailBody: emailBody, SMSBody: smsBody}
	}

	subject := fmt.Sprintf("[%s] Overdue Fee Reminder: %s", school, studentName)
	emailBody := fmt.Sprintf(
		"Dear Parent/Guardian,\n\n"+
			"This is a gentle reminder that school fees for %s (%s, Roll: %s) are overdue.\n"+
			"Overdue Months: %s\n"+
			"Total Due Amount: %.2f\n\n"+
			"Please settle the dues at your earliest convenience. Ignore this message if already paid.\n\n"+
			"Regards,\n%s",
		studentName, classDisplay, rollDisplay, monthsList, totalDue, school,
	)
	smsBody := fmt.Sprintf(
		"%s: Fee due for %s (%s, R:%s). Months: %s. Total due: %.0f. Please pay soon.",
		shortenName(school, 20), shortenName(studentName, 22), classDisplay, rollDisplay, shortenName(monthsList, 36), totalDue,
	)
	smsBody = clampSMS(smsBody, 160)
	return AlertMessageContent{Subject: subject, EmailBody: emailBody, SMSBody: smsBody}
}

// RenderArrivalAlert formats an immediate check-in notification for parents.
func RenderArrivalAlert(cfg AlertConfig, studentName, className, roll string, arrivedAt time.Time) AlertMessageContent {
	school := cfg.SchoolName
	if school == "" {
		school = DefaultSchoolName
	}
	classDisplay := fallbackDash(className)
	rollDisplay := fallbackDash(roll)
	timeFormatted := arrivedAt.Format("03:04 PM")

	if cfg.AlertLang == "bn" {
		subject := fmt.Sprintf("[%s] উপস্থিতি নিশ্চিতকরণ: %s", school, studentName)
		emailBody := fmt.Sprintf(
			"সম্মানিত অভিভাবক,\n\n"+
				"%s (%s, রোল: %s) আজ সকাল/বিকাল %s-এ স্কুলে নিরাপদে পৌঁছেছে।\n\n"+
				"ধন্যবাদান্তে,\n%s",
			studentName, classDisplay, rollDisplay, timeFormatted, school,
		)
		smsBody := fmt.Sprintf(
			"%s: %s (%s, রোল %s) %s-এ স্কুলে পৌঁছেছে।",
			school, shortenName(studentName, 24), classDisplay, rollDisplay, timeFormatted,
		)
		return AlertMessageContent{Subject: subject, EmailBody: emailBody, SMSBody: smsBody}
	}

	subject := fmt.Sprintf("[%s] Arrival Confirmation: %s", school, studentName)
	emailBody := fmt.Sprintf(
		"Dear Parent/Guardian,\n\n"+
			"%s (%s, Roll: %s) arrived at school at %s.\n\n"+
			"Regards,\n%s",
		studentName, classDisplay, rollDisplay, timeFormatted, school,
	)
	smsBody := fmt.Sprintf(
		"%s: %s (%s, R:%s) arrived at school at %s.",
		shortenName(school, 20), shortenName(studentName, 26), classDisplay, rollDisplay, timeFormatted,
	)
	smsBody = clampSMS(smsBody, 160)
	return AlertMessageContent{Subject: subject, EmailBody: emailBody, SMSBody: smsBody}
}

func fallbackDash(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return "-"
	}
	return v
}

func shortenName(s string, maxLen int) string {
	s = strings.TrimSpace(s)
	runes := []rune(s)
	if len(runes) <= maxLen || maxLen <= 3 {
		return s
	}
	return string(runes[:maxLen-3]) + "..."
}

func clampSMS(msg string, limit int) string {
	if len(msg) <= limit {
		return msg
	}
	if limit <= 3 {
		return msg[:limit]
	}
	return msg[:limit-3] + "..."
}
