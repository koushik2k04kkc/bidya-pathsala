package handlers

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/models"
	"github.com/user/vidya-pathsala/internal/services"
)

// MeritHandler manages HTTP endpoints for the Merit List & Rank Generator.
type MeritHandler struct {
	svc *services.MeritService
}

// NewMeritHandler creates a new MeritHandler.
func NewMeritHandler(svc *services.MeritService) *MeritHandler {
	return &MeritHandler{svc: svc}
}

type meritQueryParams struct {
	ClassID   uint
	SectionID uint
	Session   string
	ExamType  string
}

func parseMeritQueryParams(c *gin.Context) (meritQueryParams, bool) {
	var p meritQueryParams

	classStr := strings.TrimSpace(c.Query("class_id"))
	if classStr == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "class_id is required"})
		return p, false
	}
	cid, err := strconv.ParseUint(classStr, 10, 32)
	if err != nil || cid == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid class_id format"})
		return p, false
	}
	p.ClassID = uint(cid)

	if secStr := strings.TrimSpace(c.Query("section_id")); secStr != "" {
		sid, err := strconv.ParseUint(secStr, 10, 32)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid section_id format"})
			return p, false
		}
		p.SectionID = uint(sid)
	}

	p.Session = strings.TrimSpace(c.Query("session"))
	if p.Session == "" {
		p.Session = time.Now().Format("2006")
	}

	normType, err := services.NormalizeMeritExamType(c.Query("exam_type"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return p, false
	}
	p.ExamType = normType
	return p, true
}

func (h *MeritHandler) authorizeStaffClass(c *gin.Context, classID uint) bool {
	roleVal, _ := c.Get("role")
	role, _ := roleVal.(string)
	userIDVal, _ := c.Get("user_id")
	userID, _ := userIDVal.(uint)

	switch role {
	case models.RoleAdmin:
		return true
	case models.RoleTeacher:
		if err := h.svc.CheckTeacherClassAccess(userID, classID); err != nil {
			if errors.Is(err, services.ErrMeritForbidden) {
				c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
				return false
			}
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return false
		}
		return true
	default:
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: insufficient permissions"})
		return false
	}
}

func handleMeritServiceError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, services.ErrMeritClassRequired),
		errors.Is(err, services.ErrMeritSessionRequired),
		errors.Is(err, services.ErrMeritInvalidExamType):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.Is(err, services.ErrMeritClassNotFound),
		errors.Is(err, services.ErrMeritNotPublished),
		errors.Is(err, services.ErrMeritStudentNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	case errors.Is(err, services.ErrMeritForbidden):
		c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
	}
}

// GetLookups handles GET /api/merit/lookups.
func (h *MeritHandler) GetLookups(c *gin.Context) {
	roleVal, _ := c.Get("role")
	role, _ := roleVal.(string)
	userIDVal, _ := c.Get("user_id")
	userID, _ := userIDVal.(uint)

	if role != models.RoleAdmin && role != models.RoleTeacher && role != models.RoleStudent {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: insufficient permissions"})
		return
	}

	lookups, err := h.svc.GetLookups(role, userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, lookups)
}

// GetMerit handles GET /api/merit?class_id=&session=&exam_type=&section_id=.
func (h *MeritHandler) GetMerit(c *gin.Context) {
	params, ok := parseMeritQueryParams(c)
	if !ok {
		return
	}
	if !h.authorizeStaffClass(c, params.ClassID) {
		return
	}

	res, err := h.svc.GetMeritList(params.ClassID, params.Session, params.ExamType, params.SectionID)
	if err != nil {
		handleMeritServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

// GetToppers handles GET /api/merit/toppers?class_id=&session=&exam_type=&section_id=.
func (h *MeritHandler) GetToppers(c *gin.Context) {
	params, ok := parseMeritQueryParams(c)
	if !ok {
		return
	}
	if !h.authorizeStaffClass(c, params.ClassID) {
		return
	}

	res, err := h.svc.GetMeritList(params.ClassID, params.Session, params.ExamType, params.SectionID)
	if err != nil {
		handleMeritServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"class_id":   res.ClassID,
		"class_name": res.ClassName,
		"session":    res.Session,
		"exam_type":  res.ExamType,
		"toppers":    res.Toppers,
	})
}

// GetSubjectHighest handles GET /api/merit/subject-highest?class_id=&session=&exam_type=&section_id=.
func (h *MeritHandler) GetSubjectHighest(c *gin.Context) {
	params, ok := parseMeritQueryParams(c)
	if !ok {
		return
	}
	if !h.authorizeStaffClass(c, params.ClassID) {
		return
	}

	res, err := h.svc.GetMeritList(params.ClassID, params.Session, params.ExamType, params.SectionID)
	if err != nil {
		handleMeritServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"class_id":        res.ClassID,
		"class_name":      res.ClassName,
		"session":         res.Session,
		"exam_type":       res.ExamType,
		"subject_highest": res.SubjectHighest,
	})
}

