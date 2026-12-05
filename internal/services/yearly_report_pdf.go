package services

import (
	"bytes"
	"fmt"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"
)

const yearlyPDFPageBreakLimit = 272.0

// ExportYearlyReportPDF generates a downloadable A4 PDF report for the requested session.
func (s *YearlyReportService) ExportYearlyReportPDF(session string, force bool, generatedBy uint) ([]byte, string, *YearlyReportData, error) {
	data, err := s.GetReport(session, force, generatedBy)
	if err != nil {
		return nil, "", nil, err
	}
	pdfBytes, err := RenderYearlyReportPDF(data)
	if err != nil {
		return nil, "", nil, err
	}
	safeSession := strings.NewReplacer(" ", "-", "/", "-", "\\", "-").Replace(strings.ToLower(data.Session))
	filename := fmt.Sprintf("yearly-school-report-%s.pdf", safeSession)
	return pdfBytes, filename, data, nil
}

// RenderYearlyReportPDF renders a formal A4 multi-section school annual report via go-pdf/fpdf.
func RenderYearlyReportPDF(data *YearlyReportData) ([]byte, error) {
	if data == nil {
		return nil, fmt.Errorf("yearly report data is nil")
	}

	schoolName := data.Cover.SchoolName
	if schoolName == "" {
		schoolName = DefaultTranscriptSchoolName
	}
	schoolAddress := data.Cover.SchoolAddress
	if schoolAddress == "" {
		schoolAddress = DefaultTranscriptSchoolAddress
	}

	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(15, 14, 15)
	pdf.SetAutoPageBreak(true, 22)
	pdf.AliasNbPages("{nb}")
	pdf.SetTitle(fmt.Sprintf("Yearly School Report - %s", data.Session), true)
	pdf.SetAuthor(schoolName, true)
	pdf.SetCreator("Bidya Pathsala Smart Campus Suite", true)

	genDateStr := data.GeneratedAt.Format("02 Jan 2006 15:04")
	pdf.SetFooterFunc(func() {
		pdf.SetY(-16)
		pdf.SetDrawColor(226, 232, 240)
		pdf.SetLineWidth(0.25)
		pdf.Line(15, pdf.GetY()-1, 195, pdf.GetY()-1)
		pdf.SetFont("Arial", "I", 8)
		pdf.SetTextColor(100, 116, 139)
		footer := fmt.Sprintf("%s  |  Annual Report (%s)  |  Generated: %s  |  Page %d of {nb}",
			schoolName, data.Session, genDateStr, pdf.PageNo())
		pdf.CellFormat(0, 5, sanitizePDFText(footer), "", 0, "C", false, 0, "")
	})

	// --- Page 1: Cover Page ---
	renderYearlyCoverPage(pdf, data, schoolName, schoolAddress, genDateStr)

	// --- Content Pages ---
	pdf.AddPage()

	if len(data.Highlights) > 0 {
		drawYearlySectionHeading(pdf, "Executive Highlights")
		for i, item := range data.Highlights {
			ensureYearlySpace(pdf, 10)
			pdf.SetFont("Arial", "B", 9)
			pdf.SetTextColor(30, 58, 138)
			pdf.CellFormat(7, 5.2, fmt.Sprintf("%d.", i+1), "", 0, "L", false, 0, "")
			pdf.SetFont("Arial", "", 9.2)
			pdf.SetTextColor(30, 41, 59)
			pdf.MultiCell(173, 5.2, sanitizePDFText(item), "", "L", false)
			pdf.Ln(1)
		}
		pdf.Ln(3)
	}

	if data.EmptyReport {
		pdf.SetFillColor(248, 250, 252)
		pdf.SetDrawColor(203, 213, 225)
		pdf.Rect(15, pdf.GetY(), 180, 20, "FD")
		pdf.SetXY(20, pdf.GetY()+6)
		pdf.SetFont("Arial", "B", 10)
		pdf.SetTextColor(100, 116, 139)
		pdf.CellFormat(170, 8, sanitizePDFText(fmt.Sprintf("No data available for academic session %s.", data.Session)), "", 1, "C", false, 0, "")
	}

	// Section: Enrollment
	if data.Enrollment.HasData {
		renderEnrollmentPDFSection(pdf, data.Enrollment)
	}

	// Section: Attendance
	if data.Attendance.HasData {
		renderAttendancePDFSection(pdf, data.Attendance)
	}

	// Section: Academic Results
	if data.Academics.HasData {
		renderAcademicsPDFSection(pdf, data.Academics)
	}

	// Section: Fees Collection
	if data.Fees.HasData {
		renderFeesPDFSection(pdf, data.Fees)
	}

	// Section: Communication & Safety
	if data.CommsSafety.HasData {
		renderCommsSafetyPDFSection(pdf, data.CommsSafety)
	}

	// Official Signatures on final page
	ensureYearlySpace(pdf, 34)
	tCfg := TranscriptConfig{
		SchoolName:    schoolName,
		SchoolAddress: schoolAddress,
		PrincipalName: data.Cover.PrincipalName,
	}
	if tCfg.PrincipalName == "" {
		tCfg.PrincipalName = DefaultTranscriptPrincipalName
	}
	drawSignatures(pdf, tCfg, pdf.GetY()+4)

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, fmt.Errorf("failed generating yearly report PDF: %w", err)
	}
	return buf.Bytes(), nil
}

