package models

// Assignment is a homework task for a whole class.
type Assignment struct {
	ID          int
	Title       string
	Description string
	Class       string
	Subject     string
	DueDate     string
	ClassSize   int
	Submitted   int // submitted or graded
	Graded      int

	// Set only when a student views the list: their own status.
	MyStatus string // "", "submitted" or "graded"
	MyGrade  string
}

// Pending is how many students in the class have not submitted.
func (a Assignment) Pending() int {
	if a.ClassSize < a.Submitted {
		return 0
	}
	return a.ClassSize - a.Submitted
}

// Submission is one student's answer to an assignment (Status "" = not submitted).
type Submission struct {
	StudentID   int
	StudentName string
	RollNo      string
	Text        string
	Status      string
	Grade       string
	Feedback    string
	SubmittedAt string
}
