package services

import (
	"errors"
	"fmt"
	"math"

	"github.com/user/vidya-pathsala/internal/models"
	"github.com/user/vidya-pathsala/internal/utils"
)

// ExpectedMarkInput represents a user's what-if mark input for a subject exam type.
type ExpectedMarkInput struct {
	SubjectID uint    `json:"subject_id"`
	ExamType  string  `json:"exam_type"`
	Marks     float64 `json:"marks"`
	FullMarks float64 `json:"full_marks,omitempty"`
}

// ExamTypeDetail captures percentage and source for a specific exam type of a subject.
type ExamTypeDetail struct {
	ExamType   string  `json:"exam_type"`
	Weight     float64 `json:"weight"`
	Marks      float64 `json:"marks,omitempty"`
	FullMarks  float64 `json:"full_marks,omitempty"`
	Percentage float64 `json:"percentage"`
	IsExpected bool    `json:"is_expected"`
	HasData    bool    `json:"has_data"`
}

// SubjectForecast captures the calculated status for a single subject.
type SubjectForecast struct {
	SubjectID     uint                      `json:"subject_id"`
	SubjectName   string                    `json:"subject_name"`
	SubjectCode   string                    `json:"subject_code"`
	Percentage    float64                   `json:"percentage"`
	Grade         string                    `json:"grade"`
	GradePoint    float64                   `json:"grade_point"`
	IsPartial     bool                      `json:"is_partial"`
	HasData       bool                      `json:"has_data"`
	ExamBreakdown map[string]ExamTypeDetail `json:"exam_breakdown"`
}

// ForecastResult holds the calculated GPA and subject breakdown.
type ForecastResult struct {
	StudentID       uint              `json:"student_id"`
	StudentName     string            `json:"student_name"`
	RollNumber      string            `json:"roll_number"`
	ClassName       string            `json:"class_name"`
	Session         string            `json:"session"`
	GPA             float64           `json:"gpa"`
	Subjects        []SubjectForecast `json:"subjects"`
	MissingSubjects []string          `json:"missing_subjects"`
	FailedSubjects  []string          `json:"failed_subjects"`
	IsPartial       bool              `json:"is_partial"`
}

// SubjectSimulateBreakdown compares current vs predicted performance for a subject.
type SubjectSimulateBreakdown struct {
	SubjectID           uint    `json:"subject_id"`
	SubjectName         string  `json:"subject_name"`
	SubjectCode         string  `json:"subject_code"`
	CurrentPercentage   float64 `json:"current_percentage"`
	PredictedPercentage float64 `json:"predicted_percentage"`
	CurrentGrade        string  `json:"current_grade"`
	PredictedGrade      string  `json:"predicted_grade"`
	CurrentGradePoint   float64 `json:"current_grade_point"`
	PredictedGradePoint float64 `json:"predicted_grade_point"`
	GradePointChange    float64 `json:"grade_point_change"`
	IsPartial           bool    `json:"is_partial"`
}

// SimulateResult captures current GPA vs predicted GPA with scenarios applied.
type SimulateResult struct {
	StudentID       uint                       `json:"student_id"`
	StudentName     string                     `json:"student_name"`
	RollNumber      string                     `json:"roll_number"`
	ClassName       string                     `json:"class_name"`
	Session         string                     `json:"session"`
	CurrentGPA      float64                    `json:"current_gpa"`
	PredictedGPA    float64                    `json:"predicted_gpa"`
	Difference      float64                    `json:"difference"`
	Subjects        []SubjectSimulateBreakdown `json:"subjects"`
	MissingSubjects []string                   `json:"missing_subjects"`
	FailedSubjects  []string                   `json:"failed_subjects"`
}

// SubjectTargetProgress captures target requirements per subject.
type SubjectTargetProgress struct {
	SubjectID               uint    `json:"subject_id"`
	SubjectName             string  `json:"subject_name"`
	SubjectCode             string  `json:"subject_code"`
	CurrentPercentage       float64 `json:"current_percentage"`
	HasFinalExam            bool    `json:"has_final_exam"`
	RequiredFinalPercentage float64 `json:"required_final_percentage"`
	ProjectedPercentage     float64 `json:"projected_percentage"`
	ProjectedGrade          string  `json:"projected_grade"`
	ProjectedGradePoint     float64 `json:"projected_grade_point"`
}

