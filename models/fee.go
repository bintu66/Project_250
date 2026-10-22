package models

// FeeRecord represents an invoice or fee ledger entry for a student.
type FeeRecord struct {
	ID          int     `json:"id"`
	StudentID   int     `json:"student_id"`
	StudentName string  `json:"student_name"`
	RollNo      string  `json:"roll_no"`
	Class       string  `json:"class"`
	Title       string  `json:"title"` // e.g. "Term 1 Tuition Fee", "Lab Fee"
	Amount      float64 `json:"amount"`
	PaidAmount  float64 `json:"paid_amount"`
	DueAmount   float64 `json:"due_amount"`
	DueDate     string  `json:"due_date"`
	Status      string  `json:"status"` // "paid", "pending", "partial"
	IsOverdue   bool    `json:"is_overdue"`
}
