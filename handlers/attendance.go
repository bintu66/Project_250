package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"school-monitor/db"
	"school-monitor/middleware"
	"school-monitor/models"
	"school-monitor/services"
)

// AttendancePage: the register of a class for a date + totals for a date range.
// a teacher gets the classes they teach, their own class first
func (s *Server) AttendancePage(w http.ResponseWriter, r *http.Request) {
	user := middleware.CurrentUser(r)
	q := r.URL.Query()
	classes, err := classesFor(user)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if len(classes) == 0 {
		s.render(w, r, "attendance_manual.html", "Attendance", map[string]any{"Classes": classes})
		return
	}
	class, err := startClass(user, classes, q.Get("class"))
	if err != nil {
		s.serverError(w, r, err)
		return
	}

	date := q.Get("date")
	day, ok := parseDate(date)
	if !ok {
		day, date = s.todayDate(), s.Cfg.Today()
	}
	from, to := q.Get("from"), q.Get("to")
	if _, ok := parseDate(to); !ok {
		to = date
	}
	if _, ok := parseDate(from); !ok {
		from = day.AddDate(0, 0, -29).Format("2006-01-02")
	}
	if from > to {
		from, to = to, from
	}

	sheet, err := db.AttendanceSheet(class, date)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	summary, err := db.AttendanceSummary(class, from, to)
	if err != nil {
		s.serverError(w, r, err)
		return
	}

	counts := map[string]int{}
	for _, row := range sheet {
		counts[row.Status]++
	}
	data := map[string]any{
		"Classes": classes, "Class": class, "Date": date, "From": from, "To": to,
		"Sheet": sheet, "Summary": summary, "Counts": counts,
		"IsFuture":    date > s.Cfg.Today(),
		"IsSchoolDay": s.Cfg.IsSchoolDay(day),
	}
	if err := attendanceTabs(user, data); err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, "attendance_manual.html", "Attendance", data)
}

// AttendanceSave saves the whole register in one go
func (s *Server) AttendanceSave(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		redirectErr(w, r, "/attendance", "The form could not be read.")
		return
	}
	class, date := r.FormValue("class"), r.FormValue("date")
	back := query("/attendance", "class", class, "date", date)
	classes, err := classesFor(middleware.CurrentUser(r))
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if !slices.Contains(classes, class) {
		redirectErr(w, r, "/attendance", "You can only take attendance of the classes you teach.")
		return
	}
	inClass, err := db.StudentIDsInClass(class)
	if err != nil {
		s.serverError(w, r, err)
		return
	}

	if _, ok := parseDate(date); !ok {
		redirectErr(w, r, "/attendance", "Choose a valid date.")
		return
	}
	if date > s.Cfg.Today() {
		redirectErr(w, r, back, "Attendance cannot be recorded for a future date.")
		return
	}

	statuses := make(map[int]string)
	for key, values := range r.Form {
		idText, isStatus := strings.CutPrefix(key, "status_")
		if !isStatus {
			continue
		}
		id, ok := positiveInt(idText)
		if !ok || len(values) != 1 || !models.IsValidAttendanceStatus(values[0]) || !inClass[id] {
			redirectErr(w, r, back, "The sheet contained an invalid status; nothing was saved.")
			return
		}
		statuses[id] = values[0]
	}
	if len(statuses) == 0 {
		redirectErr(w, r, back, "Mark at least one student.")
		return
	}
	if err := db.SaveAttendance(date, "manual", statuses); err != nil {
		s.serverError(w, r, err)
		return
	}
	redirectMsg(w, r, back, "Attendance saved for "+strconv.Itoa(len(statuses))+" students.")
}

// ---------- face / fingerprint pages (a classroom device, run by the teacher) ----------

func (s *Server) CameraPage(w http.ResponseWriter, r *http.Request) {
	s.attendanceModePage(w, r, "attendance_camera.html", "Face check-in")
}

func (s *Server) BiometricPage(w http.ResponseWriter, r *http.Request) {
	s.attendanceModePage(w, r, "attendance_biometric.html", "Fingerprint check-in")
}

// attendanceModePage: one class at a time, only classes the teacher may mark
func (s *Server) attendanceModePage(w http.ResponseWriter, r *http.Request, page, title string) {
	user := middleware.CurrentUser(r)
	classes, err := classesFor(user)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	class, err := startClass(user, classes, r.URL.Query().Get("class"))
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	data := map[string]any{"Classes": classes, "Class": class}
	if err := attendanceTabs(user, data); err != nil {
		s.serverError(w, r, err)
		return
	}
	if class == "" {
		s.render(w, r, page, title, data)
		return
	}
	roster, err := db.Roster(class, s.Cfg.Today())
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	faces, creds := 0, 0
	for _, e := range roster {
		if e.FaceSignature != "" {
			faces++
		}
		if e.WebAuthnCredID != "" {
			creds++
		}
	}
	// Roster goes to js as json, html/template makes it safe inside <script type="application/json">
	data["Roster"], data["FaceCount"], data["CredCount"] = roster, faces, creds
	s.render(w, r, page, title, data)
}

// json we send back to the camera / fingerprint js
type apiResponse struct {
	OK      bool   `json:"ok"`
	Error   string `json:"error,omitempty"`
	Student string `json:"student,omitempty"`
	Status  string `json:"status,omitempty"`
	Method  string `json:"method,omitempty"`
}

func writeJSON(w http.ResponseWriter, status int, v apiResponse) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

// readJSON reads a small json body (max 64 KB)
func readJSON(r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(nil, r.Body, 64<<10)
	return json.NewDecoder(r.Body).Decode(v)
}

