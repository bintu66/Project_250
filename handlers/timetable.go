package handlers

import (
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"school-monitor/db"
	"school-monitor/middleware"
	"school-monitor/models"
	"school-monitor/services"
)

// TimetablePage shows the routine of a class, or of one teacher.
// ?class=7 or ?teacher=3 (view=class:7 / teacher:3 also works).
// students only see their own class. admins (head teacher too) open the class
// routine where they can make and change it, teachers open their own routine first
func (s *Server) TimetablePage(w http.ResponseWriter, r *http.Request) {
	user := middleware.CurrentUser(r)
	q := r.URL.Query()
	class, teacherID := q.Get("class"), 0
	if kind, val, ok := strings.Cut(q.Get("view"), ":"); ok {
		if kind == "class" {
			class = val
		} else if kind == "teacher" {
			teacherID, _ = positiveInt(val)
		}
	}
	if id, ok := positiveInt(q.Get("teacher")); ok {
		teacherID = id
	}

	if user.IsStudent() {
		student, err := db.StudentByID(user.StudentID)
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		class, teacherID = student.Class, 0
	} else if !models.IsClass(class) && teacherID == 0 {
		if user.TeacherID != 0 && !user.IsAdmin() {
			teacherID = user.TeacherID // a teacher first sees their own routine
		} else {
			var err error
			if class, err = startClass(user, models.Classes, ""); err != nil {
				s.serverError(w, r, err)
				return
			}
		}
	}

	data := map[string]any{"Days": s.Cfg.SchoolDays, "Classes": models.Classes, "MyTeacherID": user.TeacherID}
	if !user.IsStudent() {
		teachers, err := db.ListTeachers()
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		data["Teachers"] = teachers
	}

	if teacherID != 0 && !user.IsStudent() {
		if !s.teacherRoutine(w, r, teacherID, data) {
			return
		}
		s.render(w, r, "timetable.html", "Routine", data)
		return
	}
	if !models.IsClass(class) {
		class = "1"
	}
	if !s.classRoutine(w, r, class, user.IsAdmin(), data) {
		return
	}
	s.render(w, r, "timetable.html", "Routine", data)
}

// classRoutine fills data for one class. false = error already shown
func (s *Server) classRoutine(w http.ResponseWriter, r *http.Request, class string, isAdmin bool, data map[string]any) bool {
	slots, err := db.ClassTimetable(class)
	if err != nil {
		s.serverError(w, r, err)
		return false
	}
	grid := make(map[string]map[int]models.TimetableSlot)
	for _, d := range s.Cfg.SchoolDays {
		grid[d] = make(map[int]models.TimetableSlot)
	}
	for _, sl := range slots {
		if grid[sl.Day] != nil {
			grid[sl.Day][sl.PeriodNo] = sl
		}
	}
	_, classTeacher, err := db.ClassTeacher(class)
	if err != nil {
		s.serverError(w, r, err)
		return false
	}
	plan, err := db.ClassSubjects(class)
	if err != nil {
		s.serverError(w, r, err)
		return false
	}
	perDay := models.PeriodsPerDay(class)
	data["Class"], data["View"] = class, "class:"+class
	data["Grid"], data["HasSchedule"] = grid, len(slots) > 0
	data["Periods"] = services.PeriodsUpTo(perDay)
	data["ClassTeacherName"], data["Plan"] = classTeacher, plan
	data["Slots"] = perDay * len(s.Cfg.SchoolDays)

	if isAdmin {
		loads, err := db.TeacherLoads()
		if err != nil {
			s.serverError(w, r, err)
			return false
		}
		classTeacherID, _, err := db.ClassTeacher(class)
		if err != nil {
			s.serverError(w, r, err)
			return false
		}
		total := 0
		for _, c := range plan {
			total += c.Periods
		}
		data["Loads"], data["ClassTeacherID"], data["PlanTotal"] = loads, classTeacherID, total
	}
	return true
}

// teacherRoutine fills data for one teacher's own week
func (s *Server) teacherRoutine(w http.ResponseWriter, r *http.Request, teacherID int, data map[string]any) bool {
	var teacher models.Teacher
	for _, t := range data["Teachers"].([]models.Teacher) {
		if t.ID == teacherID {
			teacher = t
		}
	}
	if teacher.ID == 0 {
		s.NotFound(w, r)
		return false
	}
	slots, err := db.TeacherTimetable(teacherID)
	if err != nil {
		s.serverError(w, r, err)
		return false
	}
	grid := make(map[string]map[int]models.TeacherSlot)
	for _, d := range s.Cfg.SchoolDays {
		grid[d] = make(map[int]models.TeacherSlot)
	}
	for _, sl := range slots {
		if grid[sl.Day] != nil {
			grid[sl.Day][sl.PeriodNo] = sl
		}
	}
	classOf, err := db.ClassTeacherOf(teacherID)
	if err != nil {
		s.serverError(w, r, err)
		return false
	}
	data["Teacher"], data["View"] = teacher, "teacher:"+strconv.Itoa(teacherID)
	data["TeacherGrid"], data["PeriodCount"] = grid, len(slots)
	data["Periods"], data["ClassTeacherOf"] = services.Periods, classOf
	return true
}

