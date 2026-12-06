package handlers

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/services"
)

type ResultHandler struct {
	svc *services.ResultService
}

func NewResultHandler(svc *services.ResultService) *ResultHandler {
	return &ResultHandler{svc: svc}
}

func handleResultError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, services.ErrResultForbidden):
		c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
	case errors.Is(err, services.ErrResultNotFound), errors.Is(err, services.ErrExamNotFound), errors.Is(err, services.ErrStudentNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	case errors.Is(err, services.ErrInvalidExamInput), errors.Is(err, services.ErrInvalidMarksInput), errors.Is(err, services.ErrInvalidResultTargets):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed processing exam/result request"})
	}
}

func (h *ResultHandler) GetLookups(c *gin.Context) {
	roleVal, _ := c.Get("role")
	role, _ := roleVal.(string)
	res, err := h.svc.GetLookups(role)
	if err != nil {
		handleResultError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *ResultHandler) ListExams(c *gin.Context) {
	roleVal, _ := c.Get("role")
	role, _ := roleVal.(string)
	cid, _ := strconv.ParseUint(c.Query("class_id"), 10, 64)
	list, err := h.svc.ListExams(role, uint(cid), c.Query("session"), c.Query("type"))
	if err != nil {
		handleResultError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"exams": list})
}

func (h *ResultHandler) CreateExam(c *gin.Context) {
	roleVal, _ := c.Get("role")
	role, _ := roleVal.(string)
	var body services.CreateExamInput
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid exam payload"})
		return
	}
	exam, err := h.svc.CreateExam(role, body)
	if err != nil {
		handleResultError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"exam": exam})
}

func (h *ResultHandler) ListResults(c *gin.Context) {
	roleVal, _ := c.Get("role")
	role, _ := roleVal.(string)
	uidVal, _ := c.Get("user_id")
	uid, _ := uidVal.(uint)

	cid, _ := strconv.ParseUint(c.Query("class_id"), 10, 64)
	eid, _ := strconv.ParseUint(c.Query("exam_id"), 10, 64)
	subid, _ := strconv.ParseUint(c.Query("subject_id"), 10, 64)
	sid, _ := strconv.ParseUint(c.Query("student_id"), 10, 64)

	rows, err := h.svc.ListResults(role, uid, services.ResultFilter{
		ClassID:   uint(cid),
		ExamID:    uint(eid),
		SubjectID: uint(subid),
		StudentID: uint(sid),
		Session:   strings.TrimSpace(c.Query("session")),
		Search:    strings.TrimSpace(c.Query("search")),
	})
	if err != nil {
		handleResultError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"results": rows, "count": len(rows)})
}

func (h *ResultHandler) UpsertMark(c *gin.Context) {
	roleVal, _ := c.Get("role")
	role, _ := roleVal.(string)
	var body services.UpsertResultInput
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid marks payload"})
		return
	}
	res, err := h.svc.UpsertMark(role, body)
	if err != nil {
		handleResultError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"result": res})
}

func (h *ResultHandler) GetGPASummary(c *gin.Context) {
	roleVal, _ := c.Get("role")
	role, _ := roleVal.(string)
	uidVal, _ := c.Get("user_id")
	uid, _ := uidVal.(uint)

	sid, _ := strconv.ParseUint(c.Query("student_id"), 10, 64)
	eid, _ := strconv.ParseUint(c.Query("exam_id"), 10, 64)

	res, err := h.svc.ComputeGPASummary(role, uid, uint(sid), uint(eid))
	if err != nil {
		handleResultError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *ResultHandler) DeleteResult(c *gin.Context) {
	roleVal, _ := c.Get("role")
	role, _ := roleVal.(string)
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid result id"})
		return
	}
	if err := h.svc.DeleteResult(role, uint(id)); err != nil {
		handleResultError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"deleted": true})
}

func (h *ResultHandler) ServeResultsPage(c *gin.Context) {
	c.HTML(http.StatusOK, "results.html", gin.H{
		"title": "Exams & Results - বিদ্যা পাঠশালা",
	})
}