func renderYearlyCoverPage(pdf *fpdf.Fpdf, data *YearlyReportData, schoolName, schoolAddress, genDateStr string) {
	pdf.AddPage()

	// Outer page frame
	pdf.SetDrawColor(30, 58, 138)
	pdf.SetLineWidth(1.0)
	pdf.Rect(10, 10, 190, 267, "D")
	pdf.SetDrawColor(203, 213, 225)
	pdf.SetLineWidth(0.35)
	pdf.Rect(12.5, 12.5, 185, 262, "D")

	// Top royal navy banner
	pdf.SetFillColor(30, 58, 138)
	pdf.Rect(15, 15, 180, 14, "F")
	pdf.SetXY(15, 18.5)
	pdf.SetFont("Arial", "B", 10)
	pdf.SetTextColor(255, 255, 255)
	pdf.CellFormat(180, 7, sanitizePDFText("INSTITUTIONAL PERFORMANCE & OPERATIONS ARCHIVE"), "", 1, "C", false, 0, "")

	pdf.SetY(40)
	if logoPath, ok := resolvePDFLogoPath(data.Cover.SchoolLogoPath); ok {
		opts := fpdf.ImageOptions{ImageType: "PNG", ReadDpi: true}
		pdf.ImageOptions(logoPath, 90, 38, 30, 0, false, opts, 0, "")
		pdf.SetY(74)
	}

	pdf.SetFont("Arial", "B", 22)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(0, 10, sanitizePDFText(schoolName), "", 1, "C", false, 0, "")

	pdf.SetFont("Arial", "", 10.5)
	pdf.SetTextColor(71, 85, 105)
	pdf.CellFormat(0, 6, sanitizePDFText(schoolAddress), "", 1, "C", false, 0, "")
	pdf.Ln(10)

	// Main title block
	pdf.SetFillColor(241, 245, 249)
	pdf.SetDrawColor(30, 58, 138)
	pdf.SetLineWidth(0.6)
	pdf.Rect(24, pdf.GetY(), 162, 34, "FD")

	titleY := pdf.GetY() + 7
	pdf.SetXY(24, titleY)
	pdf.SetFont("Arial", "B", 18)
	pdf.SetTextColor(30, 58, 138)
	pdf.CellFormat(162, 9, sanitizePDFText("ANNUAL SCHOOL REPORT"), "", 1, "C", false, 0, "")

	pdf.SetX(24)
	pdf.SetFont("Arial", "B", 12)
	pdf.SetTextColor(51, 65, 85)
	pdf.CellFormat(162, 8, sanitizePDFText(fmt.Sprintf("Academic Session: %s", data.Session)), "", 1, "C", false, 0, "")

	pdf.SetY(titleY + 38)

	// Snapshot KPI summary cards on cover
	kpis := []struct {
		Label string
		Value string
	}{
		{"Total Enrollment", fmt.Sprintf("%d", data.Enrollment.TotalStudents)},
		{"Attendance Avg", formatOptPct(data.Attendance.HasData, data.Attendance.SchoolAverageRate)},
		{"Academic Pass Rate", formatOptPct(data.Academics.HasData, data.Academics.OverallPassRate)},
		{"Fee Collection", formatOptPct(data.Fees.HasData, data.Fees.CollectionRate)},
	}
	cardW := 41.0
	gap := 4.0
	startX := 17.0
	cardY := pdf.GetY()
	for i, k := range kpis {
		x := startX + float64(i)*(cardW+gap)
		pdf.SetFillColor(248, 250, 252)
		pdf.SetDrawColor(203, 213, 225)
		pdf.SetLineWidth(0.3)
		pdf.Rect(x, cardY, cardW, 24, "FD")
		pdf.SetXY(x+2, cardY+4)
		pdf.SetFont("Arial", "B", 13)
		pdf.SetTextColor(30, 58, 138)
		pdf.CellFormat(cardW-4, 8, sanitizePDFText(k.Value), "", 1, "C", false, 0, "")
		pdf.SetXY(x+2, cardY+14)
		pdf.SetFont("Arial", "", 7.5)
		pdf.SetTextColor(100, 116, 139)
		pdf.CellFormat(cardW-4, 5, sanitizePDFText(k.Label), "", 0, "C", false, 0, "")
	}

	pdf.SetY(cardY + 40)

	// Metadata table on cover
	metaY := pdf.GetY()
	pdf.SetFillColor(248, 250, 252)
	pdf.SetDrawColor(203, 213, 225)
	pdf.Rect(28, metaY, 154, 42, "FD")

	rows := [][2]string{
		{"Academic Session", data.Session},
		{"Report Generated", genDateStr},
		{"Principal / Head", nonEmptyOrDash(data.Cover.PrincipalName)},
		{"Snapshot Ref / Hash", fmt.Sprintf("#%d  (%s)", data.ReportID, truncateStr(data.DataHash, 18))},
	}
	pdf.SetY(metaY + 4)
	for _, r := range rows {
		pdf.SetX(34)
		pdf.SetFont("Arial", "B", 9)
		pdf.SetTextColor(71, 85, 105)
		pdf.CellFormat(48, 8, sanitizePDFText(r[0]+":"), "", 0, "L", false, 0, "")
		pdf.SetFont("Arial", "", 9)
		pdf.SetTextColor(15, 23, 42)
		pdf.CellFormat(95, 8, sanitizePDFText(r[1]), "", 1, "L", false, 0, "")
	}
}

