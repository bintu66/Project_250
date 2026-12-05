package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"school-monitor/db"
	"school-monitor/middleware"
	"school-monitor/models"
	"school-monitor/services"
)

// ---------- student: my attendance, check in, ask the teacher ----------

// checkInClosed gives why a student can't check in now ("" = open).
// demo mode is always open so it can be shown any time
func (s *Server) checkInClosed() string {
	if s.Cfg.DemoMode {
		return ""
	}
	if !s.Cfg.IsSchoolDay(s.todayDate()) {
		return "No school today."
	}
	now := s.Cfg.Now()
	if _, open := services.CheckInStatus(now); open {
		return ""
	}
	if now.Hour()*60+now.Minute() < services.CheckInFrom {
		return "Check-in opens at 7:00."
	}
	return "Check-in closed at 11:15. If you are in school, ask your class teacher below."
}

// MyAttendancePage: today + check in + last 30 days + my requests
func (s *Server) MyAttendancePage(w http.ResponseWriter, r *http.Request) {
	user := middleware.CurrentUser(r)
	st, err := db.StudentByID(user.StudentID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	today := s.Cfg.Today()
	status, method, err := db.DayOf(st.ID, today)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	face, finger, err := db.FaceAndFinger(st.ID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	window := s.Cfg.FlagWindowDays
	days, err := db.StudentDays(st.ID, s.todayDate().AddDate(0, 0, -(window-1)).Format("2006-01-02"))
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	counts := map[string]int{}
	for _, d := range days {
		counts[d.Status]++
	}
	came, counted := counts["present"]+counts["late"], counts["present"]+counts["late"]+counts["absent"]
	asks, err := db.MyRequests(st.ID, s.todayDate().AddDate(0, 0, -30).Format("2006-01-02"))
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	wouldBe, _ := services.CheckInStatus(s.Cfg.Now())
	_, classTeacher, err := db.ClassTeacher(st.Class)
	if err != nil {
		s.serverError(w, r, err)
		return
	}

	s.render(w, r, "my_attendance.html", "My attendance", map[string]any{
		"Student": st, "TodayStatus": status, "TodayMethod": models.MethodName(method),
		"CanCheckIn": status == "" || status == models.StatusAbsent, "Closed": s.checkInClosed(), "WouldBe": wouldBe,
		"HasFace": face != "", "HasFinger": finger != "", "FingerID": finger,
		"Days": days, "Counts": counts, "Rate": services.Percent(float64(came), float64(counted)), "HasRate": counted > 0,
		"WindowDays": window, "Asks": asks, "ClassTeacher": classTeacher,
		"AskMin": s.todayDate().AddDate(0, 0, -7).Format("2006-01-02"),
	})
}

// MySaveFace: the student saves their face once. after that only a teacher can remove it
func (s *Server) MySaveFace(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Signature []float64 `json:"signature"`
	}
	if err := readJSON(r, &body); err != nil || len(body.Signature) != services.FaceSize {
		writeJSON(w, http.StatusBadRequest, apiResponse{Error: "Start the camera first."})
		return
	}
	sig, _ := json.Marshal(body.Signature)
	err := db.SaveFaceOnce(middleware.CurrentUser(r).StudentID, string(sig))
	if errors.Is(err, db.ErrAlreadySaved) {
		writeJSON(w, http.StatusConflict, apiResponse{Error: "Your face is already saved. To save it again, ask your class teacher to remove the old one."})
		return
	} else if err != nil {
		s.apiError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, apiResponse{OK: true})
}

// MySaveFinger: same for the fingerprint of this device
func (s *Server) MySaveFinger(w http.ResponseWriter, r *http.Request) {
	var body struct {
		CredID string `json:"cred_id"`
	}
	if err := readJSON(r, &body); err != nil || !s.fingerOK(body.CredID) {
		writeJSON(w, http.StatusBadRequest, apiResponse{Error: "No fingerprint was read. This device needs a fingerprint reader."})
		return
	}
	err := db.SaveFingerOnce(middleware.CurrentUser(r).StudentID, body.CredID)
	if errors.Is(err, db.ErrAlreadySaved) {
		writeJSON(w, http.StatusConflict, apiResponse{Error: "Your fingerprint is already saved. To save it again, ask your class teacher to remove the old one."})
		return
	} else if err != nil {
		s.apiError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, apiResponse{OK: true})
}

// MyCheckIn: the server compares the face / fingerprint with the saved one,
// so a student can't check in as someone else
func (s *Server) MyCheckIn(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Method    string    `json:"method"`
		Signature []float64 `json:"signature"`
		CredID    string    `json:"cred_id"`
	}
	if err := readJSON(r, &body); err != nil || (body.Method != models.MethodFace && body.Method != models.MethodFinger) {
		writeJSON(w, http.StatusBadRequest, apiResponse{Error: "Invalid check-in request."})
		return
	}
	if why := s.checkInClosed(); why != "" {
		writeJSON(w, http.StatusConflict, apiResponse{Error: why})
		return
	}
	studentID := middleware.CurrentUser(r).StudentID
	face, finger, err := db.FaceAndFinger(studentID)
	if err != nil {
		s.apiError(w, r, err)
		return
	}
	switch body.Method {
	case models.MethodFace:
		var saved []float64
		if face == "" || json.Unmarshal([]byte(face), &saved) != nil {
			writeJSON(w, http.StatusConflict, apiResponse{Error: "Save your face first."})
			return
		}
		if score := services.FaceSimilarity(saved, body.Signature); score < services.FaceMatchMin {
			writeJSON(w, http.StatusForbidden, apiResponse{Error: "Face did not match (" + strconv.Itoa(int(score*100)) + "% alike). Try again facing the camera in good light, or ask your teacher."})
			return
		}
	case models.MethodFinger:
		if finger == "" {
			writeJSON(w, http.StatusConflict, apiResponse{Error: "Set up your fingerprint first."})
			return
		}
		if finger != body.CredID || !s.fingerOK(body.CredID) {
			writeJSON(w, http.StatusForbidden, apiResponse{Error: "This is not your saved fingerprint. Use the same device you saved it on."})
			return
		}
	}
	status, _ := services.CheckInStatus(s.Cfg.Now())
	now, method, err := db.CheckIn(studentID, s.Cfg.Today(), status, body.Method)
	if err != nil {
		s.apiError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, apiResponse{OK: true, Status: now, Method: models.MethodName(method)})
}

