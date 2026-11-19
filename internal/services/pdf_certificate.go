package services

import (
	"bytes"
	"fmt"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"
)

// getGenderGrammar returns relationship and pronouns according to student gender.
func getGenderGrammar(gender string) (childOf, subj, poss, obj string) {
	switch strings.ToLower(strings.TrimSpace(gender)) {
	case "male", "m", "boy":
		return "son of", "He", "his", "him"
	case "female", "f", "girl":
		return "daughter of", "She", "her", "her"
	default:
		return "child of", "They", "their", "them"
	}
}

// drawCertificateBorder draws classic ornate double borders around the certificate page.
func drawCertificateBorder(pdf *fpdf.Fpdf) {
	// Outer border
	pdf.SetDrawColor(30, 58, 138) // Deep Blue
	pdf.SetLineWidth(1.2)
	pdf.Rect(10, 10, 190, 277, "D")

	// Inner border
	pdf.SetDrawColor(148, 163, 184) // Slate
	pdf.SetLineWidth(0.4)
	pdf.Rect(12, 12, 186, 273, "D")
}

// GenerateTestimonialPDF produces an official testimonial certificate PDF.
func GenerateTestimonialPDF(data *TestimonialData, certNumber string, issuedAt time.Time, cfg TranscriptConfig) ([]byte, error) {
	pdf := createBasePDF("Testimonial Certificate - "+data.Student.Name, certNumber, issuedAt, cfg)
	pdf.AddPage()

	drawCertificateBorder(pdf)
	drawHeader(pdf, "Testimonial Certificate", cfg)

	verifyURL := fmt.Sprintf("%s/verify/%s", strings.TrimRight(cfg.PublicBaseURL, "/"), certNumber)

	// Top Meta: Cert No and Date
	metaY := pdf.GetY() + 4
	pdf.SetXY(16, metaY)
	pdf.SetFont("Arial", "B", 8.5)
	pdf.SetTextColor(30, 41, 59)
	pdf.CellFormat(30, 5, sanitizePDFText("Certificate No:"), "", 0, "L", false, 0, "")
	pdf.SetFont("Arial", "B", 8.5)
	pdf.SetTextColor(30, 58, 138)
	pdf.CellFormat(60, 5, sanitizePDFText(certNumber), "", 0, "L", false, 0, "")

	pdf.SetFont("Arial", "B", 8.5)
	pdf.SetTextColor(30, 41, 59)
	pdf.CellFormat(25, 5, sanitizePDFText("Date of Issue:"), "", 0, "R", false, 0, "")
	pdf.SetFont("Arial", "", 8.5)
	pdf.CellFormat(50, 5, sanitizePDFText(issuedAt.Format("02 January 2006")), "", 1, "L", false, 0, "")

	// QR Code in upper section
	qrX := 160.0
	qrY := metaY + 8.0
	_ = drawQRCode(pdf, verifyURL, certNumber, qrX, qrY, 26)
	pdf.SetXY(qrX-5, qrY+26)
	pdf.SetFont("Arial", "I", 6.5)
	pdf.SetTextColor(100, 116, 139)
	pdf.CellFormat(36, 3, sanitizePDFText("Scan to verify"), "", 0, "C", false, 0, "")

	childOf, subj, poss, obj := getGenderGrammar(data.Student.Gender)

	guardian := data.Student.GuardianName
	if guardian == "" {
		guardian = "Guardian"
	}
	classSec := data.Student.ClassName
	if data.Student.SectionName != "" {
		classSec = fmt.Sprintf("%s, Section: %s", data.Student.ClassName, data.Student.SectionName)
	}

	bodyY := metaY + 14.0
	pdf.SetY(bodyY)

	// Student Name Emphasis Line
	pdf.SetFont("Arial", "I", 11)
	pdf.SetTextColor(51, 65, 85)
	pdf.CellFormat(140, 7, sanitizePDFText("This is to solemnly certify that:"), "", 1, "L", false, 0, "")

	pdf.SetFont("Arial", "B", 14)
	pdf.SetTextColor(30, 58, 138)
	pdf.CellFormat(140, 8, sanitizePDFText(data.Student.Name), "", 1, "L", false, 0, "")

	pdf.Ln(12)

	// Main Testimonial Narrative
	pdf.SetX(18)
	pdf.SetFont("Arial", "", 10.5)
	pdf.SetTextColor(30, 41, 59)

	admDateStr := "the institutional records"
	if data.AdmissionDate != nil {
		admDateStr = data.AdmissionDate.Format("02 January 2006")
	}

	p1 := fmt.Sprintf("%s, %s %s, bearing Roll Number %s, was a registered student of this school in %s during the academic session %s. %s was officially admitted to this institution on %s.",
		subj, childOf, guardian, data.Student.RollNumber, classSec, data.Session, subj, admDateStr)

	pdf.MultiCell(174, 6.5, sanitizePDFText(p1), "", "L", false)
	pdf.Ln(4)

	var p2 string
	if data.LatestFinalGPA != nil {
		p2 = fmt.Sprintf("During %s academic tenure at %s, %s maintained commendable scholarly diligence and successfully completed the evaluation with an earned Grade Point Average (GPA) of %.2f on a 5.0 scale in the Final Examination.",
			poss, cfg.SchoolName, strings.ToLower(subj), *data.LatestFinalGPA)
	} else {
		p2 = fmt.Sprintf("During %s academic tenure at %s, %s regularly attended instructional periods and satisfactorily participated in prescribed curricular activities.",
			poss, cfg.SchoolName, strings.ToLower(subj))
	}
	pdf.SetX(18)
	pdf.MultiCell(174, 6.5, sanitizePDFText(p2), "", "L", false)
	pdf.Ln(4)

	p3 := fmt.Sprintf("To the best of our knowledge and according to our official registry, %s bears an unblemished moral character, exemplary demeanor, and has never engaged in any activity detrimental to the discipline of the institution or the state.",
		strings.ToLower(subj))
	pdf.SetX(18)
	pdf.MultiCell(174, 6.5, sanitizePDFText(p3), "", "L", false)
	pdf.Ln(4)

	p4 := fmt.Sprintf("We hold %s in high esteem and sincerely wish %s prosperity, good health, and glorious success in all future educational pursuits and life endeavors.",
		obj, obj)
	pdf.SetX(18)
	pdf.MultiCell(174, 6.5, sanitizePDFText(p4), "", "L", false)

	// Signatures
	drawSignatures(pdf, cfg, 215)

	var buf bytes.Buffer
	err := pdf.Output(&buf)
	return buf.Bytes(), err
}