func renderEnrollmentPDFSection(pdf *fpdf.Fpdf, enr EnrollmentSection) {
	drawYearlySectionHeading(pdf, "1. Student Enrollment")

	summary := fmt.Sprintf("Active Students: %d   |   Classes: %d   |   New Admissions: %d",
		enr.TotalStudents, enr.TotalClasses, enr.NewAdmissions)
	if len(enr.GenderSplit) > 0 {
		var parts []string
		for _, g := range enr.GenderSplit {
			parts = append(parts, fmt.Sprintf("%s: %d (%.1f%%)", g.Gender, g.Count, g.Percentage))
		}
		summary += "   |   " + strings.Join(parts, ", ")
	}
	drawYearlySummaryStrip(pdf, summary)

	if len(enr.ByClass) > 0 {
		headers := []string{"Class", "Sections", "Male", "Female", "Other", "New Adm.", "Total", "Share %"}
		widths := []float64{46, 18, 18, 18, 18, 22, 20, 20}
		aligns := []string{"L", "C", "R", "R", "R", "R", "R", "R"}
		var rows [][]string
		var barItems []pdfBarItem
		for _, c := range enr.ByClass {
			rows = append(rows, []string{
				c.ClassName,
				fmt.Sprintf("%d", c.SectionCount),
				fmt.Sprintf("%d", c.MaleCount),
				fmt.Sprintf("%d", c.FemaleCount),
				fmt.Sprintf("%d", c.OtherCount),
				fmt.Sprintf("%d", c.NewAdmissions),
				fmt.Sprintf("%d", c.TotalStudents),
				fmt.Sprintf("%.2f%%", c.SharePercent),
			})
			barItems = append(barItems, pdfBarItem{
				Label: c.ClassName,
				Value: float64(c.TotalStudents),
				Text:  fmt.Sprintf("%d", c.TotalStudents),
			})
		}
		renderYearlyTable(pdf, headers, widths, aligns, rows)
		renderYearlyBarChart(pdf, "Enrollment Distribution by Class", barItems, 0, [3]int{30, 58, 138})
	}
}