// TimetablePlan saves who teaches what in a class + periods a week (admin)
func (s *Server) TimetablePlan(w http.ResponseWriter, r *http.Request) {
	class := r.FormValue("class")
	back := query("/timetable", "class", class)
	if !models.IsClass(class) {
		redirectErr(w, r, "/timetable", "Pick a class from the list.")
		return
	}
	teachers, err := db.ListTeachers()
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	known := map[int]bool{}
	for _, t := range teachers {
		known[t.ID] = true
	}
	var plan []models.ClassSubject
	total := 0
	for _, subj := range models.SubjectsFor(class) {
		tid, _ := positiveInt(r.FormValue("t_" + subj))
		periods, err := strconv.Atoi(r.FormValue("p_" + subj))
		if err != nil || periods < 0 || periods > 12 {
			redirectErr(w, r, back, subj+": periods a week must be 0 to 12.")
			return
		}
		if tid != 0 && !known[tid] {
			redirectErr(w, r, back, "Pick the teachers from the list.")
			return
		}
		total += periods
		plan = append(plan, models.ClassSubject{Subject: subj, TeacherID: tid, Periods: periods})
	}
	if slots := models.PeriodsPerDay(class) * len(s.Cfg.SchoolDays); total > slots {
		redirectErr(w, r, back, fmt.Sprintf("That is %d periods, but class %s only has %d in a week.", total, class, slots))
		return
	}
	classTeacher, _ := positiveInt(r.FormValue("class_teacher"))
	if classTeacher != 0 && !known[classTeacher] {
		classTeacher = 0
	}
	if err := db.SaveClassPlan(class, plan, classTeacher); err != nil {
		s.serverError(w, r, err)
		return
	}
	redirectMsg(w, r, back, "Saved. Press \"Make routine\" to use it.")
}

// TimetableGenerate makes the routine of one class from its plan (admin)
func (s *Server) TimetableGenerate(w http.ResponseWriter, r *http.Request) {
	class := r.FormValue("class")
	back := query("/timetable", "class", class)
	if !models.IsClass(class) {
		redirectErr(w, r, "/timetable", "Pick a class from the list.")
		return
	}
	busy, err := db.BusyInOtherClasses(class)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	missing, err := db.MakeClassRoutine(class, s.Cfg.SchoolDays, busy)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if len(missing) > 0 {
		redirectErr(w, r, back, "Routine made, but some periods did not fit because the teacher is busy in other classes: "+
			missingText(missing)+". Change the teacher or put them in by hand.")
		return
	}
	redirectMsg(w, r, back, "Routine of class "+class+" made. No teacher is in two classes at once.")
}

// TimetableGenerateAll makes every class again (admin)
func (s *Server) TimetableGenerateAll(w http.ResponseWriter, r *http.Request) {
	missing, err := db.MakeAllRoutines(s.Cfg.SchoolDays)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if len(missing) > 0 {
		var parts []string
		for _, class := range models.Classes {
			if m := missing[class]; m != nil {
				parts = append(parts, "class "+class+" ("+missingText(m)+")")
			}
		}
		redirectErr(w, r, "/timetable", "Routines made, but some periods did not fit: "+strings.Join(parts, ", ")+".")
		return
	}
	redirectMsg(w, r, "/timetable", "Routines of all classes made.")
}

// missingText: "Physics 2, ICT 1"
func missingText(m map[string]int) string {
	var parts []string
	for subj, n := range m {
		parts = append(parts, fmt.Sprintf("%s %d", subj, n))
	}
	sort.Strings(parts)
	return strings.Join(parts, ", ")
}

// TimetableSetPeriod changes one period by hand (admin)
func (s *Server) TimetableSetPeriod(w http.ResponseWriter, r *http.Request) {
	class, day, subject := r.FormValue("class"), r.FormValue("day"), r.FormValue("subject")
	period, _ := positiveInt(r.FormValue("period"))
	back := query("/timetable", "class", class)
	validDay := false
	for _, d := range s.Cfg.SchoolDays {
		validDay = validDay || d == day
	}
	if !models.IsClass(class) || !validDay || period > models.PeriodsPerDay(class) || period == 0 {
		redirectErr(w, r, back, "Invalid period.")
		return
	}
	teacherID := 0
	if subject != "" {
		plan, err := db.ClassSubjects(class)
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		found := false
		for _, c := range plan {
			if c.Subject == subject {
				found, teacherID = true, c.TeacherID
			}
		}
		if !found {
			redirectErr(w, r, back, "Class "+class+" has no "+subject+".")
			return
		}
	}
	clash, err := db.SetPeriod(class, day, period, subject, teacherID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if clash != "" {
		redirectErr(w, r, back, fmt.Sprintf("Not saved: the %s teacher already has class %s on %s period %d.", subject, clash, day, period))
		return
	}
	redirectMsg(w, r, back, fmt.Sprintf("%s period %d saved.", day, period))
}

func (s *Server) TimetableClear(w http.ResponseWriter, r *http.Request) {
	class := r.FormValue("class")
	if !models.IsClass(class) {
		redirectErr(w, r, "/timetable", "Pick a class from the list.")
		return
	}
	if err := db.ClearClassTimetable(class); err != nil {
		s.serverError(w, r, err)
		return
	}
	redirectMsg(w, r, query("/timetable", "class", class), "Routine cleared.")
}
