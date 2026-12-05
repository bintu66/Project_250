package models

// Fee is one bill of a student
type Fee struct {
	ID          int
	StudentID   int
	StudentName string
	RollNo      int
	Class       string
	Title       string
	Amount      float64
	Paid        float64
	DueDate     string
}

// Due = money still left
func (f Fee) Due() float64 { return f.Amount - f.Paid }

// Status is worked out from the amounts, not saved,
// so it can never be wrong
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

// IsOverdue: money left and due date is over
func (f Fee) IsOverdue(today string) bool { return f.Status() != "paid" && f.DueDate < today }
