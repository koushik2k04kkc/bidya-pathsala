package services

import (
	"bytes"
	"fmt"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"
)

// ExportMeritPDF renders an official A4 PDF merit sheet for a class, session, and exam type.
func (s *MeritService) ExportMeritPDF(classID uint, session, examType string, sectionID uint) ([]byte, string, error) {
	data, err := s.GetMeritList(classID, session, examType, sectionID)
	if err != nil {
		return nil, "", err
	}

	pdfBytes, err := RenderMeritListPDF(data, s.cfg)
	if err != nil {
		return nil, "", err
	}

	safeClass := strings.NewReplacer(" ", "-", "/", "-").Replace(strings.ToLower(data.ClassName))
	filename := fmt.Sprintf("merit-list-%s-%s-%s.pdf", safeClass, data.Session, data.ExamType)
	return pdfBytes, filename, nil
}

// RenderMeritListPDF generates an A4 PDF byte slice from a computed MeritListResponse.
func RenderMeritListPDF(data *MeritListResponse, cfg MeritConfig) ([]byte, error) {
	tCfg := TranscriptConfig{
		SchoolName:     cfg.SchoolName,
		SchoolAddress:  cfg.SchoolAddress,
		SchoolPhone:    DefaultTranscriptSchoolPhone,
		SchoolLogoPath: cfg.SchoolLogoPath,
		PrincipalName:  cfg.PrincipalName,
	}
	if tCfg.SchoolName == "" {
		tCfg.SchoolName = DefaultTranscriptSchoolName
	}
	if tCfg.SchoolAddress == "" {
		tCfg.SchoolAddress = DefaultTranscriptSchoolAddress
	}

	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(15, 14, 15)
	pdf.SetAutoPageBreak(true, 22)
	pdf.AliasNbPages("{nb}")
	pdf.SetTitle(fmt.Sprintf("Merit List - %s (%s)", data.ClassName, data.Session), true)
	pdf.SetAuthor(tCfg.SchoolName, true)
	pdf.SetCreator("Bidya Pathsala Smart Campus", true)

	nowStr := time.Now().Format("02 Jan 2006 15:04")
	pdf.SetFooterFunc(func() {
		pdf.SetY(-16)
		pdf.SetFont("Arial", "I", 8)
		pdf.SetTextColor(100, 116, 139)
		footer := fmt.Sprintf("%s  |  Merit List (%s - %s)  |  Generated: %s  |  Page %d of {nb}",
			tCfg.SchoolName, data.ClassName, data.Session, nowStr, pdf.PageNo())
		pdf.CellFormat(0, 5, sanitizePDFText(footer), "", 0, "C", false, 0, "")
	})

	pdf.AddPage()
	drawHeader(pdf, "Official Merit List & Rank Sheet", tCfg)

	// Scope Metadata Box
	secDisplay := "All Sections"
	if data.SectionName != "" {
		secDisplay = data.SectionName
	}
	pubLabel := "Draft (Unpublished)"
	if data.Publication.Published {
		pubLabel = "Published to Students"
	}

	pdf.SetFillColor(248, 250, 252)
	pdf.SetDrawColor(203, 213, 225)
	pdf.Rect(15, pdf.GetY(), 180, 18, "FD")
	boxY := pdf.GetY() + 2

	pdf.SetXY(18, boxY)
	pdf.SetFont("Arial", "B", 9)
	pdf.SetTextColor(30, 41, 59)
	pdf.CellFormat(86, 5, sanitizePDFText(fmt.Sprintf("Class: %s  |  Section: %s", data.ClassName, secDisplay)), "", 0, "L", false, 0, "")
	pdf.CellFormat(88, 5, sanitizePDFText(fmt.Sprintf("Session: %s  |  Exam: %s", data.Session, ExamTypeLabel(data.ExamType))), "", 1, "R", false, 0, "")

	pdf.SetX(18)
	pdf.SetFont("Arial", "", 8.5)
	pdf.SetTextColor(71, 85, 105)
	summaryLine := fmt.Sprintf("Ranked: %d   |   Failed: %d   |   Incomplete: %d   |   Pass Rate: %.2f%%   |   Status: %s",
		data.Summary.RankedCount, data.Summary.FailedCount, data.Summary.IncompleteCount, data.Summary.PassRate, pubLabel)
	pdf.CellFormat(174, 6, sanitizePDFText(summaryLine), "", 1, "L", false, 0, "")
	pdf.SetY(boxY + 19)

	// Main Merit Table
	colWidths := []float64{18, 18, 52, 20, 20, 20, 16, 16}
	headers := []string{"Class #", "Sec #", "Student Name", "Roll", "Section", "Marks", "%", "GPA/Grd"}

	drawMeritHeader := func() {
		pdf.SetFillColor(30, 58, 138)
		pdf.SetTextColor(255, 255, 255)
		pdf.SetFont("Arial", "B", 8)
		for idx, h := range headers {
			align := "C"
			if idx == 2 || idx == 4 {
				align = "L"
			}
			pdf.CellFormat(colWidths[idx], 7, sanitizePDFText(h), "1", 0, align, true, 0, "")
		}
		pdf.Ln(-1)
	}

	if len(data.MeritList) == 0 {
		pdf.SetFont("Arial", "I", 9.5)
		pdf.SetTextColor(100, 116, 139)
		pdf.CellFormat(180, 10, sanitizePDFText("No ranked students found for the selected filter criteria."), "1", 1, "C", false, 0, "")
	} else {
		drawMeritHeader()
		for i, e := range data.MeritList {
			if pdf.GetY() > 260 {
				pdf.AddPage()
				drawMeritHeader()
			}
			if i%2 == 1 {
				pdf.SetFillColor(248, 250, 252)
			} else {
				pdf.SetFillColor(255, 255, 255)
			}
			pdf.SetTextColor(15, 23, 42)
			pdf.SetFont("Arial", "", 8)

			cRank := fmt.Sprintf("%d", e.ClassRank)
			if e.IsTie {
				cRank += " (T)"
			}
			sRank := fmt.Sprintf("%d", e.SectionRank)
			marksStr := fmt.Sprintf("%.0f/%.0f", e.TotalMarks, e.FullMarks)
			pctStr := fmt.Sprintf("%.2f%%", e.Percentage)
			gpaStr := fmt.Sprintf("%.2f %s", e.GPA, e.Grade)

			rowVals := []string{cRank, sRank, truncatePDFStr(e.Name, 29), e.RollNumber, truncatePDFStr(e.SectionName, 11), marksStr, pctStr, gpaStr}
			for colIdx, val := range rowVals {
				align := "C"
				if colIdx == 2 || colIdx == 4 {
					align = "L"
				}
				pdf.CellFormat(colWidths[colIdx], 6.5, sanitizePDFText(val), "1", 0, align, true, 0, "")
			}
			pdf.Ln(-1)
		}
	}

	// Failed & Incomplete Summaries
	if len(data.FailedList) > 0 {
		pdf.Ln(5)
		if pdf.GetY() > 245 {
			pdf.AddPage()
		}
		pdf.SetFont("Arial", "B", 10)
		pdf.SetTextColor(185, 28, 28)
		pdf.CellFormat(0, 6, sanitizePDFText(fmt.Sprintf("Failed Students (%d)", len(data.FailedList))), "", 1, "L", false, 0, "")
		pdf.SetFont("Arial", "", 8)
		pdf.SetTextColor(51, 65, 85)
		for _, f := range data.FailedList {
			if pdf.GetY() > 265 {
				pdf.AddPage()
			}
			line := fmt.Sprintf("- %s (Roll %s, %s): Total %.2f (%.2f%%) | Failed in: %s",
				f.Name, f.RollNumber, f.SectionName, f.TotalMarks, f.Percentage, strings.Join(f.FailedSubjects, ", "))
			pdf.CellFormat(0, 5, sanitizePDFText(truncatePDFStr(line, 115)), "", 1, "L", false, 0, "")
		}
	}

	if len(data.IncompleteList) > 0 {
		pdf.Ln(4)
		if pdf.GetY() > 245 {
			pdf.AddPage()
		}
		pdf.SetFont("Arial", "B", 10)
		pdf.SetTextColor(180, 83, 9)
		pdf.CellFormat(0, 6, sanitizePDFText(fmt.Sprintf("Incomplete Results (%d)", len(data.IncompleteList))), "", 1, "L", false, 0, "")
		pdf.SetFont("Arial", "", 8)
		pdf.SetTextColor(51, 65, 85)
		for _, inc := range data.IncompleteList {
			if pdf.GetY() > 265 {
				pdf.AddPage()
			}
			line := fmt.Sprintf("- %s (Roll %s, %s): Missing: %s",
				inc.Name, inc.RollNumber, inc.SectionName, strings.Join(inc.MissingSubjects, ", "))
			pdf.CellFormat(0, 5, sanitizePDFText(truncatePDFStr(line, 115)), "", 1, "L", false, 0, "")
		}
	}

	// Subject-Wise Highest Scorers
	if len(data.SubjectHighest) > 0 {
		pdf.Ln(5)
		if pdf.GetY() > 235 {
			pdf.AddPage()
		}
		pdf.SetFont("Arial", "B", 10)
		pdf.SetTextColor(30, 58, 138)
		pdf.CellFormat(0, 6, sanitizePDFText("Subject-Wise Highest Scorers"), "", 1, "L", false, 0, "")

		sCols := []float64{52, 28, 100}
		pdf.SetFillColor(241, 245, 249)
		pdf.SetTextColor(30, 41, 59)
		pdf.SetFont("Arial", "B", 8)
		pdf.CellFormat(sCols[0], 6.5, "Subject", "1", 0, "L", true, 0, "")
		pdf.CellFormat(sCols[1], 6.5, "Highest", "1", 0, "C", true, 0, "")
		pdf.CellFormat(sCols[2], 6.5, "Top Scorer(s)", "1", 1, "L", true, 0, "")

		pdf.SetFont("Arial", "", 8)
		for _, sh := range data.SubjectHighest {
			if pdf.GetY() > 265 {
				pdf.AddPage()
			}
			var names []string
			for _, sc := range sh.Scorers {
				names = append(names, fmt.Sprintf("%s (R:%s)", sc.Name, sc.RollNumber))
			}
			pdf.CellFormat(sCols[0], 6, sanitizePDFText(truncatePDFStr(sh.SubjectName, 30)), "1", 0, "L", false, 0, "")
			pdf.CellFormat(sCols[1], 6, sanitizePDFText(fmt.Sprintf("%.2f / %.0f", sh.HighestMarks, sh.FullMarks)), "1", 0, "C", false, 0, "")
			pdf.CellFormat(sCols[2], 6, sanitizePDFText(truncatePDFStr(strings.Join(names, ", "), 62)), "1", 1, "L", false, 0, "")
		}
	}

	// Signatures block if room at bottom
	if pdf.GetY() < 245 {
		drawSignatures(pdf, tCfg, pdf.GetY()+8)
	}

	var out bytes.Buffer
	if err := pdf.Output(&out); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func truncatePDFStr(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	if maxLen <= 3 {
		return s[:maxLen]
	}
	return s[:maxLen-3] + "..."
}