func renderAttendancePDFSection(pdf *fpdf.Fpdf, att AttendanceSection) {
	drawYearlySectionHeading(pdf, "2. Attendance & Punctuality")

	summary := fmt.Sprintf("Recorded Days: %d   |   Present: %d   |   Late: %d   |   Absent: %d   |   Avg Rate: %.2f%%   |   Below %.0f%%: %d",
		att.TotalRecords, att.PresentCount, att.LateCount, att.AbsentCount, att.SchoolAverageRate, att.ThresholdPercent, att.Below75Count)
	if att.QRCheckInCount > 0 {
		summary += fmt.Sprintf("   |   QR Arrivals: %d (Avg %s)", att.QRCheckInCount, nonEmptyOrDash(att.QRAvgArrivalTime))
	}
	drawYearlySummaryStrip(pdf, summary)

	if len(att.MonthlyTrend) > 0 {
		var bars []pdfBarItem
		for _, m := range att.MonthlyTrend {
			bars = append(bars, pdfBarItem{
				Label: m.Label,
				Value: m.Rate,
				Text:  fmt.Sprintf("%.1f%%", m.Rate),
			})
		}
		renderYearlyBarChart(pdf, "Monthly Attendance Rate (%)", bars, 100, [3]int{16, 185, 129})
	}

	if len(att.ByClass) > 0 {
		headers := []string{"Class", "Recorded Entries", "Average Rate %"}
		widths := []float64{95, 45, 40}
		aligns := []string{"L", "R", "R"}
		var rows [][]string
		for _, c := range att.ByClass {
			rows = append(rows, []string{c.ClassName, fmt.Sprintf("%d", c.TotalRecords), fmt.Sprintf("%.2f%%", c.AvgRate)})
		}
		renderYearlyTable(pdf, headers, widths, aligns, rows)
	}

	if len(att.Below75Students) > 0 {
		ensureYearlySpace(pdf, 18)
		pdf.SetFont("Arial", "B", 9.5)
		pdf.SetTextColor(180, 83, 9)
		pdf.CellFormat(0, 6, sanitizePDFText(fmt.Sprintf("Students Below %.0f%% Attendance Threshold (%d)", att.ThresholdPercent, att.Below75Count)), "", 1, "L", false, 0, "")
		headers := []string{"Student Name", "Roll", "Class", "Section", "Present/Total", "Rate %"}
		widths := []float64{58, 22, 34, 24, 24, 18}
		aligns := []string{"L", "L", "L", "L", "R", "R"}
		var rows [][]string
		for _, st := range att.Below75Students {
			rows = append(rows, []string{
				st.Name,
				st.RollNumber,
				st.ClassName,
				nonEmptyOrDash(st.SectionName),
				fmt.Sprintf("%d / %d", st.PresentDays, st.TotalDays),
				fmt.Sprintf("%.2f%%", st.Rate),
			})
		}
		renderYearlyTable(pdf, headers, widths, aligns, rows)
	}
}

