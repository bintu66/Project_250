package models

// TimetableSlot is one period of a class
type TimetableSlot struct {
	ID          int
	Class       string
	Day         string
	PeriodNo    int
	Subject     string
	TeacherID   int // 0 = free period
	TeacherName string
}

// CoverCandidate is a teacher who can cover, with why they are in that place
type CoverCandidate struct {
	TeacherID   int
	Name        string
	Subject     string
	SameSubject bool
	LoadThatDay int // classes + covers that day
}

// CoverItem is one class the absent teacher would take that day
type CoverItem struct {
	Date        string
	Day         string
	PeriodNo    int
	PeriodTime  string
	Class       string
	Subject     string
	TimetableID int

	SubstituteID   int // 0 = not covered yet
	SubstituteName string
	Candidates     []CoverCandidate // best first, empty if nobody free
}

// CoverDuty is a class someone has to cover
type CoverDuty struct {
	Date       string
	PeriodNo   int
	PeriodTime string
	Class      string
	Subject    string
	AbsentName string
}

// ClassSubject: who teaches a subject in a class and how many periods a week
type ClassSubject struct {
	Subject     string
	TeacherID   int // 0 = not picked
	TeacherName string
	Periods     int
}

// TeacherSlot is one period in a teacher's own routine
type TeacherSlot struct {
	Day      string
	PeriodNo int
	Class    string
	Subject  string
}
