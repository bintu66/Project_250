package models

// Assignment is homework for a whole class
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

	// only filled for the student view
	MyStatus string // "", "submitted" or "graded"
	MyGrade  string
}

// Pending = students who did not submit yet
func (a Assignment) Pending() int {
	if a.ClassSize < a.Submitted {
		return 0
	}
	return a.ClassSize - a.Submitted
}

// Submission is the answer of one student (Status "" = not given)
type Submission struct {
	StudentID   int
	StudentName string
	RollNo      int
	Text        string
	Status      string
	Grade       string
	Feedback    string
	SubmittedAt string
}
