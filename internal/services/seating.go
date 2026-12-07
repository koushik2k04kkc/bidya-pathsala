package services

import (
	"errors"
	"fmt"
	"math/rand"
	"sort"
	"strings"

	"github.com/user/vidya-pathsala/internal/models"
	"gorm.io/gorm"
)

// ErrInsufficientCapacity is returned when the student count exceeds total available seats.
var ErrInsufficientCapacity = errors.New("insufficient hall capacity")

// ErrPlanConflict is returned when a plan already exists and replace flag is false.
var ErrPlanConflict = errors.New("seating plan already exists for this exam")

// StudentAllocInfo represents minimal student data needed for seat allocation.
type StudentAllocInfo struct {
	StudentID  uint   `json:"student_id"`
	RollNumber string `json:"roll_number"`
	Name       string `json:"name"`
	ClassID    uint   `json:"class_id"`
	ClassName  string `json:"class_name"`
}

// AllocationStats captures metrics and warnings from the allocation algorithm.
type AllocationStats struct {
	TotalStudents        int          `json:"total_students"`
	HallsUsed            int          `json:"halls_used"`
	SeatsPerHall         map[uint]int `json:"seats_per_hall"`
	ViolationsRemaining  int          `json:"violations_remaining"`
	AdjacencyUnavoidable bool         `json:"adjacency_unavoidable"`
	Warnings             []string     `json:"warnings"`
}

// AllocationResult represents the output of pure AllocateSeats calculation.
type AllocationResult struct {
	Assignments []models.SeatAssignment `json:"assignments"`
	Stats       AllocationStats         `json:"stats"`
}

// ExamLookupInfo represents an exam option in the seating plan UI.
type ExamLookupInfo struct {
	ID        uint   `json:"id"`
	Name      string `json:"name"`
	Type      string `json:"type"`
	ClassID   uint   `json:"class_id"`
	ClassName string `json:"class_name"`
	Session   string `json:"session"`
}

// ClassLookupInfo represents a class option with student count.
type ClassLookupInfo struct {
	ID           uint   `json:"id"`
	Name         string `json:"name"`
	StudentCount int64  `json:"student_count"`
}

// GeneratePlanInput represents user input parameters for seating plan generation.
type GeneratePlanInput struct {
	ExamID    uint   `json:"exam_id"`
	ExamIDs   []uint `json:"exam_ids"`
	HallIDs   []uint `json:"hall_ids"`
	ClassIDs  []uint `json:"class_ids"`
	Seed      int64  `json:"seed"`
	Replace   bool   `json:"replace"`
	Strategy  string `json:"strategy"`
	CreatedBy uint   `json:"created_by"`
}

// RowIndexToLetters converts a 1-based row index to letter(s) (1 -> "A", 26 -> "Z", 27 -> "AA").
func RowIndexToLetters(row int) string {
	if row <= 0 {
		return "A"
	}
	result := ""
	for row > 0 {
		row--
		rem := row % 26
		result = string(rune('A'+rem)) + result
		row /= 26
	}
	return result
}

// SeatingRepository abstracts database operations for seating plans.
type SeatingRepository interface {
	GetExam(examID uint) (*models.Exam, error)
	GetExams(examIDs []uint) ([]models.Exam, error)
	GetEligibleStudents(classIDs []uint) ([]StudentAllocInfo, error)
	GetHalls(hallIDs []uint, activeOnly bool) ([]models.ExamHall, error)
	GetAllHalls() ([]models.ExamHall, error)
	GetHallByID(id uint) (*models.ExamHall, error)
	CreateHall(hall *models.ExamHall) error
	UpdateHall(hall *models.ExamHall) error
	DeleteHall(id uint) error
	IsHallUsedInPlan(hallID uint) (bool, error)
	SavePlan(plan *models.SeatingPlan, assignments []models.SeatAssignment, replace bool) error
	GetPlan(planID uint) (*models.SeatingPlan, error)
	GetPlanByExam(examID uint) (*models.SeatingPlan, error)
	GetStudentSeat(planID uint, studentID uint) (*models.SeatAssignment, error)
	DeletePlan(planID uint) error
	PublishPlan(planID uint) error
	GetLookups() ([]ExamLookupInfo, []ClassLookupInfo, error)
	GetStudentByUserID(userID uint) (*models.Student, error)
}

