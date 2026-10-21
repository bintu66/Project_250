package models

// AttendanceRecord represents a single student's attendance entry for a date.
type AttendanceRecord struct {
	ID          int
	StudentID   int
	StudentName string
	RollNo      string
	Class       string
	Date        string
	Status      string // "present", "absent", "late", "excused"
	Method      string // "manual", "camera", "biometric"
	MarkedAt    string
}
