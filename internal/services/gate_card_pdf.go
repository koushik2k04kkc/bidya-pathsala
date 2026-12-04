package services

import (
	"bytes"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"
	"github.com/skip2/go-qrcode"
	"github.com/user/vidya-pathsala/internal/models"
)

// GenerateQRPNG generates a 256x256 PNG QR code with medium error correction.
func GenerateQRPNG(token string) ([]byte, error) {
	return qrcode.Encode(token, qrcode.Medium, 256)
}

// sanitizeCardText replaces unsupported runes with ASCII/Latin-1 characters or '?'.
func sanitizeCardText(s string) string {
	s = strings.ReplaceAll(s, "“", "\"")
	s = strings.ReplaceAll(s, "”", "\"")
	s = strings.ReplaceAll(s, "‘", "'")
	s = strings.ReplaceAll(s, "’", "'")
	s = strings.ReplaceAll(s, "–", "-")
	s = strings.ReplaceAll(s, "—", "-")

	var b strings.Builder
	for _, r := range s {
		if r >= 32 && r <= 126 {
			b.WriteRune(r)
		} else if r >= 160 && r <= 255 {
			b.WriteRune(r)
		} else {
			b.WriteRune('?')
		}
	}
	return b.String()
}

// drawCardContent renders the graphical elements of a single ID card at (x, y) with size 86x54 mm.
func drawCardContent(pdf *fpdf.Fpdf, x, y float64, student *models.Student, token string, cfg GateConfig, drawCutBorder bool) error {
	w := 86.0
	h := 54.0

	// 1. Card Background & Outer Boundary
	pdf.SetFillColor(255, 255, 255)
	if drawCutBorder {
		pdf.SetDrawColor(203, 213, 225) // light slate cut border
		pdf.SetLineWidth(0.2)
		pdf.Rect(x, y, w, h, "FD")
	} else {
		pdf.SetDrawColor(30, 58, 138)
		pdf.SetLineWidth(0.4)
		pdf.Rect(x, y, w, h, "FD")
	}

	// 2. Top Banner Header (School Crest Logo + Name + Location)
	bannerH := 11.0
	pdf.SetFillColor(30, 58, 138) // Deep Blue
	pdf.Rect(x, y, w, bannerH, "F")

	schoolName := cfg.SchoolName
	if schoolName == "" {
		schoolName = DefaultGateSchoolName
	}
	schoolAddr := cfg.SchoolAddress
	if schoolAddr == "" {
		schoolAddr = DefaultGateSchoolAddress
	}

	logoPath, hasLogo := resolvePDFLogoPath(cfg.SchoolLogoPath)
	textX := x
	textW := w
	if hasLogo {
		logoSize := 8.6
		opts := fpdf.ImageOptions{ImageType: "PNG", ReadDpi: true}
		pdf.ImageOptions(logoPath, x+2.5, y+1.2, logoSize, logoSize, false, opts, 0, "")
		textX = x + 12.0
		textW = w - 14.0
	}

	pdf.SetXY(textX, y+1.5)
	pdf.SetFont("Arial", "B", 8)
	pdf.SetTextColor(255, 255, 255)
	pdf.CellFormat(textW, 4, sanitizeCardText(strings.ToUpper(schoolName)), "", 1, "C", false, 0, "")

	pdf.SetXY(textX, y+5.8)
	pdf.SetFont("Arial", "", 5.6)
	pdf.SetTextColor(226, 232, 240)
	pdf.CellFormat(textW, 3.2, sanitizeCardText(schoolAddr+"  |  STUDENT SMART GATE ID"), "", 1, "C", false, 0, "")

	// 3. QR Code (on the right: 28x28 mm at x+54, y+13)
	qrSize := 28.0
	qrX := x + w - qrSize - 3.5
	qrY := y + bannerH + 3.0

	qrPng, err := GenerateQRPNG(token)
	if err == nil {
		imageKey := fmt.Sprintf("qr_card_%d_%d", student.ID, time.Now().UnixNano())
		opts := fpdf.ImageOptions{ImageType: "PNG"}
		reader := bytes.NewReader(qrPng)
		pdf.RegisterImageOptionsReader(imageKey, opts, reader)
		pdf.ImageOptions(imageKey, qrX, qrY, qrSize, qrSize, false, opts, 0, "")
	}

	pdf.SetXY(qrX, qrY+qrSize+1.0)
	pdf.SetFont("Arial", "I", 5.5)
	pdf.SetTextColor(100, 116, 139)
	pdf.CellFormat(qrSize, 3, sanitizeCardText("Scan at Gate"), "", 0, "C", false, 0, "")

	// 4. Photo on the Left (18x22 mm at x+4, y+13)
	photoX := x + 4.0
	photoY := y + bannerH + 3.0
	photoW := 18.0
	photoH := 22.0

	photoDrawn := false
	if student.Photo != "" {
		if file, err := os.Open(student.Photo); err == nil {
			if _, format, err := image.DecodeConfig(file); err == nil {
				opts := fpdf.ImageOptions{ImageType: strings.ToUpper(format)}
				pdf.ImageOptions(student.Photo, photoX, photoY, photoW, photoH, false, opts, 0, "")
				photoDrawn = true
			}
			file.Close()
		}
	}

	if !photoDrawn {
		// Draw photo placeholder box
		pdf.SetDrawColor(203, 213, 225)
		pdf.SetFillColor(241, 245, 249)
		pdf.SetLineWidth(0.2)
		pdf.Rect(photoX, photoY, photoW, photoH, "FD")

		pdf.SetXY(photoX, photoY+9.0)
		pdf.SetFont("Arial", "", 6)
		pdf.SetTextColor(148, 163, 184)
		pdf.CellFormat(photoW, 3, sanitizeCardText("PHOTO"), "", 0, "C", false, 0, "")
	}

	// 5. Student Details (Center Column)
	detailsX := photoX + photoW + 2.8
	detailsW := qrX - detailsX - 1.5

	studentName := "Student"
	if student.User != nil && student.User.Name != "" {
		studentName = student.User.Name
	}
	className := "-"
	if student.Class != nil && student.Class.Name != "" {
		className = student.Class.Name
	}
	sectionName := ""
	if student.Section != nil && student.Section.Name != "" {
		sectionName = student.Section.Name
	}
	classSec := className
	if sectionName != "" {
		classSec = fmt.Sprintf("%s (%s)", className, sectionName)
	}
	if !strings.HasPrefix(strings.ToLower(classSec), "class") {
		classSec = "Class: " + classSec
	}

	// Name rendering (auto shrink if long)
	pdf.SetXY(detailsX, photoY)
	pdf.SetTextColor(30, 41, 59)
	nameLen := len(studentName)
	if nameLen > 35 {
		pdf.SetFont("Arial", "B", 6.5)
	} else if nameLen > 24 {
		pdf.SetFont("Arial", "B", 7)
	} else {
		pdf.SetFont("Arial", "B", 8)
	}
	// MultiCell for wrapped name if needed
	pdf.MultiCell(detailsW, 3.8, sanitizeCardText(studentName), "", "L", false)

	// Class & Roll & ID
	detailsY := pdf.GetY() + 1.0
	if detailsY < photoY+8.0 {
		detailsY = photoY + 8.0
	}

	pdf.SetXY(detailsX, detailsY)
	pdf.SetFont("Arial", "", 6.2)
	pdf.SetTextColor(71, 85, 105)

	pdf.CellFormat(detailsW, 3.5, sanitizeCardText(classSec), "", 2, "L", false, 0, "")
	pdf.CellFormat(detailsW, 3.5, sanitizeCardText("Roll: "+student.RollNumber), "", 2, "L", false, 0, "")
	pdf.CellFormat(detailsW, 3.5, sanitizeCardText(fmt.Sprintf("Student ID: %d", student.ID)), "", 2, "L", false, 0, "")

	// 6. Bottom Micro-Bar with Authenticity Notice
	pdf.SetXY(x+4.0, y+h-5.0)
	pdf.SetFont("Arial", "I", 5)
	pdf.SetTextColor(148, 163, 184)
	pdf.CellFormat(w-8.0, 3, sanitizeCardText("Official Digital Pass - "+schoolName+", "+schoolAddr), "", 0, "C", false, 0, "")

	return nil
}

