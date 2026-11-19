package handlers

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/models"
	"github.com/user/vidya-pathsala/internal/services"
)

// TranscriptHandler handles HTTP endpoints for transcripts, certificates, and verification.
type TranscriptHandler struct {
	svc *services.TranscriptService
}

// NewTranscriptHandler creates a new TranscriptHandler instance.
func NewTranscriptHandler(svc *services.TranscriptService) *TranscriptHandler {
	return &TranscriptHandler{svc: svc}
}

// RevokePayload binds JSON body for document revocation requests.
type RevokePayload struct {
	Reason string `json:"reason"`
}

// parseStudentID extracts student ID from route param or query string.
func parseStudentID(c *gin.Context) uint {
	idStr := c.Param("student_id")
	if idStr == "" {
		idStr = c.Query("student_id")
	}
	if idStr != "" {
		if id, err := strconv.ParseUint(idStr, 10, 32); err == nil {
			return uint(id)
		}
	}
	return 0
}

// GetTranscriptPDF handles GET /api/transcripts/:student_id and GET /api/transcripts/pdf
func (h *TranscriptHandler) GetTranscriptPDF(c *gin.Context) {
	roleVal, _ := c.Get("role")
	role, _ := roleVal.(string)

	userIDVal, _ := c.Get("user_id")
	userID, _ := userIDVal.(uint)

	requestedID := parseStudentID(c)
	var targetStudentID uint

	switch role {
	case models.RoleAdmin:
		if requestedID == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "student_id is required"})
			return
		}
		targetStudentID = requestedID

	case models.RoleStudent:
		student, err := h.svc.GetStudentByUserID(userID)
		if err != nil || student == nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "student profile not found for user"})
			return
		}
		if requestedID != 0 && requestedID != student.ID {
			c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: students can only access their own transcript"})
			return
		}
		targetStudentID = student.ID

	case models.RoleTeacher:
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: teachers do not have permission to generate official transcripts"})
		return

	default:
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
		return
	}

	session := c.Query("session")

	doc, pdfBytes, err := h.svc.IssueDocument(models.DocTypeTranscript, targetStudentID, userID, session)
	if err != nil {
		if errors.Is(err, services.ErrStudentNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "student not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	filename := fmt.Sprintf("transcript-%s.pdf", doc.CertNumber)
	c.Header("Content-Type", "application/pdf")
	c.Header("Content-Disposition", fmt.Sprintf("inline; filename=\"%s\"", filename))
	c.Data(http.StatusOK, "application/pdf", pdfBytes)
}

// GetCertificatePDF handles streaming testimonial or bonafide certificates (admin only).
// Routes: GET /api/certificates/:type/:student_id or GET /api/transcripts/certificate/:type/:student_id
func (h *TranscriptHandler) GetCertificatePDF(c *gin.Context) {
	roleVal, _ := c.Get("role")
	role, _ := roleVal.(string)

	userIDVal, _ := c.Get("user_id")
	userID, _ := userIDVal.(uint)

	if role != models.RoleAdmin {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: only administrators can issue official certificates"})
		return
	}

	certType := strings.ToLower(c.Param("type"))
	if certType != models.DocTypeTestimonial && certType != models.DocTypeBonafide {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid certificate type: must be testimonial or bonafide"})
		return
	}

	studentID := parseStudentID(c)
	if studentID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "student_id is required"})
		return
	}

	doc, pdfBytes, err := h.svc.IssueDocument(certType, studentID, userID, "")
	if err != nil {
		if errors.Is(err, services.ErrStudentNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "student not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	filename := fmt.Sprintf("%s-%s.pdf", certType, doc.CertNumber)
	c.Header("Content-Type", "application/pdf")
	c.Header("Content-Disposition", fmt.Sprintf("inline; filename=\"%s\"", filename))
	c.Data(http.StatusOK, "application/pdf", pdfBytes)
}

// GetTestimonialPDF handles GET /api/certificates/testimonial/:student_id
func (h *TranscriptHandler) GetTestimonialPDF(c *gin.Context) {
	c.Params = append(c.Params, gin.Param{Key: "type", Value: models.DocTypeTestimonial})
	h.GetCertificatePDF(c)
}

// GetBonafidePDF handles GET /api/certificates/bonafide/:student_id
func (h *TranscriptHandler) GetBonafidePDF(c *gin.Context) {
	c.Params = append(c.Params, gin.Param{Key: "type", Value: models.DocTypeBonafide})
	h.GetCertificatePDF(c)
}

// GetStudentLookup handles GET /api/transcripts/students (admin only search).
func (h *TranscriptHandler) GetStudentLookup(c *gin.Context) {
	roleVal, _ := c.Get("role")
	role, _ := roleVal.(string)

	if role != models.RoleAdmin {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: only administrators can search student records"})
		return
	}

	query := c.Query("q")
	students, err := h.svc.SearchStudents(query, 20)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"students": students})
}

