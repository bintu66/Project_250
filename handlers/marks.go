package handlers

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"school-monitor/db"
	"school-monitor/middleware"
	"school-monitor/models"
	"school-monitor/services"
)

// MarksPage shows the marks entry sheet for a class, subject and exam (staff only).
func (s *Server) MarksPage(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	classes, err := db.Classes()
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	subjects, err := db.Subjects()
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	class, subject, exam := q.Get("class"), q.Get("subject"), q.Get("exam")
	if class == "" && len(classes) > 0 {
		class = classes[0]
	}
	if subject == "" && len(subjects) > 0 {
		subject = subjects[0]
	}
	if !models.IsValidExamType(exam) {
		exam = "midterm"
	}

	sheet, err := db.MarkSheet(class, subject, exam)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	maxScore := 100.0
	for _, row := range sheet {
		if row.HasScore {
			maxScore = row.MaxScore // keep the max score used for this exam before
			break
		}
	}
	s.render(w, r, "marks_entry.html", "Marks", map[string]any{
		"Classes": classes, "Subjects": subjects, "ExamTypes": models.ExamTypes,
		"Class": class, "Subject": subject, "Exam": exam, "Sheet": sheet, "MaxScore": maxScore,
	})
}

// MarksSave validates every score first and saves nothing if any is wrong,
// so a typo never leaves half a class updated (staff only).
func (s *Server) MarksSave(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		redirectErr(w, r, "/marks", "The form could not be read.")
		return
	}
	class, subject, exam := r.FormValue("class"), strings.TrimSpace(r.FormValue("subject")), r.FormValue("exam")
	back := query("/marks", "class", class, "subject", subject, "exam", exam)

	if subject == "" || !models.IsValidExamType(exam) {
		redirectErr(w, r, back, "Choose a subject and exam type.")
		return
	}
	maxScore, err := strconv.ParseFloat(r.FormValue("max_score"), 64)
	if err != nil || maxScore <= 0 || maxScore > 1000 {
		redirectErr(w, r, back, "Maximum score must be a number between 1 and 1000.")
		return
	}

	scores := make(map[int]*float64)
	for key, values := range r.Form {
		idText, isScore := strings.CutPrefix(key, "score_")
		if !isScore {
			continue
		}
		id, ok := positiveInt(idText)
		if !ok || len(values) != 1 {
			redirectErr(w, r, back, "The sheet was not valid; nothing was saved.")
			return
		}
		raw := strings.TrimSpace(values[0])
		if raw == "" {
			scores[id] = nil // empty box = no mark
			continue
		}
		score, err := strconv.ParseFloat(raw, 64)
		if err != nil || score < 0 || score > maxScore {
			redirectErr(w, r, back, fmt.Sprintf("Score %q is not between 0 and %g; nothing was saved.", raw, maxScore))
			return
		}
		scores[id] = &score
	}

	if err := db.SaveMarks(subject, exam, maxScore, scores); err != nil {
		s.serverError(w, r, err)
		return
	}
	redirectMsg(w, r, back, "Marks saved.")
}

// ReportCardPage shows a printable report card.
// A student can only ever see their own card: the ID in the URL is ignored for them.
func (s *Server) ReportCardPage(w http.ResponseWriter, r *http.Request) {
	user := middleware.CurrentUser(r)
	exam := r.URL.Query().Get("exam")
	if !models.IsValidExamType(exam) {
		exam = "midterm"
	}

	studentID, ok := positiveInt(r.URL.Query().Get("student_id"))
	if user.IsStudent() {
		studentID, ok = user.StudentID, true
	}
	if !ok {
		// Staff without a chosen student: show the picker.
		students, err := db.ListStudents("")
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		s.render(w, r, "report_card.html", "Report Cards", map[string]any{"Students": students, "Exam": exam, "ExamTypes": models.ExamTypes})
		return
	}

	student, err := db.StudentByID(studentID)
	if errors.Is(err, db.ErrNotFound) {
		s.NotFound(w, r)
		return
	} else if err != nil {
		s.serverError(w, r, err)
		return
	}
	results, err := db.StudentResults(studentID, exam)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	attended, counted, err := db.StudentAttendance(studentID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}

	card := models.ReportCard{Student: student, ExamType: exam, Subjects: results}
	services.Summarize(&card)
	if counted > 0 {
		card.HasAttendance = true
		card.AttendanceRate = services.Round1(services.Percent(float64(attended), float64(counted)))
	}

	data := map[string]any{"Card": card, "Exam": exam, "ExamTypes": models.ExamTypes, "PassMark": services.PassMark}
	if user.IsStaff() {
		students, err := db.ListStudents("")
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		data["Students"] = students
	}
	s.render(w, r, "report_card.html", "Report Card: "+student.Name, data)
}
