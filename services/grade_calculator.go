package services

import "math"

// GradeInfo holds the computed letter grade and GPA.
type GradeInfo struct {
	Grade string
	GPA   float64
}

// ScoreToGrade maps a score and max score to a letter grade and 4.0 scale GPA.
func ScoreToGrade(score, maxScore float64) GradeInfo {
	if maxScore <= 0 {
		return GradeInfo{Grade: "N/A", GPA: 0.0}
	}

	percent := (score / maxScore) * 100.0

	switch {
	case percent >= 80.0:
		return GradeInfo{Grade: "A+", GPA: 4.0}
	case percent >= 70.0:
		return GradeInfo{Grade: "A", GPA: 3.5}
	case percent >= 60.0:
		return GradeInfo{Grade: "B", GPA: 3.0}
	case percent >= 50.0:
		return GradeInfo{Grade: "C", GPA: 2.0}
	case percent >= 40.0:
		return GradeInfo{Grade: "D", GPA: 1.0}
	default:
		return GradeInfo{Grade: "F", GPA: 0.0}
	}
}

// CalculateOverallSummary calculates overall grade and GPA across multiple marks.
func CalculateOverallSummary(totalScore, totalMaxScore float64, recordsCount int, totalGPA float64) (float64, string, float64, string) {
	if totalMaxScore <= 0 || recordsCount == 0 {
		return 0.0, "N/A", 0.0, "N/A"
	}

	overallPercent := (totalScore / totalMaxScore) * 100.0
	overallGPA := math.Round((totalGPA/float64(recordsCount))*100) / 100

	overallGrade := "F"
	status := "Fail"

	if overallPercent >= 40.0 {
		status = "Pass"
	}

	switch {
	case overallPercent >= 80.0:
		overallGrade = "A+"
	case overallPercent >= 70.0:
		overallGrade = "A"
	case overallPercent >= 60.0:
		overallGrade = "B"
	case overallPercent >= 50.0:
		overallGrade = "C"
	case overallPercent >= 40.0:
		overallGrade = "D"
	default:
		overallGrade = "F"
	}

	return math.Round(overallPercent*10) / 10, overallGrade, overallGPA, status
}