func renderAcademicsPDFSection(pdf *fpdf.Fpdf, acad AcademicsSection) {
	drawYearlySectionHeading(pdf, "3. Academic Performance")

	summary := fmt.Sprintf("Classes Evaluated: %d   |   Appeared: %d   |   Passed: %d   |   Failed: %d   |   Pass Rate: %.2f%%   |   Avg GPA: %.2f",
		acad.ClassesEvaluated, acad.TotalAppeared, acad.TotalPassed, acad.TotalFailed, acad.OverallPassRate, acad.OverallAvgGPA)
	drawYearlySummaryStrip(pdf, summary)

	if len(acad.ClassResults) > 0 {
		headers := []string{"Class", "Appeared", "Passed", "Failed", "Pass Rate %", "Avg GPA", "Avg %"}
		widths := []float64{54, 20, 20, 20, 24, 21, 21}
		aligns := []string{"L", "R", "R", "R", "R", "R", "R"}
		var rows [][]string
		for _, c := range acad.ClassResults {
			rows = append(rows, []string{
				c.ClassName,
				fmt.Sprintf("%d", c.Appeared),
				fmt.Sprintf("%d", c.Passed),
				fmt.Sprintf("%d", c.Failed),
				fmt.Sprintf("%.2f%%", c.PassRate),
				fmt.Sprintf("%.2f", c.AvgGPA),
				fmt.Sprintf("%.2f%%", c.AvgPercentage),
			})
		}
		renderYearlyTable(pdf, headers, widths, aligns, rows)
	}

	if len(acad.SubjectAverages) > 0 {
		var bars []pdfBarItem
		limit := len(acad.SubjectAverages)
		if limit > 10 {
			limit = 10
		}
		for i := 0; i < limit; i++ {
			sub := acad.SubjectAverages[i]
			bars = append(bars, pdfBarItem{
				Label: sub.SubjectName,
				Value: sub.AvgPercentage,
				Text:  fmt.Sprintf("%.1f%%", sub.AvgPercentage),
			})
		}
		renderYearlyBarChart(pdf, "Subject Average Performance (%)", bars, 100, [3]int{79, 70, 229})
	}

	if len(acad.GradeDistribution) > 0 {
		ensureYearlySpace(pdf, 18)
		pdf.SetFont("Arial", "B", 9.5)
		pdf.SetTextColor(30, 58, 138)
		pdf.CellFormat(0, 6, sanitizePDFText("School-Wide Grade Distribution"), "", 1, "L", false, 0, "")
		headers := []string{"Grade", "Students", "Share %"}
		widths := []float64{60, 60, 60}
		aligns := []string{"C", "R", "R"}
		var rows [][]string
		for _, b := range acad.GradeDistribution {
			rows = append(rows, []string{b.Label, fmt.Sprintf("%d", b.Count), fmt.Sprintf("%.2f%%", b.Percentage)})
		}
		renderYearlyTable(pdf, headers, widths, aligns, rows)
	}

	if len(acad.PublishedToppers) > 0 {
		ensureYearlySpace(pdf, 18)
		pdf.SetFont("Arial", "B", 9.5)
		pdf.SetTextColor(21, 128, 61)
		pdf.CellFormat(0, 6, sanitizePDFText("Published Merit Toppers"), "", 1, "L", false, 0, "")
		headers := []string{"Class", "Exam", "Rank", "Student Name", "Roll", "Marks", "%", "GPA/Grd"}
		widths := []float64{28, 22, 14, 48, 18, 18, 16, 16}
		aligns := []string{"L", "L", "C", "L", "L", "R", "R", "C"}
		var rows [][]string
		for _, t := range acad.PublishedToppers {
			rankStr := fmt.Sprintf("#%d", t.ClassRank)
			if t.IsTie {
				rankStr += "T"
			}
			rows = append(rows, []string{
				t.ClassName,
				t.ExamType,
				rankStr,
				t.Name,
				t.RollNumber,
				fmt.Sprintf("%.1f", t.TotalMarks),
				fmt.Sprintf("%.1f%%", t.Percentage),
				fmt.Sprintf("%.2f/%s", t.GPA, t.Grade),
			})
		}
		renderYearlyTable(pdf, headers, widths, aligns, rows)
	}
}

