package handlers

import (
	"fmt"
	"html/template"
	"net/http"
	"strconv"
	"strings"
	"time"

	"school-monitor/db"
	"school-monitor/middleware"
	"school-monitor/models"
)

// LeavesPage lists all leave requests and renders the application form.
func LeavesPage(w http.ResponseWriter, r *http.Request) {
	user := middleware.GetUser(r)

	rows, err := db.DB.Query(`
		SELECT l.id, l.applicant_type, l.applicant_id, l.start_date, l.end_date, l.reason, l.status,
		       COALESCE(l.reviewed_by, ''), l.created_at,
		       CASE
		         WHEN l.applicant_type = 'student' THEN COALESCE((SELECT s.name FROM students s WHERE s.id = l.applicant_id), 'Unknown Student')
		         ELSE COALESCE((SELECT t.name FROM teachers t WHERE t.id = l.applicant_id), 'Unknown Teacher')
		       END AS applicant_name,
		       CASE
		         WHEN l.applicant_type = 'student' THEN COALESCE((SELECT 'Grade ' || s.class || '-' || s.section FROM students s WHERE s.id = l.applicant_id), '')
		         ELSE COALESCE((SELECT t.subject FROM teachers t WHERE t.id = l.applicant_id), '')
		       END AS applicant_meta
		FROM leaves l
		ORDER BY CASE WHEN l.status = 'pending' THEN 0 ELSE 1 END, l.id DESC
	`)
	if err != nil {
		http.Error(w, "Database error: "+err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	var leaves []models.LeaveRequest
	pendingCount, approvedCount, rejectedCount := 0, 0, 0
	for rows.Next() {
		var l models.LeaveRequest
		if rows.Scan(
			&l.ID, &l.ApplicantType, &l.ApplicantID, &l.StartDate, &l.EndDate,
			&l.Reason, &l.Status, &l.ReviewedBy, &l.CreatedAt,
			&l.ApplicantName, &l.ApplicantMeta,
		) == nil {
			if len(l.StartDate) > 10 {
				l.StartDate = l.StartDate[:10]
			}
			if len(l.EndDate) > 10 {
				l.EndDate = l.EndDate[:10]
			}
			switch l.Status {
			case "pending":
				pendingCount++
			case "approved":
				approvedCount++
			case "rejected":
				rejectedCount++
			}
			leaves = append(leaves, l)
		}
	}

	// Load students and teachers for the applicant selector
	var students []models.Student
	sRows, _ := db.DB.Query("SELECT id, roll_no, name, class, section FROM students ORDER BY class, roll_no")
	if sRows != nil {
		defer sRows.Close()
		for sRows.Next() {
			var s models.Student
			if sRows.Scan(&s.ID, &s.RollNo, &s.Name, &s.Class, &s.Section) == nil {
				students = append(students, s)
			}
		}
	}

	var teachers []models.Teacher
	tRows, _ := db.DB.Query("SELECT id, name, subject FROM teachers ORDER BY name")
	if tRows != nil {
		defer tRows.Close()
		for tRows.Next() {
			var t models.Teacher
			if tRows.Scan(&t.ID, &t.Name, &t.Subject) == nil {
				teachers = append(teachers, t)
			}
		}
	}

	data := map[string]interface{}{
		"User":          user,
		"PageTitle":     "Leave Management",
		"Leaves":        leaves,
		"Students":      students,
		"Teachers":      teachers,
		"PendingCount":  pendingCount,
		"ApprovedCount": approvedCount,
		"RejectedCount": rejectedCount,
		"Today":         time.Now().Format("2006-01-02"),
	}

	tmpl := template.Must(template.ParseFiles("templates/layout.html", "templates/leaves.html"))
	tmpl.ExecuteTemplate(w, "layout", data)
}

// LeaveApply records a new student or teacher leave request.
func LeaveApply(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Redirect(w, r, "/leaves", http.StatusSeeOther)
		return
	}

	applicant := r.FormValue("applicant") // format: "student:1" or "teacher:2"
	parts := strings.SplitN(applicant, ":", 2)
	if len(parts) != 2 {
		http.Redirect(w, r, "/leaves", http.StatusSeeOther)
		return
	}

	appType := parts[0]
	appID, err := strconv.Atoi(parts[1])
	startDate := r.FormValue("start_date")
	endDate := r.FormValue("end_date")
	reason := strings.TrimSpace(r.FormValue("reason"))

	if (appType == "student" || appType == "teacher") && err == nil && appID > 0 && startDate != "" && endDate != "" && reason != "" {
		if endDate < startDate {
			endDate = startDate
		}
		_, _ = db.DB.Exec(
			"INSERT INTO leaves (applicant_type, applicant_id, start_date, end_date, reason, status) VALUES (?, ?, ?, ?, ?, 'pending')",
			appType, appID, startDate, endDate, reason,
		)
	}

	http.Redirect(w, r, "/leaves", http.StatusSeeOther)
}

// LeaveReview approves or rejects a leave request.
// Approving a student leave automatically marks attendance as 'excused' for those dates.
func LeaveReview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Redirect(w, r, "/leaves", http.StatusSeeOther)
		return
	}

	user := middleware.GetUser(r)
	leaveID, err := strconv.Atoi(r.FormValue("id"))
	decision := r.FormValue("decision")
	if err != nil || leaveID <= 0 || (decision != "approved" && decision != "rejected") {
		http.Redirect(w, r, "/leaves", http.StatusSeeOther)
		return
	}

	var appType, startDate, endDate string
	var appID int
	err = db.DB.QueryRow(
		"SELECT applicant_type, applicant_id, start_date, end_date FROM leaves WHERE id = ?",
		leaveID,
	).Scan(&appType, &appID, &startDate, &endDate)
	if err != nil {
		http.Redirect(w, r, "/leaves", http.StatusSeeOther)
		return
	}

	reviewer := user.Username
	if reviewer == "" {
		reviewer = "admin"
	}

	_, _ = db.DB.Exec(
		"UPDATE leaves SET status = ?, reviewed_by = ? WHERE id = ?",
		decision, reviewer, leaveID,
	)

	if decision == "approved" && appType == "student" {
		syncExcusedAttendance(appID, startDate, endDate)
	}

	http.Redirect(w, r, "/leaves", http.StatusSeeOther)
}

// syncExcusedAttendance marks a student's attendance as 'excused' for every day in [start, end].
func syncExcusedAttendance(studentID int, startStr, endStr string) {
	if len(startStr) > 10 {
		startStr = startStr[:10]
	}
	if len(endStr) > 10 {
		endStr = endStr[:10]
	}
	start, err1 := time.Parse("2006-01-02", startStr)
	end, err2 := time.Parse("2006-01-02", endStr)
	if err1 != nil || err2 != nil || end.Before(start) {
		return
	}

	// Cap at 30 days to guard against accidental huge ranges
	for day, count := start, 0; !day.After(end) && count < 30; day, count = day.AddDate(0, 0, 1), count+1 {
		dateVal := fmt.Sprintf("%s", day.Format("2006-01-02"))
		_, _ = db.DB.Exec(`
			INSERT INTO attendance (student_id, date, status, method)
			VALUES (?, ?, 'excused', 'manual')
			ON CONFLICT(student_id, date) DO UPDATE SET status = 'excused'
		`, studentID, dateVal)
	}
}
