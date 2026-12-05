package handlers

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"school-monitor/db"
	"school-monitor/middleware"
	"school-monitor/models"
)

// ---------- students (staff) ----------

// StudentsPage = list of students with class filter + search
func (s *Server) StudentsPage(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	search := strings.TrimSpace(q.Get("q"))
	// one class at a time. a search looks in the whole school
	class, err := startClass(middleware.CurrentUser(r), models.Classes, q.Get("class"))
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	listClass := class
	if search != "" {
		listClass = ""
	}
	students, err := db.ListStudents(listClass, search)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	nextRolls, err := db.NextRolls()
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, "students.html", "Students", map[string]any{
		"Students": students, "Class": class, "Search": search,
		"Classes": models.Classes, "Sections": models.Sections, "NextRolls": nextRolls,
		"BloodGroups": models.BloodGroups,
	})
}

// StudentsExport downloads the same list as a csv file
func (s *Server) StudentsExport(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	// same list as the page: one class, or what the search found
	class, search := q.Get("class"), strings.TrimSpace(q.Get("q"))
	if !models.IsClass(class) {
		class = "1"
	}
	if search != "" {
		class = ""
	}
	students, err := db.ListStudents(class, search)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	var buf bytes.Buffer
	out := csv.NewWriter(&buf)
	out.Write([]string{"Class", "Section", "Roll", "Name", "Gender", "Guardian", "Phone", "Address", "Birth date", "Blood group"})
	for _, st := range students {
		out.Write([]string{st.Class, st.Section, strconv.Itoa(st.RollNo), csvSafe(st.Name), st.Gender,
			csvSafe(st.GuardianName), csvSafe(st.ParentPhone), csvSafe(st.Address), st.BirthDate, st.BloodGroup})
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

// csvSafe: excel runs a cell starting with = + - @ as a formula, so put ' before it
func csvSafe(v string) string {
	if t := strings.TrimLeft(v, " \t\r\n"); t != "" && strings.ContainsRune("=+-@", rune(t[0])) {
		return "'" + v
	}
	return v
}

// studentFromForm reads the student form. 2nd value is the error text for the user ("" = ok)
func studentFromForm(r *http.Request) (models.Student, string) {
	st := models.Student{}
	var okName, okPhone, okRoll, okGuardian, okAddress bool
	st.Name, okName = text(r, "name", 100)
	st.ParentPhone, okPhone = text(r, "parent_phone", 20)
	st.GuardianName, okGuardian = text(r, "guardian_name", 100)
	st.Address, okAddress = text(r, "address", 200)
	st.Gender = r.FormValue("gender")
	st.BloodGroup = r.FormValue("blood_group")
	st.BirthDate = strings.TrimSpace(r.FormValue("birth_date"))
	st.Class = r.FormValue("class")
	st.Section = r.FormValue("section")
	st.RollNo, okRoll = positiveInt(r.FormValue("roll_no"))
	if st.Section == "" {
		st.Section = "A"
	}
	switch {
	case st.Name == "":
		return st, "Name is required."
	case !models.IsClass(st.Class) || !models.IsSection(st.Section):
		return st, "Pick a class and section from the list."
	case !okRoll || st.RollNo > 9999:
		return st, "Roll number must be a number (1 to 9999)."
	case !okName || !okPhone || !okGuardian || !okAddress:
		return st, "One of the fields is too long."
	case st.ParentPhone != "" && !looksLikePhone(st.ParentPhone):
		return st, "Guardian phone can only have digits, spaces, + and -."
	case st.Gender != "" && st.Gender != "Male" && st.Gender != "Female":
		return st, "Pick the gender from the list."
	case st.BloodGroup != "" && !slices.Contains(models.BloodGroups, st.BloodGroup):
		return st, "Pick the blood group from the list."
	}
	if st.BirthDate != "" {
		d, ok := parseDate(st.BirthDate)
		if !ok || d.Year() < 1990 || d.After(time.Now()) {
			return st, "Birth date is not valid."
		}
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

// loginFromForm reads the "also make a login" part of the teacher form.
// username is "" when the box is not ticked
func loginFromForm(r *http.Request) (username, hash, problem string) {
	if r.FormValue("make_login") == "" {
		return "", "", ""
	}
	username, ok := text(r, "username", 50)
	switch {
	case username == "" || !ok:
		return "", "", "Username is required (max 50 characters)."
	case strings.ContainsAny(username, " \t"):
		return "", "", "Username can not have spaces."
	}
	hash, problem = hashFromForm(r)
	return strings.ToLower(username), hash, problem
}

// hashFromForm hashes the "password" box (used when the login box is ticked)
func hashFromForm(r *http.Request) (hash, problem string) {
	password := r.FormValue("password")
	if p := passwordProblem(password); p != "" {
		return "", p
	}
	h, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", "Could not save the password, try again."
	}
	return string(h), ""
}

// StudentCreate adds a student (+ login) (admin only).
// the login id is made by itself (s + number), the admin only types a password
func (s *Server) StudentCreate(w http.ResponseWriter, r *http.Request) {
	st, problem := studentFromForm(r)
	hash := ""
	if problem == "" && r.FormValue("make_login") != "" {
		hash, problem = hashFromForm(r)
	}
	back := query("/students", "class", r.FormValue("class"))
	if problem != "" {
		redirectErr(w, r, back, problem)
		return
	}
	id, username, err := db.CreateStudent(st, hash)
	if err != nil {
		if db.IsUniqueViolation(err) {
			redirectErr(w, r, back, fmt.Sprintf("Roll %d is already taken in class %s-%s.", st.RollNo, st.Class, st.Section))
			return
		}
		s.serverError(w, r, err)
		return
	}
	msg := st.Name + " added to class " + st.Class + "."
	if username != "" {
		msg += " Login ID: " + username
	}
	redirectMsg(w, r, query("/students/view", "id", strconv.Itoa(id)), msg)
}

// StudentUpdate saves the edit form on the profile page (admin only)
func (s *Server) StudentUpdate(w http.ResponseWriter, r *http.Request) {
	st, problem := studentFromForm(r)
	id, ok := positiveInt(r.FormValue("id"))
	if !ok {
		redirectErr(w, r, "/students", "Invalid student.")
		return
	}
	back := query("/students/view", "id", strconv.Itoa(id))
	if problem != "" {
		redirectErr(w, r, back, problem)
		return
	}
	st.ID = id
	if err := db.UpdateStudent(st); err != nil {
		switch {
		case errors.Is(err, db.ErrNotFound):
			redirectErr(w, r, "/students", "That student no longer exists.")
		case db.IsUniqueViolation(err):
			redirectErr(w, r, back, fmt.Sprintf("Roll %d is already taken in class %s-%s.", st.RollNo, st.Class, st.Section))
		default:
			s.serverError(w, r, err)
		}
		return
	}
	redirectMsg(w, r, back, "Saved.")
}

// StudentDelete removes a student and all their records (admin only)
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

// ---------- teachers ----------

// TeachersPage lists teachers. students only see name + subject
func (s *Server) TeachersPage(w http.ResponseWriter, r *http.Request) {
	teachers, err := db.ListTeachers()
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	classOf, err := db.ClassTeacherMap()
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, "teachers.html", "Teachers", map[string]any{
		"Teachers": teachers, "Subjects": models.Subjects, "Designations": models.Designations, "ClassOf": classOf,
	})
}

func teacherFromForm(r *http.Request) (models.Teacher, string) {
	t := models.Teacher{}
	var ok1, ok2, ok3 bool
	t.Name, ok1 = text(r, "name", 100)
	t.Email, ok2 = text(r, "email", 100)
	t.Phone, ok3 = text(r, "phone", 20)
	t.Subject = r.FormValue("subject")
	t.Designation = r.FormValue("designation")
	if t.Designation == "" {
		t.Designation = "Assistant Teacher"
	}
	t.Email = strings.ToLower(t.Email)
	switch {
	case t.Name == "" || t.Email == "":
		return t, "Name and email are required."
	case !models.IsSubject(t.Subject):
		return t, "Pick the subject from the list."
	case !models.IsDesignation(t.Designation):
		return t, "Pick the designation from the list."
	case !(ok1 && ok2 && ok3):
		return t, "One of the fields is too long."
	}
	if _, err := mail.ParseAddress(t.Email); err != nil {
		return t, "Email address is not valid."
	}
	if t.Phone != "" && !looksLikePhone(t.Phone) {
		return t, "Phone can only have digits, spaces, + and -."
	}
	return t, ""
}

// TeacherCreate adds a teacher (+ login) (admin only)
func (s *Server) TeacherCreate(w http.ResponseWriter, r *http.Request) {
	t, problem := teacherFromForm(r)
	username, hash := "", ""
	if problem == "" {
		username, hash, problem = loginFromForm(r)
	}
	if problem != "" {
		redirectErr(w, r, "/teachers", problem)
		return
	}
	if err := db.CreateTeacher(t, username, hash); err != nil {
		if db.IsUniqueViolation(err) {
			msg := "Another teacher already uses " + t.Email + "."
			if db.ConstraintName(err) == "users_username_key" {
				msg = "Username " + username + " is already taken."
			}
			redirectErr(w, r, "/teachers", msg)
			return
		}
		s.serverError(w, r, err)
		return
	}
	msg := t.Name + " added."
	if username != "" {
		msg += " Login: " + username
	}
	redirectMsg(w, r, "/teachers", msg)
}

// TeacherUpdate edits a teacher (admin only)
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
	redirectMsg(w, r, "/teachers", t.Name+" saved.")
}

// TeacherDelete removes a teacher, their periods become empty (admin only)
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
	redirectMsg(w, r, "/teachers", "Teacher removed. Their periods in the timetable are now empty.")
}
