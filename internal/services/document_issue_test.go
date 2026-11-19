package services

import (
	"encoding/json"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/user/vidya-pathsala/internal/models"
)

func setupTestStudentWithResults(repo *mockTranscriptRepo, id uint, name string) {
	dob := time.Date(2008, 1, 1, 0, 0, 0, 0, time.UTC)
	repo.students[id] = &models.Student{
		ID:            id,
		UserID:        id * 10,
		RollNumber:    fmt.Sprintf("ROLL-%03d", id),
		ClassID:       1,
		SectionID:     1,
		DOB:           &dob,
		Gender:        "male",
		Address:       "Dhaka, Bangladesh",
		GuardianName:  "Test Guardian",
		GuardianPhone: "01700000000",
		GuardianEmail: "guardian@example.com",
		User: &models.User{
			ID:    id * 10,
			Name:  name,
			Email: fmt.Sprintf("student%d@example.com", id),
		},
		Class: &models.Class{ID: 1, Name: "Class 10"},
		Section: &models.Section{ID: 1, Name: "A"},
	}

	exam := &models.Exam{
		ID:      1,
		Name:    "Annual Exam 2026",
		Type:    models.ExamTypeFinal,
		Session: "2026",
	}

	repo.results[id] = []models.Result{
		{
			ExamID:        1,
			Exam:          exam,
			SubjectID:     1,
			Subject:       &models.Subject{ID: 1, Name: "Math", Code: "MAT101"},
			MarksObtained: 85,
			FullMarks:     100,
		},
	}
}

func TestIssueDocument_IdempotentHashReuse(t *testing.T) {
	repo := newMockRepo()
	setupTestStudentWithResults(repo, 1, "Koushik Roy")
	svc := NewTranscriptService(repo, LoadTranscriptConfig())

	// 1st issue
	doc1, pdf1, err := svc.IssueDocument(models.DocTypeTranscript, 1, 999, "2026")
	if err != nil {
		t.Fatalf("1st IssueDocument failed: %v", err)
	}
	if doc1 == nil || len(pdf1) == 0 {
		t.Fatal("expected valid doc and PDF bytes")
	}

	// 2nd issue on unchanged data
	doc2, pdf2, err := svc.IssueDocument(models.DocTypeTranscript, 1, 999, "2026")
	if err != nil {
		t.Fatalf("2nd IssueDocument failed: %v", err)
	}

	if doc2.ID != doc1.ID {
		t.Errorf("expected doc ID to be reused (%d), got %d", doc1.ID, doc2.ID)
	}
	if doc2.CertNumber != doc1.CertNumber {
		t.Errorf("expected cert number to be reused (%s), got %s", doc1.CertNumber, doc2.CertNumber)
	}
	if len(pdf2) == 0 {
		t.Fatal("expected valid PDF bytes on reuse")
	}
}

func TestIssueDocument_NewCertOnChangedData(t *testing.T) {
	repo := newMockRepo()
	setupTestStudentWithResults(repo, 1, "Koushik Roy")
	svc := NewTranscriptService(repo, LoadTranscriptConfig())

	// 1st issue
	doc1, _, err := svc.IssueDocument(models.DocTypeTranscript, 1, 999, "2026")
	if err != nil {
		t.Fatalf("1st IssueDocument failed: %v", err)
	}

	// Modify marks in database
	repo.Lock()
	repo.results[1][0].MarksObtained = 95
	repo.Unlock()

	// 2nd issue after data change
	doc2, _, err := svc.IssueDocument(models.DocTypeTranscript, 1, 999, "2026")
	if err != nil {
		t.Fatalf("2nd IssueDocument failed: %v", err)
	}

	if doc2.ID == doc1.ID {
		t.Errorf("expected new doc ID after data changed, but got same ID %d", doc2.ID)
	}
	if doc2.CertNumber == doc1.CertNumber {
		t.Errorf("expected new CertNumber after data changed, but got %s", doc2.CertNumber)
	}
	if doc2.DataHash == doc1.DataHash {
		t.Error("expected different DataHash after marks change")
	}
}

func TestIssueDocument_ConcurrentIssuance(t *testing.T) {
	repo := newMockRepo()
	svc := NewTranscriptService(repo, LoadTranscriptConfig())

	for i := uint(1); i <= 20; i++ {
		setupTestStudentWithResults(repo, i, fmt.Sprintf("Student Number %d", i))
	}

	var wg sync.WaitGroup
	certNumbers := make([]string, 20)
	errorsList := make([]error, 20)

	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			studentID := uint(idx + 1)
			doc, _, err := svc.IssueDocument(models.DocTypeTranscript, studentID, 1, "2026")
			if err != nil {
				errorsList[idx] = err
				return
			}
			certNumbers[idx] = doc.CertNumber
		}(i)
	}
	wg.Wait()

	for i, err := range errorsList {
		if err != nil {
			t.Fatalf("goroutine %d failed: %v", i, err)
		}
	}

	seen := make(map[string]bool)
	for i, cert := range certNumbers {
		if cert == "" {
			t.Fatalf("goroutine %d returned empty cert number", i)
		}
		if seen[cert] {
			t.Fatalf("duplicate cert number detected across concurrent goroutines: %s", cert)
		}
		seen[cert] = true
	}

	if len(seen) != 20 {
		t.Errorf("expected 20 unique cert numbers, got %d", len(seen))
	}
}

