package services

import (
	"bytes"
	"fmt"
	"image"
	_ "image/png"
	"os"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"
	"github.com/skip2/go-qrcode"
)

// sanitizePDFText ensures the string is compatible with core standard fonts (Latin-1/ASCII),
// replacing special unicode characters and stripping invalid runes to prevent PDF corruption.
func sanitizePDFText(s string) string {
	s = strings.ReplaceAll(s, "“", "\"")
	s = strings.ReplaceAll(s, "”", "\"")
	s = strings.ReplaceAll(s, "‘", "'")
	s = strings.ReplaceAll(s, "’", "'")
	s = strings.ReplaceAll(s, "–", "-")
	s = strings.ReplaceAll(s, "—", "-")
	s = strings.ReplaceAll(s, "…", "...")

	var b strings.Builder
	for _, r := range s {
		if r >= 32 && r <= 126 {
			b.WriteRune(r)
		} else if r == '\n' || r == '\r' || r == '\t' {
			b.WriteRune(r)
		} else if r >= 160 && r <= 255 {
			b.WriteRune(r)
		} else {
			b.WriteRune('?')
		}
	}
	return b.String()
}

// createBasePDF sets up an A4 PDF document with standard margins, metadata, and header/footer hooks.
func createBasePDF(title, certNumber string, issuedAt time.Time, cfg TranscriptConfig) *fpdf.Fpdf {
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(15, 15, 15)
	pdf.SetAutoPageBreak(true, 25)
	pdf.AliasNbPages("{nb}")

	pdf.SetTitle(title, true)
	pdf.SetAuthor(cfg.SchoolName, true)
	pdf.SetCreator("Bidya Pathsala Academic Management System", true)

	// Setup footer
	pdf.SetFooterFunc(func() {
		pdf.SetY(-20)
		pdf.SetFont("Arial", "I", 8)
		pdf.SetTextColor(100, 116, 139)

		// Verification note
		pdf.CellFormat(0, 4, sanitizePDFText("This official document is electronically generated and digitally verifiable via QR code."), "", 1, "C", false, 0, "")
		
		certText := fmt.Sprintf("Certificate: %s   |   Issued: %s   |   Page %d of {nb}", 
			certNumber, issuedAt.Format("02 Jan 2006"), pdf.PageNo())
		pdf.CellFormat(0, 4, sanitizePDFText(certText), "", 0, "C", false, 0, "")
	})

	return pdf
}

func resolvePDFLogoPath(configured string) (string, bool) {
	candidates := []string{
		configured,
		"../../" + configured,
		"web/static/img/logo.png",
		"../../web/static/img/logo.png",
		"web/static/img/logo-placeholder.png",
		"../../web/static/img/logo-placeholder.png",
	}
	for _, p := range candidates {
		if p == "" {
			continue
		}
		if f, err := os.Open(p); err == nil {
			_, _, decErr := image.DecodeConfig(f)
			f.Close()
			if decErr == nil {
				return p, true
			}
		}
	}
	return "", false
}