// GORMSeatingRepository implements SeatingRepository using GORM.
type GORMSeatingRepository struct {
	db *gorm.DB
}

// NewGORMSeatingRepository creates a new GORM-backed seating repository.
func NewGORMSeatingRepository(db *gorm.DB) *GORMSeatingRepository {
	return &GORMSeatingRepository{db: db}
}

func (r *GORMSeatingRepository) GetExam(examID uint) (*models.Exam, error) {
	var exam models.Exam
	if err := r.db.Preload("Class").Where("id = ?", examID).First(&exam).Error; err != nil {
		return nil, err
	}
	return &exam, nil
}

func (r *GORMSeatingRepository) GetExams(examIDs []uint) ([]models.Exam, error) {
	var exams []models.Exam
	if err := r.db.Preload("Class").Where("id IN ?", examIDs).Find(&exams).Error; err != nil {
		return nil, err
	}
	return exams, nil
}

func (r *GORMSeatingRepository) GetEligibleStudents(classIDs []uint) ([]StudentAllocInfo, error) {
	var results []StudentAllocInfo
	query := r.db.Table("students").
		Select("students.id as student_id, students.roll_number, users.name, students.class_id, classes.name as class_name").
		Joins("JOIN users ON users.id = students.user_id").
		Joins("JOIN classes ON classes.id = students.class_id").
		Where("users.deleted_at IS NULL AND students.deleted_at IS NULL AND users.is_active = true")

	if len(classIDs) > 0 {
		query = query.Where("students.class_id IN ?", classIDs)
	}

	if err := query.Scan(&results).Error; err != nil {
		return nil, err
	}
	return results, nil
}

func (r *GORMSeatingRepository) GetHalls(hallIDs []uint, activeOnly bool) ([]models.ExamHall, error) {
	var halls []models.ExamHall
	query := r.db.Model(&models.ExamHall{})
	if activeOnly {
		query = query.Where("is_active = true")
	}
	if len(hallIDs) > 0 {
		query = query.Where("id IN ?", hallIDs)
	}
	if err := query.Order("id ASC").Find(&halls).Error; err != nil {
		return nil, err
	}
	return halls, nil
}

func (r *GORMSeatingRepository) GetAllHalls() ([]models.ExamHall, error) {
	var halls []models.ExamHall
	if err := r.db.Order("id ASC").Find(&halls).Error; err != nil {
		return nil, err
	}
	return halls, nil
}

func (r *GORMSeatingRepository) GetHallByID(id uint) (*models.ExamHall, error) {
	var hall models.ExamHall
	if err := r.db.Where("id = ?", id).First(&hall).Error; err != nil {
		return nil, err
	}
	return &hall, nil
}

func (r *GORMSeatingRepository) CreateHall(hall *models.ExamHall) error {
	hall.Capacity = hall.Rows * hall.Columns
	return r.db.Create(hall).Error
}

func (r *GORMSeatingRepository) UpdateHall(hall *models.ExamHall) error {
	hall.Capacity = hall.Rows * hall.Columns
	return r.db.Save(hall).Error
}

func (r *GORMSeatingRepository) DeleteHall(id uint) error {
	return r.db.Delete(&models.ExamHall{}, id).Error
}

func (r *GORMSeatingRepository) IsHallUsedInPlan(hallID uint) (bool, error) {
	var count int64
	if err := r.db.Model(&models.SeatAssignment{}).Where("hall_id = ?", hallID).Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

func (r *GORMSeatingRepository) SavePlan(plan *models.SeatingPlan, assignments []models.SeatAssignment, replace bool) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		var existing models.SeatingPlan
		err := tx.Where("exam_id = ?", plan.ExamID).First(&existing).Error
		if err == nil {
			if !replace {
				return ErrPlanConflict
			}
			// Delete existing plan assignments first
			if err := tx.Where("plan_id = ?", existing.ID).Delete(&models.SeatAssignment{}).Error; err != nil {
				return err
			}
			if err := tx.Delete(&existing).Error; err != nil {
				return err
			}
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}

		if err := tx.Create(plan).Error; err != nil {
			return err
		}

		for i := range assignments {
			assignments[i].PlanID = plan.ID
		}

		if len(assignments) > 0 {
			if err := tx.Create(&assignments).Error; err != nil {
				return err
			}
		}

		return nil
	})
}

