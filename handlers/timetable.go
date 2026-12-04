package handlers

import (
	"net/http"

	"school-monitor/db"
	"school-monitor/middleware"
	"school-monitor/models"
	"school-monitor/services"
)

// TimetablePage shows a class's weekly routine. Students see their own class.
func (s *Server) TimetablePage(w http.ResponseWriter, r *http.Request) {
	user := middleware.CurrentUser(r)
	classes, err := db.Classes()
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	class := r.URL.Query().Get("class")
	if user.IsStudent() {
		student, err := db.StudentByID(user.StudentID)
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		class = student.Class
	}
	if class == "" && len(classes) > 0 {
		class = classes[0]
	}

	slots, err := db.ClassTimetable(class)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	// grid[day][period] makes the template a simple table of rows and columns.
	grid := make(map[string]map[int]models.TimetableSlot)
	for _, d := range s.Cfg.SchoolDays {
		grid[d] = make(map[int]models.TimetableSlot)
	}
	for _, sl := range slots {
		if grid[sl.Day] != nil {
			grid[sl.Day][sl.PeriodNo] = sl
		}
	}
	s.render(w, r, "timetable.html", "Timetable", map[string]any{
		"Classes": classes, "Class": class, "Days": s.Cfg.SchoolDays, "Periods": services.Periods,
		"Grid": grid, "HasSchedule": len(slots) > 0, "MyTeacherID": user.TeacherID,
	})
}

// TimetableGenerate builds a clash-free routine for a class (admin only).
func (s *Server) TimetableGenerate(w http.ResponseWriter, r *http.Request) {
	class := r.FormValue("class")
	back := query("/timetable", "class", class)
	classes, err := db.Classes()
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if !contains(classes, class) {
		redirectErr(w, r, back, "Choose a class that has students.")
		return
	}
	teachers, err := db.TeacherInfos()
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if len(teachers) == 0 {
		redirectErr(w, r, back, "Add teachers first: the timetable is built from their subjects.")
		return
	}
	busy, err := db.BusyInOtherClasses(class)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	week := services.BuildWeek(class, s.Cfg.SchoolDays, teachers, busy)
	if err := db.ReplaceClassTimetable(class, week); err != nil {
		s.serverError(w, r, err)
		return
	}
	free := 0
	for _, sl := range week {
		if sl.TeacherID == 0 {
			free++
		}
	}
	msg := "Timetable generated with no teacher clashes."
	if free > 0 {
		msg += " Some periods are self-study because every teacher was busy then."
	}
	redirectMsg(w, r, back, msg)
}

// TimetableClear deletes a class's routine (admin only).
func (s *Server) TimetableClear(w http.ResponseWriter, r *http.Request) {
	class := r.FormValue("class")
	if err := db.ClearClassTimetable(class); err != nil {
		s.serverError(w, r, err)
		return
	}
	redirectMsg(w, r, query("/timetable", "class", class), "Timetable cleared.")
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}
