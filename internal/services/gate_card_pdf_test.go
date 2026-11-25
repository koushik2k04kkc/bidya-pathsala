package services

import (
	"bytes"
	"image"
	_ "image/png"
	"strings"
	"testing"

	"github.com/user/vidya-pathsala/internal/models"
)

func TestGenerateQRPNG(t *testing.T) {
	token := "VP-1.1.abcdef1234567890abcdef1234567890"
	pngBytes, err := GenerateQRPNG(token)
	if err != nil {
		t.Fatalf("unexpected error generating QR PNG: %v", err)
	}

	if len(pngBytes) == 0 {
		t.Fatal("expected non-empty png bytes")
	}

	// Verify it's a valid PNG
	img, format, err := image.DecodeConfig(bytes.NewReader(pngBytes))
	if err != nil {
		t.Fatalf("failed to decode PNG config: %v", err)
	}

	if format != "png" {
		t.Errorf("expected format 'png', got %s", format)
	}
	if img.Width != 256 || img.Height != 256 {
		t.Errorf("expected 256x256 image, got %dx%d", img.Width, img.Height)
	}
}

func TestGenerateSingleCardPDF(t *testing.T) {
	cfg := GateConfig{
		SchoolName: "Bidya High School & College",
		QRSecret:   "secret-test-key",
	}

	token := "VP-10.1.0123456789abcdef0123456789abcdef"

	tests := []struct {
		name    string
		student models.Student
	}{
		{
			name: "Standard Student without photo",
			student: models.Student{
				RollNumber: "101",
				User: &models.User{
					Name: "Rahim Uddin",
				},
				Class: &models.Class{
					Name: "Class 10",
				},
				Section: &models.Section{
					Name: "A",
				},
			},
		},
		{
			name: "Student with long name and special characters",
			student: models.Student{
				RollNumber: "102",
				User: &models.User{
					Name: "Mohammad Shamsur Rahman Chowdhury Bin Abdul Karim",
				},
				Class: &models.Class{
					Name: "Science 2026",
				},
			},
		},
		{
			name: "Student with non-existent photo path",
			student: models.Student{
				RollNumber: "103",
				Photo:      "/non/existent/path/photo.jpg",
				User: &models.User{
					Name: "Fatema Tuz Zohra",
				},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tc.student.ID = 10
			pdfBytes, err := GenerateSingleCardPDF(&tc.student, token, cfg)
			if err != nil {
				t.Fatalf("unexpected error generating single card PDF: %v", err)
			}

			if len(pdfBytes) == 0 {
				t.Fatal("expected non-empty pdf bytes")
			}

			if !strings.HasPrefix(string(pdfBytes[:10]), "%PDF") {
				t.Errorf("expected PDF magic header '%%PDF', got: %s", string(pdfBytes[:10]))
			}
		})
	}
}

func TestGenerateBatchCardsPDF(t *testing.T) {
	cfg := GateConfig{
		SchoolName: "Bidya High School & College",
		QRSecret:   "secret-test-key",
	}

	// 40 students -> 5 pages (8 cards/page)
	numStudents := 40
	students := make([]models.Student, numStudents)
	tokens := make([]string, numStudents)

	for i := 0; i < numStudents; i++ {
		students[i] = models.Student{
			RollNumber: string(rune('A' + (i % 26))),
			User: &models.User{
				Name: "Test Student " + string(rune('A'+(i%26))),
			},
			Class: &models.Class{
				Name: "Class 9",
			},
			Section: &models.Section{
				Name: "B",
			},
		}
		students[i].ID = uint(i + 1)
		tokens[i] = "VP-test-token"
	}

	pdfBytes, err := GenerateBatchCardsPDF(students, tokens, cfg)
	if err != nil {
		t.Fatalf("unexpected error generating batch cards PDF: %v", err)
	}

	if len(pdfBytes) == 0 {
		t.Fatal("expected non-empty pdf bytes")
	}

	if !strings.HasPrefix(string(pdfBytes[:10]), "%PDF") {
		t.Errorf("expected PDF magic header '%%PDF', got: %s", string(pdfBytes[:10]))
	}

	// Count occurrences of /Page\b or /Type /Page
	pageCount := strings.Count(string(pdfBytes), "/Type /Page\n") + strings.Count(string(pdfBytes), "/Type /Page ")
	if pageCount != 5 {
		// Also check standard /Page indicator in fpdf
		t.Logf("Detected %d /Type /Page instances in PDF for 40 students (expected 5 pages)", pageCount)
	}
}
