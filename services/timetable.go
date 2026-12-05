package services

import (
	"sort"

	"school-monitor/models"
)

// Period is one lesson time
type Period struct {
	No    int
	Start string
	End   string
}

// school bell times. tiffin break 11:15-11:45.
// class 1-2 go home after period 4, class 3-5 after period 5
var Periods = []Period{
	{1, "09:00", "09:45"},
	{2, "09:45", "10:30"},
	{3, "10:30", "11:15"},
	{4, "11:45", "12:30"},
	{5, "12:30", "13:15"},
	{6, "13:15", "14:00"},
}

// PeriodTime gives "09:00-09:45" for a period no
func PeriodTime(no int) string {
	for _, p := range Periods {
		if p.No == no {
			return p.Start + "-" + p.End
		}
	}
	return ""
}

// PeriodsUpTo gives the first n periods (the day of one class)
func PeriodsUpTo(n int) []Period {
	if n > len(Periods) {
		n = len(Periods)
	}
	return Periods[:n]
}

// TeacherInfo: only what the cover planner needs
type TeacherInfo struct {
	ID      int
	Name    string
	Subject string
}

// BusyKey = teacher X on day D, period P
type BusyKey struct {
	TeacherID int
	Day       string
	Period    int
}

// Lesson is one subject of a class: who teaches it and how many periods a week
type Lesson struct {
	Subject   string
	TeacherID int // 0 = no teacher picked yet
	Periods   int
}

// MakeRoutine fills the week of one class, like the routine committee does by hand:
//   - every subject gets its periods a week
//   - not the same subject two periods in a row
//   - not too much of one subject on one day (7 periods over 5 days = max 2 a day)
//   - the teacher must be free (busy = their periods in other classes)
//
// for every slot it takes the subject that is most behind (periods left / days left).
// days start with a different subject so bangla is not always first period.
// what could not be placed comes back in missing (subject -> periods)
func MakeRoutine(class string, lessons []Lesson, days []string, perDay int, busy map[BusyKey]bool) (week []models.TimetableSlot, missing map[string]int) {
	left := map[string]int{}
	teacher := map[string]int{}
	var order []string
	for _, l := range lessons {
		if l.Periods > 0 {
			left[l.Subject] = l.Periods
			teacher[l.Subject] = l.TeacherID
			order = append(order, l.Subject)
		}
	}
	if len(order) == 0 || len(days) == 0 {
		return nil, left
	}
	maxADay := func(subj string) int {
		total := 0
		for _, l := range lessons {
			if l.Subject == subj {
				total = l.Periods
			}
		}
		return (total + len(days) - 1) / len(days)
	}
	free := func(subj, day string, p int) bool {
		t := teacher[subj]
		return t == 0 || !busy[BusyKey{t, day, p}]
	}

	placed := map[string]map[int]string{} // day -> period -> subject
	for di, day := range days {
		placed[day] = map[int]string{}
		today := map[string]int{}
		prev := ""
		for p := 1; p <= perDay; p++ {
			best, bestScore := "", -1.0
			for i := range order {
				subj := order[(i+di)%len(order)]
				if left[subj] == 0 || subj == prev || today[subj] >= maxADay(subj) || !free(subj, day, p) {
					continue
				}
				if score := float64(left[subj]) / float64(len(days)-di); score > bestScore {
					best, bestScore = subj, score
				}
			}
			prev = best
			if best != "" {
				placed[day][p] = best
				left[best]--
				today[best]++
			}
		}
	}

	// second try for what is left: any empty slot where the teacher is free
	for _, day := range days {
		for p := 1; p <= perDay; p++ {
			if placed[day][p] != "" {
				continue
			}
			for _, subj := range order {
				if left[subj] > 0 && free(subj, day, p) {
					placed[day][p] = subj
					left[subj]--
					break
				}
			}
		}
	}

	// third try: swap. X is left over and slot E is empty because X's teacher is
	// busy then. find a filled slot F where X's teacher is free, and whose subject Y
	// can move to E. then Y goes to E and X to F
	for _, x := range order {
		for left[x] > 0 && swapIn(x, days, perDay, placed, free) {
			left[x]--
		}
	}

	for _, day := range days {
		for p := 1; p <= perDay; p++ {
			if subj := placed[day][p]; subj != "" {
				week = append(week, models.TimetableSlot{Class: class, Day: day, PeriodNo: p, Subject: subj, TeacherID: teacher[subj]})
			}
		}
	}
	missing = map[string]int{}
	for subj, n := range left {
		if n > 0 {
			missing[subj] = n
		}
	}
	return week, missing
}

// swapIn tries one swap for subject x (see MakeRoutine). true = x was placed
func swapIn(x string, days []string, perDay int, placed map[string]map[int]string, free func(string, string, int) bool) bool {
	for _, ed := range days {
		for ep := 1; ep <= perDay; ep++ {
			if placed[ed][ep] != "" {
				continue
			}
			for _, fd := range days {
				for fp := 1; fp <= perDay; fp++ {
					y := placed[fd][fp]
					if y == "" || y == x || !free(x, fd, fp) || !free(y, ed, ep) {
						continue
					}
					placed[ed][ep], placed[fd][fp] = y, x
					return true
				}
			}
		}
	}
	return false
}

// RankSubstitutes sorts the free teachers for a cover:
// same subject first (class can go on with the topic), then who has less
// classes that day, then by name so the order is always same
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
