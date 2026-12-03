package handlers

import (
	"bytes"
	"database/sql"
	"encoding/csv"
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

	students, err := findStudents(search)
	if err != nil {
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}

	data := map[string]interface{}{
		"User":      user,
		"PageTitle": "Student Directory",
		"Students":  students,
		"Search":    search,
	}

	renderPage(w, "templates/students.html", data)
}

// StudentsExport downloads the current directory view as a CSV file.
func StudentsExport(w http.ResponseWriter, r *http.Request) {
	students, err := findStudents(strings.TrimSpace(r.URL.Query().Get("q")))
	if err != nil {
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}

	var data bytes.Buffer
	writer := csv.NewWriter(&data)
	if err := writer.Write([]string{"Roll Number", "Name", "Class", "Section", "Parent Phone"}); err != nil {
		http.Error(w, "Failed to create CSV", http.StatusInternalServerError)
		return
	}
	for _, student := range students {
		if err := writer.Write([]string{
			csvSafeValue(student.RollNo),
			csvSafeValue(student.Name),
			csvSafeValue(student.Class),
			csvSafeValue(student.Section),
			csvSafeValue(student.ParentPhone),
		}); err != nil {
			http.Error(w, "Failed to create CSV", http.StatusInternalServerError)
			return
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		http.Error(w, "Failed to create CSV", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="students.csv"`)
	w.Write(data.Bytes())
}

func findStudents(search string) ([]models.Student, error) {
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
		return nil, err
	}
	defer rows.Close()

	var students []models.Student
	for rows.Next() {
		var s models.Student
		if err := rows.Scan(&s.ID, &s.RollNo, &s.Name, &s.Class, &s.Section, &s.ParentPhone); err != nil {
			return nil, err
		}
		students = append(students, s)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return students, nil
}

func csvSafeValue(value string) string {
	for _, char := range value {
		if char == ' ' || char == '\t' || char == '\r' || char == '\n' {
			continue
		}
		if char == '=' || char == '+' || char == '-' || char == '@' {
			return "'" + value
		}
		break
	}
	return value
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

// StudentUpdate updates an existing student's name, class, section, or parent phone.
func StudentUpdate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Redirect(w, r, "/students", http.StatusSeeOther)
		return
	}

	id := r.FormValue("id")
	name := strings.TrimSpace(r.FormValue("name"))
	class := strings.TrimSpace(r.FormValue("class"))
	section := strings.TrimSpace(r.FormValue("section"))
	parentPhone := strings.TrimSpace(r.FormValue("parent_phone"))

	if id != "" && name != "" && class != "" {
		if section == "" {
			section = "A"
		}
		_, _ = db.DB.Exec(
			"UPDATE students SET name = ?, class = ?, section = ?, parent_phone = ? WHERE id = ?",
			name, class, section, parentPhone, id,
		)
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
