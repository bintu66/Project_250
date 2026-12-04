package handlers

import (
	"errors"
	"net/http"
	"strconv"

	"school-monitor/db"
	"school-monitor/middleware"
	"school-monitor/models"
)

// HomeworkPage lists assignments. Students only see their own class.
func (s *Server) HomeworkPage(w http.ResponseWriter, r *http.Request) {
	user := middleware.CurrentUser(r)
	class := r.URL.Query().Get("class")

	data := map[string]any{}
	if user.IsStudent() {
		student, err := db.StudentByID(user.StudentID)
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		class = student.Class
	} else {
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
		data["Classes"], data["Subjects"] = classes, subjects
	}

	list, err := db.ListAssignments(class, user.StudentID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	data["Assignments"], data["Class"] = list, class
	data["DefaultDue"] = s.todayDate().AddDate(0, 0, 7).Format("2006-01-02")
	s.render(w, r, "homework.html", "Homework", data)
}

// HomeworkDetail shows one assignment. Staff see every student's submission;
// a student sees only their own, and only for their own class.
func (s *Server) HomeworkDetail(w http.ResponseWriter, r *http.Request) {
	user := middleware.CurrentUser(r)
	id, ok := positiveInt(r.URL.Query().Get("id"))
	if !ok {
		s.NotFound(w, r)
		return
	}
	a, err := db.AssignmentByID(id)
	if errors.Is(err, db.ErrNotFound) {
		s.NotFound(w, r)
		return
	} else if err != nil {
		s.serverError(w, r, err)
		return
	}
	if user.IsStudent() {
		student, err := db.StudentByID(user.StudentID)
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		if student.Class != a.Class {
			s.Forbidden(w, r)
			return
		}
	}

	subs, err := db.Submissions(a, user.StudentID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	submitted, graded := 0, 0
	for _, x := range subs {
		if x.Status != "" {
			submitted++
		}
		if x.Status == "graded" {
			graded++
		}
	}
	s.render(w, r, "homework_detail.html", "Homework: "+a.Title, map[string]any{
		"Assignment": a, "Submissions": subs, "SubmittedCount": submitted, "GradedCount": graded,
		"IsOverdue": a.DueDate < s.Cfg.Today(),
	})
}

// HomeworkCreate adds an assignment (staff only).
func (s *Server) HomeworkCreate(w http.ResponseWriter, r *http.Request) {
	var a models.Assignment
	var ok1, ok2, ok3, ok4 bool
	a.Title, ok1 = text(r, "title", 150)
	a.Description, ok2 = text(r, "description", 2000)
	a.Class, ok3 = text(r, "class", 20)
	a.Subject, ok4 = text(r, "subject", 50)
	a.DueDate = r.FormValue("due_date")
	back := query("/homework", "class", a.Class)

	switch {
	case a.Title == "" || a.Class == "" || a.Subject == "":
		redirectErr(w, r, back, "Title, class and subject are required.")
		return
	case !(ok1 && ok2 && ok3 && ok4):
		redirectErr(w, r, back, "One of the fields is too long.")
		return
	}
	if _, ok := parseDate(a.DueDate); !ok || a.DueDate < s.Cfg.Today() {
		redirectErr(w, r, back, "Choose a due date from today onwards.")
		return
	}
	if err := db.CreateAssignment(a); err != nil {
		s.serverError(w, r, err)
		return
	}
	redirectMsg(w, r, back, "Homework \""+a.Title+"\" assigned to class "+a.Class+".")
}

// HomeworkSubmit saves the SIGNED-IN student's answer. The student ID comes
// from their account, never from the form, so nobody can submit as someone else.
func (s *Server) HomeworkSubmit(w http.ResponseWriter, r *http.Request) {
	user := middleware.CurrentUser(r)
	id, ok := positiveInt(r.FormValue("assignment_id"))
	if !ok {
		s.NotFound(w, r)
		return
	}
	back := "/homework/detail?id=" + strconv.Itoa(id)
	answer, okLen := text(r, "submission_text", 5000)
	if answer == "" || !okLen {
		redirectErr(w, r, back, "Write your answer (at most 5000 characters).")
		return
	}

	a, err := db.AssignmentByID(id)
	if errors.Is(err, db.ErrNotFound) {
		s.NotFound(w, r)
		return
	} else if err != nil {
		s.serverError(w, r, err)
		return
	}
	student, err := db.StudentByID(user.StudentID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if student.Class != a.Class {
		s.Forbidden(w, r)
		return
	}
	if a.DueDate < s.Cfg.Today() {
		redirectErr(w, r, back, "The due date has passed; submissions are closed.")
		return
	}
	if err := db.SubmitHomework(id, user.StudentID, answer); err != nil {
		s.serverError(w, r, err)
		return
	}
	redirectMsg(w, r, back, "Your answer was submitted.")
}

// HomeworkGrade records a grade for a submitted answer (staff only).
func (s *Server) HomeworkGrade(w http.ResponseWriter, r *http.Request) {
	id, ok1 := positiveInt(r.FormValue("assignment_id"))
	studentID, ok2 := positiveInt(r.FormValue("student_id"))
	if !ok1 || !ok2 {
		s.NotFound(w, r)
		return
	}
	back := "/homework/detail?id=" + strconv.Itoa(id)
	grade, okG := text(r, "grade", 10)
	feedback, okF := text(r, "feedback", 1000)
	if grade == "" || !okG || !okF {
		redirectErr(w, r, back, "Enter a grade (at most 10 characters) and feedback up to 1000 characters.")
		return
	}
	if err := db.GradeHomework(id, studentID, grade, feedback); errors.Is(err, db.ErrNotFound) {
		redirectErr(w, r, back, "This student has not submitted anything to grade yet.")
		return
	} else if err != nil {
		s.serverError(w, r, err)
		return
	}
	redirectMsg(w, r, back, "Grade saved.")
}

// HomeworkDelete removes an assignment and its submissions (staff only).
func (s *Server) HomeworkDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := positiveInt(r.FormValue("id"))
	if !ok {
		redirectErr(w, r, "/homework", "Invalid assignment.")
		return
	}
	if err := db.DeleteAssignment(id); errors.Is(err, db.ErrNotFound) {
		redirectErr(w, r, "/homework", "That assignment no longer exists.")
		return
	} else if err != nil {
		s.serverError(w, r, err)
		return
	}
	redirectMsg(w, r, "/homework", "Homework deleted.")
}
