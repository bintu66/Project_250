package handlers

import (
	"html/template"
	"net/http"
	"strconv"
	"time"

	"school-monitor/db"
	"school-monitor/middleware"
	"school-monitor/models"
)

// HomeworkPage displays all assignments, submission metrics, and the creation form.
func HomeworkPage(w http.ResponseWriter, r *http.Request) {
	user := middleware.GetUser(r)
	filterClass := r.URL.Query().Get("class")

	query := `
		SELECT a.id, a.title, a.description, a.class, a.subject, a.due_date, a.created_at,
		       (SELECT COUNT(*) FROM students s WHERE s.class = a.class) as total_students,
		       (SELECT COUNT(*) FROM assignment_submissions sub WHERE sub.assignment_id = a.id AND sub.status IN ('submitted', 'graded')) as submitted_count,
		       (SELECT COUNT(*) FROM assignment_submissions sub WHERE sub.assignment_id = a.id AND sub.status = 'graded') as graded_count
		FROM assignments a
	`
	var args []interface{}
	if filterClass != "" {
		query += " WHERE a.class = ? ORDER BY a.due_date ASC"
		args = append(args, filterClass)
	} else {
		query += " ORDER BY a.due_date ASC"
	}

	rows, err := db.DB.Query(query, args...)
	if err != nil {
		http.Error(w, "Database error: "+err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	today := time.Now().Format("2006-01-02")
	var assignments []models.Assignment
	for rows.Next() {
		var a models.Assignment
		if err := rows.Scan(
			&a.ID, &a.Title, &a.Description, &a.Class, &a.Subject, &a.DueDate, &a.CreatedAt,
			&a.TotalStudents, &a.SubmittedCount, &a.GradedCount,
		); err == nil {
			a.PendingCount = a.TotalStudents - a.SubmittedCount
			if a.PendingCount < 0 {
				a.PendingCount = 0
			}
			a.IsOverdue = a.DueDate < today
			assignments = append(assignments, a)
		}
	}

	// Distinct classes for filter dropdown
	cRows, _ := db.DB.Query("SELECT DISTINCT class FROM students ORDER BY class")
	var classes []string
	if cRows != nil {
		defer cRows.Close()
		for cRows.Next() {
			var c string
			if cRows.Scan(&c) == nil {
				classes = append(classes, c)
			}
		}
	}

	// Distinct subjects from teachers
	sRows, _ := db.DB.Query("SELECT DISTINCT subject FROM teachers ORDER BY subject")
	var subjects []string
	if sRows != nil {
		defer sRows.Close()
		for sRows.Next() {
			var s string
			if sRows.Scan(&s) == nil {
				subjects = append(subjects, s)
			}
		}
	}
	if len(subjects) == 0 {
		subjects = []string{"Mathematics", "Physics", "Chemistry", "English", "Computer Science"}
	}

	data := map[string]interface{}{
		"User":         user,
		"PageTitle":    "Homework & Assignments",
		"Assignments":  assignments,
		"Classes":      classes,
		"Subjects":     subjects,
		"CurrentClass": filterClass,
		"Today":        today,
	}

	tmpl := template.Must(template.ParseFiles("templates/layout.html", "templates/homework.html"))
	tmpl.ExecuteTemplate(w, "layout", data)
}

// HomeworkCreate creates a new assignment for an entire class.
func HomeworkCreate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Redirect(w, r, "/homework", http.StatusSeeOther)
		return
	}

	title := r.FormValue("title")
	description := r.FormValue("description")
	class := r.FormValue("class")
	subject := r.FormValue("subject")
	dueDate := r.FormValue("due_date")

	if title != "" && class != "" && subject != "" && dueDate != "" {
		res, err := db.DB.Exec(
			"INSERT INTO assignments (title, description, class, subject, due_date) VALUES (?, ?, ?, ?, ?)",
			title, description, class, subject, dueDate,
		)
		if err == nil {
			assignmentID, _ := res.LastInsertId()
			// Auto-populate pending submission records for all students currently enrolled in the class
			_, _ = db.DB.Exec(
				"INSERT OR IGNORE INTO assignment_submissions (assignment_id, student_id, status) SELECT ?, id, 'pending' FROM students WHERE class = ?",
				assignmentID, class,
			)
		}
	}

	http.Redirect(w, r, "/homework?class="+class, http.StatusSeeOther)
}

