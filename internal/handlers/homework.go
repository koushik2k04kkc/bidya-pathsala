package handlers

import (
	"errors"
	"net/http"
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
