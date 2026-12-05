package db

import (
	"time"

	"school-monitor/models"
)

const leaveSelect = `
	SELECT l.id, COALESCE(l.student_id, 0), COALESCE(l.teacher_id, 0),
	       COALESCE(s.name, t.name, ''),
	       CASE WHEN l.student_id IS NOT NULL THEN 'Class ' || s.class || '-' || s.section ELSE t.subject END,
	       l.start_date::text, l.end_date::text, l.reason, l.status, l.reviewed_by,
	       to_char(l.created_at, 'YYYY-MM-DD'),
	       (SELECT COUNT(*) FROM substitutions x WHERE x.leave_id = l.id)
	FROM leaves l
	LEFT JOIN students s ON s.id = l.student_id
	LEFT JOIN teachers t ON t.id = l.teacher_id`

func scanLeave(row interface{ Scan(...any) error }) (models.Leave, error) {
	var l models.Leave
	err := row.Scan(&l.ID, &l.StudentID, &l.TeacherID, &l.ApplicantName, &l.ApplicantInfo,
		&l.StartDate, &l.EndDate, &l.Reason, &l.Status, &l.ReviewedBy, &l.CreatedAt, &l.LessonsCovered)
	return l, notFound(err)
}

// ListLeaves: admin sees all. a teacher sees their own, the approved leaves
// of other teachers (who is away) and the leaves of their own class.
// student only own. pending ones first
func ListLeaves(u models.User) ([]models.Leave, error) {
	rows, err := DB.Query(leaveSelect+`
		WHERE $1 = 'admin'
		   OR ($1 = 'teacher' AND (l.teacher_id = $3
		        OR (l.teacher_id IS NOT NULL AND l.status = 'approved' AND l.end_date >= CURRENT_DATE - 30)
		        OR s.class = (SELECT class FROM class_teachers WHERE teacher_id = $3)))
		   OR ($1 = 'student' AND l.student_id = $2)
		ORDER BY (l.status = 'pending') DESC, l.start_date DESC, l.id DESC`,
		u.Role, u.StudentID, u.TeacherID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []models.Leave
	for rows.Next() {
		l, err := scanLeave(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, l)
	}
	return list, rows.Err()
}

func LeaveByID(id int) (models.Leave, error) {
	return scanLeave(DB.QueryRow(leaveSelect+` WHERE l.id = $1`, id))
}

// CreateLeave for a student (teacherID 0) or a teacher (studentID 0)
func CreateLeave(studentID, teacherID int, start, end, reason string) error {
	_, err := DB.Exec(`INSERT INTO leaves (student_id, teacher_id, start_date, end_date, reason)
		VALUES (NULLIF($1, 0), NULLIF($2, 0), $3, $4, $5)`, studentID, teacherID, start, end, reason)
	return err
}

// ReviewLeave approves / rejects a PENDING leave. for a student leave the days
// are marked excused in the same transaction, so both always match
func ReviewLeave(l models.Leave, decision, reviewer string, schoolDays []time.Time) error {
	tx, err := DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	res, err := tx.Exec(`UPDATE leaves SET status = $2, reviewed_by = $3 WHERE id = $1 AND status = 'pending'`,
		l.ID, decision, reviewer)
	if err := mustAffect(res, err); err != nil {
		return err // not found or already reviewed
	}
	if decision == "approved" && l.StudentID != 0 {
		if err := markExcusedTx(tx, l.StudentID, schoolDays); err != nil {
			return err
		}
	}
	return tx.Commit()
}