func (r *GORMSeatingRepository) GetPlan(planID uint) (*models.SeatingPlan, error) {
	var plan models.SeatingPlan
	err := r.db.Preload("Exam.Class").
		Preload("Creator").
		Preload("Assignments.Hall").
		Preload("Assignments.Student.User").
		Preload("Assignments.Student.Class").
		Where("id = ?", planID).
		First(&plan).Error
	if err != nil {
		return nil, err
	}
	return &plan, nil
}

func (r *GORMSeatingRepository) GetPlanByExam(examID uint) (*models.SeatingPlan, error) {
	var plan models.SeatingPlan
	err := r.db.Preload("Exam.Class").
		Preload("Creator").
		Preload("Assignments.Hall").
		Preload("Assignments.Student.User").
		Preload("Assignments.Student.Class").
		Where("exam_id = ?", examID).
		First(&plan).Error
	if err != nil {
		return nil, err
	}
	return &plan, nil
}

func (r *GORMSeatingRepository) GetStudentSeat(planID uint, studentID uint) (*models.SeatAssignment, error) {
	var assignment models.SeatAssignment
	err := r.db.Preload("Hall").
		Preload("Plan.Exam").
		Preload("Student.User").
		Preload("Student.Class").
		Preload("Student.Section").
		Where("plan_id = ? AND student_id = ?", planID, studentID).
		First(&assignment).Error
	if err != nil {
		return nil, err
	}
	return &assignment, nil
}

func (r *GORMSeatingRepository) DeletePlan(planID uint) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("plan_id = ?", planID).Delete(&models.SeatAssignment{}).Error; err != nil {
			return err
		}
		return tx.Delete(&models.SeatingPlan{}, planID).Error
	})
}

func (r *GORMSeatingRepository) PublishPlan(planID uint) error {
	return r.db.Model(&models.SeatingPlan{}).Where("id = ?", planID).Update("status", PlanStatusPublished).Error
}

func (r *GORMSeatingRepository) GetLookups() ([]ExamLookupInfo, []ClassLookupInfo, error) {
	var exams []models.Exam
	if err := r.db.Preload("Class").Order("id DESC").Find(&exams).Error; err != nil {
		return nil, nil, err
	}

	var examLookups []ExamLookupInfo
	for _, e := range exams {
		className := ""
		if e.Class != nil {
			className = e.Class.Name
		}
		examLookups = append(examLookups, ExamLookupInfo{
			ID:        e.ID,
			Name:      e.Name,
			Type:      e.Type,
			ClassID:   e.ClassID,
			ClassName: className,
			Session:   e.Session,
		})
	}

	var classes []models.Class
	if err := r.db.Order("name ASC").Find(&classes).Error; err != nil {
		return nil, nil, err
	}

	var classLookups []ClassLookupInfo
	for _, c := range classes {
		var count int64
		r.db.Model(&models.Student{}).Where("class_id = ?", c.ID).Count(&count)
		classLookups = append(classLookups, ClassLookupInfo{
			ID:           c.ID,
			Name:         c.Name,
			StudentCount: count,
		})
	}

	return examLookups, classLookups, nil
}

func (r *GORMSeatingRepository) GetStudentByUserID(userID uint) (*models.Student, error) {
	var student models.Student
	if err := r.db.Preload("User").Preload("Class").Where("user_id = ?", userID).First(&student).Error; err != nil {
		return nil, err
	}
	return &student, nil
}