func renderFeesPDFSection(pdf *fpdf.Fpdf, fees FeesSection) {
	drawYearlySectionHeading(pdf, "4. Fees & Financial Summary")

	summary := fmt.Sprintf("Invoices: %d (Paid: %d, Partial: %d, Due: %d)   |   Billed: %.2f   |   Collected: %.2f   |   Due: %.2f   |   Rate: %.2f%%",
		fees.TotalInvoices, fees.PaidInvoices, fees.PartialInvoices, fees.DueInvoices, fees.TotalBilled, fees.TotalCollected, fees.TotalDue, fees.CollectionRate)
	drawYearlySummaryStrip(pdf, summary)

	if len(fees.MonthlyBreakdown) > 0 {
		var bars []pdfBarItem
		for _, m := range fees.MonthlyBreakdown {
			bars = append(bars, pdfBarItem{
				Label: m.Label,
				Value: m.CollectionRate,
				Text:  fmt.Sprintf("%.1f%%", m.CollectionRate),
			})
		}
		renderYearlyBarChart(pdf, "Monthly Fee Collection Rate (%)", bars, 100, [3]int{217, 119, 6})

		headers := []string{"Month", "Billed", "Collected", "Outstanding Due", "Collection Rate %"}
		widths := []float64{30, 38, 38, 38, 36}
		aligns := []string{"L", "R", "R", "R", "R"}
		var rows [][]string
		for _, m := range fees.MonthlyBreakdown {
			rows = append(rows, []string{
				m.Label,
				fmt.Sprintf("%.2f", m.Billed),
				fmt.Sprintf("%.2f", m.Collected),
				fmt.Sprintf("%.2f", m.Due),
				fmt.Sprintf("%.2f%%", m.CollectionRate),
			})
		}
		renderYearlyTable(pdf, headers, widths, aligns, rows)
	}

	if len(fees.TopDueStudents) > 0 {
		ensureYearlySpace(pdf, 18)
		pdf.SetFont("Arial", "B", 9.5)
		pdf.SetTextColor(185, 28, 28)
		pdf.CellFormat(0, 6, sanitizePDFText(fmt.Sprintf("Outstanding Student Dues (Showing Top %d of %d)", len(fees.TopDueStudents), fees.DueStudentsCount)), "", 1, "L", false, 0, "")
		headers := []string{"Student Name", "Roll", "Class", "Billed", "Paid", "Due"}
		widths := []float64{56, 22, 36, 22, 22, 22}
		aligns := []string{"L", "L", "L", "R", "R", "R"}
		var rows [][]string
		for _, d := range fees.TopDueStudents {
			rows = append(rows, []string{
				d.Name,
				d.RollNumber,
				d.ClassName,
				fmt.Sprintf("%.2f", d.Billed),
				fmt.Sprintf("%.2f", d.Paid),
				fmt.Sprintf("%.2f", d.Due),
			})
		}
		renderYearlyTable(pdf, headers, widths, aligns, rows)
	}
}