// studentForStaff: the student, if this teacher may mark their class
func studentForStaff(u models.User, id int) (models.Student, bool, error) {
	st, err := db.StudentByID(id)
	if errors.Is(err, db.ErrNotFound) {
		return st, false, nil
	} else if err != nil {
		return st, false, err
	}
	classes, err := classesFor(u)
	return st, slices.Contains(classes, st.Class), err
}

// simulated fingerprints (computer has no reader) only work in demo mode
func (s *Server) fingerOK(credID string) bool {
	return credID != "" && len(credID) <= 1024 && (s.Cfg.DemoMode || !strings.HasPrefix(credID, "simulated-"))
}

// EnrollFace saves the face of a student (teacher can replace it)
func (s *Server) EnrollFace(w http.ResponseWriter, r *http.Request) {
	var body struct {
		StudentID int       `json:"student_id"`
		Signature []float64 `json:"signature"`
	}
	if err := readJSON(r, &body); err != nil || body.StudentID <= 0 || len(body.Signature) != services.FaceSize {
		writeJSON(w, http.StatusBadRequest, apiResponse{Error: "Choose a student and start the camera first."})
		return
	}
	st, ok, err := studentForStaff(middleware.CurrentUser(r), body.StudentID)
	if err != nil {
		s.apiError(w, r, err)
		return
	} else if !ok {
		writeJSON(w, http.StatusForbidden, apiResponse{Error: "You can only do this for your own classes."})
		return
	}
	sig, _ := json.Marshal(body.Signature)
	if err := db.SetFaceSignature(st.ID, string(sig)); err != nil {
		s.apiError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, apiResponse{OK: true, Student: st.Name})
}

// EnrollBiometric saves the fingerprint (webauthn credential id)
func (s *Server) EnrollBiometric(w http.ResponseWriter, r *http.Request) {
	var body struct {
		StudentID int    `json:"student_id"`
		CredID    string `json:"cred_id"`
	}
	if err := readJSON(r, &body); err != nil || body.StudentID <= 0 || !s.fingerOK(body.CredID) {
		writeJSON(w, http.StatusBadRequest, apiResponse{Error: "No fingerprint was read. This device needs a fingerprint reader."})
		return
	}
	st, ok, err := studentForStaff(middleware.CurrentUser(r), body.StudentID)
	if err != nil {
		s.apiError(w, r, err)
		return
	} else if !ok {
		writeJSON(w, http.StatusForbidden, apiResponse{Error: "You can only do this for your own classes."})
		return
	}
	if err := db.SetWebAuthnCredential(st.ID, body.CredID); err != nil {
		s.apiError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, apiResponse{OK: true, Student: st.Name})
}

// CheckIn on the classroom device: present before 9:00, late after.
// a day already marked present / late / leave is not changed
func (s *Server) CheckIn(w http.ResponseWriter, r *http.Request) {
	var body struct {
		StudentID int    `json:"student_id"`
		Method    string `json:"method"`
		CredID    string `json:"cred_id"`
	}
	if err := readJSON(r, &body); err != nil || body.StudentID <= 0 || (body.Method != models.MethodFace && body.Method != models.MethodFinger) {
		writeJSON(w, http.StatusBadRequest, apiResponse{Error: "Invalid check-in request."})
		return
	}
	st, ok, err := studentForStaff(middleware.CurrentUser(r), body.StudentID)
	if err != nil {
		s.apiError(w, r, err)
		return
	} else if !ok {
		writeJSON(w, http.StatusForbidden, apiResponse{Error: "You can only do this for your own classes."})
		return
	}
	if body.Method == models.MethodFinger {
		_, stored, err := db.FaceAndFinger(st.ID)
		if err != nil {
			s.apiError(w, r, err)
			return
		}
		if stored == "" || stored != body.CredID || !s.fingerOK(body.CredID) {
			writeJSON(w, http.StatusForbidden, apiResponse{Error: "This fingerprint is not saved for " + st.Name + "."})
			return
		}
	}
	status, _ := services.CheckInStatus(s.Cfg.Now())
	now, method, err := db.CheckIn(st.ID, s.Cfg.Today(), status, body.Method)
	if err != nil {
		s.apiError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, apiResponse{OK: true, Student: st.Name, Status: now, Method: models.MethodName(method)})
}

// FaceRemove / FingerRemove: teacher removes a saved one so it can be saved again
func (s *Server) FaceRemove(w http.ResponseWriter, r *http.Request) {
	s.removeSaved(w, r, "/attendance/camera", db.ClearFace, "Face removed")
}

func (s *Server) FingerRemove(w http.ResponseWriter, r *http.Request) {
	s.removeSaved(w, r, "/attendance/biometric", db.ClearFinger, "Fingerprint removed")
}

func (s *Server) removeSaved(w http.ResponseWriter, r *http.Request, page string, clear func(int) error, msg string) {
	id, _ := positiveInt(r.FormValue("student_id"))
	back := query(page, "class", r.FormValue("class"))
	st, ok, err := studentForStaff(middleware.CurrentUser(r), id)
	if err != nil {
		s.serverError(w, r, err)
		return
	} else if !ok {
		s.Forbidden(w, r)
		return
	}
	if err := clear(st.ID); err != nil {
		s.serverError(w, r, err)
		return
	}
	redirectMsg(w, r, back, msg+" for "+st.Name+". It can be saved again now.")
}

func (s *Server) apiError(w http.ResponseWriter, r *http.Request, err error) {
	logError(r, err)
	writeJSON(w, http.StatusInternalServerError, apiResponse{Error: "Server error, please try again."})
}
