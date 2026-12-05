package models

import "slices"

// exams of the year: a few class tests, half-yearly in june, final in december
var ExamTypes = []string{"class_test", "half_yearly", "final"}

func IsValidExamType(s string) bool { return slices.Contains(ExamTypes, s) }

// ExamName for showing on pages
func ExamName(e string) string {
	switch e {
	case "class_test":
		return "Class test"
	case "half_yearly":
		return "Half-yearly"
	case "final":
		return "Final"
	}
	return e
}

// ExamMax is the usual full marks (class test is small)
func ExamMax(e string) float64 {
	if e == "class_test" {
		return 20
	}
	return 100
}

// MarkEntryRow is one line of the marks sheet
type MarkEntryRow struct {
	StudentID int
	RollNo    int
	Name      string
	Section   string
	HasScore  bool
	Score     float64
	MaxScore  float64
	Grade     string
}

// SubjectResult is one subject on the report card
type SubjectResult struct {
	Subject  string
	Score    float64
	MaxScore float64
	Percent  float64
	Grade    string
	GPA      float64
	Passed   bool
}

// ReportCard has everything printed on it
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
