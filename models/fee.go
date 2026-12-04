package models

// Fee is one invoice for a student.
type Fee struct {
	ID          int
	StudentID   int
	StudentName string
	RollNo      string
	Class       string
	Title       string
	Amount      float64
	Paid        float64
	DueDate     string
}

// Due is the amount still owed.
func (f Fee) Due() float64 { return f.Amount - f.Paid }

// Status is calculated from the amounts instead of being stored,
// so it can never disagree with them.
func (f Fee) Status() string {
	switch {
	case f.Paid >= f.Amount:
		return "paid"
	case f.Paid > 0:
		return "partial"
	default:
		return "pending"
	}
}

// IsOverdue reports whether money is still owed after the due date.
func (f Fee) IsOverdue(today string) bool { return f.Status() != "paid" && f.DueDate < today }
