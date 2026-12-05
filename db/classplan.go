package db

import (
	"database/sql"
	"errors"

	"school-monitor/models"
)

// ClassSubjects gives every subject of the class with its teacher and periods.
// a subject not saved yet comes with the default periods and no teacher
func ClassSubjects(class string) ([]models.ClassSubject, error) {
	rows, err := DB.Query(`SELECT cs.subject, COALESCE(cs.teacher_id, 0), COALESCE(t.name, ''), cs.periods
		FROM class_subjects cs LEFT JOIN teachers t ON t.id = cs.teacher_id
		WHERE cs.class = $1`, class)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	saved := map[string]models.ClassSubject{}
	for rows.Next() {
		var c models.ClassSubject
		if err := rows.Scan(&c.Subject, &c.TeacherID, &c.TeacherName, &c.Periods); err != nil {
			return nil, err
		}
		saved[c.Subject] = c
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var out []models.ClassSubject
	for _, subj := range models.SubjectsFor(class) {
		c, ok := saved[subj]
		if !ok {
			c = models.ClassSubject{Subject: subj, Periods: models.DefaultPeriods(class, subj)}
		}
		out = append(out, c)
	}
	return out, nil
}

// SaveClassPlan saves teachers + periods of a class and its class teacher, in one go
func SaveClassPlan(class string, plan []models.ClassSubject, classTeacherID int) error {
	tx, err := DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, c := range plan {
		if _, err := tx.Exec(`INSERT INTO class_subjects (class, subject, teacher_id, periods)
			VALUES ($1, $2, NULLIF($3, 0), $4)
			ON CONFLICT (class, subject) DO UPDATE SET teacher_id = EXCLUDED.teacher_id, periods = EXCLUDED.periods`,
			class, c.Subject, c.TeacherID, c.Periods); err != nil {
			return err
		}
	}
	// a teacher can be class teacher of only one class, so free them first
	if _, err := tx.Exec(`DELETE FROM class_teachers WHERE class = $1 OR teacher_id = $2`, class, classTeacherID); err != nil {
		return err
	}
	if classTeacherID != 0 {
		if _, err := tx.Exec(`INSERT INTO class_teachers (class, teacher_id) VALUES ($1, $2)`, class, classTeacherID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ClassTeacher gives the class teacher of a class (0, "" if none)
func ClassTeacher(class string) (int, string, error) {
	var id int
	var name string
	err := DB.QueryRow(`SELECT t.id, t.name FROM class_teachers c JOIN teachers t ON t.id = c.teacher_id
		WHERE c.class = $1`, class).Scan(&id, &name)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, "", nil
	}
	return id, name, err
}

// ClassTeacherOf gives the class a teacher is class teacher of ("" if none)
func ClassTeacherOf(teacherID int) (string, error) {
	var class string
	err := DB.QueryRow(`SELECT class FROM class_teachers WHERE teacher_id = $1`, teacherID).Scan(&class)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return class, err
}

// TeacherLoads: periods a week every teacher has in the plans of all classes
func TeacherLoads() (map[int]int, error) {
	rows, err := DB.Query(`SELECT teacher_id, SUM(periods) FROM class_subjects
		WHERE teacher_id IS NOT NULL GROUP BY teacher_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int]int{}
	for rows.Next() {
		var id, n int
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		out[id] = n
	}
	return out, rows.Err()
}

// SubjectsOfTeacher gives the subjects a teacher has in a class (from the plan).
// marks and homework of a teacher are limited to these
func SubjectsOfTeacher(teacherID int, class string) ([]string, error) {
	return strings1(`SELECT subject FROM class_subjects WHERE teacher_id = $1 AND class = $2 ORDER BY subject`, teacherID, class)
}

// ClassesOfTeacher: classes where the teacher has a subject or is class teacher
func ClassesOfTeacher(teacherID int) ([]string, error) {
	return strings1(`SELECT class FROM (
			SELECT class FROM class_subjects WHERE teacher_id = $1
			UNION SELECT class FROM class_teachers WHERE teacher_id = $1) x
		ORDER BY class::int`, teacherID)
}

// ClassTeacherMap: teacher id -> class they are class teacher of
func ClassTeacherMap() (map[int]string, error) {
	rows, err := DB.Query(`SELECT teacher_id, class FROM class_teachers`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int]string{}
	for rows.Next() {
		var id int
		var class string
		if err := rows.Scan(&id, &class); err != nil {
			return nil, err
		}
		out[id] = class
	}
	return out, rows.Err()
}
