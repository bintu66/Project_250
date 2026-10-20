package handlers

import (
	"html/template"
	"net/http"
	"school-monitor/db"
	"school-monitor/middleware"
	"school-monitor/models"
)

// StudentsPage lists all students and allows adding a new student.
func StudentsPage(w http.ResponseWriter, r *http.Request) {
	user := middleware.GetUser(r)

	rows, err := db.DB.Query("SELECT id, roll_no, name, class, section, COALESCE(parent_phone, '') FROM students ORDER BY class, roll_no")
	if err != nil {
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	var students []models.Student
	for rows.Next() {
		var s models.Student
		if err := rows.Scan(&s.ID, &s.RollNo, &s.Name, &s.Class, &s.Section, &s.ParentPhone); err == nil {
			students = append(students, s)
		}
	}

	data := map[string]interface{}{
		"User":      user,
		"PageTitle": "Student Directory",
		"Students":  students,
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
