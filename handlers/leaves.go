package handlers

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"school-monitor/db"
	"school-monitor/middleware"
	"school-monitor/models"
)

// LeavesPage lists the leave requests the user may see, with the apply form.
func (s *Server) LeavesPage(w http.ResponseWriter, r *http.Request) {
	user := middleware.CurrentUser(r)
	leaves, err := db.ListLeaves(user)
	if err != nil {
		s.serverError(w, r, err)
		return
	}

	// For approved teacher leaves, show how many lessons need cover.
	for i, l := range leaves {
		if l.IsTeacherLeave() && l.Status == "approved" {
			if leaves[i].LessonsToCover, err = db.LessonsOnDays(l.TeacherID, s.leaveDays(l)); err != nil {
				s.serverError(w, r, err)
				return
			}
		}
	}

	data := map[string]any{"Leaves": leaves, "MaxDays": s.Cfg.MaxLeaveDays}
	if user.IsAdmin() { // only admins file leave on someone else's behalf
		students, err := db.ListStudents("")
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		teachers, err := db.ListTeachers()
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		data["Students"], data["Teachers"] = students, teachers
	}
	s.render(w, r, "leaves.html", "Leave Requests", data)
}

// leaveDays returns the school days a leave covers.
func (s *Server) leaveDays(l models.Leave) []time.Time {
	start, _ := parseDate(l.StartDate)
	end, _ := parseDate(l.EndDate)
	return s.schoolDaysBetween(start, end, s.Cfg.MaxLeaveDays)
}

// LeaveApply files a leave request. Students and teachers always apply for
// THEMSELVES (taken from their account); only an admin may choose the person.
func (s *Server) LeaveApply(w http.ResponseWriter, r *http.Request) {
	user := middleware.CurrentUser(r)
	reason, okR := text(r, "reason", 500)
	startText, endText := r.FormValue("start_date"), r.FormValue("end_date")
	start, okS := parseDate(startText)
	end, okE := parseDate(endText)

	switch {
	case !okS || !okE:
		redirectErr(w, r, "/leaves", "Choose valid start and end dates.")
		return
	case end.Before(start):
		redirectErr(w, r, "/leaves", "The end date is before the start date.")
		return
	case reason == "" || !okR:
		redirectErr(w, r, "/leaves", "Give a reason (at most 500 characters).")
		return
	case len(s.schoolDaysBetween(start, end, s.Cfg.MaxLeaveDays+1)) > s.Cfg.MaxLeaveDays:
		redirectErr(w, r, "/leaves", fmt.Sprintf("A single request can cover at most %d school days.", s.Cfg.MaxLeaveDays))
		return
	case len(s.schoolDaysBetween(start, end, 1)) == 0:
		redirectErr(w, r, "/leaves", "Those dates contain no school days.")
		return
	}

	studentID, teacherID := user.StudentID, user.TeacherID
	if user.IsAdmin() {
		studentID, _ = positiveInt(r.FormValue("student_id"))
		teacherID, _ = positiveInt(r.FormValue("teacher_id"))
		if (studentID == 0) == (teacherID == 0) {
			redirectErr(w, r, "/leaves", "Choose either a student or a teacher.")
			return
		}
	}
	if err := db.CreateLeave(studentID, teacherID, startText, endText, reason); err != nil {
		s.serverError(w, r, err)
		return
	}
	redirectMsg(w, r, "/leaves", "Leave request submitted.")
}

// LeaveReview approves or rejects a pending request (staff).
// Teachers may review student leaves only; teacher leaves need an admin,
// and nobody reviews their own request.
func (s *Server) LeaveReview(w http.ResponseWriter, r *http.Request) {
	user := middleware.CurrentUser(r)
	id, ok := positiveInt(r.FormValue("id"))
	decision := r.FormValue("decision")
	if !ok || (decision != "approved" && decision != "rejected") {
		redirectErr(w, r, "/leaves", "Invalid decision.")
		return
	}
	l, err := db.LeaveByID(id)
	if errors.Is(err, db.ErrNotFound) {
		redirectErr(w, r, "/leaves", "That request no longer exists.")
		return
	} else if err != nil {
		s.serverError(w, r, err)
		return
	}
	if l.IsTeacherLeave() && !user.IsAdmin() || (l.TeacherID != 0 && l.TeacherID == user.TeacherID) {
		s.Forbidden(w, r)
		return
	}

	if err := db.ReviewLeave(l, decision, user.Username, s.leaveDays(l)); errors.Is(err, db.ErrNotFound) {
		redirectErr(w, r, "/leaves", "That request was already reviewed.")
		return
	} else if err != nil {
		s.serverError(w, r, err)
		return
	}

	if decision == "approved" && l.IsTeacherLeave() {
		redirectMsg(w, r, "/leaves/cover?id="+strconv.Itoa(l.ID), "Leave approved. Now arrange cover for "+l.ApplicantName+"'s lessons.")
		return
	}
	msg := "Leave " + decision + "."
	if decision == "approved" {
		msg = "Leave approved; those school days are marked excused."
	}
	redirectMsg(w, r, "/leaves", msg)
}

