package models

import "strconv"

type Student struct {
	ID           int
	RollNo       int
	Name         string
	Class        string
	Section      string
	ParentPhone  string
	Gender       string
	GuardianName string
	Address      string
	BirthDate    string // "" if not known
	BloodGroup   string
	HasFace      bool // has face saved (camera demo)
	HasBiometric bool // has fingerprint saved (demo)
}

// StudentUsername is the login id we give a student, like s1023.
// made from the id so it never clashes
func StudentUsername(id int) string { return "s" + strconv.Itoa(1000+id) }
