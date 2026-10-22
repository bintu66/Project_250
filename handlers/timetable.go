package handlers

import (
	"html/template"
	"net/http"
	"school-monitor/db"
	"school-monitor/middleware"
	"school-monitor/services"
)

// TimetablePage renders the weekly routine schedule grid.
func TimetablePage(w http.ResponseWriter, r *http.Request) {
	user := middleware.GetUser(r)

	selectedClass := r.URL.Query().Get("class")

	// 1. Fetch available classes
	rows, err := db.DB.Query("SELECT DISTINCT class FROM students ORDER BY class")
	var classes []string
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var c string
			if rows.Scan(&c) == nil {
				classes = append(classes, c)
			}
		}
	}
	if len(classes) == 0 {
		classes = []string{"10", "9", "8"}
	}
	if selectedClass == "" && len(classes) > 0 {
		selectedClass = classes[0]
	}

	// 2. Fetch the timetable grid
	grid, _ := services.GetClassScheduleGrid(db.DB, selectedClass)

	// Check if this class has any scheduled periods
	hasSchedule := false
	for _, daySlots := range grid {
		if len(daySlots) > 0 {
			hasSchedule = true
			break
		}
	}

	data := map[string]interface{}{
		"User":            user,
		"PageTitle":       "Academic Timetable Routine",
		"Classes":         classes,
		"SelectedClass":   selectedClass,
		"StandardPeriods": services.StandardPeriods,
		"WeekDays":        services.WeekDays,
		"Grid":            grid,
		"HasSchedule":     hasSchedule,
		"Error":           r.URL.Query().Get("error"),
		"Success":         r.URL.Query().Get("success"),
	}

	tmpl := template.Must(template.ParseFiles("templates/layout.html", "templates/timetable.html"))
	tmpl.ExecuteTemplate(w, "layout", data)
}

// TimetableGenerate triggers the automated conflict-free schedule algorithm.
func TimetableGenerate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Redirect(w, r, "/timetable", http.StatusSeeOther)
		return
	}

	targetClass := r.FormValue("class")
	if targetClass == "" {
		http.Redirect(w, r, "/timetable?error=Please+select+a+class", http.StatusSeeOther)
		return
	}

	err := services.GenerateClassTimetable(db.DB, targetClass)
	if err != nil {
		http.Redirect(w, r, "/timetable?class="+targetClass+"&error="+err.Error(), http.StatusSeeOther)
		return
	}

	http.Redirect(w, r, "/timetable?class="+targetClass+"&success=Timetable+generated+successfully!", http.StatusSeeOther)
}

// TimetableClear removes all scheduled periods for a class.
func TimetableClear(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Redirect(w, r, "/timetable", http.StatusSeeOther)
		return
	}

	targetClass := r.FormValue("class")
	if targetClass != "" {
		_, _ = db.DB.Exec("DELETE FROM timetable WHERE class = ?", targetClass)
	}

	http.Redirect(w, r, "/timetable?class="+targetClass, http.StatusSeeOther)
}