// TargetResult holds the estimated marks needed to achieve a target GPA.
type TargetResult struct {
	StudentID               uint                    `json:"student_id"`
	StudentName             string                  `json:"student_name"`
	RollNumber              string                  `json:"roll_number"`
	ClassName               string                  `json:"class_name"`
	Session                 string                  `json:"session"`
	TargetGPA               float64                 `json:"target_gpa"`
	CurrentGPA              float64                 `json:"current_gpa"`
	Status                  string                  `json:"status"` // "already_reached", "reachable", "unreachable"
	RequiredFinalPercentage float64                 `json:"required_final_percentage,omitempty"`
	Subjects                []SubjectTargetProgress `json:"subjects"`
	Message                 string                  `json:"message,omitempty"`
}

// ForecastService handles grade forecaster and simulation business logic.
type ForecastService struct {
	repo ForecastRepository
}

// NewForecastService creates a new ForecastService.
func NewForecastService(repo ForecastRepository) *ForecastService {
	return &ForecastService{repo: repo}
}

// CurrentGPA calculates the student's current GPA and subject breakdown for a session without scenarios.
func (s *ForecastService) CurrentGPA(studentID uint, session string) (*ForecastResult, error) {
	return s.Forecast(studentID, session, nil)
}

// Forecast calculates the student's GPA and subject breakdown for a session, incorporating any expected marks.
// expectedMarks format: map[subjectID]map[examType]percentage
func (s *ForecastService) Forecast(studentID uint, session string, expectedMarks map[uint]map[string]float64) (*ForecastResult, error) {
	student, err := s.repo.GetStudent(studentID)
	if err != nil {
		return nil, fmt.Errorf("student not found: %w", err)
	}

	subjects, err := s.getStudentSubjects(student)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch subjects: %w", err)
	}

	results, err := s.repo.GetStudentResults(studentID, session)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch student results: %w", err)
	}

	return s.calculateForecast(student, session, subjects, results, expectedMarks), nil
}

// Simulate evaluates scenarios against existing results, returning current vs predicted GPA and per-subject difference.
func (s *ForecastService) Simulate(studentID uint, session string, scenarios []ExpectedMarkInput) (*SimulateResult, error) {
	// Validate scenarios input
	expectedMap := make(map[uint]map[string]float64)
	for _, sc := range scenarios {
		fullMarks := sc.FullMarks
		if fullMarks <= 0 {
			fullMarks = 100.0
		}
		if sc.Marks < 0 || sc.Marks > fullMarks {
			return nil, fmt.Errorf("invalid marks for subject ID %d (%s): marks (%.2f) must be between 0 and full marks (%.2f)",
				sc.SubjectID, sc.ExamType, sc.Marks, fullMarks)
		}
		if sc.ExamType != models.ExamTypeClassTest && sc.ExamType != models.ExamTypeTerm && sc.ExamType != models.ExamTypeFinal {
			return nil, fmt.Errorf("invalid exam type '%s': must be class_test, term, or final", sc.ExamType)
		}

		pct := (sc.Marks / fullMarks) * 100.0
		if expectedMap[sc.SubjectID] == nil {
			expectedMap[sc.SubjectID] = make(map[string]float64)
		}
		expectedMap[sc.SubjectID][sc.ExamType] = pct
	}

	// Calculate Current Forecast (no scenarios)
	currentRes, err := s.Forecast(studentID, session, nil)
	if err != nil {
		return nil, err
	}

	// Calculate Predicted Forecast (with scenarios)
	predictedRes, err := s.Forecast(studentID, session, expectedMap)
	if err != nil {
		return nil, err
	}

	// Build per-subject comparison
	currentSubjMap := make(map[uint]SubjectForecast, len(currentRes.Subjects))
	for _, sub := range currentRes.Subjects {
		currentSubjMap[sub.SubjectID] = sub
	}

	var subjectBreakdowns []SubjectSimulateBreakdown
	for _, predSub := range predictedRes.Subjects {
		currSub, exists := currentSubjMap[predSub.SubjectID]
		currPct := 0.0
		currGrade := "N/A"
		currGP := 0.0

		if exists && currSub.HasData {
			currPct = currSub.Percentage
			currGrade = currSub.Grade
			currGP = currSub.GradePoint
		}

		gpDiff := math.Round((predSub.GradePoint-currGP)*100) / 100

		subjectBreakdowns = append(subjectBreakdowns, SubjectSimulateBreakdown{
			SubjectID:           predSub.SubjectID,
			SubjectName:         predSub.SubjectName,
			SubjectCode:         predSub.SubjectCode,
			CurrentPercentage:   currPct,
			PredictedPercentage: predSub.Percentage,
			CurrentGrade:        currGrade,
			PredictedGrade:      predSub.Grade,
			CurrentGradePoint:   currGP,
			PredictedGradePoint: predSub.GradePoint,
			GradePointChange:    gpDiff,
			IsPartial:           predSub.IsPartial,
		})
	}

	diff := math.Round((predictedRes.GPA-currentRes.GPA)*100) / 100

	return &SimulateResult{
		StudentID:       studentID,
		StudentName:     currentRes.StudentName,
		RollNumber:      currentRes.RollNumber,
		ClassName:       currentRes.ClassName,
		Session:         session,
		CurrentGPA:      currentRes.GPA,
		PredictedGPA:    predictedRes.GPA,
		Difference:      diff,
		Subjects:        subjectBreakdowns,
		MissingSubjects: predictedRes.MissingSubjects,
		FailedSubjects:  predictedRes.FailedSubjects,
	}, nil
}

