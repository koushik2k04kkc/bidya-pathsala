package handlers

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/models"
	"github.com/user/vidya-pathsala/internal/services"
)

// ForecastHandler handles HTTP requests for Grade Forecaster endpoints.
type ForecastHandler struct {
	svc *services.ForecastService
}

// NewForecastHandler creates a new ForecastHandler.
func NewForecastHandler(svc *services.ForecastService) *ForecastHandler {
	return &ForecastHandler{svc: svc}
}

// SimulateRequest represents payload for POST /api/forecast/simulate.
type SimulateRequest struct {
	StudentID uint                         `json:"student_id"`
	Session   string                       `json:"session"`
	Expected  []services.ExpectedMarkInput `json:"expected"`
}

// resolveAuthorizedStudentID resolves and authorizes the student ID based on role.
// - student role may only use their own student_id (resolving from JWT user_id).
// - teacher/admin can query any student.
func (h *ForecastHandler) resolveAuthorizedStudentID(c *gin.Context, requestedID uint) (uint, bool) {
	roleVal, _ := c.Get("role")
	role, _ := roleVal.(string)

	userIDVal, _ := c.Get("user_id")
	userID, _ := userIDVal.(uint)

	if role == models.RoleStudent {
		student, err := h.svc.GetStudentByUserID(userID)
		if err != nil || student == nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "student profile not found for user"})
			return 0, false
		}

		// If student requested a different student ID, block with 403
		if requestedID != 0 && requestedID != student.ID {
			c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: students can only access their own forecast data"})
			return 0, false
		}

		return student.ID, true
	}

	// Teacher or Admin
	if requestedID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "student_id is required"})
		return 0, false
	}

	return requestedID, true
}

// GetForecast handles GET /api/forecast?student_id=&session=.
func (h *ForecastHandler) GetForecast(c *gin.Context) {
	var requestedID uint
	if idStr := c.Query("student_id"); idStr != "" {
		if id, err := strconv.ParseUint(idStr, 10, 32); err == nil {
			requestedID = uint(id)
		} else {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid student_id format"})
			return
		}
	}

	studentID, ok := h.resolveAuthorizedStudentID(c, requestedID)
	if !ok {
		return
	}

	session := c.Query("session")
	if session == "" {
		session = time.Now().Format("2006")
	}

	res, err := h.svc.CurrentGPA(studentID, session)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, res)
}

// Simulate handles POST /api/forecast/simulate.
func (h *ForecastHandler) Simulate(c *gin.Context) {
	var req SimulateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body: " + err.Error()})
		return
	}

	studentID, ok := h.resolveAuthorizedStudentID(c, req.StudentID)
	if !ok {
		return
	}

	session := req.Session
	if session == "" {
		session = time.Now().Format("2006")
	}

	res, err := h.svc.Simulate(studentID, session, req.Expected)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, res)
}

// RequiredMarksForTarget handles GET /api/forecast/target?student_id=&session=&target_gpa=.
func (h *ForecastHandler) RequiredMarksForTarget(c *gin.Context) {
	var requestedID uint
	if idStr := c.Query("student_id"); idStr != "" {
		if id, err := strconv.ParseUint(idStr, 10, 32); err == nil {
			requestedID = uint(id)
		} else {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid student_id format"})
			return
		}
	}

	studentID, ok := h.resolveAuthorizedStudentID(c, requestedID)
	if !ok {
		return
	}

	session := c.Query("session")
	if session == "" {
		session = time.Now().Format("2006")
	}

	targetGPAStr := c.Query("target_gpa")
	if targetGPAStr == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "target_gpa parameter is required"})
		return
	}

	targetGPA, err := strconv.ParseFloat(targetGPAStr, 64)
	if err != nil || targetGPA < 0.0 || targetGPA > 5.0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "target_gpa must be a valid number between 0.0 and 5.0"})
		return
	}

	res, err := h.svc.RequiredMarksForTarget(studentID, session, targetGPA)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, res)
}

// GetStudents handles GET /api/forecast/students?search= (admin/teacher only, max 20).
func (h *ForecastHandler) GetStudents(c *gin.Context) {
	roleVal, _ := c.Get("role")
	role, _ := roleVal.(string)

	if role != models.RoleAdmin && role != models.RoleTeacher {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: only teachers and administrators can search students"})
		return
	}

	search := c.Query("search")
	students, err := h.svc.SearchStudents(search, 20)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"students": students})
}

// ServeForecastPage handles GET /forecast to render forecast.html.
func (h *ForecastHandler) ServeForecastPage(c *gin.Context) {
	c.HTML(http.StatusOK, "forecast.html", gin.H{
		"title": "Grade Forecaster - বিদ্যা পাঠশালা",
	})
}
