package db

import (
	"school-monitor/models"
)

// ListAssignments with counts (class "" = all).
// if studentID != 0 each one also has that student's own status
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

func AssignmentByID(id int) (models.Assignment, error) {
	var a models.Assignment
	err := DB.QueryRow(`SELECT id, title, description, class, subject, due_date::text FROM assignments WHERE id = $1`, id).
		Scan(&a.ID, &a.Title, &a.Description, &a.Class, &a.Subject, &a.DueDate)
	return a, notFound(err)
}

func CreateAssignment(a models.Assignment) error {
	_, err := DB.Exec(`INSERT INTO assignments (title, description, class, subject, due_date) VALUES ($1, $2, $3, $4, $5)`,
		a.Title, a.Description, a.Class, a.Subject, a.DueDate)
	return err
}

// DeleteAssignment, answers are deleted too
func DeleteAssignment(id int) error {
	res, err := DB.Exec(`DELETE FROM assignments WHERE id = $1`, id)
	return mustAffect(res, err)
}

// Submissions: every student of the class with their answer
// (Status "" = not given). studentID != 0 = only that student
func Submissions(a models.Assignment, studentID int) ([]models.Submission, error) {
	rows, err := DB.Query(`
		SELECT s.id, s.name, s.roll_no,
		       COALESCE(x.submission_text, ''), COALESCE(x.status, ''), COALESCE(x.grade, ''), COALESCE(x.feedback, ''),
		       COALESCE(to_char(x.submitted_at, 'YYYY-MM-DD HH24:MI'), '')
		FROM students s
		LEFT JOIN assignment_submissions x ON x.student_id = s.id AND x.assignment_id = $1
		WHERE s.class = $2 AND ($3 = 0 OR s.id = $3)
		ORDER BY s.section, s.roll_no`, a.ID, a.Class, studentID)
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

// SubmitHomework saves the answer. sending again replaces the text
// and the teacher has to check it again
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

// GradeHomework saves grade + comment
func GradeHomework(assignmentID, studentID int, grade, feedback string) error {
	res, err := DB.Exec(`
		UPDATE assignment_submissions SET status = 'graded', grade = $3, feedback = $4
		WHERE assignment_id = $1 AND student_id = $2`, assignmentID, studentID, grade, feedback)
	return mustAffect(res, err) // nothing submitted = nothing to grade
}
