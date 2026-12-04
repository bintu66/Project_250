// Package services holds the school's rules and calculations as plain Go
// functions. They take values and return values (no database, no HTTP), which
// makes them easy to read, explain and unit-test.
package services

import (
	"math"

	"school-monitor/models"
)

// PassMark is the minimum percentage needed to pass a subject.
const PassMark = 40.0

// gradeBands is the grading scale, highest first. One table, used everywhere.
var gradeBands = []struct {
	MinPercent float64
	Letter     string
	GPA        float64
}{
	{80, "A+", 4.0},
	{70, "A", 3.5},
	{60, "B", 3.0},
	{50, "C", 2.0},
	{40, "D", 1.0},
	{0, "F", 0.0},
}

// Percent converts a score to a percentage (0 when maxScore is not positive).
func Percent(score, maxScore float64) float64 {
	if maxScore <= 0 {
		return 0
	}
	return score / maxScore * 100
}

// Grade returns the letter grade and GPA points for a percentage.
func Grade(percent float64) (letter string, gpa float64) {
	for _, band := range gradeBands {
		if percent >= band.MinPercent {
			return band.Letter, band.GPA
		}
	}
	return "F", 0
}

// Round1 rounds to one decimal place for display.
func Round1(x float64) float64 { return math.Round(x*10) / 10 }

// SubjectResultFor grades one subject.
func SubjectResultFor(subject string, score, maxScore float64) models.SubjectResult {
	pct := Percent(score, maxScore)
	letter, gpa := Grade(pct)
	return models.SubjectResult{
		Subject: subject, Score: score, MaxScore: maxScore,
		Percent: Round1(pct), Grade: letter, GPA: gpa, Passed: pct >= PassMark,
	}
}

// Summarize fills in the overall result of a report card from its subjects.
// As in most school boards, failing ANY subject means the overall result is a fail
// (and the overall grade becomes F), even if the average is high.
func Summarize(card *models.ReportCard) {
	card.TotalScore, card.TotalMax, card.GPA = 0, 0, 0
	card.HasResults = len(card.Subjects) > 0
	if !card.HasResults {
		return
	}

	card.Passed = true
	var gpaSum float64
	for _, s := range card.Subjects {
		card.TotalScore += s.Score
		card.TotalMax += s.MaxScore
		gpaSum += s.GPA
		if !s.Passed {
			card.Passed = false
		}
	}

	card.Percent = Round1(Percent(card.TotalScore, card.TotalMax))
	card.Grade, _ = Grade(card.Percent)
	card.GPA = math.Round(gpaSum/float64(len(card.Subjects))*100) / 100
	if !card.Passed {
		card.Grade, card.GPA = "F", 0
	}
}
