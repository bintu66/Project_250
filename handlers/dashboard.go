package handlers

import (
	"net/http"

	"school-monitor/db"
	"school-monitor/middleware"
	"school-monitor/models"
	"school-monitor/services"
)

// Dashboard shows staff a school overview and students their own progress.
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
	report, err := db.RiskReport(today, s.Cfg.RiskWindowDays, 0)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	alerts, err := db.AbsenceAlerts(today, s.Cfg.AbsenceAlertStreak)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	trend, err := db.DailyRates(today.AddDate(0, 0, -13).Format("2006-01-02"), s.Cfg.Today())
	if err != nil {
		s.serverError(w, r, err)
		return
	}

	levels := map[string]int{}
	for _, row := range report {
		levels[row.Risk.Level]++
	}

	// The chart is drawn by charts.js from two JSON arrays.
	labels, rates := make([]string, len(trend)), make([]float64, len(trend))
	for i, d := range trend {
		labels[i], rates[i] = d.Date[5:], services.Round1(d.Rate) // "MM-DD"
	}

	data := map[string]any{
		"StudentCount": students, "TeacherCount": teachers,
		"TodayMarked": marked, "HasToday": marked > 0,
		"TodayRate": services.Percent(float64(attended), float64(marked)),
		"Report":    report,
		"Critical":  levels[services.LevelCritical], "Warning": levels[services.LevelWarning],
		"Alerts":      alerts,
		"AlertStreak": s.Cfg.AbsenceAlertStreak,
		"RiskWindow":  s.Cfg.RiskWindowDays,
		"TrendLabels": labels, "TrendRates": rates,
	}
	if user.IsTeacher() {
		duties, err := db.CoverDuties(user.TeacherID, s.Cfg.Today())
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		data["CoverDuties"] = duties
	}
	s.render(w, r, "dashboard.html", "Dashboard", data)
}

// studentDashboard shows a student only their OWN data (user.StudentID comes
// from the database via the verified token, never from the URL or a form).
func (s *Server) studentDashboard(w http.ResponseWriter, r *http.Request) {
	user := middleware.CurrentUser(r)
	student, err := db.StudentByID(user.StudentID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	report, err := db.RiskReport(s.todayDate(), s.Cfg.RiskWindowDays, user.StudentID)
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

	data := map[string]any{"Student": student, "Fees": fees, "Owed": owed, "Homework": todo, "RiskWindow": s.Cfg.RiskWindowDays}
	if len(report) == 1 {
		data["Risk"] = report[0].Risk
	}
	s.render(w, r, "dashboard_student.html", "My Dashboard", data)
}