// GenerateSingleCardPDF produces an individual CR80-sized (86x54 mm) ID card PDF.
func GenerateSingleCardPDF(student *models.Student, token string, cfg GateConfig) ([]byte, error) {
	// Keep OrientationStr "P" when specifying explicit Wd > Ht in InitType, because fpdf swaps Wd/Ht for "L".
	pdf := fpdf.NewCustom(&fpdf.InitType{
		OrientationStr: "P",
		UnitStr:        "mm",
		Size:           fpdf.SizeType{Wd: 86.0, Ht: 54.0},
	})
	pdf.SetMargins(0, 0, 0)
	pdf.SetAutoPageBreak(false, 0)
	pdf.AddPage()

	if err := drawCardContent(pdf, 0, 0, student, token, cfg, false); err != nil {
		return nil, err
	}

	var buf bytes.Buffer
	err := pdf.Output(&buf)
	return buf.Bytes(), err
}

// GenerateBatchCardsPDF creates an A4 sheet layout containing 8 cards per page (2 columns x 4 rows).
func GenerateBatchCardsPDF(students []models.Student, tokens []string, cfg GateConfig) ([]byte, error) {
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(0, 0, 0)
	pdf.SetAutoPageBreak(false, 0)

	const cardW = 86.0
	const cardH = 54.0
	const colGap = 12.0
	const rowGap = 12.0
	const startX = 13.0
	const startY = 18.0
	const cardsPerPage = 8

	for i := range students {
		slotInPage := i % cardsPerPage
		if slotInPage == 0 {
			pdf.AddPage()
		}

		col := slotInPage % 2
		row := slotInPage / 2

		cardX := startX + float64(col)*(cardW+colGap)
		cardY := startY + float64(row)*(cardH+rowGap)

		token := ""
		if i < len(tokens) {
			token = tokens[i]
		}

		_ = drawCardContent(pdf, cardX, cardY, &students[i], token, cfg, true)
	}

	var buf bytes.Buffer
	err := pdf.Output(&buf)
	return buf.Bytes(), err
}