// AllocateSeats is a pure function that calculates seat assignments given students, halls, config, and seed.
func AllocateSeats(students []StudentAllocInfo, halls []models.ExamHall, cfg SeatingConfig, seed int64) (*AllocationResult, error) {
	// 1. Filter active halls with valid capacity
	var activeHalls []models.ExamHall
	totalCapacity := 0
	for _, h := range halls {
		if h.IsActive && h.Rows > 0 && h.Columns > 0 {
			cap := h.Rows * h.Columns
			h.Capacity = cap
			totalCapacity += cap
			activeHalls = append(activeHalls, h)
		}
	}

	totalStudents := len(students)
	if totalStudents == 0 {
		return &AllocationResult{
			Assignments: []models.SeatAssignment{},
			Stats: AllocationStats{
				TotalStudents: 0,
				HallsUsed:     0,
				SeatsPerHall:  map[uint]int{},
				Warnings:      []string{},
			},
		}, nil
	}

	if len(activeHalls) == 0 {
		return nil, errors.New("no active exam halls available for allocation")
	}

	// 2. Capacity Check
	if totalStudents > totalCapacity {
		return nil, fmt.Errorf("insufficient hall capacity: %d seats needed for %d students, but only %d seats available across selected halls",
			totalStudents, totalStudents, totalCapacity)
	}

	// 3. Group students by ClassID and sort roll numbers
	classMap := make(map[uint][]StudentAllocInfo)
	var classIDs []uint
	for _, s := range students {
		if _, ok := classMap[s.ClassID]; !ok {
			classIDs = append(classIDs, s.ClassID)
		}
		classMap[s.ClassID] = append(classMap[s.ClassID], s)
	}
	sort.Slice(classIDs, func(i, j int) bool {
		return classIDs[i] < classIDs[j]
	})

	// Natural sort by RollNumber within each class
	for cID := range classMap {
		sort.Slice(classMap[cID], func(i, j int) bool {
			return classMap[cID][i].RollNumber < classMap[cID][j].RollNumber
		})
	}

	// 4. Seeded RNG shuffle per class
	rng := rand.New(rand.NewSource(seed))
	for cID := range classMap {
		list := classMap[cID]
		rng.Shuffle(len(list), func(i, j int) {
			list[i], list[j] = list[j], list[i]
		})
		classMap[cID] = list
	}

	var warnings []string
	adjacencyUnavoidable := false
	useAlternateSpacing := false

	// 5. Single class check & alternate spacing
	if len(classIDs) == 1 {
		totalAltSeats := 0
		for _, h := range activeHalls {
			// In alternate spacing, we skip every other column: (Columns + 1) / 2
			altCols := (h.Columns + 1) / 2
			totalAltSeats += h.Rows * altCols
		}

		if cfg.AlternateSingle && totalStudents <= totalAltSeats {
			useAlternateSpacing = true
		} else {
			adjacencyUnavoidable = true
			warnings = append(warnings, "Single class present: capacity does not allow alternate-seat spacing; adjacent same-class seating is unavoidable")
		}
	}

	// 6. Hall Target Distribution (Balanced or Sequential)
	hallsTarget := make([]int, len(activeHalls))
	if cfg.FillStrategy == FillStrategySequential || useAlternateSpacing {
		remaining := totalStudents
		for i, h := range activeHalls {
			maxInHall := h.Capacity
			if useAlternateSpacing {
				maxInHall = h.Rows * ((h.Columns + 1) / 2)
			}
			take := remaining
			if take > maxInHall {
				take = maxInHall
			}
			hallsTarget[i] = take
			remaining -= take
			if remaining <= 0 {
				break
			}
		}
	} else {
		// Balanced distribution proportional to hall capacity
		allocated := 0
		type remainder struct {
			index int
			rem   float64
		}
		var rems []remainder

		for i, h := range activeHalls {
			exact := float64(totalStudents) * float64(h.Capacity) / float64(totalCapacity)
			floorVal := int(exact)
			if floorVal > h.Capacity {
				floorVal = h.Capacity
			}
			hallsTarget[i] = floorVal
			allocated += floorVal
			rems = append(rems, remainder{index: i, rem: exact - float64(floorVal)})
		}

		// Distribute remainder students to halls with highest fraction
		sort.Slice(rems, func(i, j int) bool {
			return rems[i].rem > rems[j].rem
		})

		remNeeded := totalStudents - allocated
		for _, r := range rems {
			if remNeeded <= 0 {
				break
			}
			if hallsTarget[r.index] < activeHalls[r.index].Capacity {
				hallsTarget[r.index]++
				remNeeded--
			}
		}
	}

	// 7. Round-Robin Interleaving of Students
	// Create working queues
	queues := make([][]StudentAllocInfo, len(classIDs))
	for i, cID := range classIDs {
		queues[i] = append([]StudentAllocInfo{}, classMap[cID]...)
	}

	var interleaved []StudentAllocInfo
	for len(interleaved) < totalStudents {
		for i := 0; i < len(queues); i++ {
			if len(queues[i]) > 0 {
				interleaved = append(interleaved, queues[i][0])
				queues[i] = queues[i][1:]
			}
		}
	}

	// 8. Place students in halls in Snake Order
	type seatCoord struct {
		hallIndex int
		hallID    uint
		rowNo     int
		colNo     int
		label     string
	}

	var allSeatCoords []seatCoord
	seatsPerHall := make(map[uint]int)
	hallsUsedCount := 0

	for hIdx, h := range activeHalls {
		target := hallsTarget[hIdx]
		if target <= 0 {
			continue
		}
		hallsUsedCount++
		seatsPerHall[h.ID] = target

		placedInHall := 0
		if useAlternateSpacing {
			for r := 1; r <= h.Rows && placedInHall < target; r++ {
				for c := 1; c <= h.Columns && placedInHall < target; c += 2 {
					allSeatCoords = append(allSeatCoords, seatCoord{
						hallIndex: hIdx,
						hallID:    h.ID,
						rowNo:     r,
						colNo:     c,
						label:     fmt.Sprintf("%s-%d", RowIndexToLetters(r), c),
					})
					placedInHall++
				}
			}
		} else {
			// Snake order
			for r := 1; r <= h.Rows && placedInHall < target; r++ {
				if r%2 == 1 {
					// Odd row: left to right
					for c := 1; c <= h.Columns && placedInHall < target; c++ {
						allSeatCoords = append(allSeatCoords, seatCoord{
							hallIndex: hIdx,
							hallID:    h.ID,
							rowNo:     r,
							colNo:     c,
							label:     fmt.Sprintf("%s-%d", RowIndexToLetters(r), c),
						})
						placedInHall++
					}
				} else {
					// Even row: right to left
					for c := h.Columns; c >= 1 && placedInHall < target; c-- {
						allSeatCoords = append(allSeatCoords, seatCoord{
							hallIndex: hIdx,
							hallID:    h.ID,
							rowNo:     r,
							colNo:     c,
							label:     fmt.Sprintf("%s-%d", RowIndexToLetters(r), c),
						})
						placedInHall++
					}
				}
			}
		}
	}

	// 9. Initial Placement
	placedStudents := make([]StudentAllocInfo, len(allSeatCoords))
	copy(placedStudents, interleaved)

	// Helper to count conflicts for a layout
	countConflicts := func() int {
		if adjacencyUnavoidable {
			return 0
		}
		// Build grid lookup per hall
		type key struct {
			hallID uint
			r, c   int
		}
		grid := make(map[key]uint)
		for i, coord := range allSeatCoords {
			grid[key{coord.hallID, coord.rowNo, coord.colNo}] = placedStudents[i].ClassID
		}

		conflicts := 0
		for _, coord := range allSeatCoords {
			cID := grid[key{coord.hallID, coord.rowNo, coord.colNo}]
			// Right neighbor
			if rightCID, exists := grid[key{coord.hallID, coord.rowNo, coord.colNo + 1}]; exists {
				if rightCID == cID {
					conflicts++
				}
			}
			// Back neighbor (if AvoidFrontBack)
			if cfg.AvoidFrontBack {
				if backCID, exists := grid[key{coord.hallID, coord.rowNo + 1, coord.colNo}]; exists {
					if backCID == cID {
						conflicts++
					}
				}
			}
		}
		return conflicts
	}

	// Helper to count conflicts touching an individual seat
	seatConflicts := func(idx int) int {
		coord := allSeatCoords[idx]
		cID := placedStudents[idx].ClassID
		conf := 0

		type key struct {
			hallID uint
			r, c   int
		}
		grid := make(map[key]uint)
		for i, c := range allSeatCoords {
			grid[key{c.hallID, c.rowNo, c.colNo}] = placedStudents[i].ClassID
		}

		checkDirs := [][]int{{0, 1}, {0, -1}}
		if cfg.AvoidFrontBack {
			checkDirs = append(checkDirs, []int{1, 0}, []int{-1, 0})
		}

		for _, dir := range checkDirs {
			nr, nc := coord.rowNo+dir[0], coord.colNo+dir[1]
			if neighborCID, exists := grid[key{coord.hallID, nr, nc}]; exists {
				if neighborCID == cID {
					conf++
				}
			}
		}
		return conf
	}

	// 10. Local Swaps to resolve conflicts
	if !adjacencyUnavoidable {
		maxPasses := 100
		for pass := 0; pass < maxPasses; pass++ {
			totalConf := countConflicts()
			if totalConf == 0 {
				break
			}

			improved := false
			for i := 0; i < len(placedStudents); i++ {
				if seatConflicts(i) == 0 {
					continue
				}

				for j := i + 1; j < len(placedStudents); j++ {
					if placedStudents[i].ClassID == placedStudents[j].ClassID {
						continue
					}

					// Try swap
					placedStudents[i], placedStudents[j] = placedStudents[j], placedStudents[i]
					newConf := countConflicts()
					if newConf < totalConf {
						totalConf = newConf
						improved = true
						break
					} else {
						// Revert
						placedStudents[i], placedStudents[j] = placedStudents[j], placedStudents[i]
					}
				}
				if improved {
					break
				}
			}

			if !improved {
				break
			}
		}
	}

	// 11. Count final remaining violations
	finalViolations := countConflicts()
	if finalViolations > 0 && !adjacencyUnavoidable {
		warnings = append(warnings, fmt.Sprintf("%d adjacency violation(s) remain due to class size distribution or hall layout", finalViolations))
	}

	// 12. Create SeatAssignment records
	var assignments []models.SeatAssignment
	for i, coord := range allSeatCoords {
		st := placedStudents[i]
		assignments = append(assignments, models.SeatAssignment{
			HallID:    coord.hallID,
			StudentID: st.StudentID,
			RowNo:     coord.rowNo,
			ColNo:     coord.colNo,
			SeatLabel: coord.label,
		})
	}

	return &AllocationResult{
		Assignments: assignments,
		Stats: AllocationStats{
			TotalStudents:        totalStudents,
			HallsUsed:            hallsUsedCount,
			SeatsPerHall:         seatsPerHall,
			ViolationsRemaining:  finalViolations,
			AdjacencyUnavoidable: adjacencyUnavoidable,
			Warnings:             warnings,
		},
	}, nil
}