// ListDocuments handles GET /api/transcripts/documents (admin only log).
func (h *TranscriptHandler) ListDocuments(c *gin.Context) {
	roleVal, _ := c.Get("role")
	role, _ := roleVal.(string)

	if role != models.RoleAdmin {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: only administrators can view issued document logs"})
		return
	}

	filter := services.DocumentFilter{
		Type:       c.Query("type"),
		Status:     c.Query("status"),
		CertNumber: c.Query("cert_number"),
	}

	if sid := c.Query("student_id"); sid != "" {
		if id, err := strconv.ParseUint(sid, 10, 32); err == nil {
			filter.StudentID = uint(id)
		}
	}
	if p := c.Query("page"); p != "" {
		if page, err := strconv.Atoi(p); err == nil {
			filter.Page = page
		}
	}
	if ps := c.Query("page_size"); ps != "" {
		if pageSize, err := strconv.Atoi(ps); err == nil {
			filter.PageSize = pageSize
		}
	}

	docs, total, err := h.svc.ListDocuments(filter)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	page := filter.Page
	if page <= 0 {
		page = 1
	}
	pageSize := filter.PageSize
	if pageSize <= 0 {
		pageSize = 20
	}

	c.JSON(http.StatusOK, gin.H{
		"documents": docs,
		"total":     total,
		"page":      page,
		"page_size": pageSize,
	})
}

// RevokeDocument handles POST /api/transcripts/revoke/:id (admin only).
func (h *TranscriptHandler) RevokeDocument(c *gin.Context) {
	roleVal, _ := c.Get("role")
	role, _ := roleVal.(string)

	if role != models.RoleAdmin {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: only administrators can revoke documents"})
		return
	}

	idStr := c.Param("id")
	docID, err := strconv.ParseUint(idStr, 10, 32)
	if err != nil || docID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid document id"})
		return
	}

	var payload RevokePayload
	_ = c.ShouldBindJSON(&payload)
	reason := strings.TrimSpace(payload.Reason)
	if reason == "" {
		reason = "Administrative cancellation"
	}

	err = h.svc.RevokeDocument(uint(docID), reason)
	if err != nil {
		if errors.Is(err, services.ErrDocumentNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "document not found"})
			return
		}
		if errors.Is(err, services.ErrDocumentAlreadyRevoked) {
			c.JSON(http.StatusConflict, gin.H{"error": "document is already revoked"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "revoked",
		"id":      docID,
		"reason":  reason,
		"message": "document successfully revoked",
	})
}

// VerifyDocumentJSON handles public GET /api/verify/:cert_number (no auth required).
func (h *TranscriptHandler) VerifyDocumentJSON(c *gin.Context) {
	certNumber := strings.TrimSpace(c.Param("cert_number"))
	if certNumber == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "cert_number is required"})
		return
	}

	res, err := h.svc.VerifyDocument(certNumber)
	if err != nil {
		if errors.Is(err, services.ErrDocumentNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "certificate not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, res)
}

// ServeVerifyPage handles public GET /verify/:cert_number (no auth required).
func (h *TranscriptHandler) ServeVerifyPage(c *gin.Context) {
	certNumber := strings.TrimSpace(c.Param("cert_number"))
	res, err := h.svc.VerifyDocument(certNumber)

	c.HTML(http.StatusOK, "verify.html", gin.H{
		"title":       "Verify Document - Bidya Pathsala",
		"cert_number": certNumber,
		"result":      res,
		"found":       err == nil,
	})
}

// ServeTranscriptsPage handles GET /transcripts (authenticated web UI).
func (h *TranscriptHandler) ServeTranscriptsPage(c *gin.Context) {
	c.HTML(http.StatusOK, "transcripts.html", gin.H{
		"title": "Academic Transcripts & Certificates - Bidya Pathsala",
	})
}
