package handlers

import (
	"bytes"
	"encoding/csv"
	"fmt"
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

// GeneratePlanPayload represents the body for POST /api/seating-plan.
type GeneratePlanPayload struct {
	ExamID   uint   `json:"exam_id"`
	ExamIDs  []uint `json:"exam_ids"`
	HallIDs  []uint `json:"hall_ids"`
	ClassIDs []uint `json:"class_ids"`
	Seed     int64  `json:"seed"`
	Replace  bool   `json:"replace"`
	Strategy string `json:"strategy"`
}

// SeatCellDTO represents a single cell in a hall's visual seat grid.
type SeatCellDTO struct {
	RowNo       int    `json:"row_no"`
	ColNo       int    `json:"col_no"`
	SeatLabel   string `json:"seat_label"`
	StudentID   uint   `json:"student_id,omitempty"`
	RollNumber  string `json:"roll_number,omitempty"`
	StudentName string `json:"student_name,omitempty"`
	ClassID     uint   `json:"class_id,omitempty"`
	ClassName   string `json:"class_name,omitempty"`
	IsOccupied  bool   `json:"is_occupied"`
}

// HallGridDTO represents a hall layout with complete seat grid.
type HallGridDTO struct {
	HallID        uint            `json:"hall_id"`
	HallName      string          `json:"hall_name"`
	Rows          int             `json:"rows"`
	Columns       int             `json:"columns"`
	Capacity      int             `json:"capacity"`
	AssignedCount int             `json:"assigned_count"`
	Grid          [][]SeatCellDTO `json:"grid"`
	Students      []SeatCellDTO   `json:"students"`
}

// --- Hall Management Endpoints (Admin Only) ---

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

	halls, err := h.svc.GetAllHalls()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	var targetHall *models.ExamHall
	for _, hallItem := range halls {
		if hallItem.ID == uint(id) {
			targetHall = &hallItem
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

// --- Seating Plan API Endpoints ---

// GetLookups handles GET /api/seating-plan/lookups (admin only).
// GetLookups handles GET /api/seating-plan/lookups (admin, teacher, and class-filtered for students).
func (h *SeatingHandler) GetLookups(c *gin.Context) {
	exams, classes, err := h.svc.GetLookups()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	if role := c.GetString("role"); role == models.RoleStudent {
		userIDVal, _ := c.Get("user_id")
		userID, _ := userIDVal.(uint)
		if st, sErr := h.svc.GetStudentByUserID(userID); sErr == nil && st != nil {
			filtered := make([]services.ExamLookupInfo, 0, len(exams))
			for _, ex := range exams {
				if ex.ClassID == st.ClassID {
					filtered = append(filtered, ex)
				}
			}
			exams = filtered
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"exams":   exams,
		"classes": classes,
	})
}

// GeneratePlan handles POST /api/seating-plan (admin only).
func (h *SeatingHandler) GeneratePlan(c *gin.Context) {
	var payload GeneratePlanPayload
	if err := c.ShouldBindJSON(&payload); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body: " + err.Error()})
		return
	}

	if payload.ExamID == 0 && len(payload.ExamIDs) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "exam_id or exam_ids is required"})
		return
	}
	if len(payload.HallIDs) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "at least one hall_id is required"})
		return
	}

	userIDVal, _ := c.Get("user_id")
	userID, _ := userIDVal.(uint)

	input := services.GeneratePlanInput{
		ExamID:    payload.ExamID,
		ExamIDs:   payload.ExamIDs,
		HallIDs:   payload.HallIDs,
		ClassIDs:  payload.ClassIDs,
		Seed:      payload.Seed,
		Replace:   payload.Replace,
		Strategy:  payload.Strategy,
		CreatedBy: userID,
	}

	plan, stats, err := h.svc.GeneratePlan(input)
	if err != nil {
		if err == services.ErrPlanConflict {
			c.JSON(http.StatusConflict, gin.H{"error": "seating plan already exists for this exam (use replace=true to overwrite)"})
			return
		}
		if strings.Contains(err.Error(), "insufficient hall capacity") {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	hallGrids := formatPlanGrids(plan)
	c.JSON(http.StatusCreated, gin.H{
		"plan":  plan,
		"stats": stats,
		"halls": hallGrids,
	})
}

// GetPlanByExam handles GET /api/seating-plan?exam_id= (admin only).
func (h *SeatingHandler) GetPlanByExam(c *gin.Context) {
	examIDStr := c.Query("exam_id")
	if examIDStr == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "exam_id query parameter is required"})
		return
	}
	examID, err := strconv.ParseUint(examIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid exam_id format"})
		return
	}

	plan, err := h.svc.GetPlanByExam(uint(examID))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "no seating plan found for this exam"})
		return
	}

	hallGrids := formatPlanGrids(plan)
	c.JSON(http.StatusOK, gin.H{
		"plan":  plan,
		"halls": hallGrids,
	})
}

