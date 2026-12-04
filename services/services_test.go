package services

import (
	"strings"
	"testing"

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

func TestAssessRiskNoData(t *testing.T) {
	r := AssessRisk(RiskInput{})
	if r.Level != LevelNoData {
		t.Fatalf("level = %s, want %s (never pretend a new student is fine)", r.Level, LevelNoData)
	}
}

func TestAssessRiskWeightsAndReasons(t *testing.T) {
	r := AssessRisk(RiskInput{
		AttendedNow: 12, CountedNow: 20, // 60%
		AttendedPrev: 19, CountedPrev: 20, // 95% -> fell by 35 points
		Subjects:    []SubjectScore{{"Mathematics", 30, 100}, {"English", 70, 100}}, // 50% overall
		HomeworkDue: 4, HomeworkMissed: 2,                                           // 50%
	})
	// 0.4*60 + 0.4*50 + 0.2*50 = 54
	if r.Score != 54 || r.Level != LevelWarning {
		t.Fatalf("score=%v level=%s, want 54 Warning", r.Score, r.Level)
	}
	joined := strings.Join(r.Reasons, " | ")
	for _, want := range []string{"below the 75%", "fell from 95% to 60%", "Mathematics is at 30%", "Missed 2 of 4"} {
		if !strings.Contains(joined, want) {
			t.Errorf("reasons %q should mention %q", joined, want)
		}
	}
	if strings.Contains(joined, "English") {
		t.Errorf("a passing subject must not be listed as a reason: %q", joined)
	}
}

func TestAssessRiskReweightsMissingSignals(t *testing.T) {
	// Only attendance is known: the score is just the attendance rate.
	r := AssessRisk(RiskInput{AttendedNow: 9, CountedNow: 10})
	if r.Score != 90 || r.Level != LevelGood || r.HasMarks || r.HasHomework {
		t.Fatalf("got %+v", r)
	}
	if len(r.Reasons) != 1 || r.Reasons[0] != "On track" {
		t.Errorf("reasons = %v", r.Reasons)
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

var testTeachers = []TeacherInfo{
	{1, "Kamal", "Mathematics"}, {2, "Shirin", "Physics"}, {3, "Rezaul", "English"},
	{4, "Nusrat", "Computer Science"}, {5, "Arif", "Mathematics"},
}

func TestBuildWeekNeverDoubleBooks(t *testing.T) {
	days := []string{"Sun", "Mon", "Tue", "Wed", "Thu"}
	busy := make(map[BusyKey]bool)
	for _, class := range []string{"10", "9", "8"} {
		for _, s := range BuildWeek(class, days, testTeachers, busy) {
			if s.TeacherID == 0 {
				continue
			}
			key := BusyKey{s.TeacherID, s.Day, s.PeriodNo}
			if busy[key] {
				t.Fatalf("teacher %d double-booked on %s period %d", s.TeacherID, s.Day, s.PeriodNo)
			}
			busy[key] = true
		}
	}
}

func TestBuildWeekAvoidsSameSubjectTwiceInARow(t *testing.T) {
	week := BuildWeek("10", []string{"Sun", "Mon"}, testTeachers, nil)
	for i := 1; i < len(week); i++ {
		if week[i].Day == week[i-1].Day && week[i].Subject == week[i-1].Subject {
			t.Errorf("%s periods %d and %d are both %s", week[i].Day, week[i-1].PeriodNo, week[i].PeriodNo, week[i].Subject)
		}
	}
}

func TestBuildWeekFreePeriodWhenEveryoneBusy(t *testing.T) {
	busy := map[BusyKey]bool{}
	for _, tc := range testTeachers {
		busy[BusyKey{tc.ID, "Sun", 1}] = true
	}
	week := BuildWeek("10", []string{"Sun"}, testTeachers, busy)
	if week[0].TeacherID != 0 || week[0].Subject != FreePeriodSubject {
		t.Fatalf("period 1 = %+v, want a self-study period", week[0])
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
