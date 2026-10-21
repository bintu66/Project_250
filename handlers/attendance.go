package handlers

import (
	"fmt"
	"html/template"
	"net/http"
	"school-monitor/db"
	"school-monitor/middleware"
	"strconv"
	"strings"
	"time"
)

type StudentAttendanceItem struct {
	StudentID   int
	RollNo      string
	Name        string
	Class       string
	Section     string
	Status      string // "present", "absent", "late", "excused", or ""
	MarkedAt    string
}

// AttendancePage displays the manual attendance sheet for a selected class & date.
func AttendancePage(w http.ResponseWriter, r *http.Request) {
	user := middleware.GetUser(r)

	selectedDate := r.URL.Query().Get("date")
	if selectedDate == "" {
		selectedDate = time.Now().Format("2006-01-02")
	}

	selectedClass := r.URL.Query().Get("class")

	// 1. Fetch available classes
	classRows, err := db.DB.Query("SELECT DISTINCT class FROM students ORDER BY class")
	var classes []string
	if err == nil {
		defer classRows.Close()
		for classRows.Next() {
			var c string
			if classRows.Scan(&c) == nil {
				classes = append(classes, c)
			}
		}
	}
	if selectedClass == "" && len(classes) > 0 {
		selectedClass = classes[0]
	}

	// 2. Fetch students in the selected class along with their attendance for this date
	var items []StudentAttendanceItem
	var presentCount, absentCount, lateCount int

	if selectedClass != "" {
		query := `
			SELECT s.id, s.roll_no, s.name, s.class, s.section,
			       COALESCE(a.status, 'unmarked')
			FROM students s
			LEFT JOIN attendance a ON a.student_id = s.id AND a.date = ?
			WHERE s.class = ?
			ORDER BY s.roll_no
		`
		rows, err := db.DB.Query(query, selectedDate, selectedClass)
		if err == nil {
			defer rows.Close()
			for rows.Next() {
				var item StudentAttendanceItem
				if err := rows.Scan(&item.StudentID, &item.RollNo, &item.Name, &item.Class, &item.Section, &item.Status); err == nil {
					items = append(items, item)
					switch item.Status {
					case "present":
						presentCount++
					case "absent":
						absentCount++
					case "late":
						lateCount++
					}
				}
			}
		}
	}

	attendanceRate := 0.0
	if len(items) > 0 {
		attendanceRate = float64(presentCount) / float64(len(items)) * 100.0
	}

	data := map[string]interface{}{
		"User":           user,
		"PageTitle":      "Attendance Tracker",
		"Classes":        classes,
		"SelectedClass":  selectedClass,
		"SelectedDate":   selectedDate,
		"Items":          items,
		"TotalStudents":  len(items),
		"PresentCount":   presentCount,
		"AbsentCount":    absentCount,
		"LateCount":      lateCount,
		"AttendanceRate": fmt.Sprintf("%.1f", attendanceRate),
	}

	tmpl := template.Must(template.ParseFiles("templates/layout.html", "templates/attendance_manual.html"))
	tmpl.ExecuteTemplate(w, "layout", data)
}

// AttendanceSave handles the bulk attendance save from the manual attendance form.
func AttendanceSave(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Redirect(w, r, "/attendance", http.StatusSeeOther)
		return
	}

	if err := r.ParseForm(); err != nil {
		http.Error(w, "Invalid form data", http.StatusBadRequest)
		return
	}

	date := r.FormValue("date")
	class := r.FormValue("class")

	if date == "" {
		date = time.Now().Format("2006-01-02")
	}

	// Begin a transaction for atomic bulk insert/update
	tx, err := db.DB.Begin()
	if err != nil {
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()

	stmt, err := tx.Prepare(`
		INSERT INTO attendance (student_id, date, status, method, marked_at)
		VALUES (?, ?, ?, 'manual', CURRENT_TIMESTAMP)
		ON CONFLICT(student_id, date) DO UPDATE SET
			status = excluded.status,
			method = 'manual',
			marked_at = CURRENT_TIMESTAMP
	`)
	if err != nil {
		http.Error(w, "Database prepare error", http.StatusInternalServerError)
		return
	}
	defer stmt.Close()

	for key, values := range r.Form {
		if strings.HasPrefix(key, "status_") && len(values) > 0 {
			studentIDStr := strings.TrimPrefix(key, "status_")
			studentID, err := strconv.Atoi(studentIDStr)
			if err == nil && values[0] != "" {
				_, _ = stmt.Exec(studentID, date, values[0])
			}
		}
	}

	if err := tx.Commit(); err != nil {
		http.Error(w, "Failed to commit attendance", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, fmt.Sprintf("/attendance?class=%s&date=%s", class, date), http.StatusSeeOther)
}
