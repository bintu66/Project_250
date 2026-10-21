package handlers

import (
	"fmt"
	"html/template"
	"net/http"
	"school-monitor/db"
	"school-monitor/middleware"
	"school-monitor/models"
	"school-monitor/services"
	"strconv"
	"strings"
)

type StudentMarkEntryItem struct {
	StudentID int
	RollNo    string
	Name      string
	Class     string
	Section   string
	Score     float64
	MaxScore  float64
	Grade     string
	GPA       float64
}

// MarksPage displays the marks entry spreadsheet for a class, subject, and exam type.
func MarksPage(w http.ResponseWriter, r *http.Request) {
	user := middleware.GetUser(r)

	selectedClass := r.URL.Query().Get("class")
	selectedSubject := r.URL.Query().Get("subject")
	selectedExam := r.URL.Query().Get("exam")
	if selectedExam == "" {
		selectedExam = "final"
	}

	// 1. Fetch classes
	classRows, _ := db.DB.Query("SELECT DISTINCT class FROM students ORDER BY class")
	var classes []string
	if classRows != nil {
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

	// 2. Fetch subjects (from teachers or predefined list)
	subRows, _ := db.DB.Query("SELECT DISTINCT subject FROM teachers ORDER BY subject")
	var subjects []string
	if subRows != nil {
		defer subRows.Close()
		for subRows.Next() {
			var s string
			if subRows.Scan(&s) == nil {
				subjects = append(subjects, s)
			}
		}
	}
	if len(subjects) == 0 {
		subjects = []string{"Mathematics", "English", "Science", "History"}
	}
	if selectedSubject == "" && len(subjects) > 0 {
		selectedSubject = subjects[0]
	}

	// 3. Fetch students and existing marks
	var items []StudentMarkEntryItem
	if selectedClass != "" && selectedSubject != "" {
		query := `
			SELECT s.id, s.roll_no, s.name, s.class, s.section,
			       COALESCE(m.score, 0), COALESCE(m.max_score, 100)
			FROM students s
			LEFT JOIN marks m ON m.student_id = s.id AND m.subject = ? AND m.exam_type = ?
			WHERE s.class = ?
			ORDER BY s.roll_no
		`
		rows, err := db.DB.Query(query, selectedSubject, selectedExam, selectedClass)
		if err == nil {
			defer rows.Close()
			for rows.Next() {
				var item StudentMarkEntryItem
				if err := rows.Scan(&item.StudentID, &item.RollNo, &item.Name, &item.Class, &item.Section, &item.Score, &item.MaxScore); err == nil {
					gradeInfo := services.ScoreToGrade(item.Score, item.MaxScore)
					item.Grade = gradeInfo.Grade
					item.GPA = gradeInfo.GPA
					items = append(items, item)
				}
			}
		}
	}

	data := map[string]interface{}{
		"User":            user,
		"PageTitle":       "Examination & Marks Entry",
		"Classes":         classes,
		"Subjects":        subjects,
		"SelectedClass":   selectedClass,
		"SelectedSubject": selectedSubject,
		"SelectedExam":    selectedExam,
		"Items":           items,
	}

	tmpl := template.Must(template.ParseFiles("templates/layout.html", "templates/marks_entry.html"))
	tmpl.ExecuteTemplate(w, "layout", data)
}

// MarksSave saves bulk score submissions for an exam.
func MarksSave(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Redirect(w, r, "/marks", http.StatusSeeOther)
		return
	}

	if err := r.ParseForm(); err != nil {
		http.Error(w, "Invalid form", http.StatusBadRequest)
		return
	}

	class := r.FormValue("class")
	subject := r.FormValue("subject")
	examType := r.FormValue("exam")

	tx, err := db.DB.Begin()
	if err != nil {
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()

	for key, values := range r.Form {
		if strings.HasPrefix(key, "score_") && len(values) > 0 {
			studentIDStr := strings.TrimPrefix(key, "score_")
			studentID, err := strconv.Atoi(studentIDStr)
			score, errScore := strconv.ParseFloat(values[0], 64)

			if err == nil && errScore == nil {
				// Delete existing mark record for this student + subject + exam
				_, _ = tx.Exec("DELETE FROM marks WHERE student_id = ? AND subject = ? AND exam_type = ?", studentID, subject, examType)
				// Insert new score
				_, _ = tx.Exec("INSERT INTO marks (student_id, subject, exam_type, score, max_score) VALUES (?, ?, ?, ?, 100)",
					studentID, subject, examType, score)
			}
		}
	}

	if err := tx.Commit(); err != nil {
		http.Error(w, "Failed to commit marks", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, fmt.Sprintf("/marks?class=%s&subject=%s&exam=%s", class, subject, examType), http.StatusSeeOther)
}

// ReportCardPage generates a comprehensive printable academic report card for a student.
func ReportCardPage(w http.ResponseWriter, r *http.Request) {
	studentIDStr := r.URL.Query().Get("student_id")
	examType := r.URL.Query().Get("exam")
	if examType == "" {
		examType = "final"
	}

	studentID, _ := strconv.Atoi(studentIDStr)
	if studentID == 0 {
		// Default to first student if not specified
		_ = db.DB.QueryRow("SELECT id FROM students LIMIT 1").Scan(&studentID)
	}

	// 1. Fetch student info
	var card models.StudentReportCard
	card.StudentID = studentID
	card.ExamType = examType

	err := db.DB.QueryRow("SELECT roll_no, name, class, section FROM students WHERE id = ?", studentID).
		Scan(&card.RollNo, &card.StudentName, &card.Class, &card.Section)
	if err != nil {
		http.Error(w, "Student record not found", http.StatusNotFound)
		return
	}

	// 2. Fetch subject marks
	rows, err := db.DB.Query("SELECT subject, score, max_score FROM marks WHERE student_id = ? AND exam_type = ? ORDER BY subject", studentID, examType)
	var totalGPA float64
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var rec models.MarkRecord
			if rows.Scan(&rec.Subject, &rec.Score, &rec.MaxScore) == nil {
				rec.StudentID = studentID
				rec.ExamType = examType
				g := services.ScoreToGrade(rec.Score, rec.MaxScore)
				rec.Grade = g.Grade
				rec.GPA = g.GPA

				card.Records = append(card.Records, rec)
				card.TotalScore += rec.Score
				card.TotalMaxScore += rec.MaxScore
				totalGPA += rec.GPA
			}
		}
	}

	// 3. Calculate Overall Performance
	card.OverallPercent, card.OverallGrade, card.OverallGPA, card.OverallStatus =
		services.CalculateOverallSummary(card.TotalScore, card.TotalMaxScore, len(card.Records), totalGPA)

	// 4. Calculate Attendance Rate for this student
	var totalDays, presentDays int
	db.DB.QueryRow("SELECT COUNT(*) FROM attendance WHERE student_id = ?", studentID).Scan(&totalDays)
	db.DB.QueryRow("SELECT COUNT(*) FROM attendance WHERE student_id = ? AND status = 'present'", studentID).Scan(&presentDays)
	if totalDays > 0 {
		card.AttendanceRate = (float64(presentDays) / float64(totalDays)) * 100.0
	} else {
		card.AttendanceRate = 100.0 // Default full if no absence recorded
	}

	data := map[string]interface{}{
		"User":      middleware.GetUser(r),
		"PageTitle": "Academic Report Card - " + card.StudentName,
		"Card":      card,
	}

	tmpl := template.Must(template.ParseFiles("templates/layout.html", "templates/report_card.html"))
	tmpl.ExecuteTemplate(w, "layout", data)
}