// SeatingService coordinates exam seating plan business logic.
type SeatingService struct {
	repo SeatingRepository
}

// NewSeatingService creates a new SeatingService instance.
func NewSeatingService(repo SeatingRepository) *SeatingService {
	return &SeatingService{repo: repo}
}

// GeneratePlan generates a seating plan for an exam across designated halls and persists it.
func (s *SeatingService) GeneratePlan(input GeneratePlanInput) (*models.SeatingPlan, *AllocationStats, error) {
	if input.ExamID == 0 && len(input.ExamIDs) == 0 {
		return nil, nil, errors.New("exam_id or exam_ids is required")
	}
	if len(input.HallIDs) == 0 {
		return nil, nil, errors.New("at least one hall_id is required")
	}

	targetExamID := input.ExamID
	var allExamIDs []uint
	if targetExamID > 0 {
		allExamIDs = append(allExamIDs, targetExamID)
	}
	for _, id := range input.ExamIDs {
		if id != targetExamID {
			allExamIDs = append(allExamIDs, id)
		}
	}
	if targetExamID == 0 && len(allExamIDs) > 0 {
		targetExamID = allExamIDs[0]
	}

	// Determine eligible class IDs
	var classIDs []uint
	if len(input.ClassIDs) > 0 {
		classIDs = input.ClassIDs
	} else {
		exams, err := s.repo.GetExams(allExamIDs)
		if err != nil {
			return nil, nil, fmt.Errorf("failed to fetch exams: %w", err)
		}
		if len(exams) == 0 {
			return nil, nil, errors.New("no exams found for the provided IDs")
		}
		cMap := make(map[uint]bool)
		for _, e := range exams {
			if e.ClassID > 0 && !cMap[e.ClassID] {
				cMap[e.ClassID] = true
				classIDs = append(classIDs, e.ClassID)
			}
		}
	}

	students, err := s.repo.GetEligibleStudents(classIDs)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to fetch eligible students: %w", err)
	}
	if len(students) == 0 {
		return nil, nil, errors.New("no eligible active students found for target class(es)")
	}

	halls, err := s.repo.GetHalls(input.HallIDs, true)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to fetch exam halls: %w", err)
	}
	if len(halls) == 0 {
		return nil, nil, errors.New("no active exam halls found for provided IDs")
	}

	seed := input.Seed
	if seed == 0 {
		seed = rand.Int63()
	}

	cfg := DefaultSeatingConfig()
	if input.Strategy != "" {
		cfg.FillStrategy = input.Strategy
	}

	allocResult, err := AllocateSeats(students, halls, cfg, seed)
	if err != nil {
		return nil, nil, err
	}

	strategy := cfg.FillStrategy
	if strategy == "" {
		strategy = FillStrategyBalanced
	}

	plan := &models.SeatingPlan{
		ExamID:    targetExamID,
		Seed:      seed,
		Strategy:  strategy,
		Status:    PlanStatusGenerated,
		CreatedBy: input.CreatedBy,
	}

	if err := s.repo.SavePlan(plan, allocResult.Assignments, input.Replace); err != nil {
		return nil, nil, err
	}

	savedPlan, err := s.repo.GetPlan(plan.ID)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to load saved plan: %w", err)
	}

	return savedPlan, &allocResult.Stats, nil
}