// GetPlan handles GET /api/seating-plan/:id (admin and teacher).
func (h *SeatingHandler) GetPlan(c *gin.Context) {
	idParam := c.Param("id")
	id, err := strconv.ParseUint(idParam, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid plan id"})
		return
	}

	plan, err := h.svc.GetPlan(uint(id))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "seating plan not found"})
		return
	}

	hallGrids := formatPlanGrids(plan)
	c.JSON(http.StatusOK, gin.H{
		"plan":  plan,
		"halls": hallGrids,
	})
}

// DeletePlan handles DELETE /api/seating-plan/:id (admin only).
func (h *SeatingHandler) DeletePlan(c *gin.Context) {
	idParam := c.Param("id")
	id, err := strconv.ParseUint(idParam, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid plan id"})
		return
	}

	if err := h.svc.DeletePlan(uint(id)); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "seating plan deleted successfully"})
}

// PublishPlan handles POST /api/seating-plan/:id/publish (admin only).
func (h *SeatingHandler) PublishPlan(c *gin.Context) {
	idParam := c.Param("id")
	id, err := strconv.ParseUint(idParam, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid plan id"})
		return
	}

	if err := h.svc.PublishPlan(uint(id)); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "seating plan published successfully",
		"status":  services.PlanStatusPublished,
	})
}

// GetMySeat handles GET /api/seating-plan/mine?exam_id=<optional> (student sees their published seat).
func (h *SeatingHandler) GetMySeat(c *gin.Context) {
	userIDVal, _ := c.Get("user_id")
	userID, _ := userIDVal.(uint)

	student, err := h.svc.GetStudentByUserID(userID)
	if err != nil || student == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "student profile not found for user"})
		return
	}

	examIDStr := c.Query("exam_id")
	var examID uint64
	var seat *services.SeatingService
	_ = seat

	var assignment *models.SeatAssignment
	if examIDStr != "" {
		examID, err = strconv.ParseUint(examIDStr, 10, 32)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid exam_id format"})
			return
		}
		assignment, err = h.svc.GetStudentSeat(uint(examID), student.ID)
		if err != nil {
			if strings.Contains(err.Error(), "not been published") {
				c.JSON(http.StatusNotFound, gin.H{"error": "seating plan for this exam has not been published yet"})
				return
			}
			c.JSON(http.StatusNotFound, gin.H{"error": "no seat assigned for you in this exam"})
			return
		}
	} else {
		exams, _, lErr := h.svc.GetLookups()
		if lErr != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": lErr.Error()})
			return
		}
		for _, ex := range exams {
			if ex.ClassID != student.ClassID {
				continue
			}
			if found, sErr := h.svc.GetStudentSeat(ex.ID, student.ID); sErr == nil && found != nil {
				assignment = found
				examID = uint64(ex.ID)
				break
			}
		}
		if assignment == nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "no published seating plan found for your exams yet"})
			return
		}
	}

	hallName := ""
	if assignment.Hall != nil {
		hallName = assignment.Hall.Name
	}
	examName := ""
	if assignment.Plan != nil && assignment.Plan.Exam != nil {
		examName = assignment.Plan.Exam.Name
	}
	studentName := ""
	rollNumber := student.RollNumber
	className := ""
	sectionName := ""
	if assignment.Student != nil {
		if assignment.Student.RollNumber != "" {
			rollNumber = assignment.Student.RollNumber
		}
		if assignment.Student.User != nil {
			studentName = assignment.Student.User.Name
		}
		if assignment.Student.Class != nil {
			className = assignment.Student.Class.Name
		}
		if assignment.Student.Section != nil {
			sectionName = assignment.Student.Section.Name
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"exam_id":      examID,
		"exam_name":    examName,
		"hall_id":      assignment.HallID,
		"hall_name":    hallName,
		"seat_label":   assignment.SeatLabel,
		"row_no":       assignment.RowNo,
		"col_no":       assignment.ColNo,
		"student_id":   assignment.StudentID,
		"roll_number":  rollNumber,
		"student_name": studentName,
		"class_name":   className,
		"section_name": sectionName,
		"status":       services.PlanStatusPublished,
	})
}

