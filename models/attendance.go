package models

// Attendance statuses. "Attended" means present or late; excused days are
// left out of attendance rates entirely, so an approved leave never lowers them.
const (
	StatusPresent = "present"
	StatusAbsent  = "absent"
	StatusLate    = "late"
	StatusExcused = "excused"
)

// IsValidAttendanceStatus reports whether s is one of the four statuses.
func IsValidAttendanceStatus(s string) bool {
	return s == StatusPresent || s == StatusAbsent || s == StatusLate || s == StatusExcused
}

// AttendanceRow is one student's line on the daily attendance sheet.
type AttendanceRow struct {
	StudentID int
	RollNo    string
	Name      string
	Section   string
	Status    string // "" when not marked yet
	Method    string
}

// AttendanceSummary is one student's totals over a date range.
type AttendanceSummary struct {
	RollNo  string
	Name    string
	Present int
	Absent  int
	Late    int
	Excused int
	Rate    float64 // attended / (present+late+absent) * 100
	HasRate bool    // false when no countable days yet
}

// DailyRate is the school-wide attendance rate for one day (dashboard chart).
type DailyRate struct {
	Date string
	Rate float64
}

// RosterEntry is the data the camera/biometric pages need in the browser.
type RosterEntry struct {
	ID             int    `json:"id"`
	RollNo         string `json:"roll_no"`
	Name           string `json:"name"`
	Class          string `json:"class"`
	FaceSignature  string `json:"face_signature"`
	WebAuthnCredID string `json:"webauthn_cred_id"`
	TodayStatus    string `json:"today_status"`
	TodayMethod    string `json:"today_method"`
}

// AbsenceAlert is a student absent several school days in a row.
type AbsenceAlert struct {
	StudentID   int
	RollNo      string
	Name        string
	Class       string
	Section     string
	ParentPhone string
	Streak      int
}
