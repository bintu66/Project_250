package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"school-monitor/db"
	"school-monitor/middleware"
	"school-monitor/services"
)

// Dashboard renders the main overview page.
func Dashboard(w http.ResponseWriter, r *http.Request) {
	user := middleware.GetUser(r)

	var studentCount, teacherCount, noticeCount int
	db.DB.QueryRow("SELECT COUNT(*) FROM students").Scan(&studentCount)
	db.DB.QueryRow("SELECT COUNT(*) FROM teachers").Scan(&teacherCount)
	db.DB.QueryRow("SELECT COUNT(*) FROM notices").Scan(&noticeCount)

	var todayTotal, todayPresent int
	_ = db.DB.QueryRow("SELECT COUNT(*), COALESCE(SUM(CASE WHEN status IN ('present','late','excused') THEN 1 ELSE 0 END), 0) FROM attendance WHERE date = date('now')").
		Scan(&todayTotal, &todayPresent)

	todayAttendancePct := "—"
	if todayTotal > 0 {
		todayAttendancePct = fmt.Sprintf("%.1f%%", (float64(todayPresent)/float64(todayTotal))*100.0)
	}

	// Build 7-day attendance trend for dashboard chart
	var trendLabels []string
	var trendRates []float64
	trendRows, err := db.DB.Query(`
		SELECT substr(date, 1, 10) AS d,
		       COUNT(*) AS total,
		       COALESCE(SUM(CASE WHEN status IN ('present','late','excused') THEN 1 ELSE 0 END), 0) AS present
		FROM attendance
		WHERE date >= date('now', '-6 days')
		GROUP BY d
		ORDER BY d ASC
	`)
	if err == nil {
		defer trendRows.Close()
		for trendRows.Next() {
			var d string
			var total, present int
			if trendRows.Scan(&d, &total, &present) == nil && total > 0 {
				label := d
				if len(d) >= 10 {
					label = d[5:10] // MM-DD
				}
				trendLabels = append(trendLabels, label)
				rate := float64(present) / float64(total) * 100.0
				trendRates = append(trendRates, float64(int(rate*10))/10.0)
			}
		}
	}
	labelsJSON, _ := json.Marshal(trendLabels)
	ratesJSON, _ := json.Marshal(trendRates)

	profiles, _ := services.EvaluateAllStudents(db.DB)

	// If a student is logged in with a linked student ID, only show their own academic record
	if user.Role == "student" && user.RefID > 0 {
		var own []services.StudentRiskProfile
		for _, p := range profiles {
			if p.StudentID == user.RefID {
				own = append(own, p)
				break
			}
		}
		profiles = own
	}

	var criticalCount, warningCount int
	for _, p := range profiles {
		if p.Status == "Critical" {
			criticalCount++
		} else if p.Status == "Warning" {
			warningCount++
		}
	}

	var absenceAlerts []services.AbsenceAlert
	if user.Role == "admin" || user.Role == "teacher" {
		absenceAlerts, _ = services.FindAbsenceAlerts(db.DB)
	}

	data := map[string]interface{}{
		"User":               user,
		"PageTitle":          "Dashboard",
		"StudentCount":       studentCount,
		"TeacherCount":       teacherCount,
		"NoticeCount":        noticeCount,
		"TodayAttendancePct": todayAttendancePct,
		"TodayTotalMarked":   todayTotal,
		"CriticalCount":      criticalCount,
		"WarningCount":       warningCount,
		"Profiles":           profiles,
		"AbsenceAlerts":      absenceAlerts,
		"TrendLabels":        string(labelsJSON),
		"TrendRates":         string(ratesJSON),
		"HasTrend":           len(trendLabels) > 0,
	}

	renderPage(w, "templates/dashboard.html", data)
}
