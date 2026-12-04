package services

import (
	"bytes"
	"fmt"
	"strings"
	"time"
)

// GenerateTranscriptPDF produces a complete official academic transcript PDF document.
func GenerateTranscriptPDF(data *TranscriptData, certNumber string, issuedAt time.Time, cfg TranscriptConfig) ([]byte, error) {
	pdf := createBasePDF("Academic Transcript - "+data.Student.Name, certNumber, issuedAt, cfg)
	pdf.AddPage()

	// Top School Header
	drawHeader(pdf, "Official Academic Transcript", cfg)

	// Verification URL for QR code
	verifyURL := fmt.Sprintf("%s/verify/%s", strings.TrimRight(cfg.PublicBaseURL, "/"), certNumber)

	// Draw Top Meta Section: Student Details on Left, QR Code on Right
	topStartY := pdf.GetY() + 2
	pdf.SetY(topStartY)

	// Outer border for metadata
	pdf.SetDrawColor(226, 232, 240)
	pdf.SetFillColor(248, 250, 252)
	pdf.Rect(15, topStartY, 180, 36, "FD")

	// QR Code (size 26x26) on the right side
	qrX := 162.0
	qrY := topStartY + 3.0
	_ = drawQRCode(pdf, verifyURL, certNumber, qrX, qrY, 26)

	// Student Info (Left 2 columns)
	pdf.SetTextColor(30, 41, 59)

	// Row 1
	pdf.SetXY(18, topStartY+3)
	pdf.SetFont("Arial", "B", 8.5)
	pdf.CellFormat(24, 5, sanitizePDFText("Student Name:"), "", 0, "L", false, 0, "")
	pdf.SetFont("Arial", "", 8.5)
	pdf.CellFormat(60, 5, sanitizePDFText(data.Student.Name), "", 0, "L", false, 0, "")

	pdf.SetFont("Arial", "B", 8.5)
	pdf.CellFormat(22, 5, sanitizePDFText("Roll Number:"), "", 0, "L", false, 0, "")
	pdf.SetFont("Arial", "", 8.5)
	pdf.CellFormat(35, 5, sanitizePDFText(data.Student.RollNumber), "", 1, "L", false, 0, "")

	// Row 2
	pdf.SetXY(18, topStartY+8.5)
	pdf.SetFont("Arial", "B", 8.5)
	pdf.CellFormat(24, 5, sanitizePDFText("Class & Sec:"), "", 0, "L", false, 0, "")
	pdf.SetFont("Arial", "", 8.5)
	classSec := fmt.Sprintf("%s (%s)", data.Student.ClassName, data.Student.SectionName)
	if data.Student.SectionName == "" {
		classSec = data.Student.ClassName
	}
	pdf.CellFormat(60, 5, sanitizePDFText(classSec), "", 0, "L", false, 0, "")

	pdf.SetFont("Arial", "B", 8.5)
	pdf.CellFormat(25, 5, sanitizePDFText("Academic Year:"), "", 0, "L", false, 0, "")
	pdf.SetFont("Arial", "", 8.5)
	pdf.CellFormat(35, 5, sanitizePDFText(data.Session), "", 1, "L", false, 0, "")

	// Row 3
	pdf.SetXY(18, topStartY+14)
	pdf.SetFont("Arial", "B", 8.5)
	pdf.CellFormat(24, 5, sanitizePDFText("Guardian:"), "", 0, "L", false, 0, "")
	pdf.SetFont("Arial", "", 8.5)
	guardian := data.Student.GuardianName
	if guardian == "" {
		guardian = "N/A"
	}
	pdf.CellFormat(60, 5, sanitizePDFText(guardian), "", 0, "L", false, 0, "")

	pdf.SetFont("Arial", "B", 8.5)
	pdf.CellFormat(22, 5, sanitizePDFText("Date of Birth:"), "", 0, "L", false, 0, "")
	pdf.SetFont("Arial", "", 8.5)
	dobStr := "N/A"
	if data.Student.DOB != nil {
		dobStr = data.Student.DOB.Format("02 Jan 2006")
	}
	pdf.CellFormat(35, 5, sanitizePDFText(dobStr), "", 1, "L", false, 0, "")

	// Row 4
	pdf.SetXY(18, topStartY+19.5)
	pdf.SetFont("Arial", "B", 8.5)
	pdf.CellFormat(24, 5, sanitizePDFText("Gender:"), "", 0, "L", false, 0, "")
	pdf.SetFont("Arial", "", 8.5)
	genderStr := strings.Title(data.Student.Gender)
	if genderStr == "" {
		genderStr = "N/A"
	}
	pdf.CellFormat(60, 5, sanitizePDFText(genderStr), "", 0, "L", false, 0, "")

	pdf.SetFont("Arial", "B", 8.5)
	pdf.CellFormat(22, 5, sanitizePDFText("Admission:"), "", 0, "L", false, 0, "")
	pdf.SetFont("Arial", "", 8.5)
	admStr := "N/A"
	if data.Student.AdmissionDate != nil {
		admStr = data.Student.AdmissionDate.Format("02 Jan 2006")
	}
	pdf.CellFormat(35, 5, sanitizePDFText(admStr), "", 1, "L", false, 0, "")

	// Row 5: Certificate info
	pdf.SetXY(18, topStartY+25)
	pdf.SetFont("Arial", "B", 8.5)
	pdf.CellFormat(24, 5, sanitizePDFText("Cert Number:"), "", 0, "L", false, 0, "")
	pdf.SetFont("Arial", "B", 8.5)
	pdf.SetTextColor(30, 58, 138)
	pdf.CellFormat(60, 5, sanitizePDFText(certNumber), "", 0, "L", false, 0, "")

	pdf.SetFont("Arial", "B", 8.5)
	pdf.SetTextColor(30, 41, 59)
	pdf.CellFormat(22, 5, sanitizePDFText("Issue Date:"), "", 0, "L", false, 0, "")
	pdf.SetFont("Arial", "", 8.5)
	pdf.CellFormat(35, 5, sanitizePDFText(issuedAt.Format("02 Jan 2006")), "", 1, "L", false, 0, "")

	// Micro instruction under QR
	pdf.SetXY(qrX-5, qrY+26)
	pdf.SetFont("Arial", "I", 6.5)
	pdf.SetTextColor(100, 116, 139)
	pdf.CellFormat(36, 3, sanitizePDFText("Scan to verify online"), "", 0, "C", false, 0, "")

	pdf.SetY(topStartY + 40)

	// If no exam records available
	if !data.HasRecords || len(data.Exams) == 0 {
		pdf.Ln(4)
		pdf.SetFillColor(254, 242, 242)
		pdf.SetDrawColor(252, 165, 165)
		pdf.SetTextColor(153, 27, 27)
		pdf.SetFont("Arial", "B", 10)
		msg := data.Message
		if msg == "" {
			msg = "No examination records available"
		}
		pdf.CellFormat(180, 12, sanitizePDFText("Notice: "+msg), "1", 1, "C", true, 0, "")
		pdf.Ln(10)
		drawSignatures(pdf, cfg, pdf.GetY())
		var buf bytes.Buffer
		err := pdf.Output(&buf)
		return buf.Bytes(), err
	}

	// Exam Tables
	for _, exam := range data.Exams {
		// Check space before starting exam table
		if pdf.GetY() > 210 {
			pdf.AddPage()
		}

		// Exam Header
		pdf.SetFont("Arial", "B", 9.5)
		pdf.SetTextColor(30, 58, 138)
		pdf.SetFillColor(241, 245, 249)
		pdf.SetDrawColor(203, 213, 225)
		pdf.CellFormat(180, 6, sanitizePDFText("  "+exam.ExamName+" (Session: "+exam.Session+")"), "1", 1, "L", true, 0, "")

		// Table Column Headers: Subject(70), Code(20), FullMarks(22), Obtained(22), %(20), Grade(12), GP(14) = 180
		pdf.SetFont("Arial", "B", 8)
		pdf.SetTextColor(51, 65, 85)
		pdf.SetFillColor(226, 232, 240)
		pdf.CellFormat(70, 5, sanitizePDFText("Subject Name"), "1", 0, "L", true, 0, "")
		pdf.CellFormat(20, 5, sanitizePDFText("Code"), "1", 0, "C", true, 0, "")
		pdf.CellFormat(22, 5, sanitizePDFText("Full Marks"), "1", 0, "C", true, 0, "")
		pdf.CellFormat(22, 5, sanitizePDFText("Marks Obt."), "1", 0, "C", true, 0, "")
		pdf.CellFormat(20, 5, sanitizePDFText("Percentage"), "1", 0, "C", true, 0, "")
		pdf.CellFormat(12, 5, sanitizePDFText("Grade"), "1", 0, "C", true, 0, "")
		pdf.CellFormat(14, 5, sanitizePDFText("Point"), "1", 1, "C", true, 0, "")

		// Table Rows
		pdf.SetFont("Arial", "", 8)
		for i, sub := range exam.Subjects {
			fill := i%2 == 1
			if fill {
				pdf.SetFillColor(248, 250, 252)
			} else {
				pdf.SetFillColor(255, 255, 255)
			}

			// Red text for failed subjects
			if sub.Grade == "F" {
				pdf.SetTextColor(185, 28, 28)
			} else {
				pdf.SetTextColor(30, 41, 59)
			}

			pdf.CellFormat(70, 4.5, sanitizePDFText(" "+sub.SubjectName), "1", 0, "L", fill, 0, "")
			pdf.CellFormat(20, 4.5, sanitizePDFText(sub.SubjectCode), "1", 0, "C", fill, 0, "")
			pdf.CellFormat(22, 4.5, fmt.Sprintf("%.0f", sub.FullMarks), "1", 0, "C", fill, 0, "")
			pdf.CellFormat(22, 4.5, fmt.Sprintf("%.1f", sub.MarksObtained), "1", 0, "C", fill, 0, "")
			pdf.CellFormat(20, 4.5, fmt.Sprintf("%.1f%%", sub.Percentage), "1", 0, "C", fill, 0, "")
			pdf.CellFormat(12, 4.5, sanitizePDFText(sub.Grade), "1", 0, "C", fill, 0, "")
			pdf.CellFormat(14, 4.5, fmt.Sprintf("%.2f", sub.GradePoint), "1", 1, "C", fill, 0, "")
		}

		// Exam Subtotal Row
		pdf.SetFont("Arial", "B", 8)
		pdf.SetTextColor(30, 41, 59)
		pdf.SetFillColor(241, 245, 249)
		pdf.CellFormat(90, 5, sanitizePDFText(" Exam Total & Summary"), "1", 0, "L", true, 0, "")
		pdf.CellFormat(22, 5, fmt.Sprintf("%.0f", exam.TotalFullMarks), "1", 0, "C", true, 0, "")
		pdf.CellFormat(22, 5, fmt.Sprintf("%.1f", exam.TotalMarksObtained), "1", 0, "C", true, 0, "")
		pdf.CellFormat(20, 5, fmt.Sprintf("%.1f%%", exam.ExamPercentage), "1", 0, "C", true, 0, "")
		
		gpaText := fmt.Sprintf("GPA: %.2f", exam.ExamGPA)
		if exam.HasFail {
			pdf.SetTextColor(185, 28, 28)
			gpaText = "FAIL (0.00)"
		} else {
			pdf.SetTextColor(22, 101, 52)
		}
		pdf.CellFormat(26, 5, sanitizePDFText(gpaText), "1", 1, "C", true, 0, "")
		pdf.Ln(2)
	}

	// Overall Summary Box
	if pdf.GetY() > 215 {
		pdf.AddPage()
	}

	summaryY := pdf.GetY() + 1
	pdf.SetY(summaryY)
	pdf.SetDrawColor(30, 58, 138)
	pdf.SetLineWidth(0.4)
	pdf.SetFillColor(248, 250, 252)
	pdf.Rect(15, summaryY, 180, 22, "FD")

	pdf.SetXY(18, summaryY+2)
	pdf.SetFont("Arial", "B", 9)
	pdf.SetTextColor(30, 58, 138)
	pdf.CellFormat(0, 5, sanitizePDFText("OVERALL CUMULATIVE TRANSCRIPT RESULT"), "", 1, "L", false, 0, "")

	pdf.SetXY(18, summaryY+7.5)
	pdf.SetFont("Arial", "", 8.5)
	pdf.SetTextColor(51, 65, 85)
	pdf.CellFormat(45, 4.5, fmt.Sprintf("Total Marks: %.1f / %.0f", data.TotalMarks, data.OverallFullMarks), "", 0, "L", false, 0, "")
	pdf.CellFormat(45, 4.5, fmt.Sprintf("Overall Marks: %.2f%%", data.OverallPercentage), "", 0, "L", false, 0, "")
	
	pdf.SetFont("Arial", "B", 9)
	pdf.SetTextColor(30, 41, 59)
	pdf.CellFormat(45, 4.5, fmt.Sprintf("Cumulative GPA: %.2f", data.OverallGPA), "", 0, "L", false, 0, "")

	// Passed / Failed Badge
	pdf.SetFont("Arial", "B", 10)
	if data.Passed {
		pdf.SetTextColor(22, 101, 52) // Emerald Green
		pdf.CellFormat(40, 4.5, sanitizePDFText("RESULT: PASSED"), "", 1, "R", false, 0, "")
	} else {
		pdf.SetTextColor(185, 28, 28) // Red
		pdf.CellFormat(40, 4.5, sanitizePDFText("RESULT: FAILED"), "", 1, "R", false, 0, "")
	}

	// Failed Subjects row if any
	pdf.SetXY(18, summaryY+13.5)
	if len(data.FailedSubjects) > 0 {
		pdf.SetFont("Arial", "B", 8)
		pdf.SetTextColor(185, 28, 28)
		failedStr := fmt.Sprintf("Failed Subject(s): %s (Fails prevent passing and set session GPA to 0.00)", strings.Join(data.FailedSubjects, ", "))
		pdf.CellFormat(0, 4, sanitizePDFText(failedStr), "", 1, "L", false, 0, "")
	} else {
		pdf.SetFont("Arial", "I", 8)
		pdf.SetTextColor(71, 85, 105)
		pdf.CellFormat(0, 4, sanitizePDFText("Student has successfully met all academic standards for this session."), "", 1, "L", false, 0, "")
	}

	pdf.SetY(summaryY + 25)

	// Compact Grading Scale Legend
	if pdf.GetY() > 230 {
		pdf.AddPage()
	}
	pdf.SetDrawColor(226, 232, 240)
	pdf.SetFillColor(241, 245, 249)
	pdf.SetFont("Arial", "", 7)
	pdf.SetTextColor(100, 116, 139)
	legend := "Grading Scale (5.0 Max): 80-100% = A+ (5.0) | 70-79% = A (4.0) | 60-69% = A- (3.5) | 50-59% = B (3.0) | 40-49% = C (2.0) | 33-39% = D (1.0) | Below 33% = F (0.0)"
	pdf.CellFormat(180, 4, sanitizePDFText(legend), "1", 1, "C", true, 0, "")

	// Signatures Block
	sigY := pdf.GetY() + 4
	if sigY > 245 {
		pdf.AddPage()
		sigY = 20
	}
	drawSignatures(pdf, cfg, sigY)

	var buf bytes.Buffer
	err := pdf.Output(&buf)
	return buf.Bytes(), err
}