func renderCommsSafetyPDFSection(pdf *fpdf.Fpdf, cs CommsSafetySection) {
	drawYearlySectionHeading(pdf, "5. Communication & Campus Safety")

	var parts []string
	if cs.HasAlerts {
		parts = append(parts, fmt.Sprintf("Parent Alerts: %d (Sent: %d, Failed: %d)", cs.TotalAlerts, cs.AlertsSent, cs.AlertsFailed))
	}
	if cs.HasVisitors {
		parts = append(parts, fmt.Sprintf("Visitor Passes: %d (Checked-In: %d, Checked-Out: %d, Overstays: %d, Denied Scans: %d)",
			cs.TotalPasses, cs.CheckedInCount, cs.CheckedOutCount, cs.OverstayCount, cs.DeniedScans))
	}
	drawYearlySummaryStrip(pdf, strings.Join(parts, "   |   "))

	if cs.HasAlerts && len(cs.AlertsByType) > 0 {
		headers := []string{"Alert Category", "Dispatched Count"}
		widths := []float64{120, 60}
		aligns := []string{"L", "R"}
		var rows [][]string
		for _, item := range cs.AlertsByType {
			rows = append(rows, []string{item.Label, fmt.Sprintf("%d", item.Count)})
		}
		renderYearlyTable(pdf, headers, widths, aligns, rows)
	}

	if cs.HasVisitors {
		headers := []string{"Gate Safety Metric", "Count"}
		widths := []float64{120, 60}
		aligns := []string{"L", "R"}
		rows := [][]string{
			{"Total Visitor Passes Issued", fmt.Sprintf("%d", cs.TotalPasses)},
			{"Completed Check-Ins", fmt.Sprintf("%d", cs.CheckedInCount)},
			{"Completed Check-Outs", fmt.Sprintf("%d", cs.CheckedOutCount)},
			{"Overstay Events Flagged", fmt.Sprintf("%d", cs.OverstayCount)},
			{"Denied Gate Scan Attempts", fmt.Sprintf("%d", cs.DeniedScans)},
		}
		renderYearlyTable(pdf, headers, widths, aligns, rows)
	}
}

type pdfBarItem struct {
	Label string
	Value float64
	Text  string
}

func renderYearlyBarChart(pdf *fpdf.Fpdf, title string, items []pdfBarItem, fixedMax float64, rgb [3]int) {
	if len(items) == 0 {
		return
	}
	neededH := 10.0 + float64(len(items))*6.5 + 4.0
	if neededH > 100 {
		neededH = 45
	}
	ensureYearlySpace(pdf, neededH)

	pdf.SetFont("Arial", "B", 9.5)
	pdf.SetTextColor(30, 41, 59)
	pdf.CellFormat(0, 6, sanitizePDFText(title), "", 1, "L", false, 0, "")

	maxVal := fixedMax
	if maxVal <= 0 {
		for _, it := range items {
			if it.Value > maxVal {
				maxVal = it.Value
			}
		}
	}
	if maxVal <= 0 {
		maxVal = 1
	}

	labelW := 44.0
	barAreaW := 108.0
	valW := 24.0
	for _, it := range items {
		ensureYearlySpace(pdf, 7.5)
		y := pdf.GetY()
		pdf.SetXY(15, y)
		pdf.SetFont("Arial", "", 8)
		pdf.SetTextColor(51, 65, 85)
		pdf.CellFormat(labelW, 5.5, sanitizePDFText(truncateStr(it.Label, 24)), "", 0, "L", false, 0, "")

		// Background track
		barX := 15.0 + labelW + 2.0
		pdf.SetFillColor(241, 245, 249)
		pdf.Rect(barX, y+1.0, barAreaW, 3.6, "F")

		fillW := (it.Value / maxVal) * barAreaW
		if fillW < 0 {
			fillW = 0
		}
		if fillW > barAreaW {
			fillW = barAreaW
		}
		if fillW > 0 {
			pdf.SetFillColor(rgb[0], rgb[1], rgb[2])
			pdf.Rect(barX, y+1.0, fillW, 3.6, "F")
		}

		pdf.SetXY(barX+barAreaW+2.0, y)
		pdf.SetFont("Arial", "B", 8)
		pdf.SetTextColor(30, 41, 59)
		pdf.CellFormat(valW, 5.5, sanitizePDFText(it.Text), "", 1, "R", false, 0, "")
	}
	pdf.Ln(3)
}

