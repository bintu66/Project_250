package services

import (
	"fmt"
	"sort"
)

// Risk levels shown on the dashboard.
const (
	LevelGood     = "Good"
	LevelWarning  = "Warning"
	LevelCritical = "Critical"
	LevelNoData   = "No data"
)

// Weights of the three signals. Attendance and marks matter most; homework
// is an early signal that shows up before exam results do.
const (
	weightAttendance = 0.4
	weightMarks      = 0.4
	weightHomework   = 0.2

	attendanceTarget = 75.0 // most boards require 75% attendance to sit exams
	trendAlertDrop   = 10.0 // a fall of 10+ points between periods is worth flagging
)

// SubjectScore is a student's total in one subject across all exams.
type SubjectScore struct {
	Subject  string
	Score    float64
	MaxScore float64
}

// RiskInput is everything the risk engine looks at for one student.
// "Counted" days are present + late + absent (excused days are left out).
type RiskInput struct {
	AttendedNow, CountedNow   int // this window (e.g. last 30 days)
	AttendedPrev, CountedPrev int // the window before it, for the trend
	Subjects                  []SubjectScore
	HomeworkDue               int // assignments whose due date has passed
	HomeworkMissed            int // ...of which the student submitted nothing
}

// RiskResult is the score plus plain-language reasons a teacher can act on.
type RiskResult struct {
	Score      float64 // 0-100, higher is healthier
	Level      string
	Reasons    []string
	Attendance float64 // % this window (only if HasAttendance)
	Marks      float64 // % across all exams (only if HasMarks)
	Homework   float64 // % of due homework submitted (only if HasHomework)
	Trend      float64 // attendance change in points vs previous window (only if HasTrend)

	HasAttendance, HasMarks, HasHomework, HasTrend bool
}

// AssessRisk turns a student's numbers into a health score and the reasons behind it.
//
// Score = 40% attendance + 40% marks + 20% homework completion.
// If a signal has no data yet (e.g. no exams so far), its weight is shared among
// the others instead of guessing a value, and with no data at all the level is
// "No data" rather than pretending the student is fine.
func AssessRisk(in RiskInput) RiskResult {
	var r RiskResult
	var weighted, totalWeight float64

	if in.CountedNow > 0 {
		r.HasAttendance = true
		r.Attendance = Round1(Percent(float64(in.AttendedNow), float64(in.CountedNow)))
		weighted += weightAttendance * r.Attendance
		totalWeight += weightAttendance
	}

	var scored, max float64
	for _, s := range in.Subjects {
		scored += s.Score
		max += s.MaxScore
	}
	if max > 0 {
		r.HasMarks = true
		r.Marks = Round1(Percent(scored, max))
		weighted += weightMarks * r.Marks
		totalWeight += weightMarks
	}

	if in.HomeworkDue > 0 {
		r.HasHomework = true
		r.Homework = Round1(Percent(float64(in.HomeworkDue-in.HomeworkMissed), float64(in.HomeworkDue)))
		weighted += weightHomework * r.Homework
		totalWeight += weightHomework
	}

	if totalWeight == 0 {
		r.Level = LevelNoData
		r.Reasons = []string{"No attendance, marks or homework recorded yet"}
		return r
	}

	r.Score = Round1(weighted / totalWeight)
	switch {
	case r.Score >= 75:
		r.Level = LevelGood
	case r.Score >= 50:
		r.Level = LevelWarning
	default:
		r.Level = LevelCritical
	}

	// Reasons, most urgent first.
	if r.HasAttendance && r.Attendance < attendanceTarget {
		r.Reasons = append(r.Reasons, fmt.Sprintf("Attendance %.0f%% is below the %.0f%% requirement", r.Attendance, attendanceTarget))
	}
	if in.CountedNow > 0 && in.CountedPrev > 0 {
		prev := Percent(float64(in.AttendedPrev), float64(in.CountedPrev))
		r.HasTrend = true
		r.Trend = Round1(r.Attendance - prev)
		if r.Trend <= -trendAlertDrop {
			r.Reasons = append(r.Reasons, fmt.Sprintf("Attendance fell from %.0f%% to %.0f%% compared with the previous period", prev, r.Attendance))
		}
	}

	failing := append([]SubjectScore(nil), in.Subjects...)
	sort.Slice(failing, func(i, j int) bool {
		return Percent(failing[i].Score, failing[i].MaxScore) < Percent(failing[j].Score, failing[j].MaxScore)
	})
	for _, s := range failing {
		if pct := Percent(s.Score, s.MaxScore); s.MaxScore > 0 && pct < PassMark {
			r.Reasons = append(r.Reasons, fmt.Sprintf("%s is at %.0f%% (pass mark %.0f%%)", s.Subject, pct, PassMark))
		}
	}

	if in.HomeworkMissed > 0 {
		r.Reasons = append(r.Reasons, fmt.Sprintf("Missed %d of %d homework assignments", in.HomeworkMissed, in.HomeworkDue))
	}

	if len(r.Reasons) == 0 {
		r.Reasons = []string{"On track"}
	}
	return r
}

// AbsenceStreak counts consecutive "absent" days, starting from the most recent.
// statuses must be ordered newest first. An excused day ends the streak, because
// the student was away with permission.
func AbsenceStreak(statuses []string) int {
	streak := 0
	for _, s := range statuses {
		if s != "absent" {
			break
		}
		streak++
	}
	return streak
}
