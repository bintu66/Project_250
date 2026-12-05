package models

// attendance status. present + late count as came.
// excused (leave) is not counted at all so leave never lowers the %
const (
	StatusPresent = "present"
	StatusAbsent  = "absent"
	StatusLate    = "late"
	StatusExcused = "excused"
)

func IsValidAttendanceStatus(s string) bool {
	return s == StatusPresent || s == StatusAbsent || s == StatusLate || s == StatusExcused
}

// AttendanceRow is one line of the register
type AttendanceRow struct {
	StudentID int
	RollNo    int
	Name      string
	Section   string
	Status    string // "" when not marked yet
	Method    string
}

// AttendanceSummary: totals of one student between 2 dates
type AttendanceSummary struct {
	RollNo  int
	Name    string
	Present int
	Absent  int
	Late    int
	Excused int
	Rate    float64 // attended / (present+late+absent) * 100
	HasRate bool    // false if no days yet
}

// DailyRate: whole school % for a day (chart)
type DailyRate struct {
	Date string
	Rate float64
}

// RosterEntry: what camera / fingerprint pages need in js
type RosterEntry struct {
	ID             int    `json:"id"`
	RollNo         int    `json:"roll_no"`
	Name           string `json:"name"`
	Class          string `json:"class"`
	FaceSignature  string `json:"face_signature"`
	WebAuthnCredID string `json:"webauthn_cred_id"`
	TodayStatus    string `json:"today_status"`
	TodayMethod    string `json:"today_method"`
}

// how a day was marked (attendance.method)
const (
	MethodManual  = "manual"    // teacher's register
	MethodFace    = "camera"    // face check-in
	MethodFinger  = "biometric" // fingerprint check-in
	MethodLeave   = "leave"     // approved leave
	MethodRequest = "request"   // student asked, teacher said yes
)

// MethodName is what people see instead of the db word
func MethodName(m string) string {
	switch m {
	case MethodManual:
		return "Register"
	case MethodFace:
		return "Face"
	case MethodFinger:
		return "Fingerprint"
	case MethodLeave:
		return "Leave"
	case MethodRequest:
		return "Asked teacher"
	}
	return m
}

// DayRecord: one day of one student (my attendance page)
type DayRecord struct {
	Date   string
	Status string
	Method string
}

// AttendanceRequest: a student asks to be marked present on a day
type AttendanceRequest struct {
	ID          int
	StudentID   int
	StudentName string
	Class       string
	RollNo      int
	Date        string
	Note        string
	Status      string // pending, present, late, refused
	DecidedBy   string
	NowStatus   string // what the register says for that day now ("" = not marked)
}
