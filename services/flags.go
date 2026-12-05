package services

import (
	"fmt"
	"sort"
	"strings"
)

const (
	attendanceNeeded = 75.0 // board rule: 75% attendance needed to sit exams
	bigDrop          = 10.0 // attendance falling 10+ points is worth a flag
)

// SubjectScore is total marks of one subject (all exams added)
type SubjectScore struct {
	Subject  string
	Score    float64
	MaxScore float64
}

// FlagInput has all the numbers we check for one student.
// counted days = present + late + absent (excused days dont count)
type FlagInput struct {
	AttendedNow, CountedNow   int // last N days
	AttendedPrev, CountedPrev int // the N days before that
	Subjects                  []SubjectScore
	HomeworkDue               int // homework whose due date is over
	HomeworkMissed            int // of those, not submitted
	AbsentStreak              int // absent days in a row till today
}

// Progress is what the profile page shows
type Progress struct {
	Attendance float64
	Marks      float64
	Homework   float64
	Flags      []string // empty = nothing to worry

	HasAttendance, HasMarks, HasHomework bool
}

// CheckStudent works out the percentages and the flags.
// streakLimit = how many absent days in a row gives a flag
func CheckStudent(in FlagInput, streakLimit int) Progress {
	var p Progress

	if in.CountedNow > 0 {
		p.HasAttendance = true
		p.Attendance = Round1(Percent(float64(in.AttendedNow), float64(in.CountedNow)))
		if p.Attendance < attendanceNeeded {
			p.Flags = append(p.Flags, fmt.Sprintf("Attendance is %.0f%% (needs %.0f%%)", p.Attendance, attendanceNeeded))
		}
		if in.CountedPrev > 0 {
			before := Percent(float64(in.AttendedPrev), float64(in.CountedPrev))
			if before-p.Attendance >= bigDrop {
				p.Flags = append(p.Flags, fmt.Sprintf("Attendance dropped from %.0f%% to %.0f%%", before, p.Attendance))
			}
		}
	}
	if in.AbsentStreak >= streakLimit {
		p.Flags = append(p.Flags, fmt.Sprintf("Absent %d school days in a row", in.AbsentStreak))
	}

	// marks: overall % and every failed subject (worst first)
	subjects := append([]SubjectScore(nil), in.Subjects...)
	sort.Slice(subjects, func(i, j int) bool {
		return Percent(subjects[i].Score, subjects[i].MaxScore) < Percent(subjects[j].Score, subjects[j].MaxScore)
	})
	var got, max float64
	var failing []string
	for _, s := range subjects {
		got += s.Score
		max += s.MaxScore
		if pct := Percent(s.Score, s.MaxScore); s.MaxScore > 0 && pct < PassMark {
			failing = append(failing, fmt.Sprintf("%s (%.0f%%)", s.Subject, pct))
		}
	}
	// one or two failed subjects get a line each, more go in one line (easier to read)
	if len(failing) <= 2 {
		for _, f := range failing {
			p.Flags = append(p.Flags, "Failing "+f)
		}
	} else {
		p.Flags = append(p.Flags, fmt.Sprintf("Failing %d subjects: %s", len(failing), strings.Join(failing, ", ")))
	}
	if max > 0 {
		p.HasMarks = true
		p.Marks = Round1(Percent(got, max))
	}

	if in.HomeworkDue > 0 {
		p.HasHomework = true
		p.Homework = Round1(Percent(float64(in.HomeworkDue-in.HomeworkMissed), float64(in.HomeworkDue)))
		if in.HomeworkMissed > 0 {
			p.Flags = append(p.Flags, fmt.Sprintf("Missed %d of %d homework", in.HomeworkMissed, in.HomeworkDue))
		}
	}
	return p
}

// AbsenceStreak counts "absent" from the newest day back.
// statuses must be newest first. excused (leave) breaks the streak.
func AbsenceStreak(statuses []string) int {
	n := 0
	for _, s := range statuses {
		if s != "absent" {
			break
		}
		n++
	}
	return n
}