// ExportCSV handles GET /api/seating-plan/:id/export.csv (admin only).
func (h *SeatingHandler) ExportCSV(c *gin.Context) {
	idParam := c.Param("id")
	id, err := strconv.ParseUint(idParam, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid plan id"})
		return
	}

	plan, err := h.svc.GetPlan(uint(id))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "seating plan not found"})
		return
	}

	var buf bytes.Buffer
	writer := csv.NewWriter(&buf)

	// CSV Header
	writer.Write([]string{"Hall", "Seat", "Roll Number", "Student Name", "Class"})

	for _, a := range plan.Assignments {
		hallName := ""
		if a.Hall != nil {
			hallName = a.Hall.Name
		}
		roll := ""
		studentName := ""
		className := ""
		if a.Student != nil {
			roll = a.Student.RollNumber
			if a.Student.User != nil {
				studentName = a.Student.User.Name
			}
			if a.Student.Class != nil {
				className = a.Student.Class.Name
			}
		}

		writer.Write([]string{
			hallName,
			a.SeatLabel,
			roll,
			studentName,
			className,
		})
	}
	writer.Flush()

	c.Header("Content-Type", "text/csv")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=seating_plan_%d.csv", plan.ID))
	c.Data(http.StatusOK, "text/csv", buf.Bytes())
}

// ServeSeatingPage renders seating.html.
func (h *SeatingHandler) ServeSeatingPage(c *gin.Context) {
	c.HTML(http.StatusOK, "seating.html", gin.H{
		"title": "Exam Seating Plan Generator - বিদ্যা পাঠশালা",
	})
}

// ServeHallsPage renders seating_halls.html.
func (h *SeatingHandler) ServeHallsPage(c *gin.Context) {
	c.HTML(http.StatusOK, "seating_halls.html", gin.H{
		"title": "Exam Hall Management - বিদ্যা পাঠশালা",
	})
}

// Helper: formats plan assignments into 2D visual grids per hall.
func formatPlanGrids(plan *models.SeatingPlan) []HallGridDTO {
	type hallInfo struct {
		hall        models.ExamHall
		assignments []models.SeatAssignment
	}
	hallMap := make(map[uint]*hallInfo)

	for _, a := range plan.Assignments {
		hID := a.HallID
		if _, exists := hallMap[hID]; !exists {
			hObj := models.ExamHall{ID: hID, Name: fmt.Sprintf("Hall #%d", hID), Rows: 1, Columns: 1}
			if a.Hall != nil {
				hObj = *a.Hall
			}
			hallMap[hID] = &hallInfo{
				hall: hObj,
			}
		}
		hallMap[hID].assignments = append(hallMap[hID].assignments, a)
	}

	var result []HallGridDTO
	for hID, info := range hallMap {
		h := info.hall
		rows := h.Rows
		cols := h.Columns
		if rows <= 0 {
			rows = 1
		}
		if cols <= 0 {
			cols = 1
		}

		// Initialize 2D grid
		grid := make([][]SeatCellDTO, rows)
		for r := 0; r < rows; r++ {
			grid[r] = make([]SeatCellDTO, cols)
			for c := 0; c < cols; c++ {
				grid[r][c] = SeatCellDTO{
					RowNo:      r + 1,
					ColNo:      c + 1,
					SeatLabel:  fmt.Sprintf("%s-%d", services.RowIndexToLetters(r+1), c+1),
					IsOccupied: false,
				}
			}
		}

		var studentsList []SeatCellDTO
		for _, a := range info.assignments {
			rIdx := a.RowNo - 1
			cIdx := a.ColNo - 1

			studentName := ""
			className := ""
			roll := ""
			var classID uint
			if a.Student != nil {
				roll = a.Student.RollNumber
				classID = a.Student.ClassID
				if a.Student.User != nil {
					studentName = a.Student.User.Name
				}
				if a.Student.Class != nil {
					className = a.Student.Class.Name
				}
			}

			cell := SeatCellDTO{
				RowNo:       a.RowNo,
				ColNo:       a.ColNo,
				SeatLabel:   a.SeatLabel,
				StudentID:   a.StudentID,
				RollNumber:  roll,
				StudentName: studentName,
				ClassID:     classID,
				ClassName:   className,
				IsOccupied:  true,
			}

			if rIdx >= 0 && rIdx < rows && cIdx >= 0 && cIdx < cols {
				grid[rIdx][cIdx] = cell
			}
			studentsList = append(studentsList, cell)
		}

		result = append(result, HallGridDTO{
			HallID:        hID,
			HallName:      h.Name,
			Rows:          rows,
			Columns:       cols,
			Capacity:      rows * cols,
			AssignedCount: len(info.assignments),
			Grid:          grid,
			Students:      studentsList,
		})
	}

	return result
}
