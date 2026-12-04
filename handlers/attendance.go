package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"school-monitor/db"
	"school-monitor/models"
)

// AttendancePage shows the manual roll-call sheet for a class and date,
// plus a per-student summary over a date range (staff only).
func (s *Server) AttendancePage(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	classes, err := db.Classes()
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	class := q.Get("class")
	if class == "" && len(classes) > 0 {
		class = classes[0]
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
	s.render(w, r, "attendance_manual.html", "Attendance", map[string]any{
		"Classes": classes, "Class": class, "Date": date, "From": from, "To": to,
		"Sheet": sheet, "Summary": summary, "Counts": counts,
		"IsFuture":    date > s.Cfg.Today(),
		"IsSchoolDay": s.Cfg.IsSchoolDay(day),
	})
}

// AttendanceSave stores the whole sheet at once (staff only).
func (s *Server) AttendanceSave(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		redirectErr(w, r, "/attendance", "The form could not be read.")
		return
	}
	class, date := r.FormValue("class"), r.FormValue("date")
	back := query("/attendance", "class", class, "date", date)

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
		if !ok || len(values) != 1 || !models.IsValidAttendanceStatus(values[0]) {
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

// ---------- Camera and biometric (demo modes, staff only) ----------

// CameraPage shows the webcam check-in demo.
func (s *Server) CameraPage(w http.ResponseWriter, r *http.Request) {
	s.attendanceModePage(w, r, "attendance_camera.html", "Camera Attendance (demo)")
}

// BiometricPage shows the fingerprint (WebAuthn) check-in demo.
func (s *Server) BiometricPage(w http.ResponseWriter, r *http.Request) {
	s.attendanceModePage(w, r, "attendance_biometric.html", "Biometric Attendance (demo)")
}

func (s *Server) attendanceModePage(w http.ResponseWriter, r *http.Request, page, title string) {
	roster, err := db.Roster(s.Cfg.Today())
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	faces, creds, camera, bio := 0, 0, 0, 0
	for _, e := range roster {
		if e.FaceSignature != "" {
			faces++
		}
		if e.WebAuthnCredID != "" {
			creds++
		}
		if e.TodayMethod == "camera" {
			camera++
		}
		if e.TodayMethod == "biometric" {
			bio++
		}
	}
	// Roster is passed as a Go value: html/template turns it into safe JSON inside
	// the <script type="application/json"> block (the old code double-encoded it,
	// which broke both pages).
	s.render(w, r, page, title, map[string]any{
		"Roster": roster, "FaceCount": faces, "CredCount": creds,
		"CameraMarked": camera, "BiometricMarked": bio,
	})
}

// apiResponse is the JSON shape returned to the camera/biometric scripts.
type apiResponse struct {
	OK      bool   `json:"ok"`
	Error   string `json:"error,omitempty"`
	Student string `json:"student,omitempty"`
}

func writeJSON(w http.ResponseWriter, status int, v apiResponse) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

// readJSON decodes a small JSON body (at most 64 KB) into v.
func readJSON(r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(nil, r.Body, 64<<10)
	return json.NewDecoder(r.Body).Decode(v)
}

// EnrollFace stores a student's camera signature.
func (s *Server) EnrollFace(w http.ResponseWriter, r *http.Request) {
	var body struct {
		StudentID int       `json:"student_id"`
		Signature []float64 `json:"signature"`
	}
	if err := readJSON(r, &body); err != nil || body.StudentID <= 0 || len(body.Signature) != 256 {
		writeJSON(w, http.StatusBadRequest, apiResponse{Error: "Choose a student and capture a frame first."})
		return
	}
	sig, _ := json.Marshal(body.Signature)
	if err := db.SetFaceSignature(body.StudentID, string(sig)); errors.Is(err, db.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, apiResponse{Error: "Student not found."})
		return
	} else if err != nil {
		s.apiError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, apiResponse{OK: true})
}

// EnrollBiometric stores a student's WebAuthn credential ID.
func (s *Server) EnrollBiometric(w http.ResponseWriter, r *http.Request) {
	var body struct {
		StudentID int    `json:"student_id"`
		CredID    string `json:"cred_id"`
	}
	if err := readJSON(r, &body); err != nil || body.StudentID <= 0 || body.CredID == "" || len(body.CredID) > 1024 {
		writeJSON(w, http.StatusBadRequest, apiResponse{Error: "Missing student or credential."})
		return
	}
	if err := db.SetWebAuthnCredential(body.StudentID, body.CredID); errors.Is(err, db.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, apiResponse{Error: "Student not found."})
		return
	} else if err != nil {
		s.apiError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, apiResponse{OK: true})
}

// CheckIn marks a student present today by camera or biometric.
// For biometric, the credential the browser used must match the enrolled one.
func (s *Server) CheckIn(w http.ResponseWriter, r *http.Request) {
	var body struct {
		StudentID int    `json:"student_id"`
		Method    string `json:"method"`
		CredID    string `json:"cred_id"`
	}
	if err := readJSON(r, &body); err != nil || body.StudentID <= 0 || (body.Method != "camera" && body.Method != "biometric") {
		writeJSON(w, http.StatusBadRequest, apiResponse{Error: "Invalid check-in request."})
		return
	}
	student, err := db.StudentByID(body.StudentID)
	if errors.Is(err, db.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, apiResponse{Error: "Student not found."})
		return
	} else if err != nil {
		s.apiError(w, r, err)
		return
	}
	if body.Method == "biometric" {
		stored, err := db.WebAuthnCredential(body.StudentID)
		if err != nil {
			s.apiError(w, r, err)
			return
		}
		if stored == "" || stored != body.CredID {
			writeJSON(w, http.StatusForbidden, apiResponse{Error: "This fingerprint is not enrolled for " + student.Name + "."})
			return
		}
	}
	if err := db.SaveAttendance(s.Cfg.Today(), body.Method, map[int]string{body.StudentID: models.StatusPresent}); err != nil {
		s.apiError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, apiResponse{OK: true, Student: student.Name})
}

func (s *Server) apiError(w http.ResponseWriter, r *http.Request, err error) {
	logError(r, err)
	writeJSON(w, http.StatusInternalServerError, apiResponse{Error: "Server error, please try again."})
}
