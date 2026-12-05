package models

import "slices"

// our school has class 1 to 10
var Classes = []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10"}

var Sections = []string{"A", "B", "C"}

// every subject taught in the school (teacher subject must be one of these)
var Subjects = []string{
	"Bangla", "English", "Mathematics", "Science", "Social Science",
	"Religion", "ICT", "Physics", "Chemistry", "Biology",
}

// SubjectsFor gives the subjects of one class.
// small classes have less subjects, 9-10 get physics, chem, bio
func SubjectsFor(class string) []string {
	switch class {
	case "1", "2":
		return []string{"Bangla", "English", "Mathematics"}
	case "3", "4", "5":
		return []string{"Bangla", "English", "Mathematics", "Science", "Social Science", "Religion"}
	case "6", "7", "8":
		return []string{"Bangla", "English", "Mathematics", "Science", "Social Science", "Religion", "ICT"}
	case "9", "10":
		return []string{"Bangla", "English", "Mathematics", "Physics", "Chemistry", "Biology", "ICT", "Religion"}
	}
	return nil
}

func IsClass(c string) bool   { return slices.Contains(Classes, c) }
func IsSection(s string) bool { return slices.Contains(Sections, s) }
func IsSubject(s string) bool { return slices.Contains(Subjects, s) }

// ClassHasSubject is true if the subject is taught in that class
func ClassHasSubject(class, subject string) bool {
	return slices.Contains(SubjectsFor(class), subject)
}

// PeriodsPerDay: small children go home early.
// class 1-2 have 4 periods, 3-5 have 5, 6-10 have 6
func PeriodsPerDay(class string) int {
	switch class {
	case "1", "2":
		return 4
	case "3", "4", "5":
		return 5
	}
	return 6
}

// DefaultPeriods is how many periods a week a subject gets in a class,
// before the head teacher changes it. adds up to the whole week (5 days)
func DefaultPeriods(class, subject string) int {
	table := map[string]map[string]int{
		"small":  {"Bangla": 7, "English": 6, "Mathematics": 7},
		"middle": {"Bangla": 5, "English": 5, "Mathematics": 5, "Science": 4, "Social Science": 3, "Religion": 3},
		"high":   {"Bangla": 6, "English": 6, "Mathematics": 5, "Science": 4, "Social Science": 4, "Religion": 3, "ICT": 2},
		"ssc":    {"Bangla": 4, "English": 4, "Mathematics": 5, "Physics": 4, "Chemistry": 4, "Biology": 4, "ICT": 2, "Religion": 3},
	}
	group := "ssc"
	switch class {
	case "1", "2":
		group = "small"
	case "3", "4", "5":
		group = "middle"
	case "6", "7", "8":
		group = "high"
	}
	return table[group][subject]
}

// teacher designations, head teacher first
var Designations = []string{"Head Teacher", "Assistant Head Teacher", "Senior Teacher", "Assistant Teacher"}

func IsDesignation(d string) bool { return slices.Contains(Designations, d) }

var BloodGroups = []string{"A+", "A-", "B+", "B-", "AB+", "AB-", "O+", "O-"}
