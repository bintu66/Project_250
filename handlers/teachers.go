package handlers

import (
	"net/http"
	"net/url"
	"school-monitor/db"
	"school-monitor/middleware"
	"school-monitor/models"
)

// TeachersPage lists all registered teachers.
func TeachersPage(w http.ResponseWriter, r *http.Request) {
	user := middleware.GetUser(r)

	rows, err := db.DB.Query("SELECT id, name, email, COALESCE(phone, ''), subject FROM teachers ORDER BY name")
	if err != nil {
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	var teachers []models.Teacher
	for rows.Next() {
		var t models.Teacher
		if err := rows.Scan(&t.ID, &t.Name, &t.Email, &t.Phone, &t.Subject); err == nil {
			teachers = append(teachers, t)
		}
	}

	data := map[string]interface{}{
		"User":      user,
		"PageTitle": "Faculty & Staff",
		"Teachers":  teachers,
		"Error":     r.URL.Query().Get("err"),
		"Success":   r.URL.Query().Get("msg"),
	}

	renderPage(w, "templates/teachers.html", data)
}

// TeacherCreate handles adding a new teacher and surfaces duplicate email errors.
func TeacherCreate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Redirect(w, r, "/teachers", http.StatusSeeOther)
		return
	}

	name := r.FormValue("name")
	email := r.FormValue("email")
	phone := r.FormValue("phone")
	subject := r.FormValue("subject")

	if name == "" || email == "" || subject == "" {
		http.Redirect(w, r, "/teachers?err="+url.QueryEscape("Name, email, and subject are required."), http.StatusSeeOther)
		return
	}

	if _, err := db.DB.Exec(
		"INSERT INTO teachers (name, email, phone, subject) VALUES (?, ?, ?, ?)",
		name, email, phone, subject,
	); err != nil {
		http.Redirect(w, r, "/teachers?err="+url.QueryEscape("Could not add teacher (email may already exist)."), http.StatusSeeOther)
		return
	}

	http.Redirect(w, r, "/teachers?msg="+url.QueryEscape("Teacher added."), http.StatusSeeOther)
}

// TeacherDelete removes a teacher by ID (clearing any timetable references first).
func TeacherDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Redirect(w, r, "/teachers", http.StatusSeeOther)
		return
	}

	id := r.FormValue("id")
	if id != "" {
		_, _ = db.DB.Exec("UPDATE timetable SET teacher_id = NULL WHERE teacher_id = ?", id)
		_, _ = db.DB.Exec("DELETE FROM teachers WHERE id = ?", id)
	}

	http.Redirect(w, r, "/teachers?msg="+url.QueryEscape("Teacher removed."), http.StatusSeeOther)
}