// HomeworkDetail views individual submissions for an assignment.
func HomeworkDetail(w http.ResponseWriter, r *http.Request) {
	user := middleware.GetUser(r)
	idStr := r.URL.Query().Get("id")
	assignmentID, err := strconv.Atoi(idStr)
	if err != nil || assignmentID <= 0 {
		http.Redirect(w, r, "/homework", http.StatusSeeOther)
		return
	}

	// Fetch assignment details
	var a models.Assignment
	err = db.DB.QueryRow(
		"SELECT id, title, description, class, subject, due_date, created_at FROM assignments WHERE id = ?",
		assignmentID,
	).Scan(&a.ID, &a.Title, &a.Description, &a.Class, &a.Subject, &a.DueDate, &a.CreatedAt)
	if err != nil {
		http.Error(w, "Assignment not found", http.StatusNotFound)
		return
	}
	a.IsOverdue = a.DueDate < time.Now().Format("2006-01-02")

	// Fetch all students in the class with their submission status via LEFT JOIN
	subQuery := `
		SELECT 
			s.id, s.name, s.roll_no,
			COALESCE(sub.id, 0),
			COALESCE(sub.submission_text, ''),
			COALESCE(sub.status, 'pending'),
			COALESCE(sub.grade, ''),
			COALESCE(sub.feedback, ''),
			COALESCE(sub.submitted_at, '')
		FROM students s
		LEFT JOIN assignment_submissions sub ON sub.student_id = s.id AND sub.assignment_id = ?
		WHERE s.class = ?
		ORDER BY s.roll_no ASC
	`
	rows, err := db.DB.Query(subQuery, assignmentID, a.Class)
	if err != nil {
		http.Error(w, "Database error: "+err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	var submissions []models.AssignmentSubmission
	submittedCount := 0
	gradedCount := 0

	for rows.Next() {
		var sub models.AssignmentSubmission
		sub.AssignmentID = assignmentID
		if err := rows.Scan(
			&sub.StudentID, &sub.StudentName, &sub.StudentRoll,
			&sub.ID, &sub.SubmissionText, &sub.Status, &sub.Grade, &sub.Feedback, &sub.SubmittedAt,
		); err == nil {
			if sub.Status == "submitted" || sub.Status == "graded" {
				submittedCount++
			}
			if sub.Status == "graded" {
				gradedCount++
			}
			submissions = append(submissions, sub)
		}
	}

	a.TotalStudents = len(submissions)
	a.SubmittedCount = submittedCount
	a.GradedCount = gradedCount
	a.PendingCount = a.TotalStudents - a.SubmittedCount
	if a.PendingCount < 0 {
		a.PendingCount = 0
	}

	data := map[string]interface{}{
		"User":        user,
		"PageTitle":   "Assignment Submissions: " + a.Title,
		"Assignment":  a,
		"Submissions": submissions,
	}

	tmpl := template.Must(template.ParseFiles("templates/layout.html", "templates/homework_detail.html"))
	tmpl.ExecuteTemplate(w, "layout", data)
}

// HomeworkSubmit records or updates a student's submission.
func HomeworkSubmit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Redirect(w, r, "/homework", http.StatusSeeOther)
		return
	}

	assignmentID := r.FormValue("assignment_id")
	studentID := r.FormValue("student_id")
	submissionText := r.FormValue("submission_text")

	if assignmentID != "" && studentID != "" {
		_, _ = db.DB.Exec(`
			INSERT INTO assignment_submissions (assignment_id, student_id, submission_text, status, submitted_at)
			VALUES (?, ?, ?, 'submitted', CURRENT_TIMESTAMP)
			ON CONFLICT(assignment_id, student_id) DO UPDATE SET
				submission_text = excluded.submission_text,
				status = 'submitted',
				submitted_at = CURRENT_TIMESTAMP
		`, assignmentID, studentID, submissionText)
	}

	http.Redirect(w, r, "/homework/detail?id="+assignmentID, http.StatusSeeOther)
}

// HomeworkGrade records a teacher's evaluation and comments.
func HomeworkGrade(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Redirect(w, r, "/homework", http.StatusSeeOther)
		return
	}

	assignmentID := r.FormValue("assignment_id")
	studentID := r.FormValue("student_id")
	grade := r.FormValue("grade")
	feedback := r.FormValue("feedback")

	if assignmentID != "" && studentID != "" {
		_, _ = db.DB.Exec(`
			INSERT INTO assignment_submissions (assignment_id, student_id, status, grade, feedback)
			VALUES (?, ?, 'graded', ?, ?)
			ON CONFLICT(assignment_id, student_id) DO UPDATE SET
				status = 'graded',
				grade = excluded.grade,
				feedback = excluded.feedback
		`, assignmentID, studentID, grade, feedback)
	}

	http.Redirect(w, r, "/homework/detail?id="+assignmentID, http.StatusSeeOther)
}

// HomeworkDelete removes an assignment and cascades to its submissions.
func HomeworkDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Redirect(w, r, "/homework", http.StatusSeeOther)
		return
	}

	id := r.FormValue("id")
	if id != "" {
		_, _ = db.DB.Exec("DELETE FROM assignments WHERE id = ?", id)
	}

	http.Redirect(w, r, "/homework", http.StatusSeeOther)
}
