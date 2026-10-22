package models

// Assignment represents a homework task assigned to an entire class.
type Assignment struct {
	ID             int    `json:"id"`
	Title          string `json:"title"`
	Description    string `json:"description"`
	Class          string `json:"class"`
	Subject        string `json:"subject"`
	DueDate        string `json:"due_date"`
	CreatedAt      string `json:"created_at"`
	TotalStudents  int    `json:"total_students"`
	SubmittedCount int    `json:"submitted_count"`
	GradedCount    int    `json:"graded_count"`
	PendingCount   int    `json:"pending_count"`
	IsOverdue      bool   `json:"is_overdue"`
}

// AssignmentSubmission represents a student's submission and teacher's grade for an assignment.
type AssignmentSubmission struct {
	ID             int    `json:"id"`
	AssignmentID   int    `json:"assignment_id"`
	StudentID      int    `json:"student_id"`
	StudentName    string `json:"student_name"`
	StudentRoll    string `json:"student_roll"`
	SubmissionText string `json:"submission_text"`
	Status         string `json:"status"` // 'pending', 'submitted', 'graded'
	Grade          string `json:"grade"`
	Feedback       string `json:"feedback"`
	SubmittedAt    string `json:"submitted_at"`
}
