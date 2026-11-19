package services

import (
	"bytes"
	"fmt"
	"testing"
	"time"
)

func TestGenerateTranscriptPDF(t *testing.T) {
	cfg := LoadTranscriptConfig()
	cfg.SchoolLogoPath = "web/static/img/logo-placeholder.png"

	dob := time.Date(2007, 8, 20, 0, 0, 0, 0, time.UTC)
	adm := time.Date(2020, 1, 15, 0, 0, 0, 0, time.UTC)

	student := StudentInfo{
		ID:            1,
		Name:          "Muhammad Abdullah Al-Mamun",
		RollNumber:    "ROLL-2026-001",
		ClassName:     "Class 10",
		SectionName:   "Padma",
		DOB:           &dob,
		Gender:        "male",
		GuardianName:  "Abdul Karim",
		AdmissionDate: &adm,
	}

	t.Run("Valid transcript with records produces valid PDF", func(t *testing.T) {
		data := &TranscriptData{
			Student: student,
			Session: "2026",
			Exams: []ExamResultGroup{
				{
					ExamID:             1,
					ExamName:           "First Mid Term 2026",
					ExamType:           "term",
					Session:            "2026",
					TotalMarksObtained: 240,
					TotalFullMarks:     300,
					ExamPercentage:     80.0,
					ExamGPA:            4.80,
					Subjects: []SubjectResult{
						{SubjectID: 1, SubjectName: "Bangla 1st Paper", SubjectCode: "BAN101", MarksObtained: 82, FullMarks: 100, Percentage: 82, Grade: "A+", GradePoint: 5.0},
						{SubjectID: 2, SubjectName: "English 1st Paper", SubjectCode: "ENG101", MarksObtained: 78, FullMarks: 100, Percentage: 78, Grade: "A", GradePoint: 4.0},
						{SubjectID: 3, SubjectName: "General Mathematics", SubjectCode: "MAT101", MarksObtained: 80, FullMarks: 100, Percentage: 80, Grade: "A+", GradePoint: 5.0},
					},
				},
			},
			TotalMarks:        240,
			OverallFullMarks:  300,
			OverallPercentage: 80.0,
			OverallGPA:        4.80,
			Passed:            true,
			HasRecords:        true,
		}

		pdfBytes, err := GenerateTranscriptPDF(data, "VP-TR-2026-000001", time.Now(), cfg)
		if err != nil {
			t.Fatalf("GenerateTranscriptPDF failed: %v", err)
		}
		if len(pdfBytes) == 0 {
			t.Fatal("GenerateTranscriptPDF returned empty bytes")
		}
		if !bytes.HasPrefix(pdfBytes, []byte("%PDF")) {
			t.Fatal("output does not have %PDF header")
		}
	})

	t.Run("Empty examination records produces valid notice PDF", func(t *testing.T) {
		data := &TranscriptData{
			Student:    student,
			Session:    "2026",
			Exams:      []ExamResultGroup{},
			HasRecords: false,
			Message:    "No examination records available",
		}

		pdfBytes, err := GenerateTranscriptPDF(data, "VP-TR-2026-000002", time.Now(), cfg)
		if err != nil {
			t.Fatalf("GenerateTranscriptPDF failed on empty records: %v", err)
		}
		if !bytes.HasPrefix(pdfBytes, []byte("%PDF")) {
			t.Fatal("output does not have %PDF header")
		}
	})

	t.Run("Multi-page 60+ subject rows auto-breaks cleanly", func(t *testing.T) {
		var subjects []SubjectResult
		for i := 1; i <= 65; i++ {
			subjects = append(subjects, SubjectResult{
				SubjectID:     uint(i),
				SubjectName:   fmt.Sprintf("Academic Subject %d - Advanced Study", i),
				SubjectCode:   fmt.Sprintf("SUB%03d", i),
				MarksObtained: 75,
				FullMarks:     100,
				Percentage:    75,
				Grade:         "A",
				GradePoint:    4.0,
			})
		}

		data := &TranscriptData{
			Student: student,
			Session: "2026",
			Exams: []ExamResultGroup{
				{
					ExamID:             1,
					ExamName:           "Massive Curriculum Assessment",
					ExamType:           "final",
					Session:            "2026",
					TotalMarksObtained: float64(65 * 75),
					TotalFullMarks:     float64(65 * 100),
					ExamPercentage:     75.0,
					ExamGPA:            4.00,
					Subjects:           subjects,
				},
			},
			TotalMarks:        float64(65 * 75),
			OverallFullMarks:  float64(65 * 100),
			OverallPercentage: 75.0,
			OverallGPA:        4.00,
			Passed:            true,
			HasRecords:        true,
		}

		pdfBytes, err := GenerateTranscriptPDF(data, "VP-TR-2026-000003", time.Now(), cfg)
		if err != nil {
			t.Fatalf("GenerateTranscriptPDF failed on 65 subjects: %v", err)
		}
		if len(pdfBytes) < 5000 {
			t.Errorf("expected substantial multi-page PDF size, got %d bytes", len(pdfBytes))
		}
		if !bytes.HasPrefix(pdfBytes, []byte("%PDF")) {
			t.Fatal("output does not have %PDF header")
		}
	})

	t.Run("Missing logo and long unicode strings work without panic", func(t *testing.T) {
		brokenCfg := cfg
		brokenCfg.SchoolLogoPath = "/nonexistent/path/to/logo.png"

		weirdStudent := student
		weirdStudent.Name = "Dr. Jöhn Q. “Special” Doe-Smith & Co. — Long Name"

		data := &TranscriptData{
			Student:    weirdStudent,
			Session:    "2026",
			HasRecords: false,
		}

		pdfBytes, err := GenerateTranscriptPDF(data, "VP-TR-2026-000004", time.Now(), brokenCfg)
		if err != nil {
			t.Fatalf("GenerateTranscriptPDF failed with missing logo and special chars: %v", err)
		}
		if !bytes.HasPrefix(pdfBytes, []byte("%PDF")) {
			t.Fatal("output does not have %PDF header")
		}
	})
}

