package models

// Teacher is a single teacher record.
type Teacher struct {
	ID      int
	Name    string
	Email   string
	Phone   string
	Subject string // primary subject they teach
}
