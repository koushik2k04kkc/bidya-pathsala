package services

import (
	"fmt"
	"sort"
	"testing"

	"github.com/user/vidya-pathsala/internal/models"
)

// Helper to create test students
func makeTestStudents(classCounts map[uint]int) []StudentAllocInfo {
	var sortedClasses []uint
	for cID := range classCounts {
		sortedClasses = append(sortedClasses, cID)
	}
	sort.Slice(sortedClasses, func(i, j int) bool {
		return sortedClasses[i] < sortedClasses[j]
	})

	var list []StudentAllocInfo
	id := uint(1)
	for _, classID := range sortedClasses {
		count := classCounts[classID]
		for i := 1; i <= count; i++ {
			list = append(list, StudentAllocInfo{
				StudentID:  id,
				RollNumber: fmt.Sprintf("%d%03d", classID, i),
				Name:       fmt.Sprintf("Student %d-%d", classID, i),
				ClassID:    classID,
				ClassName:  fmt.Sprintf("Class %d", classID),
			})
			id++
		}
	}
	return list
}

func TestPureAllocateSeats(t *testing.T) {
	defaultCfg := DefaultSeatingConfig()

	// 1. Capacity overflow
	t.Run("capacity overflow", func(t *testing.T) {
		students := makeTestStudents(map[uint]int{1: 25})
		halls := []models.ExamHall{
			{ID: 1, Name: "Hall 1", Rows: 4, Columns: 5, Capacity: 20, IsActive: true},
		}
		_, err := AllocateSeats(students, halls, defaultCfg, 42)
		if err == nil {
			t.Fatal("expected error for capacity overflow, got nil")
		}
	})

	// 2. Exactly full
	t.Run("exactly full", func(t *testing.T) {
		students := makeTestStudents(map[uint]int{1: 10, 2: 10})
		halls := []models.ExamHall{
			{ID: 1, Name: "Hall 1", Rows: 4, Columns: 5, Capacity: 20, IsActive: true},
		}
		res, err := AllocateSeats(students, halls, defaultCfg, 42)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(res.Assignments) != 20 {
			t.Errorf("expected 20 assignments, got %d", len(res.Assignments))
		}
		if res.Stats.TotalStudents != 20 {
			t.Errorf("expected total_students 20, got %d", res.Stats.TotalStudents)
		}
	})

	// 3. Single class
	t.Run("single class with alternate spacing", func(t *testing.T) {
		students := makeTestStudents(map[uint]int{1: 12})
		// 5 rows, 6 cols -> alternate cols (1, 3, 5) gives 3 cols * 5 rows = 15 alternate seats
		halls := []models.ExamHall{
			{ID: 1, Name: "Hall 1", Rows: 5, Columns: 6, Capacity: 30, IsActive: true},
		}
		res, err := AllocateSeats(students, halls, defaultCfg, 42)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(res.Assignments) != 12 {
			t.Fatalf("expected 12 assignments, got %d", len(res.Assignments))
		}
		// Check that all columns are odd (alternate spacing)
		for _, a := range res.Assignments {
			if a.ColNo%2 == 0 {
				t.Errorf("expected odd column for alternate spacing, got %d for seat %s", a.ColNo, a.SeatLabel)
			}
		}
		if res.Stats.AdjacencyUnavoidable {
			t.Error("expected adjacency to be avoidable with alternate spacing")
		}
	})

	t.Run("single class capacity tight", func(t *testing.T) {
		students := makeTestStudents(map[uint]int{1: 20})
		// 5 rows, 4 cols -> alternate seats = 5 * 2 = 10 < 20, so packing is required
		halls := []models.ExamHall{
			{ID: 1, Name: "Hall 1", Rows: 5, Columns: 4, Capacity: 20, IsActive: true},
		}
		res, err := AllocateSeats(students, halls, defaultCfg, 42)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !res.Stats.AdjacencyUnavoidable {
			t.Error("expected adjacency_unavoidable to be true when single class cannot alternate-space")
		}
	})

	// 4. Two classes
	t.Run("two classes", func(t *testing.T) {
		students := makeTestStudents(map[uint]int{1: 15, 2: 15})
		halls := []models.ExamHall{
			{ID: 1, Name: "Hall 1", Rows: 5, Columns: 6, Capacity: 30, IsActive: true},
		}
		res, err := AllocateSeats(students, halls, defaultCfg, 42)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(res.Assignments) != 30 {
			t.Errorf("expected 30 assignments, got %d", len(res.Assignments))
		}
	})

	// 5. Many classes
	t.Run("many classes", func(t *testing.T) {
		students := makeTestStudents(map[uint]int{1: 10, 2: 10, 3: 10, 4: 10})
		halls := []models.ExamHall{
			{ID: 1, Name: "Hall 1", Rows: 5, Columns: 8, Capacity: 40, IsActive: true},
		}
		res, err := AllocateSeats(students, halls, defaultCfg, 42)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(res.Assignments) != 40 {
			t.Errorf("expected 40 assignments, got %d", len(res.Assignments))
		}
		if res.Stats.ViolationsRemaining != 0 {
			t.Errorf("expected 0 violations for 4 equal classes, got %d", res.Stats.ViolationsRemaining)
		}
	})

	// 6. Same seed gives same result
	t.Run("same seed gives same result", func(t *testing.T) {
		students1 := makeTestStudents(map[uint]int{1: 10, 2: 10})
		students2 := makeTestStudents(map[uint]int{1: 10, 2: 10})
		halls := []models.ExamHall{
			{ID: 1, Name: "Hall 1", Rows: 4, Columns: 5, Capacity: 20, IsActive: true},
		}
		res1, err1 := AllocateSeats(students1, halls, defaultCfg, 12345)
		res2, err2 := AllocateSeats(students2, halls, defaultCfg, 12345)
		if err1 != nil || err2 != nil {
			t.Fatalf("unexpected error: %v, %v", err1, err2)
		}
		for i := range res1.Assignments {
			if res1.Assignments[i].StudentID != res2.Assignments[i].StudentID ||
				res1.Assignments[i].SeatLabel != res2.Assignments[i].SeatLabel {
				t.Fatalf("assignment mismatch at index %d between runs with same seed", i)
			}
		}
	})

	// 7. Different seed gives different result
	t.Run("different seed gives different result", func(t *testing.T) {
		students1 := makeTestStudents(map[uint]int{1: 20, 2: 20})
		students2 := makeTestStudents(map[uint]int{1: 20, 2: 20})
		halls := []models.ExamHall{
			{ID: 1, Name: "Hall 1", Rows: 8, Columns: 5, Capacity: 40, IsActive: true},
		}
		res1, _ := AllocateSeats(students1, halls, defaultCfg, 111)
		res2, _ := AllocateSeats(students2, halls, defaultCfg, 999)

		hasDifference := false
		for i := range res1.Assignments {
			if res1.Assignments[i].StudentID != res2.Assignments[i].StudentID {
				hasDifference = true
				break
			}
		}
		if !hasDifference {
			t.Error("expected different seeds to produce different allocations")
		}
	})

	// 8. One hall
	t.Run("one hall", func(t *testing.T) {
		students := makeTestStudents(map[uint]int{1: 8, 2: 8})
		halls := []models.ExamHall{
			{ID: 10, Name: "Solo Hall", Rows: 4, Columns: 4, Capacity: 16, IsActive: true},
		}
		res, err := AllocateSeats(students, halls, defaultCfg, 42)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res.Stats.HallsUsed != 1 {
			t.Errorf("expected 1 hall used, got %d", res.Stats.HallsUsed)
		}
	})

	// 9. Inactive hall skipped
	t.Run("inactive hall skipped", func(t *testing.T) {
		students := makeTestStudents(map[uint]int{1: 5, 2: 5})
		halls := []models.ExamHall{
			{ID: 1, Name: "Inactive Hall", Rows: 5, Columns: 5, Capacity: 25, IsActive: false},
			{ID: 2, Name: "Active Hall", Rows: 4, Columns: 4, Capacity: 16, IsActive: true},
		}
		res, err := AllocateSeats(students, halls, defaultCfg, 42)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res.Stats.SeatsPerHall[1] != 0 {
			t.Errorf("expected 0 seats in inactive hall 1, got %d", res.Stats.SeatsPerHall[1])
		}
		if res.Stats.SeatsPerHall[2] != 10 {
			t.Errorf("expected 10 seats in active hall 2, got %d", res.Stats.SeatsPerHall[2])
		}
	})

	// 10. Zero students
	t.Run("zero students", func(t *testing.T) {
		var students []StudentAllocInfo
		halls := []models.ExamHall{
			{ID: 1, Name: "Hall 1", Rows: 5, Columns: 5, Capacity: 25, IsActive: true},
		}
		res, err := AllocateSeats(students, halls, defaultCfg, 42)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(res.Assignments) != 0 || res.Stats.TotalStudents != 0 {
			t.Errorf("expected 0 assignments and total students, got %d, %d", len(res.Assignments), res.Stats.TotalStudents)
		}
	})

	// 11. Uneven class sizes
	t.Run("uneven class sizes", func(t *testing.T) {
		students := makeTestStudents(map[uint]int{1: 18, 2: 4})
		halls := []models.ExamHall{
			{ID: 1, Name: "Hall 1", Rows: 5, Columns: 5, Capacity: 25, IsActive: true},
		}
		res, err := AllocateSeats(students, halls, defaultCfg, 42)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(res.Assignments) != 22 {
			t.Errorf("expected 22 assignments, got %d", len(res.Assignments))
		}
	})

	// 12. Adjacency violations are zero when possible
	t.Run("adjacency violations are zero when possible", func(t *testing.T) {
		students := makeTestStudents(map[uint]int{1: 10, 2: 10, 3: 10})
		halls := []models.ExamHall{
			{ID: 1, Name: "Hall 1", Rows: 5, Columns: 6, Capacity: 30, IsActive: true},
		}
		res, err := AllocateSeats(students, halls, defaultCfg, 777)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res.Stats.ViolationsRemaining != 0 {
			t.Errorf("expected 0 violations for 3 equal classes, got %d", res.Stats.ViolationsRemaining)
		}
	})
}
