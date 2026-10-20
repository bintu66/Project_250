package handlers

import (
	"html/template"
	"net/http"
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
	}

	tmpl := template.Must(template.ParseFiles("templates/layout.html", "templates/teachers.html"))
	tmpl.ExecuteTemplate(w, "layout", data)
}

// TeacherCreate handles adding a new teacher.
func TeacherCreate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Redirect(w, r, "/teachers", http.StatusSeeOther)
		return
	}

	name := r.FormValue("name")
	email := r.FormValue("email")
	phone := r.FormValue("phone")
	subject := r.FormValue("subject")

	if name != "" && email != "" && subject != "" {
		db.DB.Exec("INSERT INTO teachers (name, email, phone, subject) VALUES (?, ?, ?, ?)", name, email, phone, subject)
	}

	http.Redirect(w, r, "/teachers", http.StatusSeeOther)
}
