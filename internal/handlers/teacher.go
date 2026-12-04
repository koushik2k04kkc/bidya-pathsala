package handlers

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/services"
	"gorm.io/gorm"
)

type TeacherHandler struct {
	svc *services.TeacherService
}

func NewTeacherHandler(svc *services.TeacherService) *TeacherHandler {
	return &TeacherHandler{svc: svc}
}

func (h *TeacherHandler) List(c *gin.Context) {
	teachers, err := h.svc.ListTeachers(c.Query("search"))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch teachers"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"teachers": teachers, "count": len(teachers)})
}

func (h *TeacherHandler) GetByID(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid teacher id"})
		return
	}

	teacher, err := h.svc.GetTeacherByID(uint(id))
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "teacher not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch teacher"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"teacher": teacher})
}

func (h *TeacherHandler) Create(c *gin.Context) {
	var input services.CreateTeacherInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	teacher, err := h.svc.CreateTeacher(input)
	if err != nil {
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"teacher": teacher})
}

func (h *TeacherHandler) Update(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid teacher id"})
		return
	}

	var input services.UpdateTeacherInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	teacher, err := h.svc.UpdateTeacher(uint(id), input)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "teacher not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"teacher": teacher})
}

func (h *TeacherHandler) Delete(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid teacher id"})
		return
	}

	if err := h.svc.DeleteTeacher(uint(id)); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "teacher not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "teacher deactivated successfully"})
}

func (h *TeacherHandler) AssignSubject(c *gin.Context) {
	var input services.AssignSubjectInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	assignment, err := h.svc.AssignSubject(input)
	if err != nil {
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"assignment": assignment})
}

func (h *TeacherHandler) GetLookups(c *gin.Context) {
	classes, subjects, err := h.svc.GetLookups()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load teacher lookups"})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"classes":  classes,
		"subjects": subjects,
	})
}

func (h *TeacherHandler) ServeTeachersPage(c *gin.Context) {
	c.HTML(http.StatusOK, "teachers.html", gin.H{
		"title": "Teachers - Bidya Pathsala",
	})
}