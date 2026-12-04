package models

// Student is one enrolled student.
type Student struct {
	ID           int
	RollNo       string
	Name         string
	Class        string
	Section      string
	ParentPhone  string
	HasFace      bool // camera demo signature enrolled
	HasBiometric bool // biometric demo credential enrolled
}
