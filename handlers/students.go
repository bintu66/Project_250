package handlers

import (
	"database/sql"
	"html/template"
	"net/http"
	"school-monitor/db"
	"school-monitor/middleware"
	"school-monitor/models"
	"strings"
)

// StudentsPage lists all students and allows adding a new student.
func StudentsPage(w http.ResponseWriter, r *http.Request) {
	user := middleware.GetUser(r)
	search := strings.TrimSpace(r.URL.Query().Get("q"))

	query := "SELECT id, roll_no, name, class, section, COALESCE(parent_phone, '') FROM students"
	var rows *sql.Rows
	var err error
	if search == "" {
		rows, err = db.DB.Query(query + " ORDER BY class, roll_no")
	} else {
		pattern := "%" + strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(search) + "%"
		rows, err = db.DB.Query(
			query+" WHERE roll_no LIKE ? ESCAPE '!' OR name LIKE ? ESCAPE '!' OR class LIKE ? ESCAPE '!' OR section LIKE ? ESCAPE '!' OR parent_phone LIKE ? ESCAPE '!' ORDER BY class, roll_no",
			pattern, pattern, pattern, pattern, pattern,
		)
	}
	if err != nil {
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	var students []models.Student
	for rows.Next() {
		var s models.Student
		if err := rows.Scan(&s.ID, &s.RollNo, &s.Name, &s.Class, &s.Section, &s.ParentPhone); err != nil {
			http.Error(w, "Database error", http.StatusInternalServerError)
			return
		}
		students = append(students, s)
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}

	data := map[string]interface{}{
		"User":      user,
		"PageTitle": "Student Directory",
		"Students":  students,
		"Search":    search,
	}

	tmpl := template.Must(template.ParseFiles("templates/layout.html", "templates/students.html"))
	tmpl.ExecuteTemplate(w, "layout", data)
}

// StudentCreate handles the form POST to insert a new student.
func StudentCreate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Redirect(w, r, "/students", http.StatusSeeOther)
		return
	}

	rollNo := r.FormValue("roll_no")
	name := r.FormValue("name")
	class := r.FormValue("class")
	section := r.FormValue("section")
	parentPhone := r.FormValue("parent_phone")

	if rollNo != "" && name != "" && class != "" {
		_, err := db.DB.Exec(
			"INSERT INTO students (roll_no, name, class, section, parent_phone) VALUES (?, ?, ?, ?, ?)",
			rollNo, name, class, section, parentPhone,
		)
		if err != nil {
			http.Error(w, "Failed to create student: "+err.Error(), http.StatusBadRequest)
			return
		}
	}

	http.Redirect(w, r, "/students", http.StatusSeeOther)
}

// StudentDelete removes a student by ID.
func StudentDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Redirect(w, r, "/students", http.StatusSeeOther)
		return
	}

	id := r.FormValue("id")
	if id != "" {
		db.DB.Exec("DELETE FROM students WHERE id = ?", id)
	}

	http.Redirect(w, r, "/students", http.StatusSeeOther)
}