func TestGenerateCertificatesPDF(t *testing.T) {
	cfg := LoadTranscriptConfig()

	gpa := 4.85
	studentMale := StudentInfo{
		Name:         "Kowshik Roy",
		RollNumber:   "101",
		ClassName:    "Class 9",
		SectionName:  "Section B",
		Gender:       "male",
		GuardianName: "Sunil Roy",
	}

	studentFemale := StudentInfo{
		Name:         "Nusrat Jahan",
		RollNumber:   "102",
		ClassName:    "Class 9",
		SectionName:  "Section A",
		Gender:       "female",
		GuardianName: "Mizanur Rahman",
	}

	t.Run("GenerateTestimonialPDF male with GPA", func(t *testing.T) {
		testData := &TestimonialData{
			Student:        studentMale,
			Session:        "2026",
			LatestFinalGPA: &gpa,
		}
		bytesOut, err := GenerateTestimonialPDF(testData, "VP-TS-2026-000001", time.Now(), cfg)
		if err != nil {
			t.Fatalf("GenerateTestimonialPDF failed: %v", err)
		}
		if !bytes.HasPrefix(bytesOut, []byte("%PDF")) {
			t.Fatal("output does not have %PDF header")
		}
	})

	t.Run("GenerateTestimonialPDF female without GPA", func(t *testing.T) {
		testData := &TestimonialData{
			Student:        studentFemale,
			Session:        "2026",
			LatestFinalGPA: nil,
		}
		bytesOut, err := GenerateTestimonialPDF(testData, "VP-TS-2026-000002", time.Now(), cfg)
		if err != nil {
			t.Fatalf("GenerateTestimonialPDF failed: %v", err)
		}
		if !bytes.HasPrefix(bytesOut, []byte("%PDF")) {
			t.Fatal("output does not have %PDF header")
		}
	})

	t.Run("GenerateBonafidePDF with custom purpose", func(t *testing.T) {
		bonafideData := &BonafideData{
			Student: studentMale,
			Session: "2026",
			Purpose: "opening a student bank account at Sonali Bank",
		}
		bytesOut, err := GenerateBonafidePDF(bonafideData, "VP-BF-2026-000001", time.Now(), cfg)
		if err != nil {
			t.Fatalf("GenerateBonafidePDF failed: %v", err)
		}
		if !bytes.HasPrefix(bytesOut, []byte("%PDF")) {
			t.Fatal("output does not have %PDF header")
		}
	})
}
