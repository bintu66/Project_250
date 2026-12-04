package models

// Exam types that marks can be recorded for.
var ExamTypes = []string{"quiz", "midterm", "final"}

// IsValidExamType reports whether s is a known exam type.
func IsValidExamType(s string) bool {
	for _, e := range ExamTypes {
		if e == s {
			return true
		}
	}
	return false
}

// MarkEntryRow is one student's line on the marks entry sheet.
type MarkEntryRow struct {
	StudentID int
	RollNo    string
	Name      string
	Section   string
	HasScore  bool
	Score     float64
	MaxScore  float64
	Grade     string
}

// SubjectResult is one subject on a report card.
type SubjectResult struct {
	Subject  string
	Score    float64
	MaxScore float64
	Percent  float64
	Grade    string
	GPA      float64
	Passed   bool
}

// ReportCard is everything printed on one student's report card.
type ReportCard struct {
	Student        Student
	ExamType       string
	Subjects       []SubjectResult
	TotalScore     float64
	TotalMax       float64
	Percent        float64
	Grade          string
	GPA            float64
	Passed         bool
	HasResults     bool
	AttendanceRate float64
	HasAttendance  bool
}
