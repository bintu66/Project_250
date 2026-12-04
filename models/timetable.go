package models

// TimetableSlot is one lesson in a class's weekly routine.
type TimetableSlot struct {
	ID          int
	Class       string
	Day         string
	PeriodNo    int
	Subject     string
	TeacherID   int // 0 = free period
	TeacherName string
}

// CoverCandidate is a teacher who could cover a lesson, with the reasons
// they were ranked where they are.
type CoverCandidate struct {
	TeacherID   int
	Name        string
	Subject     string
	SameSubject bool
	LoadThatDay int // lessons + covers already that day
}

// CoverItem is one lesson an absent teacher would have taught on a date.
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
	Candidates     []CoverCandidate // best first; empty if nobody is free
}

// CoverDuty is a lesson a teacher has been asked to cover.
type CoverDuty struct {
	Date       string
	PeriodNo   int
	PeriodTime string
	Class      string
	Subject    string
	AbsentName string
}