// RequiredMarksForTarget estimates the minimum equal final-exam percentage needed across all subjects
// lacking a final exam to reach the specified target GPA.
func (s *ForecastService) RequiredMarksForTarget(studentID uint, session string, targetGPA float64) (*TargetResult, error) {
	if targetGPA < 0.0 || targetGPA > 5.0 {
		return nil, errors.New("invalid target GPA: target must be between 0.0 and 5.0")
	}

	student, err := s.repo.GetStudent(studentID)
	if err != nil {
		return nil, fmt.Errorf("student not found: %w", err)
	}

	subjects, err := s.getStudentSubjects(student)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch subjects: %w", err)
	}

	results, err := s.repo.GetStudentResults(studentID, session)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch student results: %w", err)
	}

	// Initial current forecast
	currentRes := s.calculateForecast(student, session, subjects, results, nil)

	studentName := ""
	if student.User != nil {
		studentName = student.User.Name
	}
	className := ""
	if student.Class != nil {
		className = student.Class.Name
	}

	res := &TargetResult{
		StudentID:   studentID,
		StudentName: studentName,
		RollNumber:  student.RollNumber,
		ClassName:   className,
		Session:     session,
		TargetGPA:   targetGPA,
		CurrentGPA:  currentRes.GPA,
	}

	// If current GPA already achieves target
	if currentRes.GPA >= targetGPA {
		res.Status = "already_reached"
		res.Message = fmt.Sprintf("Target GPA of %.2f is already reached with current GPA %.2f.", targetGPA, currentRes.GPA)
		res.Subjects = s.buildTargetProgress(subjects, results, 0.0, student, session)
		return res, nil
	}

	// Identify which subjects are missing final exams
	subjectsWithFinal := make(map[uint]bool)
	for _, r := range results {
		if r.Exam != nil && r.Exam.Type == models.ExamTypeFinal {
			subjectsWithFinal[r.SubjectID] = true
		}
	}

	var subjectsNeedingFinal []uint
	for _, sub := range subjects {
		if !subjectsWithFinal[sub.ID] {
			subjectsNeedingFinal = append(subjectsNeedingFinal, sub.ID)
		}
	}

	if len(subjectsNeedingFinal) == 0 {
		res.Status = "unreachable"
		res.Message = "All final exams for this session are already completed and target GPA cannot be changed."
		res.Subjects = s.buildTargetProgress(subjects, results, 0.0, student, session)
		return res, nil
	}

	// Test max effort (100% in all remaining final exams)
	maxForecast := s.simulateWithFinalExamPct(student, session, subjects, results, subjectsNeedingFinal, 100.0)
	if maxForecast.GPA < targetGPA {
		res.Status = "unreachable"
		res.Message = fmt.Sprintf("Target GPA of %.2f is unreachable even with 100%% marks in all remaining final exams (max possible GPA: %.2f).", targetGPA, maxForecast.GPA)
		res.Subjects = s.buildTargetProgress(subjects, results, 100.0, student, session)
		return res, nil
	}

	// Binary search for minimum percentage X in [0.0, 100.0]
	low := 0.0
	high := 100.0
	for iter := 0; iter < 30; iter++ {
		mid := (low + high) / 2.0
		sim := s.simulateWithFinalExamPct(student, session, subjects, results, subjectsNeedingFinal, mid)
		if sim.GPA >= targetGPA {
			high = mid
		} else {
			low = mid
		}
	}

	reqPct := math.Ceil(high*100) / 100 // Round up to 2 decimals
	res.Status = "reachable"
	res.RequiredFinalPercentage = reqPct
	res.Message = fmt.Sprintf("A minimum of %.2f%% in remaining final exams is required to achieve a GPA of %.2f.", reqPct, targetGPA)
	res.Subjects = s.buildTargetProgress(subjects, results, reqPct, student, session)

	return res, nil
}