// GenerateBonafidePDF produces an official bonafide student certificate PDF.
func GenerateBonafidePDF(data *BonafideData, certNumber string, issuedAt time.Time, cfg TranscriptConfig) ([]byte, error) {
	pdf := createBasePDF("Bonafide Certificate - "+data.Student.Name, certNumber, issuedAt, cfg)
	pdf.AddPage()

	drawCertificateBorder(pdf)
	drawHeader(pdf, "Bonafide Student Certificate", cfg)

	verifyURL := fmt.Sprintf("%s/verify/%s", strings.TrimRight(cfg.PublicBaseURL, "/"), certNumber)

	// Top Meta: Cert No and Date
	metaY := pdf.GetY() + 4
	pdf.SetXY(16, metaY)
	pdf.SetFont("Arial", "B", 8.5)
	pdf.SetTextColor(30, 41, 59)
	pdf.CellFormat(30, 5, sanitizePDFText("Certificate No:"), "", 0, "L", false, 0, "")
	pdf.SetFont("Arial", "B", 8.5)
	pdf.SetTextColor(30, 58, 138)
	pdf.CellFormat(60, 5, sanitizePDFText(certNumber), "", 0, "L", false, 0, "")

	pdf.SetFont("Arial", "B", 8.5)
	pdf.SetTextColor(30, 41, 59)
	pdf.CellFormat(25, 5, sanitizePDFText("Date of Issue:"), "", 0, "R", false, 0, "")
	pdf.SetFont("Arial", "", 8.5)
	pdf.CellFormat(50, 5, sanitizePDFText(issuedAt.Format("02 January 2006")), "", 1, "L", false, 0, "")

	// QR Code in upper section
	qrX := 160.0
	qrY := metaY + 8.0
	_ = drawQRCode(pdf, verifyURL, certNumber, qrX, qrY, 26)
	pdf.SetXY(qrX-5, qrY+26)
	pdf.SetFont("Arial", "I", 6.5)
	pdf.SetTextColor(100, 116, 139)
	pdf.CellFormat(36, 3, sanitizePDFText("Scan to verify"), "", 0, "C", false, 0, "")

	childOf, subj, poss, _ := getGenderGrammar(data.Student.Gender)

	guardian := data.Student.GuardianName
	if guardian == "" {
		guardian = "Guardian"
	}
	classSec := data.Student.ClassName
	if data.Student.SectionName != "" {
		classSec = fmt.Sprintf("%s, Section: %s", data.Student.ClassName, data.Student.SectionName)
	}

	bodyY := metaY + 14.0
	pdf.SetY(bodyY)

	pdf.SetFont("Arial", "I", 11)
	pdf.SetTextColor(51, 65, 85)
	pdf.CellFormat(140, 7, sanitizePDFText("TO WHOM IT MAY CONCERN"), "", 1, "L", false, 0, "")

	pdf.Ln(4)
	pdf.SetFont("Arial", "B", 14)
	pdf.SetTextColor(30, 58, 138)
	pdf.CellFormat(140, 8, sanitizePDFText(data.Student.Name), "", 1, "L", false, 0, "")

	pdf.Ln(12)

	pdf.SetX(18)
	pdf.SetFont("Arial", "", 10.5)
	pdf.SetTextColor(30, 41, 59)

	admDateStr := "our admission registry"
	if data.AdmissionDate != nil {
		admDateStr = data.AdmissionDate.Format("02 January 2006")
	}

	p1 := fmt.Sprintf("This is to certify that %s, %s %s, is a bonafide and regular student of %s. %s is currently pursuing studies in %s under Roll Number %s for the academic session %s.",
		data.Student.Name, childOf, guardian, cfg.SchoolName, subj, classSec, data.Student.RollNumber, data.Session)
	pdf.MultiCell(174, 6.5, sanitizePDFText(p1), "", "L", false)
	pdf.Ln(4)

	dobStr := ""
	if data.Student.DOB != nil {
		dobStr = fmt.Sprintf(" %s date of birth recorded in the institutional register is %s.", poss, data.Student.DOB.Format("02 January 2006"))
	}

	p2 := fmt.Sprintf("According to school records, %s was admitted on %s.%s During %s stay here, %s has maintained good conduct, disciplined behavior, and sincere devotion to studies.",
		strings.ToLower(subj), admDateStr, dobStr, poss, strings.ToLower(subj))
	pdf.SetX(18)
	pdf.MultiCell(174, 6.5, sanitizePDFText(p2), "", "L", false)
	pdf.Ln(4)

	purpose := data.Purpose
	if purpose == "" {
		purpose = "official, educational, and scholarship verification purposes"
	}
	p3 := fmt.Sprintf("This certificate is issued upon the formal request of the student/guardian for %s. We confirm that %s is in good standing with the institution.",
		purpose, strings.ToLower(subj))
	pdf.SetX(18)
	pdf.MultiCell(174, 6.5, sanitizePDFText(p3), "", "L", false)

	// Signatures
	drawSignatures(pdf, cfg, 215)

	var buf bytes.Buffer
	err := pdf.Output(&buf)
	return buf.Bytes(), err
}
