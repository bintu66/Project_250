package db

import (
	"school-monitor/models"
)

// ListAssignments returns assignments (optionally one class only) with counts.
// When studentID is not 0, each assignment also carries that student's own status.
func ListAssignments(class string, studentID int) ([]models.Assignment, error) {
	rows, err := DB.Query(`
		SELECT a.id, a.title, a.description, a.class, a.subject, a.due_date::text,
		       (SELECT COUNT(*) FROM students s WHERE s.class = a.class),
		       (SELECT COUNT(*) FROM assignment_submissions x WHERE x.assignment_id = a.id),
		       (SELECT COUNT(*) FROM assignment_submissions x WHERE x.assignment_id = a.id AND x.status = 'graded'),
		       COALESCE(mine.status, ''), COALESCE(mine.grade, '')
		FROM assignments a
		LEFT JOIN assignment_submissions mine ON mine.assignment_id = a.id AND mine.student_id = $2
		WHERE ($1 = '' OR a.class = $1)
		ORDER BY a.due_date DESC, a.id DESC`, class, studentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []models.Assignment
	for rows.Next() {
		var a models.Assignment
		if err := rows.Scan(&a.ID, &a.Title, &a.Description, &a.Class, &a.Subject, &a.DueDate,
			&a.ClassSize, &a.Submitted, &a.Graded, &a.MyStatus, &a.MyGrade); err != nil {
			return nil, err
		}
		list = append(list, a)
	}
	return list, rows.Err()
}

// AssignmentByID loads one assignment.
func AssignmentByID(id int) (models.Assignment, error) {
	var a models.Assignment
	err := DB.QueryRow(`SELECT id, title, description, class, subject, due_date::text FROM assignments WHERE id = $1`, id).
		Scan(&a.ID, &a.Title, &a.Description, &a.Class, &a.Subject, &a.DueDate)
	return a, notFound(err)
}

// CreateAssignment adds homework for a class.
func CreateAssignment(a models.Assignment) error {
	_, err := DB.Exec(`INSERT INTO assignments (title, description, class, subject, due_date) VALUES ($1, $2, $3, $4, $5)`,
		a.Title, a.Description, a.Class, a.Subject, a.DueDate)
	return err
}

// DeleteAssignment removes homework and its submissions.
func DeleteAssignment(id int) error {
	res, err := DB.Exec(`DELETE FROM assignments WHERE id = $1`, id)
	return mustAffect(res, err)
}

// Submissions lists every student of the assignment's class with their submission
// (Status "" when they have not submitted). studentID != 0 limits it to one student.
func Submissions(a models.Assignment, studentID int) ([]models.Submission, error) {
	rows, err := DB.Query(`
		SELECT s.id, s.name, s.roll_no,
		       COALESCE(x.submission_text, ''), COALESCE(x.status, ''), COALESCE(x.grade, ''), COALESCE(x.feedback, ''),
		       COALESCE(to_char(x.submitted_at, 'YYYY-MM-DD HH24:MI'), '')
		FROM students s
		LEFT JOIN assignment_submissions x ON x.student_id = s.id AND x.assignment_id = $1
		WHERE s.class = $2 AND ($3 = 0 OR s.id = $3)
		ORDER BY s.roll_no`, a.ID, a.Class, studentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []models.Submission
	for rows.Next() {
		var x models.Submission
		if err := rows.Scan(&x.StudentID, &x.StudentName, &x.RollNo, &x.Text, &x.Status, &x.Grade, &x.Feedback, &x.SubmittedAt); err != nil {
			return nil, err
		}
		list = append(list, x)
	}
	return list, rows.Err()
}

// SubmitHomework saves a student's answer. Re-submitting replaces the text,
// but an already graded answer stays graded until the teacher re-grades it.
func SubmitHomework(assignmentID, studentID int, text string) error {
	_, err := DB.Exec(`
		INSERT INTO assignment_submissions (assignment_id, student_id, submission_text, status, submitted_at)
		VALUES ($1, $2, $3, 'submitted', now())
		ON CONFLICT (assignment_id, student_id)
		DO UPDATE SET submission_text = EXCLUDED.submission_text, submitted_at = now(),
		              status = 'submitted', grade = '', feedback = ''`,
		assignmentID, studentID, text)
	return err
}

// GradeHomework records a grade and feedback for a submitted answer.
func GradeHomework(assignmentID, studentID int, grade, feedback string) error {
	res, err := DB.Exec(`
		UPDATE assignment_submissions SET status = 'graded', grade = $3, feedback = $4
		WHERE assignment_id = $1 AND student_id = $2`, assignmentID, studentID, grade, feedback)
	return mustAffect(res, err) // ErrNotFound = nothing submitted yet, so nothing to grade
}