// SearchStudents retrieves students for picker dropdown.
func (s *ForecastService) SearchStudents(search string, limit int) ([]StudentSearchResult, error) {
	return s.repo.SearchStudents(search, limit)
}

// GetStudentByUserID resolves student by logged-in user ID.
func (s *ForecastService) GetStudentByUserID(userID uint) (*models.Student, error) {
	return s.repo.GetStudentByUserID(userID)
}

// Helper: simulateWithFinalExamPct creates expected final marks of pct for missing subjects.
func (s *ForecastService) simulateWithFinalExamPct(
	student *models.Student,
	session string,
	subjects []models.Subject,
	results []models.Result,
	subjectIDs []uint,
	pct float64,
) *ForecastResult {
	expectedMap := make(map[uint]map[string]float64)
	for _, id := range subjectIDs {
		expectedMap[id] = map[string]float64{
			models.ExamTypeFinal: pct,
		}
	}
	return s.calculateForecast(student, session, subjects, results, expectedMap)
}

// Helper: buildTargetProgress creates subject-by-subject target progress list.
func (s *ForecastService) buildTargetProgress(
	subjects []models.Subject,
	results []models.Result,
	requiredFinalPct float64,
	student *models.Student,
	session string,
) []SubjectTargetProgress {
	subjectsWithFinal := make(map[uint]bool)
	for _, r := range results {
		if r.Exam != nil && r.Exam.Type == models.ExamTypeFinal {
			subjectsWithFinal[r.SubjectID] = true
		}
	}

	expectedMap := make(map[uint]map[string]float64)
	for _, sub := range subjects {
		if !subjectsWithFinal[sub.ID] {
			expectedMap[sub.ID] = map[string]float64{
				models.ExamTypeFinal: requiredFinalPct,
			}
		}
	}

	currentForecast := s.calculateForecast(student, session, subjects, results, nil)
	projectedForecast := s.calculateForecast(student, session, subjects, results, expectedMap)

	currMap := make(map[uint]SubjectForecast)
	for _, sub := range currentForecast.Subjects {
		currMap[sub.SubjectID] = sub
	}

	var progress []SubjectTargetProgress
	for _, projSub := range projectedForecast.Subjects {
		hasFinal := subjectsWithFinal[projSub.SubjectID]
		currSub := currMap[projSub.SubjectID]

		reqPct := 0.0
		if !hasFinal {
			reqPct = requiredFinalPct
		}

		progress = append(progress, SubjectTargetProgress{
			SubjectID:               projSub.SubjectID,
			SubjectName:             projSub.SubjectName,
			SubjectCode:             projSub.SubjectCode,
			CurrentPercentage:       currSub.Percentage,
			HasFinalExam:            hasFinal,
			RequiredFinalPercentage: reqPct,
			ProjectedPercentage:     projSub.Percentage,
			ProjectedGrade:          projSub.Grade,
			ProjectedGradePoint:     projSub.GradePoint,
		})
	}

	return progress
}

// Helper: getStudentSubjects returns all registered subjects for the student's class.
func (s *ForecastService) getStudentSubjects(student *models.Student) ([]models.Subject, error) {
	if student.ClassID > 0 {
		return s.repo.GetClassSubjects(student.ClassID)
	}
	return nil, nil
}

