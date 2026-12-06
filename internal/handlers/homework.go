package handlers

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/services"
)

type HomeworkHandler struct {
	svc *services.HomeworkService
}

func NewHomeworkHandler(svc *services.HomeworkService) *HomeworkHandler {
	return &HomeworkHandler{svc: svc}
}

func handleHomeworkError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, services.ErrHomeworkForbidden):
		c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
	case errors.Is(err, services.ErrHomeworkNotFound), errors.Is(err, services.ErrSubmissionNotFound), errors.Is(err, services.ErrStudentNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	case errors.Is(err, services.ErrInvalidHomeworkInput), errors.Is(err, services.ErrEmptySubmissionInput), errors.Is(err, services.ErrInvalidGradeMarks):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed processing homework request"})
	}
}

func (h *HomeworkHandler) GetLookups(c *gin.Context) {
	roleVal, _ := c.Get("role")
	role, _ := roleVal.(string)
	res, err := h.svc.GetLookups(role)
	if err != nil {
		handleHomeworkError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *HomeworkHandler) ListAssignments(c *gin.Context) {
	roleVal, _ := c.Get("role")
	role, _ := roleVal.(string)
	uidVal, _ := c.Get("user_id")
	uid, _ := uidVal.(uint)

	cid, _ := strconv.ParseUint(c.Query("class_id"), 10, 64)
	subid, _ := strconv.ParseUint(c.Query("subject_id"), 10, 64)
	previewSID, _ := strconv.ParseUint(c.Query("preview_student_id"), 10, 64)

	list, err := h.svc.ListAssignments(role, uid, uint(cid), uint(subid), strings.TrimSpace(c.Query("type")), uint(previewSID))
	if err != nil {
		handleHomeworkError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"assignments": list, "count": len(list)})
}

func (h *HomeworkHandler) CreateAssignment(c *gin.Context) {
	roleVal, _ := c.Get("role")
	role, _ := roleVal.(string)
	uidVal, _ := c.Get("user_id")
	uid, _ := uidVal.(uint)

	var body services.CreateHomeworkInput
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid homework payload"})
		return
	}
	rec, err := h.svc.CreateAssignment(role, uid, body)
	if err != nil {
		handleHomeworkError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"assignment": rec})
}

func (h *HomeworkHandler) SubmitHomework(c *gin.Context) {
	roleVal, _ := c.Get("role")
	role, _ := roleVal.(string)
	uidVal, _ := c.Get("user_id")
	uid, _ := uidVal.(uint)

	aid, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid assignment id"})
		return
	}
	var body services.SubmitHomeworkInput
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid submission payload"})
		return
	}
	sub, err := h.svc.SubmitHomework(role, uid, uint(aid), body)
	if err != nil {
		handleHomeworkError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"submission": sub})
}

func (h *HomeworkHandler) ListSubmissions(c *gin.Context) {
	roleVal, _ := c.Get("role")
	role, _ := roleVal.(string)
	aid, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid assignment id"})
		return
	}
	rows, err := h.svc.ListSubmissions(role, uint(aid))
	if err != nil {
		handleHomeworkError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"submissions": rows})
}

func (h *HomeworkHandler) GradeSubmission(c *gin.Context) {
	roleVal, _ := c.Get("role")
	role, _ := roleVal.(string)
	subID, err := strconv.ParseUint(c.Param("sub_id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid submission id"})
		return
	}
	var body services.GradeHomeworkInput
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid grade payload"})
		return
	}
	if err := h.svc.GradeSubmission(role, uint(subID), body); err != nil {
		handleHomeworkError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"graded": true})
}

func (h *HomeworkHandler) DeleteAssignment(c *gin.Context) {
	roleVal, _ := c.Get("role")
	role, _ := roleVal.(string)
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid assignment id"})
		return
	}
	if err := h.svc.DeleteAssignment(role, uint(id)); err != nil {
		handleHomeworkError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"deleted": true})
}

func (h *HomeworkHandler) ServeHomeworkPage(c *gin.Context) {
	c.HTML(http.StatusOK, "homework.html", gin.H{
		"title": "Homework & Assignment Tracker - বিদ্যা পাঠশালা",
	})
}

// UploadImage handles POST /api/homework/upload for teacher question images or student answer photos (max 5MB).
func (h *HomeworkHandler) UploadImage(c *gin.Context) {
	file, _, err := c.Request.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "image file is required"})
		return
	}
	defer file.Close()

	const maxBytes = 5 << 20
	data, err := io.ReadAll(io.LimitReader(file, maxBytes+1))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "failed reading uploaded image"})
		return
	}
	if len(data) == 0 || len(data) > maxBytes {
		c.JSON(http.StatusBadRequest, gin.H{"error": "image must be between 1 byte and 5 MB"})
		return
	}

	mime := http.DetectContentType(data)
	var ext string
	switch mime {
	case "image/png":
		ext = ".png"
	case "image/jpeg":
		ext = ".jpg"
	case "image/webp":
		ext = ".webp"
	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": "only PNG, JPEG, or WEBP images are allowed"})
		return
	}

	uploadDir := filepath.Join("web", "static", "uploads", "homework")
	if err := os.MkdirAll(uploadDir, 0755); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed creating upload directory"})
		return
	}

	rnd := make([]byte, 12)
	_, _ = rand.Read(rnd)
	filename := hex.EncodeToString(rnd) + ext
	destPath := filepath.Join(uploadDir, filename)
	if err := os.WriteFile(destPath, data, 0644); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed saving uploaded image"})
		return
	}

	c.JSON(http.StatusCreated, gin.H{"url": "/static/uploads/homework/" + filename})
}
