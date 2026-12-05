package services

import (
	"strings"
	"testing"
	"time"

	"school-monitor/models"
)

func TestGradeBoundaries(t *testing.T) {
	cases := []struct {
		percent float64
		letter  string
		gpa     float64
	}{
		{100, "A+", 4}, {80, "A+", 4}, {79.9, "A", 3.5}, {70, "A", 3.5},
		{60, "B", 3}, {50, "C", 2}, {40, "D", 1}, {39.9, "F", 0}, {0, "F", 0},
	}
	for _, c := range cases {
		if letter, gpa := Grade(c.percent); letter != c.letter || gpa != c.gpa {
			t.Errorf("Grade(%v) = %s %v, want %s %v", c.percent, letter, gpa, c.letter, c.gpa)
		}
	}
}

func TestSummarizeFailsIfAnySubjectFails(t *testing.T) {
	card := models.ReportCard{Subjects: []models.SubjectResult{
		SubjectResultFor("Mathematics", 95, 100),
		SubjectResultFor("Physics", 35, 100), // below the pass mark
	}}
	Summarize(&card)
	if card.Passed || card.Grade != "F" || card.GPA != 0 {
		t.Fatalf("a failed subject must fail the card, got passed=%v grade=%s gpa=%v", card.Passed, card.Grade, card.GPA)
	}
	if card.Percent != 65 {
		t.Errorf("percent = %v, want 65", card.Percent)
	}
}

func TestSummarizeUsesEachSubjectsMaxScore(t *testing.T) {
	card := models.ReportCard{Subjects: []models.SubjectResult{
		SubjectResultFor("Quiz", 18, 20),  // 90%
		SubjectResultFor("Exam", 70, 100), // 70%
	}}
	Summarize(&card)
	if !card.Passed || card.Percent != 73.3 || card.GPA != 3.75 {
		t.Fatalf("got passed=%v percent=%v gpa=%v", card.Passed, card.Percent, card.GPA)
	}
}

func TestNewStudentHasNoFlags(t *testing.T) {
	p := CheckStudent(FlagInput{}, 3)
	if len(p.Flags) != 0 || p.HasAttendance || p.HasMarks || p.HasHomework {
		t.Fatalf("got %+v", p)
	}
}

func TestFlagsForWeakStudent(t *testing.T) {
	p := CheckStudent(FlagInput{
		AttendedNow: 12, CountedNow: 20, // 60%
		AttendedPrev: 19, CountedPrev: 20, // 95%, so dropped 35
		Subjects:    []SubjectScore{{"Mathematics", 30, 100}, {"English", 70, 100}},
		HomeworkDue: 4, HomeworkMissed: 2,
		AbsentStreak: 3,
	}, 3)
	if p.Attendance != 60 || p.Marks != 50 || p.Homework != 50 {
		t.Fatalf("numbers wrong: %+v", p)
	}
	all := strings.Join(p.Flags, " | ")
	for _, want := range []string{"needs 75%", "dropped from 95% to 60%", "Failing Mathematics", "Missed 2 of 4", "3 school days in a row"} {
		if !strings.Contains(all, want) {
			t.Errorf("flags %q should have %q", all, want)
		}
	}
	if strings.Contains(all, "English") {
		t.Errorf("english is passed, should not be flagged: %q", all)
	}
}

func TestGoodStudentNotFlagged(t *testing.T) {
	p := CheckStudent(FlagInput{AttendedNow: 9, CountedNow: 10, AbsentStreak: 2}, 3)
	if p.Attendance != 90 || len(p.Flags) != 0 {
		t.Fatalf("got %+v", p)
	}
}

func TestAbsenceStreak(t *testing.T) {
	cases := map[string]struct {
		statuses []string
		want     int
	}{
		"three in a row":        {[]string{"absent", "absent", "absent", "present"}, 3},
		"most recent present":   {[]string{"present", "absent", "absent"}, 0},
		"excused breaks streak": {[]string{"absent", "excused", "absent"}, 1},
		"no records":            {nil, 0},
	}
	for name, c := range cases {
		if got := AbsenceStreak(c.statuses); got != c.want {
			t.Errorf("%s: got %d, want %d", name, got, c.want)
		}
	}
}

var week5 = []string{"Sun", "Mon", "Tue", "Wed", "Thu"}

// lessons of a class with the default periods, teacher ids 1, 2, 3...
func defaultLessons(class string) []Lesson {
	var out []Lesson
	for i, subj := range models.SubjectsFor(class) {
		out = append(out, Lesson{Subject: subj, TeacherID: i + 1, Periods: models.DefaultPeriods(class, subj)})
	}
	return out
}

