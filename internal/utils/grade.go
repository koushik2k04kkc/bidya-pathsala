package utils

// GradeScale maps marks to a letter grade and grade point on a 5.0 scale:
// 80 - 100: A+ (5.0)
// 70 - 79:  A  (4.0)
// 60 - 69:  A- (3.5)
// 50 - 59:  B  (3.0)
// 40 - 49:  C  (2.0)
// 33 - 39:  D  (1.0)
// Below 33: F  (0.0)
func CalculateGrade(marks float64) (grade string, gradePoint float64) {
	switch {
	case marks >= 80.0:
		return "A+", 5.0
	case marks >= 70.0:
		return "A", 4.0
	case marks >= 60.0:
		return "A-", 3.5
	case marks >= 50.0:
		return "B", 3.0
	case marks >= 40.0:
		return "C", 2.0
	case marks >= 33.0:
		return "D", 1.0
	default:
		return "F", 0.0
	}
}

// CalculateGradeFromScore scales obtained marks against full marks to 100 and computes the grade.
func CalculateGradeFromScore(marksObtained, fullMarks float64) (grade string, gradePoint float64) {
	if fullMarks <= 0 {
		return "F", 0.0
	}
	scaledMarks := (marksObtained / fullMarks) * 100.0
	return CalculateGrade(scaledMarks)
}
