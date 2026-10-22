package handlers

import (
	"fmt"
	"html/template"
	"net/http"
	"school-monitor/db"
	"school-monitor/middleware"
	"school-monitor/services"
)

// Dashboard renders the primary analytics overview, including the Academic Risk Scorer & Absence Alerts.
func Dashboard(w http.ResponseWriter, r *http.Request) {
	user := middleware.GetUser(r)

	// 1. Basic Counts
	var studentCount, teacherCount, noticeCount int
	db.DB.QueryRow("SELECT COUNT(*) FROM students").Scan(&studentCount)
	db.DB.QueryRow("SELECT COUNT(*) FROM teachers").Scan(&teacherCount)
	db.DB.QueryRow("SELECT COUNT(*) FROM notices").Scan(&noticeCount)

	// 2. Today's Campus-Wide Attendance Rate
	var todayTotal, todayPresent int
	_ = db.DB.QueryRow("SELECT COUNT(*), COALESCE(SUM(CASE WHEN status = 'present' THEN 1 ELSE 0 END), 0) FROM attendance WHERE date = date('now')").
		Scan(&todayTotal, &todayPresent)

	todayAttendancePct := "—"
	if todayTotal > 0 {
		todayAttendancePct = fmt.Sprintf("%.1f%%", (float64(todayPresent)/float64(todayTotal))*100.0)
	}

	// 3. Academic Risk Scorer Engine
	profiles, _ := services.EvaluateAllStudents(db.DB)

	var criticalCount, warningCount int
	for _, p := range profiles {
		if p.Status == "Critical" {
			criticalCount++
		} else if p.Status == "Warning" {
			warningCount++
		}
	}

	// 4. Consecutive Absence Early Warnings
	absenceAlerts, _ := services.FindAbsenceAlerts(db.DB)

	data := map[string]interface{}{
		"User":               user,
		"PageTitle":          "Campus Overview & Intelligence",
		"StudentCount":       studentCount,
		"TeacherCount":       teacherCount,
		"NoticeCount":        noticeCount,
		"TodayAttendancePct": todayAttendancePct,
		"TodayTotalMarked":   todayTotal,
		"CriticalCount":      criticalCount,
		"WarningCount":       warningCount,
		"Profiles":           profiles,
		"AbsenceAlerts":      absenceAlerts,
	}

	tmpl := template.Must(template.ParseFiles("templates/layout.html", "templates/dashboard.html"))
	tmpl.ExecuteTemplate(w, "layout", data)
}
