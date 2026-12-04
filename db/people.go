package db

import (
	"database/sql"
	"errors"
	"strings"

	"school-monitor/models"
)

// ---------- Classes and subjects (used by many dropdowns) ----------

// Classes returns every class that has at least one student, e.g. ["10", "9"].
func Classes() ([]string, error) {
	return strings1(`SELECT DISTINCT class FROM students ORDER BY class`)
}

// Subjects returns every subject taught by at least one teacher.
func Subjects() ([]string, error) {
	return strings1(`SELECT DISTINCT subject FROM teachers ORDER BY subject`)
}

// strings1 runs a query that returns a single text column.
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

// CountPeople returns how many students and teachers there are.
func CountPeople() (students, teachers int, err error) {
	err = DB.QueryRow(`SELECT (SELECT COUNT(*) FROM students), (SELECT COUNT(*) FROM teachers)`).Scan(&students, &teachers)
	return students, teachers, err
}

// ---------- Students ----------

const studentColumns = `id, roll_no, name, class, section, parent_phone,
	face_signature IS NOT NULL, webauthn_cred_id IS NOT NULL`

func scanStudents(rows *sql.Rows) ([]models.Student, error) {
	defer rows.Close()
	var list []models.Student
	for rows.Next() {
		var s models.Student
		if err := rows.Scan(&s.ID, &s.RollNo, &s.Name, &s.Class, &s.Section, &s.ParentPhone, &s.HasFace, &s.HasBiometric); err != nil {
			return nil, err
		}
		list = append(list, s)
	}
	return list, rows.Err()
}

// ListStudents returns all students, or those matching search (name, roll,
// class, section or phone; case-insensitive).
func ListStudents(search string) ([]models.Student, error) {
	if search == "" {
		rows, err := DB.Query(`SELECT ` + studentColumns + ` FROM students ORDER BY class, roll_no`)
		if err != nil {
			return nil, err
		}
		return scanStudents(rows)
	}
	// Escape LIKE wildcards so searching for "50%" means the text "50%".
	pattern := "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(search) + "%"
	rows, err := DB.Query(`SELECT `+studentColumns+` FROM students
		WHERE roll_no ILIKE $1 OR name ILIKE $1 OR class ILIKE $1 OR section ILIKE $1 OR parent_phone ILIKE $1
		ORDER BY class, roll_no`, pattern)
	if err != nil {
		return nil, err
	}
	return scanStudents(rows)
}

// StudentByID loads one student.
func StudentByID(id int) (models.Student, error) {
	rows, err := DB.Query(`SELECT `+studentColumns+` FROM students WHERE id = $1`, id)
	if err != nil {
		return models.Student{}, err
	}
	list, err := scanStudents(rows)
	if err != nil {
		return models.Student{}, err
	}
	if len(list) == 0 {
		return models.Student{}, ErrNotFound
	}
	return list[0], nil
}

// CreateStudent enrolls a student. A duplicate roll number returns a unique-violation error.
func CreateStudent(s models.Student) error {
	_, err := DB.Exec(`INSERT INTO students (roll_no, name, class, section, parent_phone)
		VALUES ($1, $2, $3, $4, $5)`, s.RollNo, s.Name, s.Class, s.Section, s.ParentPhone)
	return err
}

// UpdateStudent changes a student's details (roll number stays fixed).
func UpdateStudent(s models.Student) error {
	res, err := DB.Exec(`UPDATE students SET name = $1, class = $2, section = $3, parent_phone = $4 WHERE id = $5`,
		s.Name, s.Class, s.Section, s.ParentPhone, s.ID)
	return mustAffect(res, err)
}

// DeleteStudent removes a student; attendance, marks, fees etc. go with them (ON DELETE CASCADE).
func DeleteStudent(id int) error {
	res, err := DB.Exec(`DELETE FROM students WHERE id = $1`, id)
	return mustAffect(res, err)
}

// ---------- Teachers ----------

// ListTeachers returns all teachers ordered by name.
func ListTeachers() ([]models.Teacher, error) {
	rows, err := DB.Query(`SELECT id, name, email, phone, subject FROM teachers ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []models.Teacher
	for rows.Next() {
		var t models.Teacher
		if err := rows.Scan(&t.ID, &t.Name, &t.Email, &t.Phone, &t.Subject); err != nil {
			return nil, err
		}
		list = append(list, t)
	}
	return list, rows.Err()
}

// CreateTeacher adds a teacher. A duplicate email returns a unique-violation error.
func CreateTeacher(t models.Teacher) error {
	_, err := DB.Exec(`INSERT INTO teachers (name, email, phone, subject) VALUES ($1, $2, $3, $4)`,
		t.Name, t.Email, t.Phone, t.Subject)
	return err
}

// UpdateTeacher changes a teacher's details.
func UpdateTeacher(t models.Teacher) error {
	res, err := DB.Exec(`UPDATE teachers SET name = $1, email = $2, phone = $3, subject = $4 WHERE id = $5`,
		t.Name, t.Email, t.Phone, t.Subject, t.ID)
	return mustAffect(res, err)
}

// DeleteTeacher removes a teacher. Their timetable slots become free periods
// (ON DELETE SET NULL) instead of disappearing.
func DeleteTeacher(id int) error {
	res, err := DB.Exec(`DELETE FROM teachers WHERE id = $1`, id)
	return mustAffect(res, err)
}

// mustAffect turns "no rows changed" into ErrNotFound, so a stale form
// (e.g. deleting something already deleted) is reported instead of ignored.
func mustAffect(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// notFound converts sql.ErrNoRows into ErrNotFound.
func notFound(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}
