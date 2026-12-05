package handlers

import (
	"errors"
	"net/http"
	"strconv"

	"school-monitor/db"
	"school-monitor/middleware"
	"school-monitor/models"
)

// HomeworkPage lists homework. students only see their class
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
		// the subjects this user teaches in every class, the add form shows
		// only those. Mine says which homework they may delete
		byClass := map[string][]string{}
		mine := map[string]bool{}
		var myClasses []string
		for _, c := range models.Classes {
			subs, err := subjectsFor(user, c)
			if err != nil {
				s.serverError(w, r, err)
				return
			}
			if len(subs) > 0 {
				byClass[c] = subs
				myClasses = append(myClasses, c)
			}
			for _, subj := range subs {
				mine[c+"|"+subj] = true
			}
		}
		data["MyClasses"], data["SubjectsByClass"], data["Mine"] = myClasses, byClass, mine
		// tabs: a teacher only sees the classes they teach, one class at a time
		var err error
		if class, err = startClass(user, myClasses, class); err != nil {
			s.serverError(w, r, err)
			return
		}
		if class == "" { // teaches nothing yet: show nothing, not every class
			data["Class"], data["DefaultDue"] = "", ""
			s.render(w, r, "homework.html", "Homework", data)
			return
		}
	}

	list, err := db.ListAssignments(class, user.StudentID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	data["Assignments"], data["Class"] = list, class
	data["Give"] = r.URL.Query().Get("give") != "" // "Give homework" button opens the form
	data["DefaultDue"] = s.todayDate().AddDate(0, 0, 7).Format("2006-01-02")
	s.render(w, r, "homework.html", "Homework", data)
}

// HomeworkDetail: staff see every answer, a student only their own
// (and only for their class)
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

	canGrade := false
	if !user.IsStudent() {
		if canGrade, err = canTeach(user, a.Class, a.Subject); err != nil {
			s.serverError(w, r, err)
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
		"IsOverdue": a.DueDate < s.Cfg.Today(), "CanGrade": canGrade,
		"Grades": []string{"A+", "A", "A-", "B", "C", "D", "F"},
	})
}

func (s *Server) HomeworkCreate(w http.ResponseWriter, r *http.Request) {
	var a models.Assignment
	var ok1, ok2 bool
	a.Title, ok1 = text(r, "title", 150)
	a.Description, ok2 = text(r, "description", 2000)
	a.Class = r.FormValue("class")
	a.Subject = r.FormValue("subject")
	a.DueDate = r.FormValue("due_date")
	back := query("/homework", "class", a.Class, "give", "1") // on a mistake the form stays open

	switch {
	case a.Title == "":
		redirectErr(w, r, back, "Title is required.")
		return
	case !models.ClassHasSubject(a.Class, a.Subject):
		redirectErr(w, r, back, "Class "+a.Class+" does not have "+a.Subject+".")
		return
	case !s.mayTeach(w, r, a.Class, a.Subject):
		return
	case !(ok1 && ok2):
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
	redirectMsg(w, r, query("/homework", "class", a.Class), "Homework \""+a.Title+"\" assigned to class "+a.Class+".")
}

// HomeworkSubmit saves the answer of the LOGGED IN student. student id comes
// from the login not the form, so nobody can submit as someone else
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

// HomeworkGrade saves grade + comment
func (s *Server) HomeworkGrade(w http.ResponseWriter, r *http.Request) {
	id, ok1 := positiveInt(r.FormValue("assignment_id"))
	studentID, ok2 := positiveInt(r.FormValue("student_id"))
	if !ok1 || !ok2 {
		s.NotFound(w, r)
		return
	}
	back := "/homework/detail?id=" + strconv.Itoa(id)
	if !s.mayManageHomework(w, r, id) {
		return
	}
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

// HomeworkDelete removes it with all answers
func (s *Server) HomeworkDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := positiveInt(r.FormValue("id"))
	if !ok {
		redirectErr(w, r, "/homework", "Invalid assignment.")
		return
	}
	if !s.mayManageHomework(w, r, id) {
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

// mayTeach checks the user teaches that subject in that class.
// false = the answer was already sent
func (s *Server) mayTeach(w http.ResponseWriter, r *http.Request, class, subject string) bool {
	ok, err := canTeach(middleware.CurrentUser(r), class, subject)
	if err != nil {
		s.serverError(w, r, err)
		return false
	}
	if !ok {
		redirectErr(w, r, "/homework", "You do not teach "+subject+" in class "+class+".")
	}
	return ok
}

// mayManageHomework: only the teacher of that class subject (or admin) grades / deletes
func (s *Server) mayManageHomework(w http.ResponseWriter, r *http.Request, id int) bool {
	a, err := db.AssignmentByID(id)
	if errors.Is(err, db.ErrNotFound) {
		redirectErr(w, r, "/homework", "That homework no longer exists.")
		return false
	} else if err != nil {
		s.serverError(w, r, err)
		return false
	}
	return s.mayTeach(w, r, a.Class, a.Subject)
}
