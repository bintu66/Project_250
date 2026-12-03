package handlers

import (
	"encoding/json"
	"html/template"
	"net/http"
	"time"

	"school-monitor/db"
	"school-monitor/middleware"
)

// AttendanceModeStudent represents a student row for camera or biometric check-in.
type AttendanceModeStudent struct {
	ID             int    `json:"id"`
	RollNo         string `json:"roll_no"`
	Name           string `json:"name"`
	Class          string `json:"class"`
	Section        string `json:"section"`
	FaceToken      string `json:"face_token"`
	WebAuthnCredID string `json:"webauthn_cred_id"`
	TodayStatus    string `json:"today_status"`
	TodayMethod    string `json:"today_method"`
}

func loadAttendanceModeStudents(dateStr string) ([]AttendanceModeStudent, error) {
	rows, err := db.DB.Query(`
		SELECT s.id, s.roll_no, s.name, s.class, s.section,
		       COALESCE(s.face_token, ''),
		       COALESCE(s.webauthn_cred_id, ''),
		       COALESCE(a.status, 'unmarked'),
		       COALESCE(a.method, '')
		FROM students s
		LEFT JOIN attendance a ON a.student_id = s.id AND a.date = ?
		ORDER BY s.class, s.roll_no
	`, dateStr)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []AttendanceModeStudent
	for rows.Next() {
		var s AttendanceModeStudent
		if rows.Scan(
			&s.ID, &s.RollNo, &s.Name, &s.Class, &s.Section,
			&s.FaceToken, &s.WebAuthnCredID, &s.TodayStatus, &s.TodayMethod,
		) == nil {
			list = append(list, s)
		}
	}
	return list, nil
}

func writeJSON(w http.ResponseWriter, status int, payload interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

// CameraAttendancePage renders the webcam check-in and face signature enrollment page.
func CameraAttendancePage(w http.ResponseWriter, r *http.Request) {
	user := middleware.GetUser(r)
	today := time.Now().Format("2006-01-02")

	students, _ := loadAttendanceModeStudents(today)
	rosterJSON, _ := json.Marshal(students)

	registeredCount := 0
	cameraMarkedCount := 0
	for _, s := range students {
		if s.FaceToken != "" {
			registeredCount++
		}
		if s.TodayMethod == "camera" && s.TodayStatus == "present" {
			cameraMarkedCount++
		}
	}

	data := map[string]interface{}{
		"User":              user,
		"PageTitle":         "Camera Attendance",
		"Students":          students,
		"RosterJSON":        string(rosterJSON),
		"Today":             today,
		"RegisteredCount":   registeredCount,
		"CameraMarkedCount": cameraMarkedCount,
	}

	tmpl := template.Must(template.ParseFiles("templates/layout.html", "templates/attendance_camera.html"))
	tmpl.ExecuteTemplate(w, "layout", data)
}

// CameraRegisterFace stores a student's webcam visual signature in students.face_token.
func CameraRegisterFace(w http.ResponseWriter, r *http.Request) {
	var body struct {
		StudentID int    `json:"student_id"`
		FaceToken string `json:"face_token"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.StudentID <= 0 || body.FaceToken == "" {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "error": "student_id and face_token are required"})
		return
	}

	res, err := db.DB.Exec("UPDATE students SET face_token = ? WHERE id = ?", body.FaceToken, body.StudentID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]interface{}{"ok": false, "error": err.Error()})
		return
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		writeJSON(w, http.StatusNotFound, map[string]interface{}{"ok": false, "error": "student not found"})
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true})
}

// CameraMarkAttendance marks a student present using method='camera'.
func CameraMarkAttendance(w http.ResponseWriter, r *http.Request) {
	var body struct {
		StudentID int    `json:"student_id"`
		Date      string `json:"date"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.StudentID <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "error": "student_id is required"})
		return
	}
	if body.Date == "" {
		body.Date = time.Now().Format("2006-01-02")
	}

	var name, rollNo string
	if err := db.DB.QueryRow("SELECT name, roll_no FROM students WHERE id = ?", body.StudentID).Scan(&name, &rollNo); err != nil {
		writeJSON(w, http.StatusNotFound, map[string]interface{}{"ok": false, "error": "student not found"})
		return
	}

	_, err := db.DB.Exec(`
		INSERT INTO attendance (student_id, date, status, method, marked_at)
		VALUES (?, ?, 'present', 'camera', CURRENT_TIMESTAMP)
		ON CONFLICT(student_id, date) DO UPDATE SET
			status = 'present',
			method = 'camera',
			marked_at = CURRENT_TIMESTAMP
	`, body.StudentID, body.Date)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]interface{}{"ok": false, "error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"ok":           true,
		"student_id":   body.StudentID,
		"student_name": name,
		"roll_no":      rollNo,
		"date":         body.Date,
		"method":       "camera",
	})
}