// ---------- Substitute (cover) planning: admin only ----------

// CoverPage lists the absent teacher's lessons with ranked substitutes.
func (s *Server) CoverPage(w http.ResponseWriter, r *http.Request) {
	l, ok := s.approvedTeacherLeave(w, r, r.URL.Query().Get("id"))
	if !ok {
		return
	}
	plan, err := db.CoverPlan(l, s.leaveDays(l))
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	covered := 0
	for _, item := range plan {
		if item.SubstituteID != 0 {
			covered++
		}
	}
	s.render(w, r, "cover.html", "Arrange Cover", map[string]any{"Leave": l, "Plan": plan, "Covered": covered})
}

// CoverAssign gives a lesson to a substitute. The choice is re-checked against
// a freshly calculated plan, so a stale page or a hand-made request cannot
// double-book anyone.
func (s *Server) CoverAssign(w http.ResponseWriter, r *http.Request) {
	l, ok := s.approvedTeacherLeave(w, r, r.FormValue("leave_id"))
	if !ok {
		return
	}
	back := "/leaves/cover?id=" + strconv.Itoa(l.ID)
	plan, err := db.CoverPlan(l, s.leaveDays(l))
	if err != nil {
		s.serverError(w, r, err)
		return
	}

	// "auto" fills uncovered lessons one at a time with the top-ranked
	// candidate, re-planning after each one so workloads stay up to date.
	if r.FormValue("auto") == "1" {
		assigned := 0
		for {
			next := -1
			for i, item := range plan {
				if item.SubstituteID == 0 && len(item.Candidates) > 0 {
					next = i
					break
				}
			}
			if next < 0 {
				break
			}
			item := plan[next]
			if err := db.AssignSubstitute(l.ID, item.Date, item.TimetableID, item.PeriodNo, item.Candidates[0].TeacherID); err != nil {
				s.serverError(w, r, err)
				return
			}
			assigned++
			if plan, err = db.CoverPlan(l, s.leaveDays(l)); err != nil {
				s.serverError(w, r, err)
				return
			}
		}
		redirectMsg(w, r, back, fmt.Sprintf("Assigned %d lesson(s) automatically.", assigned))
		return
	}

	ttID, ok1 := positiveInt(r.FormValue("timetable_id"))
	teacherID, ok2 := positiveInt(r.FormValue("teacher_id"))
	date := r.FormValue("date")
	if !ok1 || !ok2 {
		redirectErr(w, r, back, "Choose a teacher.")
		return
	}
	for _, item := range plan {
		if item.TimetableID != ttID || item.Date != date {
			continue
		}
		if item.SubstituteID != 0 {
			redirectErr(w, r, back, "That lesson is already covered.")
			return
		}
		for _, c := range item.Candidates {
			if c.TeacherID == teacherID {
				if err := db.AssignSubstitute(l.ID, date, ttID, item.PeriodNo, teacherID); err != nil {
					if db.IsUniqueViolation(err) {
						redirectErr(w, r, back, "That teacher was just booked for this period.")
						return
					}
					s.serverError(w, r, err)
					return
				}
				redirectMsg(w, r, back, c.Name+" will cover class "+item.Class+", period "+strconv.Itoa(item.PeriodNo)+" on "+date+".")
				return
			}
		}
		redirectErr(w, r, back, "That teacher is not free at this time.")
		return
	}
	redirectErr(w, r, back, "That lesson is not part of this leave.")
}

// CoverRemove cancels a cover assignment.
func (s *Server) CoverRemove(w http.ResponseWriter, r *http.Request) {
	l, ok := s.approvedTeacherLeave(w, r, r.FormValue("leave_id"))
	if !ok {
		return
	}
	back := "/leaves/cover?id=" + strconv.Itoa(l.ID)
	ttID, _ := positiveInt(r.FormValue("timetable_id"))
	if err := db.RemoveSubstitute(l.ID, r.FormValue("date"), ttID); errors.Is(err, db.ErrNotFound) {
		redirectErr(w, r, back, "That cover was already removed.")
		return
	} else if err != nil {
		s.serverError(w, r, err)
		return
	}
	redirectMsg(w, r, back, "Cover removed.")
}

// approvedTeacherLeave loads the leave named by idText and checks it is an
// approved teacher leave; otherwise it writes the response and returns false.
func (s *Server) approvedTeacherLeave(w http.ResponseWriter, r *http.Request, idText string) (models.Leave, bool) {
	id, ok := positiveInt(idText)
	if !ok {
		s.NotFound(w, r)
		return models.Leave{}, false
	}
	l, err := db.LeaveByID(id)
	if errors.Is(err, db.ErrNotFound) {
		s.NotFound(w, r)
		return l, false
	} else if err != nil {
		s.serverError(w, r, err)
		return l, false
	}
	if !l.IsTeacherLeave() || l.Status != "approved" {
		redirectErr(w, r, "/leaves", "Cover can only be arranged for an approved teacher leave.")
		return l, false
	}
	return l, true
}
