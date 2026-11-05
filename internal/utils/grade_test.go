package utils

import "testing"

func TestCalculateGrade(t *testing.T) {
	tests := []struct {
		name          string
		marks         float64
		wantGrade     string
		wantGradePoint float64
	}{
		{"Top Marks", 100.0, "A+", 5.0},
		{"A+ Minimum", 80.0, "A+", 5.0},
		{"A Maximum", 79.9, "A", 4.0},
		{"A Minimum", 70.0, "A", 4.0},
		{"A- Maximum", 69.9, "A-", 3.5},
		{"A- Minimum", 60.0, "A-", 3.5},
		{"B Maximum", 59.9, "B", 3.0},
		{"B Minimum", 50.0, "B", 3.0},
		{"C Maximum", 49.9, "C", 2.0},
		{"C Minimum", 40.0, "C", 2.0},
		{"D Maximum", 39.9, "D", 1.0},
		{"D Minimum", 33.0, "D", 1.0},
		{"F Boundary", 32.9, "F", 0.0},
		{"Zero Marks", 0.0, "F", 0.0},
		{"Negative Marks", -5.0, "F", 0.0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotGrade, gotGP := CalculateGrade(tt.marks)
			if gotGrade != tt.wantGrade {
				t.Errorf("CalculateGrade(%v) gotGrade = %v, want %v", tt.marks, gotGrade, tt.wantGrade)
			}
			if gotGP != tt.wantGradePoint {
				t.Errorf("CalculateGrade(%v) gotGP = %v, want %v", tt.marks, gotGP, tt.wantGradePoint)
			}
		})
	}
}

func TestCalculateGradeFromScore(t *testing.T) {
	// 40 out of 50 is 80% -> A+ 5.0
	grade, gp := CalculateGradeFromScore(40, 50)
	if grade != "A+" || gp != 5.0 {
		t.Errorf("expected A+ (5.0), got %s (%v)", grade, gp)
	}

	// 0 full marks should return F 0.0 safely
	gradeZero, gpZero := CalculateGradeFromScore(50, 0)
	if gradeZero != "F" || gpZero != 0.0 {
		t.Errorf("expected F (0.0), got %s (%v)", gradeZero, gpZero)
	}
}