// Core calculation logic: combines existing results and expected marks using weights.
func (s *ForecastService) calculateForecast(
	student *models.Student,
	session string,
	classSubjects []models.Subject,
	results []models.Result,
	expectedMarks map[uint]map[string]float64,
) *ForecastResult {
	// Aggregate existing results by SubjectID -> ExamType -> List of percentages
	type examTypeAgg struct {
		sum   float64
		count int
	}
	subjectResults := make(map[uint]map[string]*examTypeAgg)
	subjectMap := make(map[uint]models.Subject)

	for _, sub := range classSubjects {
		subjectMap[sub.ID] = sub
	}

	for _, r := range results {
		if r.Subject != nil {
			subjectMap[r.SubjectID] = *r.Subject
		}
		if r.Exam == nil {
			continue
		}

		fullMarks := r.FullMarks
		if fullMarks <= 0 {
			fullMarks = 100.0
		}
		pct := (r.MarksObtained / fullMarks) * 100.0

		if subjectResults[r.SubjectID] == nil {
			subjectResults[r.SubjectID] = make(map[string]*examTypeAgg)
		}
		agg := subjectResults[r.SubjectID][r.Exam.Type]
		if agg == nil {
			agg = &examTypeAgg{}
			subjectResults[r.SubjectID][r.Exam.Type] = agg
		}
		agg.sum += pct
		agg.count++
	}

	// Also register subjects from expectedMarks if not already in subjectMap
	for subID := range expectedMarks {
		if _, exists := subjectMap[subID]; !exists {
			subjectMap[subID] = models.Subject{ID: subID, Name: fmt.Sprintf("Subject #%d", subID)}
		}
	}

	examTypes := []string{models.ExamTypeClassTest, models.ExamTypeTerm, models.ExamTypeFinal}

	var subjectForecasts []SubjectForecast
	var missingSubjects []string
	var failedSubjects []string
	isAnyPartial := false

	totalGP := 0.0
	includedSubjectCount := 0

	for _, sub := range subjectMap {
		breakdown := make(map[string]ExamTypeDetail)
		availableWeightSum := 0.0
		availableTypesCount := 0

		for _, examType := range examTypes {
			baseWeight := DefaultExamWeights[examType]
			detail := ExamTypeDetail{
				ExamType: examType,
				Weight:   baseWeight,
			}

			// 1. Check existing results
			if aggMap, ok := subjectResults[sub.ID]; ok {
				if agg, ok := aggMap[examType]; ok && agg.count > 0 {
					detail.HasData = true
					detail.Percentage = agg.sum / float64(agg.count)
					detail.IsExpected = false
				}
			}

			// 2. Apply what-if expectedMarks override if provided for this subject & exam type
			if expectedMarks != nil {
				if expSub, ok := expectedMarks[sub.ID]; ok {
					if expPct, ok := expSub[examType]; ok {
						detail.HasData = true
						detail.Percentage = expPct
						detail.IsExpected = true
					}
				}
			}

			if detail.HasData {
				availableWeightSum += baseWeight
				availableTypesCount++
			}

			breakdown[examType] = detail
		}

		// Subject with no data and no expected input: exclude from GPA and list under missing_subjects
		if availableTypesCount == 0 {
			missingSubjects = append(missingSubjects, sub.Name)
			continue
		}

		// Subject has data: combine percentages with normalized weights
		combinedPct := 0.0
		isPartial := (availableTypesCount < len(examTypes))
		if isPartial {
			isAnyPartial = true
		}

		for _, examType := range examTypes {
			detail := breakdown[examType]
			if detail.HasData && availableWeightSum > 0 {
				normalizedWeight := detail.Weight / availableWeightSum
				combinedPct += detail.Percentage * normalizedWeight
			}
		}

		combinedPct = math.Round(combinedPct*100) / 100
		grade, gradePoint := utils.CalculateGrade(combinedPct)

		if grade == "F" || gradePoint == 0.0 {
			failedSubjects = append(failedSubjects, sub.Name)
		}

		subjectForecasts = append(subjectForecasts, SubjectForecast{
			SubjectID:     sub.ID,
			SubjectName:   sub.Name,
			SubjectCode:   sub.Code,
			Percentage:    combinedPct,
			Grade:         grade,
			GradePoint:    gradePoint,
			IsPartial:     isPartial,
			HasData:       true,
			ExamBreakdown: breakdown,
		})

		totalGP += gradePoint
		includedSubjectCount++
	}

	overallGPA := 0.0
	if includedSubjectCount > 0 {
		if FailMakesGPAZero && len(failedSubjects) > 0 {
			overallGPA = 0.0
		} else {
			overallGPA = math.Round((totalGP/float64(includedSubjectCount))*100) / 100
		}
	}

	studentName := ""
	if student.User != nil {
		studentName = student.User.Name
	}
	className := ""
	if student.Class != nil {
		className = student.Class.Name
	}

	return &ForecastResult{
		StudentID:       student.ID,
		StudentName:     studentName,
		RollNumber:      student.RollNumber,
		ClassName:       className,
		Session:         session,
		GPA:             overallGPA,
		Subjects:        subjectForecasts,
		MissingSubjects: missingSubjects,
		FailedSubjects:  failedSubjects,
		IsPartial:       isAnyPartial,
	}
}