// GetMine handles GET /api/merit/mine?session=&exam_type= (student role only).
func (h *MeritHandler) GetMine(c *gin.Context) {
	roleVal, _ := c.Get("role")
	role, _ := roleVal.(string)
	if role != models.RoleStudent {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: /api/merit/mine is for students only"})
		return
	}

	userIDVal, _ := c.Get("user_id")
	userID, _ := userIDVal.(uint)

	session := strings.TrimSpace(c.Query("session"))
	if session == "" {
		session = time.Now().Format("2006")
	}
	examType := c.Query("exam_type")

	res, err := h.svc.GetStudentMine(userID, session, examType)
	if err != nil {
		if errors.Is(err, services.ErrMeritNotPublished) {
			c.JSON(http.StatusNotFound, gin.H{"error": err.Error(), "published": false})
			return
		}
		handleMeritServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

// MeritPublishPayload represents body for POST/DELETE /api/merit/publish.
type MeritPublishPayload struct {
	ClassID  uint   `json:"class_id"`
	Session  string `json:"session"`
	ExamType string `json:"exam_type"`
}

func parsePublishInput(c *gin.Context) (uint, string, string, bool) {
	var body MeritPublishPayload
	_ = c.ShouldBindJSON(&body)

	classID := body.ClassID
	if classID == 0 {
		if q := strings.TrimSpace(c.Query("class_id")); q != "" {
			if id, err := strconv.ParseUint(q, 10, 32); err == nil {
				classID = uint(id)
			} else {
				c.JSON(http.StatusBadRequest, gin.H{"error": "invalid class_id format"})
				return 0, "", "", false
			}
		}
	}
	if classID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "class_id is required"})
		return 0, "", "", false
	}

	session := strings.TrimSpace(body.Session)
	if session == "" {
		session = strings.TrimSpace(c.Query("session"))
	}
	if session == "" {
		session = time.Now().Format("2006")
	}

	examType := strings.TrimSpace(body.ExamType)
	if examType == "" {
		examType = c.Query("exam_type")
	}
	normType, err := services.NormalizeMeritExamType(examType)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return 0, "", "", false
	}

	return classID, session, normType, true
}

// Publish handles POST /api/merit/publish (admin only).
func (h *MeritHandler) Publish(c *gin.Context) {
	classID, session, examType, ok := parsePublishInput(c)
	if !ok {
		return
	}
	userIDVal, _ := c.Get("user_id")
	userID, _ := userIDVal.(uint)

	pub, err := h.svc.PublishMerit(classID, session, examType, userID)
	if err != nil {
		handleMeritServiceError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message":     "Merit list published successfully",
		"published":   true,
		"publication": pub,
	})
}

// Unpublish handles DELETE /api/merit/publish (admin only).
func (h *MeritHandler) Unpublish(c *gin.Context) {
	classID, session, examType, ok := parsePublishInput(c)
	if !ok {
		return
	}
	if err := h.svc.UnpublishMerit(classID, session, examType); err != nil {
		handleMeritServiceError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message":   "Merit list unpublished",
		"published": false,
	})
}

// ExportCSV handles GET /api/merit/export.csv (admin/teacher).
func (h *MeritHandler) ExportCSV(c *gin.Context) {
	params, ok := parseMeritQueryParams(c)
	if !ok {
		return
	}
	if !h.authorizeStaffClass(c, params.ClassID) {
		return
	}

	csvBytes, filename, err := h.svc.ExportMeritCSV(params.ClassID, params.Session, params.ExamType, params.SectionID)
	if err != nil {
		handleMeritServiceError(c, err)
		return
	}

	c.Header("Content-Type", "text/csv; charset=utf-8")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", filename))
	c.Data(http.StatusOK, "text/csv; charset=utf-8", csvBytes)
}

// ExportPDF handles GET /api/merit/export.pdf (admin/teacher).
func (h *MeritHandler) ExportPDF(c *gin.Context) {
	params, ok := parseMeritQueryParams(c)
	if !ok {
		return
	}
	if !h.authorizeStaffClass(c, params.ClassID) {
		return
	}

	pdfBytes, filename, err := h.svc.ExportMeritPDF(params.ClassID, params.Session, params.ExamType, params.SectionID)
	if err != nil {
		handleMeritServiceError(c, err)
		return
	}

	c.Header("Content-Type", "application/pdf")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", filename))
	c.Data(http.StatusOK, "application/pdf", pdfBytes)
}

// ServeMeritPage renders GET /merit.
func (h *MeritHandler) ServeMeritPage(c *gin.Context) {
	c.HTML(http.StatusOK, "merit.html", gin.H{
		"title": "Merit List & Rank Generator - বিদ্যা পাঠশালা",
	})
}
