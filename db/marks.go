package db

import (
	"school-monitor/models"
	"school-monitor/services"
)

// MarkSheet returns a class's students with their score (if any) for one subject and exam.
func MarkSheet(class, subject, exam string) ([]models.MarkEntryRow, error) {
	rows, err := DB.Query(`
		SELECT s.id, s.roll_no, s.name, s.section,
		       m.id IS NOT NULL, COALESCE(m.score, 0)::float8, COALESCE(m.max_score, 100)::float8
		FROM students s
		LEFT JOIN marks m ON m.student_id = s.id AND m.subject = $2 AND m.exam_type = $3
		WHERE s.class = $1
		ORDER BY s.roll_no`, class, subject, exam)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []models.MarkEntryRow
	for rows.Next() {
		var r models.MarkEntryRow
		if err := rows.Scan(&r.StudentID, &r.RollNo, &r.Name, &r.Section, &r.HasScore, &r.Score, &r.MaxScore); err != nil {
			return nil, err
		}
		if r.HasScore {
			r.Grade, _ = services.Grade(services.Percent(r.Score, r.MaxScore))
		}
		list = append(list, r)
	}
	return list, rows.Err()
}

// SaveMarks stores scores for many students in one transaction.
// A nil score means "clear this student's mark".
func SaveMarks(subject, exam string, maxScore float64, scores map[int]*float64) error {
	tx, err := DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	for studentID, score := range scores {
		if score == nil {
			if _, err := tx.Exec(`DELETE FROM marks WHERE student_id = $1 AND subject = $2 AND exam_type = $3`,
				studentID, subject, exam); err != nil {
				return err
			}
			continue
		}
		if _, err := tx.Exec(`
			INSERT INTO marks (student_id, subject, exam_type, score, max_score)
			VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (student_id, subject, exam_type)
			DO UPDATE SET score = EXCLUDED.score, max_score = EXCLUDED.max_score`,
			studentID, subject, exam, *score, maxScore); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// StudentResults returns a student's subjects for one exam, already graded.
func StudentResults(studentID int, exam string) ([]models.SubjectResult, error) {
	rows, err := DB.Query(`
		SELECT subject, score::float8, max_score::float8 FROM marks
		WHERE student_id = $1 AND exam_type = $2
		ORDER BY subject`, studentID, exam)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []models.SubjectResult
	for rows.Next() {
		var subject string
		var score, max float64
		if err := rows.Scan(&subject, &score, &max); err != nil {
			return nil, err
		}
		list = append(list, services.SubjectResultFor(subject, score, max))
	}
	return list, rows.Err()
}