// every class gets all its periods when teachers are free
func TestMakeRoutineGivesEverySubjectItsPeriods(t *testing.T) {
	for _, class := range models.Classes {
		week, missing := MakeRoutine(class, defaultLessons(class), week5, models.PeriodsPerDay(class), nil)
		if len(missing) > 0 {
			t.Fatalf("class %s: could not place %v", class, missing)
		}
		count := map[string]int{}
		for _, s := range week {
			count[s.Subject]++
		}
		for _, l := range defaultLessons(class) {
			if count[l.Subject] != l.Periods {
				t.Errorf("class %s %s: got %d periods, want %d", class, l.Subject, count[l.Subject], l.Periods)
			}
		}
	}
}

func TestMakeRoutineNoSameSubjectTwiceInARow(t *testing.T) {
	week, _ := MakeRoutine("7", defaultLessons("7"), week5, 6, nil)
	for i := 1; i < len(week); i++ {
		a, b := week[i-1], week[i]
		if a.Day == b.Day && b.PeriodNo == a.PeriodNo+1 && a.Subject == b.Subject {
			t.Errorf("%s periods %d and %d are both %s", a.Day, a.PeriodNo, b.PeriodNo, a.Subject)
		}
	}
}

// same teacher in many classes: never two rooms at once
func TestMakeRoutineNeverDoubleBooks(t *testing.T) {
	busy := map[BusyKey]bool{}
	for _, class := range []string{"10", "9", "8", "7"} {
		lessons := defaultLessons(class)
		lessons[0].TeacherID = 99 // one bangla teacher for all 4 classes
		week, _ := MakeRoutine(class, lessons, week5, 6, busy)
		for _, s := range week {
			key := BusyKey{s.TeacherID, s.Day, s.PeriodNo}
			if busy[key] {
				t.Fatalf("teacher %d double booked on %s period %d", s.TeacherID, s.Day, s.PeriodNo)
			}
			busy[key] = true
		}
	}
}

// teacher busy the whole week: the subject cant be placed and is reported
func TestMakeRoutineReportsMissing(t *testing.T) {
	busy := map[BusyKey]bool{}
	for _, d := range week5 {
		for p := 1; p <= 6; p++ {
			busy[BusyKey{1, d, p}] = true // teacher 1 = bangla
		}
	}
	week, missing := MakeRoutine("7", defaultLessons("7"), week5, 6, busy)
	if missing["Bangla"] != models.DefaultPeriods("7", "Bangla") {
		t.Fatalf("missing = %v, want all bangla periods", missing)
	}
	for _, s := range week {
		if s.Subject == "Bangla" {
			t.Fatal("bangla was placed although its teacher is never free")
		}
	}
}

func TestRankSubstitutesPrefersSameSubjectThenLightestLoad(t *testing.T) {
	free := []TeacherInfo{{2, "Shirin", "Physics"}, {3, "Rezaul", "English"}, {5, "Arif", "Mathematics"}}
	load := map[int]int{2: 1, 3: 3, 5: 4}
	got := RankSubstitutes("Mathematics", free, load)
	order := []string{got[0].Name, got[1].Name, got[2].Name}
	want := []string{"Arif", "Shirin", "Rezaul"}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("order = %v, want %v", order, want)
		}
	}
	if !got[0].SameSubject {
		t.Error("Arif should be marked as same subject")
	}
}

func TestCheckInStatusByTime(t *testing.T) {
	at := func(h, m int) time.Time { return time.Date(2026, 12, 6, h, m, 0, 0, time.UTC) }
	cases := []struct {
		h, m   int
		status string
		open   bool
	}{
		{6, 30, "present", false}, // gate not open yet
		{7, 0, "present", true},
		{8, 59, "present", true},
		{9, 0, "late", true}, // first bell
		{11, 14, "late", true},
		{11, 15, "late", false}, // tiffin: ask the teacher
	}
	for _, c := range cases {
		status, open := CheckInStatus(at(c.h, c.m))
		if status != c.status || open != c.open {
			t.Errorf("%02d:%02d = %s %v, want %s %v", c.h, c.m, status, open, c.status, c.open)
		}
	}
}

func TestFaceSimilarity(t *testing.T) {
	a := []float64{0.9, 0.9, 0.1, 0.1}
	if s := FaceSimilarity(a, a); s < 0.999 {
		t.Errorf("same face = %v", s)
	}
	if s := FaceSimilarity(a, []float64{0.1, 0.1, 0.9, 0.9}); s >= FaceMatchMin {
		t.Errorf("different face matched: %v", s)
	}
	if FaceSimilarity(a, []float64{1}) != 0 || FaceSimilarity(nil, nil) != 0 {
		t.Error("wrong sizes must give 0")
	}
}
