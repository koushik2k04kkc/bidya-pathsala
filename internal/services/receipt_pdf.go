package services

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/go-pdf/fpdf"
	"github.com/user/vidya-pathsala/internal/models"
)

// RenderReceiptPDF renders an official A4 payment receipt via go-pdf/fpdf with QR verification
// and a clear simulated banner/watermark when Payment.Mode == "simulated".
func RenderReceiptPDF(rec *models.Receipt, cfg FeePaymentConfig) ([]byte, error) {
	if rec == nil {
		return nil, fmt.Errorf("receipt is nil")
	}

	tCfg := TranscriptConfig{
		SchoolName:     cfg.SchoolName,
		SchoolAddress:  cfg.SchoolAddress,
		SchoolPhone:    cfg.SchoolPhone,
		SchoolLogoPath: cfg.SchoolLogoPath,
		PrincipalName:  cfg.PrincipalName,
		PublicBaseURL:  cfg.PublicBaseURL,
	}
	if tCfg.SchoolName == "" {
		tCfg.SchoolName = DefaultTranscriptSchoolName
	}
	if tCfg.SchoolAddress == "" {
		tCfg.SchoolAddress = DefaultTranscriptSchoolAddress
	}
	if tCfg.SchoolPhone == "" {
		tCfg.SchoolPhone = DefaultTranscriptSchoolPhone
	}
	if tCfg.PublicBaseURL == "" {
		tCfg.PublicBaseURL = DefaultTranscriptPublicBaseURL
	}

	var snap ReceiptSnapshot
	if rec.Snapshot != "" {
		_ = json.Unmarshal([]byte(rec.Snapshot), &snap)
	}
	if snap.ReceiptNumber == "" {
		snap.ReceiptNumber = rec.ReceiptNumber
	}
	if snap.Amount == 0 {
		snap.Amount = rec.Amount
	}
	if rec.Payment != nil {
		if snap.PaymentRef == "" {
			snap.PaymentRef = rec.Payment.PaymentRef
		}
		if snap.Method == "" {
			snap.Method = rec.Payment.Method
		}
		if snap.Mode == "" {
			snap.Mode = rec.Payment.Mode
		}
		if snap.ProviderTxnID == "" {
			snap.ProviderTxnID = rec.Payment.ProviderTxnID
		}
	}
	if rec.Student != nil {
		if snap.RollNumber == "" {
			snap.RollNumber = rec.Student.RollNumber
		}
		if snap.StudentName == "" && rec.Student.User != nil {
			snap.StudentName = rec.Student.User.Name
		}
		if snap.ClassName == "" && rec.Student.Class != nil {
			snap.ClassName = rec.Student.Class.Name
		}
		if snap.SectionName == "" && rec.Student.Section != nil {
			snap.SectionName = rec.Student.Section.Name
		}
	}

	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(15, 14, 15)
	pdf.SetAutoPageBreak(true, 22)
	pdf.AliasNbPages("{nb}")
	pdf.SetTitle("Fee Payment Receipt "+rec.ReceiptNumber, true)
	pdf.SetAuthor(tCfg.SchoolName, true)
	pdf.SetCreator("Bidya Pathsala Fee Management", true)

	pdf.SetFooterFunc(func() {
		pdf.SetY(-18)
		pdf.SetFont("Arial", "I", 8)
		pdf.SetTextColor(100, 116, 139)
		pdf.CellFormat(0, 4, sanitizePDFText("Verify authenticity online at "+strings.TrimRight(tCfg.PublicBaseURL, "/")+"/verify-receipt/"+rec.ReceiptNumber), "", 1, "C", false, 0, "")
		pdf.CellFormat(0, 4, sanitizePDFText(fmt.Sprintf("Receipt: %s  |  Issued: %s  |  Page %d of {nb}",
			rec.ReceiptNumber, rec.IssuedAt.Format("02 Jan 2006"), pdf.PageNo())), "", 0, "C", false, 0, "")
	})

	pdf.AddPage()
	drawHeader(pdf, "Official Tuition Fee Receipt", tCfg)

	// Simulated banner / watermark notice
	if snap.Mode == models.PaymentModeSimulated {
		pdf.SetFillColor(254, 243, 199)
		pdf.SetDrawColor(217, 119, 6)
		pdf.SetTextColor(146, 64, 14)
		pdf.SetFont("Arial", "B", 10)
		pdf.CellFormat(180, 7.5, sanitizePDFText("SIMULATED PAYMENT - NOT REAL MONEY"), "1", 1, "C", true, 0, "")
		pdf.Ln(2)
	}

	if rec.Status == models.ReceiptStatusVoid {
		pdf.SetFillColor(254, 226, 226)
		pdf.SetDrawColor(220, 38, 38)
		pdf.SetTextColor(153, 27, 27)
		pdf.SetFont("Arial", "B", 10)
		pdf.CellFormat(180, 7.5, sanitizePDFText("VOID RECEIPT - CANCELLED ("+rec.VoidReason+")"), "1", 1, "C", true, 0, "")
		pdf.Ln(2)
	}

	// Info Box + QR Code
	boxY := pdf.GetY()
	pdf.SetFillColor(248, 250, 252)
	pdf.SetDrawColor(203, 213, 225)
	pdf.Rect(15, boxY, 180, 40, "FD")

	verifyURL := fmt.Sprintf("%s/verify-receipt/%s", strings.TrimRight(tCfg.PublicBaseURL, "/"), rec.ReceiptNumber)
	_ = drawQRCode(pdf, verifyURL, rec.ReceiptNumber, 161, boxY+5, 28)

	rows := [][2]string{
		{"Receipt Number", rec.ReceiptNumber},
		{"Payment Reference", nonEmptyOrDash(snap.PaymentRef)},
		{"Transaction ID", nonEmptyOrDash(snap.ProviderTxnID)},
		{"Student Name", nonEmptyOrDash(snap.StudentName)},
		{"Roll / Class", strings.TrimSpace(fmt.Sprintf("%s  |  %s %s", snap.RollNumber, snap.ClassName, snap.SectionName))},
		{"Method & Mode", fmt.Sprintf("%s (%s)", strings.ToUpper(nonEmptyOrDash(snap.Method)), nonEmptyOrDash(snap.Mode))},
		{"Issue Date", rec.IssuedAt.Format("02 Jan 2006 15:04")},
	}
	pdf.SetY(boxY + 2.5)
	for _, r := range rows {
		pdf.SetX(18)
		pdf.SetFont("Arial", "B", 8.5)
		pdf.SetTextColor(71, 85, 105)
		pdf.CellFormat(36, 5, sanitizePDFText(r[0]+":"), "", 0, "L", false, 0, "")
		pdf.SetFont("Arial", "", 8.5)
		pdf.SetTextColor(15, 23, 42)
		pdf.CellFormat(104, 5, sanitizePDFText(r[1]), "", 1, "L", false, 0, "")
	}

	pdf.SetY(boxY + 45)

	// Items table
	pdf.SetFillColor(30, 58, 138)
	pdf.SetTextColor(255, 255, 255)
	pdf.SetDrawColor(30, 58, 138)
	pdf.SetFont("Arial", "B", 9)
	pdf.CellFormat(20, 7, sanitizePDFText("#"), "1", 0, "C", true, 0, "")
	pdf.CellFormat(115, 7, sanitizePDFText("Fee Description / Period"), "1", 0, "L", true, 0, "")
	pdf.CellFormat(45, 7, sanitizePDFText("Amount (BDT)"), "1", 1, "R", true, 0, "")

	pdf.SetFont("Arial", "", 9)
	pdf.SetDrawColor(226, 232, 240)
	if len(snap.Items) == 0 {
		pdf.SetFillColor(255, 255, 255)
		pdf.SetTextColor(30, 41, 59)
		pdf.CellFormat(20, 6.5, "1", "1", 0, "C", true, 0, "")
		pdf.CellFormat(115, 6.5, sanitizePDFText("Tuition Fee Payment"), "1", 0, "L", true, 0, "")
		pdf.CellFormat(45, 6.5, fmt.Sprintf("BDT %.2f", snap.Amount), "1", 1, "R", true, 0, "")
	} else {
		for idx, it := range snap.Items {
			if idx%2 == 1 {
				pdf.SetFillColor(248, 250, 252)
			} else {
				pdf.SetFillColor(255, 255, 255)
			}
			pdf.SetTextColor(30, 41, 59)
			pdf.CellFormat(20, 6.5, fmt.Sprintf("%d", idx+1), "1", 0, "C", true, 0, "")
			pdf.CellFormat(115, 6.5, sanitizePDFText("Monthly Tuition Fee - "+it.Period), "1", 0, "L", true, 0, "")
			pdf.CellFormat(45, 6.5, fmt.Sprintf("BDT %.2f", it.Amount), "1", 1, "R", true, 0, "")
		}
	}

	// Total row
	pdf.SetFillColor(241, 245, 249)
	pdf.SetFont("Arial", "B", 9.5)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(135, 7.5, sanitizePDFText("Total Settled Amount"), "1", 0, "R", true, 0, "")
	pdf.CellFormat(45, 7.5, fmt.Sprintf("BDT %.2f", rec.Amount), "1", 1, "R", true, 0, "")

	pdf.Ln(12)
	drawSignatures(pdf, tCfg, pdf.GetY())

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, fmt.Errorf("failed generating receipt PDF: %w", err)
	}
	return buf.Bytes(), nil
}