// MyAsk: "please mark me present" for today or up to 7 days back
func (s *Server) MyAsk(w http.ResponseWriter, r *http.Request) {
	const back = "/my-attendance"
	studentID := middleware.CurrentUser(r).StudentID
	date := r.FormValue("date")
	day, ok := parseDate(date)
	note, okNote := text(r, "note", 200)
	today := s.todayDate()
	switch {
	case !ok || day.After(today) || day.Before(today.AddDate(0, 0, -7)):
		redirectErr(w, r, back, "Pick today or a day in the last 7 days.")
		return
	case !okNote:
		redirectErr(w, r, back, "Keep the note under 200 characters.")
		return
	case !s.Cfg.IsSchoolDay(day) && !s.Cfg.DemoMode:
		redirectErr(w, r, back, "There was no school on "+date+".")
		return
	}
	status, _, err := db.DayOf(studentID, date)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	switch status {
	case models.StatusPresent, models.StatusLate:
		redirectErr(w, r, back, "You are already marked "+status+" on "+date+".")
		return
	case models.StatusExcused:
		redirectErr(w, r, back, "You were on leave on "+date+".")
		return
	}
	if err := db.AskPresent(studentID, date, note); db.IsUniqueViolation(err) {
		redirectErr(w, r, back, "You already asked for "+date+".")
		return
	} else if err != nil {
		s.serverError(w, r, err)
		return
	}
	redirectMsg(w, r, back, "Sent to your class teacher.")
}

// ---------- staff: class teacher / head teacher decide the requests ----------

// requestScope: which class's requests this user decides.
// admin = every class (""), class teacher = their class, others = none
func requestScope(u models.User) (class string, ok bool, err error) {
	if u.IsAdmin() {
		return "", true, nil
	}
	if u.TeacherID == 0 {
		return "", false, nil
	}
	class, err = db.ClassTeacherOf(u.TeacherID)
	return class, class != "", err
}

// attendanceTabs: the Requests tab (with the open count) is only for those who decide
func attendanceTabs(u models.User, data map[string]any) error {
	class, ok, err := requestScope(u)
	if err != nil || !ok {
		return err
	}
	n, err := db.PendingRequests(class)
	data["ShowRequests"], data["OpenAsks"] = true, n
	return err
}

// AttendanceRequestsPage lists open requests, then the ones of the last 7 days
func (s *Server) AttendanceRequestsPage(w http.ResponseWriter, r *http.Request) {
	user := middleware.CurrentUser(r)
	class, ok, err := requestScope(user)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if !ok {
		s.Forbidden(w, r)
		return
	}
	list, err := db.ClassRequests(class, s.todayDate().AddDate(0, 0, -7).Format("2006-01-02"))
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	data := map[string]any{"Requests": list, "ScopeClass": class}
	if err := attendanceTabs(user, data); err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, "attendance_requests.html", "Check-in requests", data)
}

// AttendanceRequestDecide: present / late writes the register, refused does not
func (s *Server) AttendanceRequestDecide(w http.ResponseWriter, r *http.Request) {
	const back = "/attendance/requests"
	user := middleware.CurrentUser(r)
	id, okID := positiveInt(r.FormValue("id"))
	decision := r.FormValue("decision")
	if !okID || (decision != "present" && decision != "late" && decision != "refused") {
		redirectErr(w, r, back, "Invalid decision.")
		return
	}
	req, err := db.RequestByID(id)
	if errors.Is(err, db.ErrNotFound) {
		redirectErr(w, r, back, "That request no longer exists.")
		return
	} else if err != nil {
		s.serverError(w, r, err)
		return
	}
	class, ok, err := requestScope(user)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if !ok || (class != "" && class != req.Class) {
		s.Forbidden(w, r) // only the class teacher of that class or the head teacher
		return
	}
	if err := db.DecideRequest(id, decision, user.Username); errors.Is(err, db.ErrNotFound) {
		redirectErr(w, r, back, "That request was already decided.")
		return
	} else if err != nil {
		s.serverError(w, r, err)
		return
	}
	msg := req.StudentName + " marked " + decision + " on " + req.Date + "."
	if decision == "refused" {
		msg = "Request of " + req.StudentName + " refused."
	}
	redirectMsg(w, r, back, msg)
}