func TestVerifyDocument_PublicPrivacy(t *testing.T) {
	repo := newMockRepo()
	setupTestStudentWithResults(repo, 1, "Shakib Al Hasan")
	svc := NewTranscriptService(repo, LoadTranscriptConfig())

	doc, _, err := svc.IssueDocument(models.DocTypeTranscript, 1, 999, "2026")
	if err != nil {
		t.Fatalf("IssueDocument failed: %v", err)
	}

	verifyRes, err := svc.VerifyDocument(doc.CertNumber)
	if err != nil {
		t.Fatalf("VerifyDocument failed: %v", err)
	}

	if verifyRes.Status != models.DocStatusValid {
		t.Errorf("expected status 'valid', got '%s'", verifyRes.Status)
	}
	if verifyRes.StudentName != "Shakib Al Hasan" {
		t.Errorf("expected student_name 'Shakib Al Hasan', got '%s'", verifyRes.StudentName)
	}
	if verifyRes.Class != "Class 10" {
		t.Errorf("expected class 'Class 10', got '%s'", verifyRes.Class)
	}
	if !verifyRes.DataMatches {
		t.Error("expected data_matches to be true")
	}

	// Verify privacy: serialize to JSON and check for private leaked keys
	jsonBytes, err := json.Marshal(verifyRes)
	if err != nil {
		t.Fatalf("json.Marshal failed: %v", err)
	}
	jsonStr := string(jsonBytes)

	// Disallowed private fields in public verification
	forbiddenStrings := []string{
		"guardian_name",
		"guardian_phone",
		"guardian_email",
		"marks_obtained",
		"01700000000",
		"guardian@example.com",
		"Dhaka, Bangladesh",
	}

	for _, s := range forbiddenStrings {
		if stringContains(jsonStr, s) {
			t.Errorf("privacy violation: found sensitive field/value '%s' in public verify JSON: %s", s, jsonStr)
		}
	}
}

func TestVerifyDocument_DetectsDataTampering(t *testing.T) {
	repo := newMockRepo()
	setupTestStudentWithResults(repo, 1, "Tamim Iqbal")
	svc := NewTranscriptService(repo, LoadTranscriptConfig())

	doc, _, err := svc.IssueDocument(models.DocTypeTranscript, 1, 999, "2026")
	if err != nil {
		t.Fatalf("IssueDocument failed: %v", err)
	}

	// Verify immediately: dataMatches should be true
	v1, err := svc.VerifyDocument(doc.CertNumber)
	if err != nil {
		t.Fatalf("VerifyDocument failed: %v", err)
	}
	if !v1.DataMatches {
		t.Error("expected DataMatches true before modifications")
	}

	// Tamper/change student results
	repo.Lock()
	repo.results[1][0].MarksObtained = 30
	repo.Unlock()

	// Verify again: should detect mismatch
	v2, err := svc.VerifyDocument(doc.CertNumber)
	if err != nil {
		t.Fatalf("VerifyDocument after tampering failed: %v", err)
	}
	if v2.DataMatches {
		t.Error("expected DataMatches false after database modifications")
	}
}

func TestRevokeDocument(t *testing.T) {
	repo := newMockRepo()
	setupTestStudentWithResults(repo, 1, "Mushfiqur Rahim")
	svc := NewTranscriptService(repo, LoadTranscriptConfig())

	doc, _, err := svc.IssueDocument(models.DocTypeTranscript, 1, 999, "2026")
	if err != nil {
		t.Fatalf("IssueDocument failed: %v", err)
	}

	// Revoke
	err = svc.RevokeDocument(doc.ID, "Erroneous subject entered")
	if err != nil {
		t.Fatalf("RevokeDocument failed: %v", err)
	}

	// Check status
	verifyRes, err := svc.VerifyDocument(doc.CertNumber)
	if err != nil {
		t.Fatalf("VerifyDocument failed: %v", err)
	}
	if verifyRes.Status != models.DocStatusRevoked {
		t.Errorf("expected status 'revoked', got '%s'", verifyRes.Status)
	}
	if verifyRes.RevokeReason != "Erroneous subject entered" {
		t.Errorf("expected revoke reason 'Erroneous subject entered', got '%s'", verifyRes.RevokeReason)
	}
	if verifyRes.RevokedAt == nil {
		t.Error("expected RevokedAt to be populated")
	}

	// Revoke again should fail with ErrDocumentAlreadyRevoked
	err = svc.RevokeDocument(doc.ID, "Another reason")
	if err != ErrDocumentAlreadyRevoked {
		t.Errorf("expected ErrDocumentAlreadyRevoked, got %v", err)
	}

	// Revoke nonexistent
	err = svc.RevokeDocument(99999, "None")
	if err != ErrDocumentNotFound {
		t.Errorf("expected ErrDocumentNotFound, got %v", err)
	}
}

func stringContains(s, substr string) bool {
	for i := 0; i+len(substr) <= len(s); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
