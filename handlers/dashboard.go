package handlers

import (
	"html/template"
	"net/http"
	"school-monitor/db"
	"school-monitor/middleware"
)

// Dashboard shows the main landing page after login.
// For now it shows basic counts. We'll add risk scores and charts in Stage 3.
func Dashboard(w http.ResponseWriter, r *http.Request) {
	user := middleware.GetUser(r)

	// Get basic counts for the KPI cards
	var studentCount, teacherCount, noticeCount int
	db.DB.QueryRow("SELECT COUNT(*) FROM students").Scan(&studentCount)
	db.DB.QueryRow("SELECT COUNT(*) FROM teachers").Scan(&teacherCount)
	db.DB.QueryRow("SELECT COUNT(*) FROM notices").Scan(&noticeCount)

	data := map[string]interface{}{
		"User":         user,
		"PageTitle":    "Dashboard",
		"StudentCount": studentCount,
		"TeacherCount": teacherCount,
		"NoticeCount":  noticeCount,
	}

	tmpl := template.Must(template.ParseFiles("templates/layout.html", "templates/dashboard.html"))
	tmpl.ExecuteTemplate(w, "layout", data)
}
