package services

import (
	"sort"

	"school-monitor/models"
)

// Period is one lesson slot in the school day.
type Period struct {
	No    int
	Start string
	End   string
}

// Periods is the daily bell schedule (recess 10:30-10:45, lunch 12:15-13:00).
var Periods = []Period{
	{1, "09:00", "09:45"},
	{2, "09:45", "10:30"},
	{3, "10:45", "11:30"},
	{4, "11:30", "12:15"},
	{5, "13:00", "13:45"},
}

// PeriodTime returns "09:00-09:45" for a period number.
func PeriodTime(no int) string {
	for _, p := range Periods {
		if p.No == no {
			return p.Start + "-" + p.End
		}
	}
	return ""
}

// FreePeriodSubject is shown when no teacher is available for a slot.
const FreePeriodSubject = "Self study"

// TeacherInfo is the part of a teacher the scheduler needs.
type TeacherInfo struct {
	ID      int
	Name    string
	Subject string
}

// BusyKey identifies "teacher X at day D, period P".
type BusyKey struct {
	TeacherID int
	Day       string
	Period    int
}

// BuildWeek creates a weekly routine for one class.
//
// For every (day, period) it considers only teachers who are free at that time
// (not in busy) and picks the best one with pickTeacher. If nobody is free the
// slot becomes a self-study period: a teacher is NEVER placed in two classes at
// once. (The database also refuses double bookings with a UNIQUE constraint.)
func BuildWeek(class string, days []string, teachers []TeacherInfo, busy map[BusyKey]bool) []models.TimetableSlot {
	subjectOf := make(map[int]string)
	for _, t := range teachers {
		subjectOf[t.ID] = t.Subject
	}
	used := make(map[int]int) // teacher ID -> lessons given to this class this week
	var week []models.TimetableSlot

	for _, day := range days {
		lastSubject := ""
		for _, p := range Periods {
			var free []TeacherInfo
			for _, t := range teachers {
				if !busy[BusyKey{t.ID, day, p.No}] {
					free = append(free, t)
				}
			}
			// Subjects other classes are already having in this period.
			taughtElsewhere := make(map[string]bool)
			for k := range busy {
				if k.Day == day && k.Period == p.No {
					taughtElsewhere[subjectOf[k.TeacherID]] = true
				}
			}

			slot := models.TimetableSlot{Class: class, Day: day, PeriodNo: p.No, Subject: FreePeriodSubject}
			if best, ok := pickTeacher(free, used, lastSubject, taughtElsewhere); ok {
				slot.Subject, slot.TeacherID, slot.TeacherName = best.Subject, best.ID, best.Name
				used[best.ID]++
			}
			lastSubject = slot.Subject
			week = append(week, slot)
		}
	}
	return week
}

// pickTeacher gives each free teacher a penalty score and returns the lowest:
//   - +1000 if their subject is the one the class just had (no double Maths),
//   - +100 if their subject is being taught in another class this period, so a
//     same-subject colleague stays free to cover if a teacher is absent,
//   - +1 for every lesson they already gave this class this week (balance).
//
// Ties go to the teacher listed first, so the result is predictable.
func pickTeacher(free []TeacherInfo, used map[int]int, lastSubject string, taughtElsewhere map[string]bool) (TeacherInfo, bool) {
	best, bestScore := TeacherInfo{}, -1
	for _, t := range free {
		score := used[t.ID]
		if taughtElsewhere[t.Subject] {
			score += 100
		}
		if t.Subject == lastSubject {
			score += 1000
		}
		if bestScore < 0 || score < bestScore {
			best, bestScore = t, score
		}
	}
	return best, bestScore >= 0
}

// RankSubstitutes orders the free teachers who could cover a lesson:
//  1. same subject as the absent teacher first (the class can continue the topic),
//  2. then the lightest workload that day (fair sharing of extra duties),
//  3. then by name, so the order is stable and predictable.
func RankSubstitutes(subject string, free []TeacherInfo, loadThatDay map[int]int) []models.CoverCandidate {
	out := make([]models.CoverCandidate, 0, len(free))
	for _, t := range free {
		out = append(out, models.CoverCandidate{
			TeacherID: t.ID, Name: t.Name, Subject: t.Subject,
			SameSubject: t.Subject == subject, LoadThatDay: loadThatDay[t.ID],
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.SameSubject != b.SameSubject {
			return a.SameSubject
		}
		if a.LoadThatDay != b.LoadThatDay {
			return a.LoadThatDay < b.LoadThatDay
		}
		return a.Name < b.Name
	})
	return out
}