func renderYearlyTable(pdf *fpdf.Fpdf, headers []string, widths []float64, aligns []string, rows [][]string) {
	if len(rows) == 0 {
		return
	}
	ensureYearlySpace(pdf, 14)

	drawHeaderRow := func() {
		pdf.SetFillColor(30, 58, 138)
		pdf.SetTextColor(255, 255, 255)
		pdf.SetDrawColor(30, 58, 138)
		pdf.SetFont("Arial", "B", 8.2)
		for i, h := range headers {
			align := "L"
			if i < len(aligns) {
				align = aligns[i]
			}
			pdf.CellFormat(widths[i], 6.5, sanitizePDFText(h), "1", 0, align, true, 0, "")
		}
		pdf.Ln(-1)
	}

	drawHeaderRow()
	for rIdx, row := range rows {
		if pdf.GetY()+6.5 > yearlyPDFPageBreakLimit {
			pdf.AddPage()
			drawHeaderRow()
		}
		if rIdx%2 == 1 {
			pdf.SetFillColor(248, 250, 252)
		} else {
			pdf.SetFillColor(255, 255, 255)
		}
		pdf.SetTextColor(30, 41, 59)
		pdf.SetDrawColor(226, 232, 240)
		pdf.SetFont("Arial", "", 8)
		for i, cell := range row {
			w := widths[i]
			align := "L"
			if i < len(aligns) {
				align = aligns[i]
			}
			maxChars := int(w / 1.9)
			if maxChars < 4 {
				maxChars = 4
			}
			pdf.CellFormat(w, 6, sanitizePDFText(truncateStr(cell, maxChars)), "1", 0, align, true, 0, "")
		}
		pdf.Ln(-1)
	}
	pdf.Ln(3)
}

func drawYearlySectionHeading(pdf *fpdf.Fpdf, title string) {
	ensureYearlySpace(pdf, 16)
	pdf.SetFont("Arial", "B", 12)
	pdf.SetTextColor(30, 58, 138)
	pdf.CellFormat(0, 7, sanitizePDFText(title), "", 1, "L", false, 0, "")
	y := pdf.GetY()
	pdf.SetDrawColor(30, 58, 138)
	pdf.SetLineWidth(0.5)
	pdf.Line(15, y, 195, y)
	pdf.Ln(2.5)
}

func drawYearlySummaryStrip(pdf *fpdf.Fpdf, text string) {
	ensureYearlySpace(pdf, 12)
	pdf.SetFillColor(248, 250, 252)
	pdf.SetDrawColor(203, 213, 225)
	pdf.SetFont("Arial", "", 8.2)
	pdf.SetTextColor(51, 65, 85)
	pdf.MultiCell(180, 5.2, sanitizePDFText(text), "1", "L", true)
	pdf.Ln(2.5)
}

func ensureYearlySpace(pdf *fpdf.Fpdf, height float64) {
	if pdf.GetY()+height > yearlyPDFPageBreakLimit {
		pdf.AddPage()
	}
}

func formatOptPct(has bool, val float64) string {
	if !has {
		return "N/A"
	}
	return fmt.Sprintf("%.1f%%", val)
}

func nonEmptyOrDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "-"
	}
	return strings.TrimSpace(s)
}

func truncateStr(s string, max int) string {
	r := []rune(strings.TrimSpace(s))
	if max <= 0 || len(r) <= max {
		return string(r)
	}
	if max <= 3 {
		return string(r[:max])
	}
	return string(r[:max-3]) + "..."
}

// Keep unused time import check satisfied if time utilities evolve cleanly
var _ = time.Second