// GetPlan retrieves a seating plan by its ID.
func (s *SeatingService) GetPlan(planID uint) (*models.SeatingPlan, error) {
	return s.repo.GetPlan(planID)
}

// GetPlanByExam finds a plan by exam ID.
func (s *SeatingService) GetPlanByExam(examID uint) (*models.SeatingPlan, error) {
	return s.repo.GetPlanByExam(examID)
}

// GetStudentSeat retrieves an individual student's assigned seat in an exam.
func (s *SeatingService) GetStudentSeat(examID uint, studentID uint) (*models.SeatAssignment, error) {
	plan, err := s.repo.GetPlanByExam(examID)
	if err != nil {
		return nil, err
	}
	if plan.Status != PlanStatusPublished {
		return nil, errors.New("seating plan has not been published yet")
	}
	return s.repo.GetStudentSeat(plan.ID, studentID)
}

// PublishPlan marks a plan as published so students can view their seats.
func (s *SeatingService) PublishPlan(planID uint) error {
	return s.repo.PublishPlan(planID)
}

// DeletePlan removes a seating plan and its assignments.
func (s *SeatingService) DeletePlan(planID uint) error {
	return s.repo.DeletePlan(planID)
}

// GetAllHalls retrieves all halls.
func (s *SeatingService) GetAllHalls() ([]models.ExamHall, error) {
	return s.repo.GetAllHalls()
}

