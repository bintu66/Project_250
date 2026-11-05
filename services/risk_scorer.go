package services

import (
	"database/sql"
	"math"
	"sort"
)

// StudentRiskProfile contains the calculated indicators for one student.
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

// ComputeRiskScore combines attendance and exam results.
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

// EvaluateAllStudents calculates indicators for all enrolled students.
func EvaluateAllStudents(db *sql.DB) ([]StudentRiskProfile, error) {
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

	for i := range profiles {
		var totalDays, presentDays int
		_ = db.QueryRow("SELECT COUNT(*) FROM attendance WHERE student_id = ?", profiles[i].StudentID).Scan(&totalDays)
		_ = db.QueryRow("SELECT COUNT(*) FROM attendance WHERE student_id = ? AND status = 'present'", profiles[i].StudentID).Scan(&presentDays)

		if totalDays > 0 {
			profiles[i].AttendanceRate = math.Round((float64(presentDays)/float64(totalDays))*1000) / 10
		} else {
			profiles[i].AttendanceRate = 100.0
		}

		var totalScore, totalMax sql.NullFloat64
		_ = db.QueryRow("SELECT SUM(score), SUM(max_score) FROM marks WHERE student_id = ?", profiles[i].StudentID).Scan(&totalScore, &totalMax)

		if totalMax.Valid && totalMax.Float64 > 0 {
			profiles[i].AverageScore = math.Round((totalScore.Float64/totalMax.Float64)*1000) / 10
		} else {
			profiles[i].AverageScore = 80.0
		}

		profiles[i].RiskScore, profiles[i].Status = ComputeRiskScore(profiles[i].AttendanceRate, profiles[i].AverageScore)
	}

	sort.Slice(profiles, func(i, j int) bool {
		return profiles[i].RiskScore < profiles[j].RiskScore
	})

	return profiles, nil
}

// FindAbsenceAlerts returns students with at least two recent absences.
func FindAbsenceAlerts(db *sql.DB) ([]AbsenceAlert, error) {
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
