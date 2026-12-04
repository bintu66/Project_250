package handlers

import (
	"bytes"
	"encoding/csv"
	"errors"
	"net/http"
	"net/mail"
	"strings"

	"school-monitor/db"
	"school-monitor/models"
)

// ---------- Students (staff only) ----------

// StudentsPage lists and searches students.
func (s *Server) StudentsPage(w http.ResponseWriter, r *http.Request) {
	search := strings.TrimSpace(r.URL.Query().Get("q"))
	students, err := db.ListStudents(search)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, "students.html", "Students", map[string]any{"Students": students, "Search": search})
}

// StudentsExport downloads the (searched) student list as CSV.
func (s *Server) StudentsExport(w http.ResponseWriter, r *http.Request) {
	students, err := db.ListStudents(strings.TrimSpace(r.URL.Query().Get("q")))
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	var buf bytes.Buffer
	out := csv.NewWriter(&buf)
	out.Write([]string{"Roll Number", "Name", "Class", "Section", "Parent Phone"})
	for _, st := range students {
		out.Write([]string{csvSafe(st.RollNo), csvSafe(st.Name), csvSafe(st.Class), csvSafe(st.Section), csvSafe(st.ParentPhone)})
	}
	out.Flush()
	if err := out.Error(); err != nil {
		s.serverError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="students.csv"`)
	w.Write(buf.Bytes())
}

// csvSafe stops "CSV injection": Excel runs a cell starting with = + - @ as a formula.
func csvSafe(v string) string {
	if t := strings.TrimLeft(v, " \t\r\n"); t != "" && strings.ContainsRune("=+-@", rune(t[0])) {
		return "'" + v
	}
	return v
}

// studentFromForm reads and validates the student form. It returns a message
// for the user when something is wrong.
func studentFromForm(r *http.Request) (models.Student, string) {
	st := models.Student{}
	var ok1, ok2, ok3, ok4, ok5 bool
	st.RollNo, ok1 = text(r, "roll_no", 20)
	st.Name, ok2 = text(r, "name", 100)
	st.Class, ok3 = text(r, "class", 20)
	st.Section, ok4 = text(r, "section", 10)
	st.ParentPhone, ok5 = text(r, "parent_phone", 20)
	if st.Section == "" {
		st.Section = "A"
	}
	switch {
	case st.Name == "" || st.Class == "":
		return st, "Name and class are required."
	case !(ok1 && ok2 && ok3 && ok4 && ok5):
		return st, "One of the fields is too long."
	case st.ParentPhone != "" && !looksLikePhone(st.ParentPhone):
		return st, "Parent phone may contain only digits, spaces, + and -."
	}
	return st, ""
}

func looksLikePhone(p string) bool {
	digits := 0
	for _, c := range p {
		switch {
		case c >= '0' && c <= '9':
			digits++
		case c == ' ' || c == '+' || c == '-':
		default:
			return false
		}
	}
	return digits >= 6
}

// StudentCreate enrolls a student (admin only).
func (s *Server) StudentCreate(w http.ResponseWriter, r *http.Request) {
	st, problem := studentFromForm(r)
	if problem == "" && st.RollNo == "" {
		problem = "Roll number is required."
	}
	if problem != "" {
		redirectErr(w, r, "/students", problem)
		return
	}
	if err := db.CreateStudent(st); err != nil {
		if db.IsUniqueViolation(err) {
			redirectErr(w, r, "/students", "Roll number "+st.RollNo+" is already used by another student.")
			return
		}
		s.serverError(w, r, err)
		return
	}
	redirectMsg(w, r, "/students", st.Name+" was enrolled.")
}

// StudentUpdate edits a student (admin only).
func (s *Server) StudentUpdate(w http.ResponseWriter, r *http.Request) {
	st, problem := studentFromForm(r)
	id, ok := positiveInt(r.FormValue("id"))
	if !ok {
		problem = "Invalid student."
	}
	if problem != "" {
		redirectErr(w, r, "/students", problem)
		return
	}
	st.ID = id
	if err := db.UpdateStudent(st); errors.Is(err, db.ErrNotFound) {
		redirectErr(w, r, "/students", "That student no longer exists.")
		return
	} else if err != nil {
		s.serverError(w, r, err)
		return
	}
	redirectMsg(w, r, "/students", st.Name+" was updated.")
}

// StudentDelete removes a student and all their records (admin only).
func (s *Server) StudentDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := positiveInt(r.FormValue("id"))
	if !ok {
		redirectErr(w, r, "/students", "Invalid student.")
		return
	}
	if err := db.DeleteStudent(id); errors.Is(err, db.ErrNotFound) {
		redirectErr(w, r, "/students", "That student no longer exists.")
		return
	} else if err != nil {
		s.serverError(w, r, err)
		return
	}
	redirectMsg(w, r, "/students", "Student deleted.")
}

// ---------- Teachers ----------

// TeachersPage lists teachers. Students see names and subjects only.
func (s *Server) TeachersPage(w http.ResponseWriter, r *http.Request) {
	teachers, err := db.ListTeachers()
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, "teachers.html", "Teachers", map[string]any{"Teachers": teachers})
}

func teacherFromForm(r *http.Request) (models.Teacher, string) {
	t := models.Teacher{}
	var ok1, ok2, ok3, ok4 bool
	t.Name, ok1 = text(r, "name", 100)
	t.Email, ok2 = text(r, "email", 100)
	t.Phone, ok3 = text(r, "phone", 20)
	t.Subject, ok4 = text(r, "subject", 50)
	t.Email = strings.ToLower(t.Email)
	switch {
	case t.Name == "" || t.Email == "" || t.Subject == "":
		return t, "Name, email and subject are required."
	case !(ok1 && ok2 && ok3 && ok4):
		return t, "One of the fields is too long."
	}
	if _, err := mail.ParseAddress(t.Email); err != nil {
		return t, "Enter a valid email address."
	}
	if t.Phone != "" && !looksLikePhone(t.Phone) {
		return t, "Phone may contain only digits, spaces, + and -."
	}
	return t, ""
}

// TeacherCreate adds a teacher (admin only).
func (s *Server) TeacherCreate(w http.ResponseWriter, r *http.Request) {
	t, problem := teacherFromForm(r)
	if problem != "" {
		redirectErr(w, r, "/teachers", problem)
		return
	}
	if err := db.CreateTeacher(t); err != nil {
		if db.IsUniqueViolation(err) {
			redirectErr(w, r, "/teachers", "Another teacher already uses "+t.Email+".")
			return
		}
		s.serverError(w, r, err)
		return
	}
	redirectMsg(w, r, "/teachers", t.Name+" was added.")
}

// TeacherUpdate edits a teacher (admin only).
func (s *Server) TeacherUpdate(w http.ResponseWriter, r *http.Request) {
	t, problem := teacherFromForm(r)
	id, ok := positiveInt(r.FormValue("id"))
	if !ok {
		problem = "Invalid teacher."
	}
	if problem != "" {
		redirectErr(w, r, "/teachers", problem)
		return
	}
	t.ID = id
	if err := db.UpdateTeacher(t); err != nil {
		switch {
		case errors.Is(err, db.ErrNotFound):
			redirectErr(w, r, "/teachers", "That teacher no longer exists.")
		case db.IsUniqueViolation(err):
			redirectErr(w, r, "/teachers", "Another teacher already uses "+t.Email+".")
		default:
			s.serverError(w, r, err)
		}
		return
	}
	redirectMsg(w, r, "/teachers", t.Name+" was updated.")
}

// TeacherDelete removes a teacher; their lessons become free periods (admin only).
func (s *Server) TeacherDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := positiveInt(r.FormValue("id"))
	if !ok {
		redirectErr(w, r, "/teachers", "Invalid teacher.")
		return
	}
	if err := db.DeleteTeacher(id); errors.Is(err, db.ErrNotFound) {
		redirectErr(w, r, "/teachers", "That teacher no longer exists.")
		return
	} else if err != nil {
		s.serverError(w, r, err)
		return
	}
	redirectMsg(w, r, "/teachers", "Teacher removed. Their timetable slots are now free periods.")
}
