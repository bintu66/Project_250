package db

import (
	"database/sql"
	"errors"
	"strings"

	"school-monitor/models"
)

func CountPeople() (students, teachers int, err error) {
	err = DB.QueryRow(`SELECT (SELECT COUNT(*) FROM students), (SELECT COUNT(*) FROM teachers)`).Scan(&students, &teachers)
	return students, teachers, err
}

// ---------- students ----------

const studentColumns = `id, roll_no, name, class, section, parent_phone,
	gender, guardian_name, address, COALESCE(to_char(birth_date, 'YYYY-MM-DD'), ''), blood_group,
	face_signature IS NOT NULL, webauthn_cred_id IS NOT NULL`

func scanStudents(rows *sql.Rows) ([]models.Student, error) {
	defer rows.Close()
	var list []models.Student
	for rows.Next() {
		var s models.Student
		if err := rows.Scan(&s.ID, &s.RollNo, &s.Name, &s.Class, &s.Section, &s.ParentPhone,
			&s.Gender, &s.GuardianName, &s.Address, &s.BirthDate, &s.BloodGroup, &s.HasFace, &s.HasBiometric); err != nil {
			return nil, err
		}
		list = append(list, s)
	}
	return list, rows.Err()
}

// ListStudents gives the students of one class ("" = all classes),
// search matches name, roll or phone
func ListStudents(class, search string) ([]models.Student, error) {
	// escape % and _ so searching "50%" means the text 50%
	pattern := "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(search) + "%"
	rows, err := DB.Query(`SELECT `+studentColumns+` FROM students
		WHERE ($1 = '' OR class = $1)
		  AND ($2 = '' OR name ILIKE $3 OR roll_no::text = $2 OR parent_phone ILIKE $3
		       OR guardian_name ILIKE $3)
		ORDER BY class::int, section, roll_no`, class, search, pattern)
	if err != nil {
		return nil, err
	}
	return scanStudents(rows)
}

// NextRolls gives the next free roll for every class+section, key is like "7-A".
// used to fill the roll box in the add form
func NextRolls() (map[string]int, error) {
	rows, err := DB.Query(`SELECT class || '-' || section, MAX(roll_no) + 1 FROM students GROUP BY class, section`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	next := map[string]int{}
	for rows.Next() {
		var key string
		var n int
		if err := rows.Scan(&key, &n); err != nil {
			return nil, err
		}
		next[key] = n
	}
	return next, rows.Err()
}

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

// CreateStudent adds a student, and a login too if passwordHash != "".
// the login id is made from the new id (s1023), so it gives it back.
// one transaction, so we never get a student with a half made login
func CreateStudent(s models.Student, passwordHash string) (id int, username string, err error) {
	tx, err := DB.Begin()
	if err != nil {
		return 0, "", err
	}
	defer tx.Rollback()
	err = tx.QueryRow(`INSERT INTO students (roll_no, name, class, section, parent_phone,
			gender, guardian_name, address, birth_date, blood_group)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NULLIF($9, '')::date, $10) RETURNING id`,
		s.RollNo, s.Name, s.Class, s.Section, s.ParentPhone,
		s.Gender, s.GuardianName, s.Address, s.BirthDate, s.BloodGroup).Scan(&id)
	if err != nil {
		return 0, "", err
	}
	if passwordHash != "" {
		username = models.StudentUsername(id)
		if _, err := tx.Exec(`INSERT INTO users (username, password_hash, role, student_id) VALUES ($1, $2, 'student', $3)`,
			username, passwordHash, id); err != nil {
			return 0, "", err
		}
	}
	return id, username, tx.Commit()
}

// UpdateStudent saves the edit form (roll can change too when class changes)
func UpdateStudent(s models.Student) error {
	res, err := DB.Exec(`UPDATE students SET roll_no = $1, name = $2, class = $3, section = $4, parent_phone = $5,
			gender = $6, guardian_name = $7, address = $8, birth_date = NULLIF($9, '')::date, blood_group = $10
		WHERE id = $11`,
		s.RollNo, s.Name, s.Class, s.Section, s.ParentPhone,
		s.Gender, s.GuardianName, s.Address, s.BirthDate, s.BloodGroup, s.ID)
	return mustAffect(res, err)
}

// DeleteStudent: attendance, marks, fees etc go too (ON DELETE CASCADE)
func DeleteStudent(id int) error {
	res, err := DB.Exec(`DELETE FROM students WHERE id = $1`, id)
	return mustAffect(res, err)
}

// ---------- teachers ----------

func ListTeachers() ([]models.Teacher, error) {
	rows, err := DB.Query(`SELECT id, name, email, phone, subject, designation FROM teachers
		ORDER BY array_position(ARRAY['Head Teacher', 'Assistant Head Teacher', 'Senior Teacher'], designation), name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []models.Teacher
	for rows.Next() {
		var t models.Teacher
		if err := rows.Scan(&t.ID, &t.Name, &t.Email, &t.Phone, &t.Subject, &t.Designation); err != nil {
			return nil, err
		}
		list = append(list, t)
	}
	return list, rows.Err()
}

// CreateTeacher adds a teacher (+ login if username != ""), same idea as CreateStudent
func CreateTeacher(t models.Teacher, username, passwordHash string) error {
	tx, err := DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var id int
	err = tx.QueryRow(`INSERT INTO teachers (name, email, phone, subject, designation) VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		t.Name, t.Email, t.Phone, t.Subject, t.Designation).Scan(&id)
	if err != nil {
		return err
	}
	if username != "" {
		if _, err := tx.Exec(`INSERT INTO users (username, password_hash, role, teacher_id) VALUES ($1, $2, 'teacher', $3)`,
			username, passwordHash, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func UpdateTeacher(t models.Teacher) error {
	res, err := DB.Exec(`UPDATE teachers SET name = $1, email = $2, phone = $3, subject = $4, designation = $5 WHERE id = $6`,
		t.Name, t.Email, t.Phone, t.Subject, t.Designation, t.ID)
	return mustAffect(res, err)
}

// DeleteTeacher: their timetable periods become free (ON DELETE SET NULL)
func DeleteTeacher(id int) error {
	res, err := DB.Exec(`DELETE FROM teachers WHERE id = $1`, id)
	return mustAffect(res, err)
}

// mustAffect: no row changed = ErrNotFound
// (like deleting something that is already deleted)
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

func notFound(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// StudentIDsInClass: to check a sheet only has students of that class
func StudentIDsInClass(class string) (map[int]bool, error) {
	rows, err := DB.Query(`SELECT id FROM students WHERE class = $1`, class)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := map[int]bool{}
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids[id] = true
	}
	return ids, rows.Err()
}