// BiometricAttendancePage renders the WebAuthn / fingerprint check-in page.
func BiometricAttendancePage(w http.ResponseWriter, r *http.Request) {
	user := middleware.GetUser(r)
	today := time.Now().Format("2006-01-02")

	students, _ := loadAttendanceModeStudents(today)
	rosterJSON, _ := json.Marshal(students)

	enrolledCount := 0
	biometricMarkedCount := 0
	for _, s := range students {
		if s.WebAuthnCredID != "" {
			enrolledCount++
		}
		if s.TodayMethod == "biometric" && s.TodayStatus == "present" {
			biometricMarkedCount++
		}
	}

	data := map[string]interface{}{
		"User":                 user,
		"PageTitle":            "Biometric Attendance",
		"Students":             students,
		"RosterJSON":           string(rosterJSON),
		"Today":                today,
		"EnrolledCount":        enrolledCount,
		"BiometricMarkedCount": biometricMarkedCount,
	}

	tmpl := template.Must(template.ParseFiles("templates/layout.html", "templates/attendance_biometric.html"))
	tmpl.ExecuteTemplate(w, "layout", data)
}

// BiometricRegisterCred saves a WebAuthn credential ID for a student.
func BiometricRegisterCred(w http.ResponseWriter, r *http.Request) {
	var body struct {
		StudentID int    `json:"student_id"`
		CredID    string `json:"cred_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.StudentID <= 0 || body.CredID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "error": "student_id and cred_id are required"})
		return
	}

	res, err := db.DB.Exec("UPDATE students SET webauthn_cred_id = ? WHERE id = ?", body.CredID, body.StudentID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]interface{}{"ok": false, "error": err.Error()})
		return
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		writeJSON(w, http.StatusNotFound, map[string]interface{}{"ok": false, "error": "student not found"})
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true})
}

// BiometricMarkAttendance verifies the student's registered credential ID and marks attendance as 'biometric'.
func BiometricMarkAttendance(w http.ResponseWriter, r *http.Request) {
	var body struct {
		StudentID int    `json:"student_id"`
		CredID    string `json:"cred_id"`
		Date      string `json:"date"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.StudentID <= 0 || body.CredID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "error": "student_id and cred_id are required"})
		return
	}
	if body.Date == "" {
		body.Date = time.Now().Format("2006-01-02")
	}

	var name, rollNo, storedCred string
	err := db.DB.QueryRow(
		"SELECT name, roll_no, COALESCE(webauthn_cred_id, '') FROM students WHERE id = ?",
		body.StudentID,
	).Scan(&name, &rollNo, &storedCred)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]interface{}{"ok": false, "error": "student not found"})
		return
	}

	if storedCred == "" || storedCred != body.CredID {
		writeJSON(w, http.StatusForbidden, map[string]interface{}{"ok": false, "error": "biometric credential not enrolled or mismatch"})
		return
	}

	_, err = db.DB.Exec(`
		INSERT INTO attendance (student_id, date, status, method, marked_at)
		VALUES (?, ?, 'present', 'biometric', CURRENT_TIMESTAMP)
		ON CONFLICT(student_id, date) DO UPDATE SET
			status = 'present',
			method = 'biometric',
			marked_at = CURRENT_TIMESTAMP
	`, body.StudentID, body.Date)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]interface{}{"ok": false, "error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"ok":           true,
		"student_id":   body.StudentID,
		"student_name": name,
		"roll_no":      rollNo,
		"date":         body.Date,
		"method":       "biometric",
	})
}
