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

// MarksPage: marks sheet for a class + subject + exam.
// a teacher only gets the classes and subjects they teach
func (s *Server) MarksPage(w http.ResponseWriter, r *http.Request) {
	user := middleware.CurrentUser(r)
	q := r.URL.Query()
	classes, err := classesWithSubjects(user)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	data := map[string]any{"Classes": classes, "ExamTypes": models.ExamTypes}
	if len(classes) == 0 {
		s.render(w, r, "marks_entry.html", "Marks", data)
		return
	}
	class, err := startClass(user, classes, q.Get("class"))
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	subjects, err := subjectsFor(user, class)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	subject := pick(subjects, q.Get("subject"))
	exam := q.Get("exam")
	if !models.IsValidExamType(exam) {
		exam = "half_yearly"
	}

	sheet, err := db.MarkSheet(class, subject, exam)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	maxScore := models.ExamMax(exam)
	for _, row := range sheet {
		if row.HasScore {
			maxScore = row.MaxScore // use the max score that was used before
			break
		}
	}
	data["Subjects"], data["Class"], data["Subject"], data["Exam"] = subjects, class, subject, exam
	data["Sheet"], data["MaxScore"] = sheet, maxScore
	s.render(w, r, "marks_entry.html", "Marks", data)
}

// MarksSave checks every score first and saves nothing if one is wrong,
// so a typo never leaves half the class saved
func (s *Server) MarksSave(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		redirectErr(w, r, "/marks", "The form could not be read.")
		return
	}
	user := middleware.CurrentUser(r)
	class, subject, exam := r.FormValue("class"), strings.TrimSpace(r.FormValue("subject")), r.FormValue("exam")
	back := query("/marks", "class", class, "subject", subject, "exam", exam)

	if !models.ClassHasSubject(class, subject) || !models.IsValidExamType(exam) {
		redirectErr(w, r, "/marks", "Choose a class, subject and exam from the lists.")
		return
	}
	if ok, err := canTeach(user, class, subject); err != nil {
		s.serverError(w, r, err)
		return
	} else if !ok {
		redirectErr(w, r, "/marks", "You do not teach "+subject+" in class "+class+".")
		return
	}
	inClass, err := db.StudentIDsInClass(class)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	maxScore, err := strconv.ParseFloat(r.FormValue("max_score"), 64)
	if err != nil || maxScore <= 0 || maxScore > 1000 {
		redirectErr(w, r, back, "Full marks must be a number between 1 and 1000.")
		return
	}

	scores := make(map[int]*float64)
	for key, values := range r.Form {
		idText, isScore := strings.CutPrefix(key, "score_")
		if !isScore {
			continue
		}
		id, ok := positiveInt(idText)
		if !ok || len(values) != 1 || !inClass[id] {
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

// ReportCardPage. a student always gets their OWN card, the id in the url is ignored
func (s *Server) ReportCardPage(w http.ResponseWriter, r *http.Request) {
	user := middleware.CurrentUser(r)
	exam := r.URL.Query().Get("exam")
	if !models.IsValidExamType(exam) {
		exam = "half_yearly"
	}

	studentID, ok := positiveInt(r.URL.Query().Get("student_id"))
	if user.IsStudent() {
		studentID, ok = user.StudentID, true
	}
	var student models.Student
	var err error
	if ok {
		student, err = db.StudentByID(studentID)
		if errors.Is(err, db.ErrNotFound) {
			s.NotFound(w, r)
			return
		} else if err != nil {
			s.serverError(w, r, err)
			return
		}
	}

	data := map[string]any{"Exam": exam, "ExamTypes": models.ExamTypes, "PassMark": services.PassMark}
	if user.IsStaff() {
		// staff pick a class, then a student of that class
		class := r.URL.Query().Get("class")
		if ok && class != "" && class != student.Class {
			ok = false // class was changed: pick again from the new class
		}
		if ok {
			class = student.Class
		}
		if class, err = startClass(user, models.Classes, class); err != nil {
			s.serverError(w, r, err)
			return
		}
		students, err := db.ListStudents(class, "")
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		data["Students"], data["Class"], data["Classes"] = students, class, models.Classes
	}
	if !ok {
		s.render(w, r, "report_card.html", "Report Cards", data)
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

	data["Card"] = card
	s.render(w, r, "report_card.html", "Report Card: "+student.Name, data)
}
