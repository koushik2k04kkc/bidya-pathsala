package handlers

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/models"
	"github.com/user/vidya-pathsala/internal/services"
)

// SeatingHandler handles HTTP requests for exam seating plans and halls.
type SeatingHandler struct {
	svc *services.SeatingService
}

// NewSeatingHandler creates a new SeatingHandler instance.
func NewSeatingHandler(svc *services.SeatingService) *SeatingHandler {
	return &SeatingHandler{svc: svc}
}

// HallInput represents the payload for creating or updating an exam hall.
type HallInput struct {
	Name     string `json:"name"`
	Rows     int    `json:"rows"`
	Columns  int    `json:"columns"`
	IsActive *bool  `json:"is_active"`
}

// GetHalls handles GET /api/exam-halls.
func (h *SeatingHandler) GetHalls(c *gin.Context) {
	halls, err := h.svc.GetAllHalls()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"halls": halls})
}

// CreateHall handles POST /api/exam-halls.
func (h *SeatingHandler) CreateHall(c *gin.Context) {
	var input HallInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body: " + err.Error()})
		return
	}

	name := strings.TrimSpace(input.Name)
	if name == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "hall name is required"})
		return
	}
	if input.Rows < 1 || input.Rows > 30 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "rows must be between 1 and 30"})
		return
	}
	if input.Columns < 1 || input.Columns > 30 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "columns must be between 1 and 30"})
		return
	}

	isActive := true
	if input.IsActive != nil {
		isActive = *input.IsActive
	}

	hall := &models.ExamHall{
		Name:     name,
		Rows:     input.Rows,
		Columns:  input.Columns,
		Capacity: input.Rows * input.Columns,
		IsActive: isActive,
	}

	if err := h.svc.CreateHall(hall); err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") || strings.Contains(strings.ToLower(err.Error()), "duplicate") {
			c.JSON(http.StatusBadRequest, gin.H{"error": "hall with this name already exists"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusCreated, hall)
}

// UpdateHall handles PUT /api/exam-halls/:id.
func (h *SeatingHandler) UpdateHall(c *gin.Context) {
	idParam := c.Param("id")
	id, err := strconv.ParseUint(idParam, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid hall id"})
		return
	}

	var input HallInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body: " + err.Error()})
		return
	}

	name := strings.TrimSpace(input.Name)
	if name == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "hall name is required"})
		return
	}
	if input.Rows < 1 || input.Rows > 30 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "rows must be between 1 and 30"})
		return
	}
	if input.Columns < 1 || input.Columns > 30 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "columns must be between 1 and 30"})
		return
	}

	hall, err := h.svc.GetAllHalls()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	var targetHall *models.ExamHall
	for _, h := range hall {
		if h.ID == uint(id) {
			targetHall = &h
			break
		}
	}

	if targetHall == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "exam hall not found"})
		return
	}

	targetHall.Name = name
	targetHall.Rows = input.Rows
	targetHall.Columns = input.Columns
	targetHall.Capacity = input.Rows * input.Columns
	if input.IsActive != nil {
		targetHall.IsActive = *input.IsActive
	}

	if err := h.svc.UpdateHall(targetHall); err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") || strings.Contains(strings.ToLower(err.Error()), "duplicate") {
			c.JSON(http.StatusBadRequest, gin.H{"error": "hall with this name already exists"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, targetHall)
}

// DeleteHall handles DELETE /api/exam-halls/:id.
func (h *SeatingHandler) DeleteHall(c *gin.Context) {
	idParam := c.Param("id")
	id, err := strconv.ParseUint(idParam, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid hall id"})
		return
	}

	if err := h.svc.DeleteHall(uint(id)); err != nil {
		if strings.Contains(err.Error(), "used in existing seating plans") {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "exam hall deleted successfully"})
}