// drawHeader renders the top school header, logo (if available), school details, and a separator line.
func drawHeader(pdf *fpdf.Fpdf, docTitle string, cfg TranscriptConfig) {
	pdf.SetY(12)

	// Resolve crisp Bidya Pathsala PNG logo
	logoWidth := 20.0
	logoX := 15.0
	logoY := 12.0
	logoPath, hasLogo := resolvePDFLogoPath(cfg.SchoolLogoPath)

	if hasLogo {
		opts := fpdf.ImageOptions{ImageType: "PNG", ReadDpi: true}
		pdf.ImageOptions(logoPath, logoX, logoY, logoWidth, 0, false, opts, 0, "")
	}

	// School info text
	textX := 15.0
	if hasLogo {
		textX = 38.0
	}
	pdf.SetXY(textX, 12)
	pdf.SetFont("Arial", "B", 18)
	pdf.SetTextColor(30, 41, 59) // Dark navy
	pdf.CellFormat(0, 8, sanitizePDFText(cfg.SchoolName), "", 1, "L", false, 0, "")

	pdf.SetX(textX)
	pdf.SetFont("Arial", "", 9)
	pdf.SetTextColor(71, 85, 105) // Slate
	pdf.CellFormat(0, 4.5, sanitizePDFText(fmt.Sprintf("%s   |   Phone: %s", cfg.SchoolAddress, cfg.SchoolPhone)), "", 1, "L", false, 0, "")

	pdf.SetX(textX)
	pdf.SetFont("Arial", "I", 8.5)
	pdf.SetTextColor(100, 116, 139)
	pdf.CellFormat(0, 4.5, sanitizePDFText("Official Academic Record and Certification Portal"), "", 1, "L", false, 0, "")

	// Decorative bar
	pdf.Ln(4)
	currY := pdf.GetY()
	pdf.SetDrawColor(30, 58, 138) // Deep Royal Blue
	pdf.SetLineWidth(0.8)
	pdf.Line(15, currY, 195, currY)

	pdf.SetDrawColor(226, 232, 240) // Subdued line
	pdf.SetLineWidth(0.3)
	pdf.Line(15, currY+1.2, 195, currY+1.2)
	pdf.Ln(3)

	// Document Title Banner
	pdf.SetFont("Arial", "B", 13)
	pdf.SetTextColor(30, 58, 138)
	pdf.CellFormat(0, 7, sanitizePDFText(strings.ToUpper(docTitle)), "", 1, "C", false, 0, "")
	pdf.Ln(1)
}

// drawQRCode embeds a 128x128 QR code image into the PDF at the given coordinates.
func drawQRCode(pdf *fpdf.Fpdf, verifyURL, certNumber string, x, y, size float64) error {
	pngBytes, err := qrcode.Encode(verifyURL, qrcode.Medium, 128)
	if err != nil {
		return err
	}

	imageName := fmt.Sprintf("qr_%s_%d", certNumber, time.Now().UnixNano())
	opts := fpdf.ImageOptions{ImageType: "PNG"}
	reader := bytes.NewReader(pngBytes)
	pdf.RegisterImageOptionsReader(imageName, opts, reader)
	pdf.ImageOptions(imageName, x, y, size, size, false, opts, 0, "")
	return nil
}

// drawSignatures renders the official signature blocks and school seal area.
func drawSignatures(pdf *fpdf.Fpdf, cfg TranscriptConfig, startY float64) {
	pdf.SetY(startY)
	pdf.SetDrawColor(148, 163, 184)
	pdf.SetLineWidth(0.3)

	// Left: Prepared By / Controller of Exams
	pdf.Line(20, startY+14, 75, startY+14)
	pdf.SetXY(20, startY+15)
	pdf.SetFont("Arial", "", 8.5)
	pdf.SetTextColor(71, 85, 105)
	pdf.CellFormat(55, 4, sanitizePDFText("Controller of Examinations"), "", 1, "C", false, 0, "")
	pdf.SetXY(20, startY+19)
	pdf.SetFont("Arial", "I", 7.5)
	pdf.CellFormat(55, 3.5, sanitizePDFText("Prepared & Verified"), "", 1, "C", false, 0, "")

	// Center: Official Institutional Seal
	pdf.SetXY(85, startY+4)
	pdf.SetDrawColor(203, 213, 225)
	pdf.Circle(105, startY+14, 10, "D")
	pdf.SetXY(85, startY+12)
	pdf.SetFont("Arial", "", 7)
	pdf.SetTextColor(148, 163, 184)
	pdf.CellFormat(40, 4, sanitizePDFText("INSTITUTIONAL SEAL"), "", 0, "C", false, 0, "")

	// Right: Principal / Headmaster
	pdf.Line(135, startY+14, 190, startY+14)
	pdf.SetXY(135, startY+15)
	pdf.SetFont("Arial", "B", 8.5)
	pdf.SetTextColor(30, 41, 59)
	pdf.CellFormat(55, 4, sanitizePDFText(cfg.PrincipalName), "", 1, "C", false, 0, "")
	pdf.SetXY(135, startY+19)
	pdf.SetFont("Arial", "", 7.5)
	pdf.SetTextColor(71, 85, 105)
	pdf.CellFormat(55, 3.5, sanitizePDFText("Head of Institution / Principal"), "", 1, "C", false, 0, "")
}
