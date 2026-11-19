package services

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/user/vidya-pathsala/internal/models"
)

var (
	ErrInvalidDocumentType = errors.New("invalid document type")
)

// VerifyResult represents public verification data safely exposed without authentication.
type VerifyResult struct {
	Status       string     `json:"status"` // "valid" | "revoked"
	CertNumber   string     `json:"cert_number"`
	Type         string     `json:"type"`
	StudentName  string     `json:"student_name"`
	Class        string     `json:"class"`
	IssueDate    time.Time  `json:"issue_date"`
	DataMatches  bool       `json:"data_matches"`
	RevokedAt    *time.Time `json:"revoked_at,omitempty"`
	RevokeReason string     `json:"revoke_reason,omitempty"`
}

type snapshotMeta struct {
	Student struct {
		Name      string `json:"name"`
		ClassName string `json:"class_name"`
	} `json:"student"`
	Session string `json:"session"`
}

// IssueDocument generates or retrieves an official document, returning the database record and PDF bytes.
// If a valid document for this student and type already exists with identical DataHash,
// the existing document is reused idempotently. If data changed, a new document is issued.
func (s *TranscriptService) IssueDocument(docType string, studentID uint, issuedBy uint, session string) (*models.IssuedDocument, []byte, error) {
	var snapshotBytes []byte
	var transcriptData *TranscriptData
	var testimonialData *TestimonialData
	var bonafideData *BonafideData

	switch docType {
	case models.DocTypeTranscript:
		data, err := s.BuildTranscript(studentID, session)
		if err != nil {
			return nil, nil, err
		}
		transcriptData = data
		sb, err := json.Marshal(data)
		if err != nil {
			return nil, nil, fmt.Errorf("failed to serialize transcript data: %w", err)
		}
		snapshotBytes = sb

	case models.DocTypeTestimonial:
		data, err := s.BuildTestimonialData(studentID)
		if err != nil {
			return nil, nil, err
		}
		testimonialData = data
		sb, err := json.Marshal(data)
		if err != nil {
			return nil, nil, fmt.Errorf("failed to serialize testimonial data: %w", err)
		}
		snapshotBytes = sb

	case models.DocTypeBonafide:
		data, err := s.BuildBonafideData(studentID)
		if err != nil {
			return nil, nil, err
		}
		bonafideData = data
		sb, err := json.Marshal(data)
		if err != nil {
			return nil, nil, fmt.Errorf("failed to serialize bonafide data: %w", err)
		}
		snapshotBytes = sb

	default:
		return nil, nil, ErrInvalidDocumentType
	}

	dataHash := fmt.Sprintf("%x", sha256.Sum256(snapshotBytes))

	// Check for idempotent reuse: existing valid document with identical snapshot hash
	existing, err := s.repo.FindValidDocumentByHash(studentID, docType, dataHash)
	if err == nil && existing != nil && existing.Status == models.DocStatusValid {
		pdfBytes, err := s.renderDocumentPDF(docType, transcriptData, testimonialData, bonafideData, existing.CertNumber, existing.IssuedAt)
		if err != nil {
			return nil, nil, err
		}
		return existing, pdfBytes, nil
	}

	// Create new issued document record
	now := time.Now()
	doc := &models.IssuedDocument{
		Type:      docType,
		StudentID: studentID,
		IssuedBy:  issuedBy,
		IssuedAt:  now,
		Status:    models.DocStatusValid,
		DataHash:  dataHash,
		Snapshot:  string(snapshotBytes),
	}

	if err := s.repo.CreateIssuedDocument(doc); err != nil {
		return nil, nil, fmt.Errorf("failed to persist issued document: %w", err)
	}

	pdfBytes, err := s.renderDocumentPDF(docType, transcriptData, testimonialData, bonafideData, doc.CertNumber, doc.IssuedAt)
	if err != nil {
		return nil, nil, err
	}

	return doc, pdfBytes, nil
}

// renderDocumentPDF produces PDF bytes according to document type.
func (s *TranscriptService) renderDocumentPDF(docType string, tr *TranscriptData, ts *TestimonialData, bf *BonafideData, certNumber string, issuedAt time.Time) ([]byte, error) {
	switch docType {
	case models.DocTypeTranscript:
		return GenerateTranscriptPDF(tr, certNumber, issuedAt, s.cfg)
	case models.DocTypeTestimonial:
		return GenerateTestimonialPDF(ts, certNumber, issuedAt, s.cfg)
	case models.DocTypeBonafide:
		return GenerateBonafidePDF(bf, certNumber, issuedAt, s.cfg)
	default:
		return nil, ErrInvalidDocumentType
	}
}

// VerifyDocument retrieves document status for public verification and verifies snapshot integrity.
func (s *TranscriptService) VerifyDocument(certNumber string) (*VerifyResult, error) {
	doc, err := s.repo.GetDocumentByCert(certNumber)
	if err != nil {
		return nil, err
	}

	var meta snapshotMeta
	_ = json.Unmarshal([]byte(doc.Snapshot), &meta)

	studentName := meta.Student.Name
	className := meta.Student.ClassName
	if doc.Student != nil {
		if studentName == "" && doc.Student.User != nil {
			studentName = doc.Student.User.Name
		}
		if className == "" && doc.Student.Class != nil {
			className = doc.Student.Class.Name
		}
	}

	// Check if current database state matches issuance hash
	dataMatches := false
	switch doc.Type {
	case models.DocTypeTranscript:
		currentData, err := s.BuildTranscript(doc.StudentID, meta.Session)
		if err == nil {
			cb, _ := json.Marshal(currentData)
			curHash := fmt.Sprintf("%x", sha256.Sum256(cb))
			dataMatches = (curHash == doc.DataHash)
		}
	case models.DocTypeTestimonial:
		currentData, err := s.BuildTestimonialData(doc.StudentID)
		if err == nil {
			cb, _ := json.Marshal(currentData)
			curHash := fmt.Sprintf("%x", sha256.Sum256(cb))
			dataMatches = (curHash == doc.DataHash)
		}
	case models.DocTypeBonafide:
		currentData, err := s.BuildBonafideData(doc.StudentID)
		if err == nil {
			cb, _ := json.Marshal(currentData)
			curHash := fmt.Sprintf("%x", sha256.Sum256(cb))
			dataMatches = (curHash == doc.DataHash)
		}
	}

	res := &VerifyResult{
		Status:       doc.Status,
		CertNumber:   doc.CertNumber,
		Type:         doc.Type,
		StudentName:  studentName,
		Class:        className,
		IssueDate:    doc.IssuedAt,
		DataMatches:  dataMatches,
		RevokedAt:    doc.RevokedAt,
		RevokeReason: doc.RevokeReason,
	}

	return res, nil
}

// RevokeDocument revokes an issued document with an official justification reason.
func (s *TranscriptService) RevokeDocument(docID uint, reason string) error {
	if reason == "" {
		reason = "Administrative cancellation"
	}
	return s.repo.RevokeDocument(docID, reason)
}
