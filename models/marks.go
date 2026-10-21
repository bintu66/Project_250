package models

// MarkRecord represents a student's score in a specific subject and exam.
type MarkRecord struct {
	ID          int
	StudentID   int
	StudentName string
	RollNo      string
	Class       string
	Subject     string
	ExamType    string // "quiz", "midterm", "final"
	Score       float64
	MaxScore    float64
	Grade       string
	GPA         float64
}

// StudentReportCard aggregates all subject scores for a single student.
type StudentReportCard struct {
	StudentID       int
	StudentName     string
	RollNo          string
	Class           string
	Section         string
	ExamType        string
	Records         []MarkRecord
	TotalScore      float64
	TotalMaxScore   float64
	OverallPercent  float64
	OverallGrade    string
	OverallGPA      float64
	OverallStatus   string // "Pass" or "Fail"
	AttendanceRate  float64
}
