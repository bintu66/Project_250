package db

import (
	"time"

	"school-monitor/services"
)

// StudentFlagInput gets all numbers the flag check needs for one student.
// days = length of the recent window, the window before it is for the drop check
func StudentFlagInput(studentID int, today time.Time, days int) (services.FlagInput, error) {
	var in services.FlagInput
	recentStart := today.AddDate(0, 0, -days+1).Format("2006-01-02")
	prevStart := today.AddDate(0, 0, -2*days+1).Format("2006-01-02")
	todayStr := today.Format("2006-01-02")

	// attendance in the two windows
	err := DB.QueryRow(`
		SELECT COUNT(*) FILTER (WHERE date >= $2 AND status IN ('present', 'late')),
		       COUNT(*) FILTER (WHERE date >= $2 AND status IN ('present', 'late', 'absent')),
		       COUNT(*) FILTER (WHERE date <  $2 AND status IN ('present', 'late')),
		       COUNT(*) FILTER (WHERE date <  $2 AND status IN ('present', 'late', 'absent'))
		FROM attendance
		WHERE student_id = $1 AND date BETWEEN $3 AND $4`,
		studentID, recentStart, prevStart, todayStr).
		Scan(&in.AttendedNow, &in.CountedNow, &in.AttendedPrev, &in.CountedPrev)
	if err != nil {
		return in, err
	}

	// marks per subject, all exams added
	rows, err := DB.Query(`
		SELECT subject, SUM(score)::float8, SUM(max_score)::float8
		FROM marks WHERE student_id = $1
		GROUP BY subject ORDER BY subject`, studentID)
	if err != nil {
		return in, err
	}
	for rows.Next() {
		var s services.SubjectScore
		if err := rows.Scan(&s.Subject, &s.Score, &s.MaxScore); err != nil {
			rows.Close()
			return in, err
		}
		in.Subjects = append(in.Subjects, s)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return in, err
	}

	// homework of the class that is already due, and how many were never given
	err = DB.QueryRow(`
		SELECT COUNT(a.id), COUNT(a.id) FILTER (WHERE x.id IS NULL)
		FROM students s
		JOIN assignments a ON a.class = s.class AND a.due_date < $2
		LEFT JOIN assignment_submissions x ON x.assignment_id = a.id AND x.student_id = s.id
		WHERE s.id = $1`, studentID, todayStr).Scan(&in.HomeworkDue, &in.HomeworkMissed)
	if err != nil {
		return in, err
	}

	// last 3 weeks of status, newest first, for the absent streak
	statuses, err := strings1(`SELECT status FROM attendance
		WHERE student_id = $1 AND date >= $2 ORDER BY date DESC`,
		studentID, today.AddDate(0, 0, -21).Format("2006-01-02"))
	if err != nil {
		return in, err
	}
	in.AbsentStreak = services.AbsenceStreak(statuses)
	return in, nil
}

// strings1 runs a query that gives back one text column
func strings1(query string, args ...any) ([]string, error) {
	rows, err := DB.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}
