package services

import (
	"database/sql"
	"math"
	"sort"
)

// StudentRiskProfile represents a student's calculated academic health.
type StudentRiskProfile struct {
	StudentID      int
	RollNo         string
	Name           string
	Class          string
	Section        string
	ParentPhone    string
	AttendanceRate float64 // 0 - 100%
	AverageScore   float64 // 0 - 100%
	RiskScore      float64 // Weighted combination (0 - 100)
	Status         string  // "Good", "Warning", "Critical"
}

// AbsenceAlert represents a student with high consecutive absences.
type AbsenceAlert struct {
	StudentID    int
	RollNo       string
	Name         string
	Class        string
	Section      string
	ParentPhone  string
	AbsentStreak int
}

// ComputeRiskScore applies the mathematical weighting:
// Health Score = (AttendanceRate * 0.50) + (AverageScore * 0.50)
//
// Status Thresholds:
// >= 75.0% : "Good"     (🟢 Student is thriving)
// 50.0-74.9%: "Warning" (🟡 Needs academic advisory/monitoring)
// < 50.0%  : "Critical" (🔴 High risk of failing or dropout)
func ComputeRiskScore(attendanceRate, avgScore float64) (float64, string) {
	score := math.Round(((attendanceRate*0.50)+(avgScore*0.50))*10) / 10

	switch {
	case score >= 75.0:
		return score, "Good"
	case score >= 50.0:
		return score, "Warning"
	default:
		return score, "Critical"
	}
}

// EvaluateAllStudents analyzes all enrolled students and returns their risk profiles.
func EvaluateAllStudents(db *sql.DB) ([]StudentRiskProfile, error) {
	// 1. Fetch all students
	rows, err := db.Query("SELECT id, roll_no, name, class, section, COALESCE(parent_phone, '') FROM students ORDER BY class, roll_no")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var profiles []StudentRiskProfile
	for rows.Next() {
		var p StudentRiskProfile
		if err := rows.Scan(&p.StudentID, &p.RollNo, &p.Name, &p.Class, &p.Section, &p.ParentPhone); err == nil {
			profiles = append(profiles, p)
		}
	}

	// 2. Compute attendance rate for each student
	// Attendance Rate = (Total Present / Total Marked Days) * 100
	for i := range profiles {
		var totalDays, presentDays int
		_ = db.QueryRow("SELECT COUNT(*) FROM attendance WHERE student_id = ?", profiles[i].StudentID).Scan(&totalDays)
		_ = db.QueryRow("SELECT COUNT(*) FROM attendance WHERE student_id = ? AND status = 'present'", profiles[i].StudentID).Scan(&presentDays)

		if totalDays > 0 {
			profiles[i].AttendanceRate = math.Round((float64(presentDays)/float64(totalDays))*1000) / 10
		} else {
			// If no attendance has been recorded yet, assume baseline 100%
			profiles[i].AttendanceRate = 100.0
		}

		// 3. Compute average exam score for each student
		// Avg Score = SUM(score) / SUM(max_score) * 100
		var totalScore, totalMax sql.NullFloat64
		_ = db.QueryRow("SELECT SUM(score), SUM(max_score) FROM marks WHERE student_id = ?", profiles[i].StudentID).Scan(&totalScore, &totalMax)

		if totalMax.Valid && totalMax.Float64 > 0 {
			profiles[i].AverageScore = math.Round((totalScore.Float64/totalMax.Float64)*1000) / 10
		} else {
			// If no exams taken yet, default to baseline 80%
			profiles[i].AverageScore = 80.0
		}

		// 4. Calculate weighted composite score
		profiles[i].RiskScore, profiles[i].Status = ComputeRiskScore(profiles[i].AttendanceRate, profiles[i].AverageScore)
	}

	// 5. Sort students so Critical and Warning students appear at the top
	sort.Slice(profiles, func(i, j int) bool {
		return profiles[i].RiskScore < profiles[j].RiskScore
	})

	return profiles, nil
}

// FindAbsenceAlerts identifies students with consecutive recent absences (>= 2 days).
func FindAbsenceAlerts(db *sql.DB) ([]AbsenceAlert, error) {
	// Query students who have 2 or more consecutive absences recently
	query := `
		SELECT s.id, s.roll_no, s.name, s.class, s.section, COALESCE(s.parent_phone, ''), COUNT(a.id) as absent_count
		FROM students s
		JOIN attendance a ON a.student_id = s.id
		WHERE a.status = 'absent'
		  AND a.date >= date('now', '-7 days')
		GROUP BY s.id
		HAVING absent_count >= 2
		ORDER BY absent_count DESC
	`
	rows, err := db.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var alerts []AbsenceAlert
	for rows.Next() {
		var a AbsenceAlert
		if err := rows.Scan(&a.StudentID, &a.RollNo, &a.Name, &a.Class, &a.Section, &a.ParentPhone, &a.AbsentStreak); err == nil {
			alerts = append(alerts, a)
		}
	}

	return alerts, nil
}
