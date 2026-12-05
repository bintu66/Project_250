package handlers

import (
	"errors"
	"net/http"
	"sort"

	"school-monitor/db"
	"school-monitor/middleware"
	"school-monitor/models"
	"school-monitor/services"
)

// Dashboard = home page. staff get the school overview, students get their own page
func (s *Server) Dashboard(w http.ResponseWriter, r *http.Request) {
	user := middleware.CurrentUser(r)
	if user.IsStudent() {
		s.studentDashboard(w, r)
		return
	}

	today := s.todayDate()
	students, teachers, err := db.CountPeople()
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	marked, attended, err := db.DayCounts(s.Cfg.Today())
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	trend, err := db.DailyRates(today.AddDate(0, 0, -13).Format("2006-01-02"), s.Cfg.Today())
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	leaves, err := db.ListLeaves(user)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	notices, err := db.ListNotices("")
	if err != nil {
		s.serverError(w, r, err)
		return
	}

	// leave requests waiting for the head teacher
	pending := 0
	for _, l := range leaves {
		if l.Status == "pending" && user.IsAdmin() && l.TeacherID != user.TeacherID {
			pending++
		}
	}
	if len(notices) > 3 {
		notices = notices[:3]
	}

	// charts.js draws the chart from these two arrays
	labels, rates := make([]string, len(trend)), make([]float64, len(trend))
	for i, d := range trend {
		labels[i], rates[i] = d.Date[5:], services.Round1(d.Rate) // "MM-DD"
	}

	data := map[string]any{
		"StudentCount": students, "TeacherCount": teachers,
		"TodayMarked": marked, "HasToday": marked > 0,
		"TodayRate":    services.Percent(float64(attended), float64(marked)),
		"PendingLeave": pending,
		"Notices":      notices,
		"TrendLabels":  labels, "TrendRates": rates,
	}
	if user.IsAdmin() {
		requests, err := db.PasswordRequests()
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		data["PasswordRequests"] = len(requests)
	}
	if user.TeacherID != 0 {
		// a teacher (or the head teacher) sees their own classes today + cover duties
		duties, err := db.CoverDuties(user.TeacherID, s.Cfg.Today())
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		routine, err := db.TeacherTimetable(user.TeacherID)
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		var mine []models.TeacherSlot
		for _, sl := range routine {
			if sl.Day == today.Format("Mon") {
				mine = append(mine, sl)
			}
		}
		sort.Slice(mine, func(i, j int) bool { return mine[i].PeriodNo < mine[j].PeriodNo })
		myClass, err := db.ClassTeacherOf(user.TeacherID)
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		data["CoverDuties"], data["MyToday"], data["MyClass"] = duties, mine, myClass
		data["IsSchoolDay"] = s.Cfg.IsSchoolDay(today)
		if myClass != "" {
			size, marked, came, err := db.ClassDayCounts(myClass, s.Cfg.Today())
			if err != nil {
				s.serverError(w, r, err)
				return
			}
			data["MyClassSize"], data["MyClassMarked"], data["MyClassCame"] = size, marked, came
		}
	}
	// class teacher / head teacher: students asking to be marked present
	if err := attendanceTabs(user, data); err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, "dashboard.html", "Dashboard", data)
}

// studentDashboard: a student only sees their own data.
// StudentID comes from the login token, never from the url
func (s *Server) studentDashboard(w http.ResponseWriter, r *http.Request) {
	user := middleware.CurrentUser(r)
	student, err := db.StudentByID(user.StudentID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	in, err := db.StudentFlagInput(student.ID, s.todayDate(), s.Cfg.FlagWindowDays)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	fees, err := db.ListFees(user.StudentID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	homework, err := db.ListAssignments(student.Class, user.StudentID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}

	var owed float64
	for _, f := range fees {
		owed += f.Due()
	}
	var todo []models.Assignment
	for _, a := range homework {
		if a.MyStatus == "" && a.DueDate >= s.Cfg.Today() {
			todo = append(todo, a)
		}
	}

	todayStatus, _, err := db.DayOf(student.ID, s.Cfg.Today())
	if err != nil {
		s.serverError(w, r, err)
		return
	}

	s.render(w, r, "dashboard_student.html", "My Dashboard", map[string]any{
		"Student": student, "Fees": fees, "Owed": owed, "Homework": todo,
		"Progress":     services.CheckStudent(in, s.Cfg.FlagAbsentDays),
		"WindowDays":   s.Cfg.FlagWindowDays,
		"NeedsCheckIn": todayStatus == "" && s.checkInClosed() == "",
	})
}

// StudentProfile is one student's page for staff: details, numbers and flags
func (s *Server) StudentProfile(w http.ResponseWriter, r *http.Request) {
	id, ok := positiveInt(r.URL.Query().Get("id"))
	if !ok {
		s.NotFound(w, r)
		return
	}
	student, err := db.StudentByID(id)
	if errors.Is(err, db.ErrNotFound) {
		s.NotFound(w, r)
		return
	} else if err != nil {
		s.serverError(w, r, err)
		return
	}
	in, err := db.StudentFlagInput(id, s.todayDate(), s.Cfg.FlagWindowDays)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	fees, err := db.ListFees(id)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	var owed float64
	for _, f := range fees {
		owed += f.Due()
	}
	username, err := db.UsernameOfStudent(id)
	if err != nil {
		s.serverError(w, r, err)
		return
	}

	// marks table: one row per subject of the class, one column per exam
	grid, err := db.StudentMarkGrid(id)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	type markCell struct {
		Has     bool
		Percent float64
		Passed  bool
	}
	type subjectRow struct {
		Subject string
		Exams   []markCell
	}
	var subjects []subjectRow
	for _, subj := range models.SubjectsFor(student.Class) {
		row := subjectRow{Subject: subj}
		for _, exam := range models.ExamTypes {
			pct, has := grid[subj][exam]
			row.Exams = append(row.Exams, markCell{has, pct, pct >= services.PassMark})
		}
		subjects = append(subjects, row)
	}
	_, classTeacher, err := db.ClassTeacher(student.Class)
	if err != nil {
		s.serverError(w, r, err)
		return
	}

	s.render(w, r, "student_profile.html", student.Name, map[string]any{
		"Student": student, "Progress": services.CheckStudent(in, s.Cfg.FlagAbsentDays),
		"SubjectRows": subjects, "Owed": owed, "Username": username,
		"WindowDays": s.Cfg.FlagWindowDays,
		"Classes":    models.Classes, "Sections": models.Sections, "ExamTypes": models.ExamTypes,
		"BloodGroups": models.BloodGroups, "Genders": []string{"Male", "Female"}, "ClassTeacherName": classTeacher,
	})
}
