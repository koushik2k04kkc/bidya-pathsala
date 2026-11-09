package services

import "github.com/user/vidya-pathsala/internal/models"

// Exam type weights for subject final percentage calculation
const (
	WeightClassTest = 0.20 // 20%
	WeightTerm      = 0.30 // 30%
	WeightFinal     = 0.50 // 50%

	// FailMakesGPAZero specifies whether any single subject getting F (0.0) forces the overall GPA to 0.0.
	FailMakesGPAZero = true
)

// DefaultExamWeights maps model exam types to their configured weights.
var DefaultExamWeights = map[string]float64{
	models.ExamTypeClassTest: WeightClassTest,
	models.ExamTypeTerm:      WeightTerm,
	models.ExamTypeFinal:     WeightFinal,
}