// CreateHall creates a new exam hall after validating dimensions.
func (s *SeatingService) CreateHall(hall *models.ExamHall) error {
	if strings.TrimSpace(hall.Name) == "" {
		return errors.New("hall name is required")
	}
	if hall.Rows < 1 || hall.Rows > 30 {
		return errors.New("rows must be between 1 and 30")
	}
	if hall.Columns < 1 || hall.Columns > 30 {
		return errors.New("columns must be between 1 and 30")
	}
	return s.repo.CreateHall(hall)
}

// UpdateHall updates an existing exam hall.
func (s *SeatingService) UpdateHall(hall *models.ExamHall) error {
	if strings.TrimSpace(hall.Name) == "" {
		return errors.New("hall name is required")
	}
	if hall.Rows < 1 || hall.Rows > 30 {
		return errors.New("rows must be between 1 and 30")
	}
	if hall.Columns < 1 || hall.Columns > 30 {
		return errors.New("columns must be between 1 and 30")
	}
	return s.repo.UpdateHall(hall)
}

// DeleteHall deletes a hall, preventing deletion if currently referenced in a plan.
func (s *SeatingService) DeleteHall(id uint) error {
	used, err := s.repo.IsHallUsedInPlan(id)
	if err != nil {
		return err
	}
	if used {
		return errors.New("cannot delete hall: it is used in existing seating plans (you may deactivate it instead)")
	}
	return s.repo.DeleteHall(id)
}

// GetLookups retrieves lightweight exams and classes for UI controls.
func (s *SeatingService) GetLookups() ([]ExamLookupInfo, []ClassLookupInfo, error) {
	return s.repo.GetLookups()
}

// GetStudentByUserID resolves a student by their user ID.
func (s *SeatingService) GetStudentByUserID(userID uint) (*models.Student, error) {
	return s.repo.GetStudentByUserID(userID)
}
