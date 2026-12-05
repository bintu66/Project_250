package db

import (
	"database/sql"
	"errors"
	"strings"

	"school-monitor/models"
)

// same columns for every user query so they all fill models.User the same
const userColumns = `
	u.id, u.username, u.role, COALESCE(u.student_id, 0), COALESCE(u.teacher_id, 0), u.token_version,
	COALESCE(s.name, t.name, ''), COALESCE(t.designation, '')`

const userFrom = `
	FROM users u
	LEFT JOIN students s ON s.id = u.student_id
	LEFT JOIN teachers t ON t.id = u.teacher_id`

func scanUser(row interface{ Scan(...any) error }) (models.User, error) {
	var u models.User
	err := row.Scan(&u.ID, &u.Username, &u.Role, &u.StudentID, &u.TeacherID, &u.TokenVersion, &u.DisplayName, &u.Designation)
	if errors.Is(err, sql.ErrNoRows) {
		return u, ErrNotFound
	}
	return u, err
}

// UserByID runs on every request (to check the token is still ok)
func UserByID(id int) (models.User, error) {
	return scanUser(DB.QueryRow(`SELECT `+userColumns+userFrom+` WHERE u.id = $1`, id))
}

// ErrManyAccounts: a phone number that belongs to more than one login
var ErrManyAccounts = errors.New("more than one account")

// UserForLogin finds a login by user id, or by phone number
// (teacher's phone or the guardian phone of a student) + the password hash
func UserForLogin(idOrPhone string) (models.User, string, error) {
	rows, err := DB.Query(`SELECT `+userColumns+`, u.password_hash`+userFrom+`
		WHERE u.username = $1
		   OR ($2 <> '' AND NOT EXISTS (SELECT 1 FROM users WHERE username = $1)
		       AND (regexp_replace(t.phone, '\D', '', 'g') = $2 OR regexp_replace(s.parent_phone, '\D', '', 'g') = $2))
		LIMIT 2`, idOrPhone, phoneDigits(idOrPhone))
	if err != nil {
		return models.User{}, "", err
	}
	defer rows.Close()
	var found []models.User
	var hash string
	for rows.Next() {
		var u models.User
		if err := rows.Scan(&u.ID, &u.Username, &u.Role, &u.StudentID, &u.TeacherID, &u.TokenVersion,
			&u.DisplayName, &u.Designation, &hash); err != nil {
			return u, "", err
		}
		found = append(found, u)
	}
	if err := rows.Err(); err != nil {
		return models.User{}, "", err
	}
	switch len(found) {
	case 0:
		return models.User{}, "", ErrNotFound
	case 1:
		return found[0], hash, nil
	}
	return models.User{}, "", ErrManyAccounts
}

// phoneDigits: "01711-000101" -> "01711000101". "" if it does not look like a phone
func phoneDigits(s string) string {
	var b []byte
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c >= '0' && c <= '9':
			b = append(b, c)
		case c == ' ' || c == '-' || c == '+':
		default:
			return ""
		}
	}
	if len(b) < 6 {
		return ""
	}
	return string(b)
}

func PasswordHash(userID int) (string, error) {
	var hash string
	err := DB.QueryRow(`SELECT password_hash FROM users WHERE id = $1`, userID).Scan(&hash)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return hash, err
}

// ListUsers gives the logins of one role (students: of one class).
// search != "" looks at every login by user id or name instead
func ListUsers(role, class, search string) ([]models.User, error) {
	pattern := "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(search) + "%"
	rows, err := DB.Query(`SELECT `+userColumns+userFrom+`
		WHERE CASE WHEN $3 <> '' THEN u.username ILIKE $4 OR COALESCE(s.name, t.name, '') ILIKE $4
		           ELSE u.role = $1 AND ($2 = '' OR s.class = $2) END
		ORDER BY CASE u.role WHEN 'admin' THEN 0 WHEN 'teacher' THEN 1 ELSE 2 END,
		         s.class::int, s.roll_no, u.username`, role, class, search, pattern)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var users []models.User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		users = append(users, u)
	}
	return users, rows.Err()
}

// CreateUser saves a login. studentID / teacherID are 0 when not linked,
// the db CHECKs make sure the link fits the role
func CreateUser(username, passwordHash, role string, studentID, teacherID int) error {
	_, err := DB.Exec(`INSERT INTO users (username, password_hash, role, student_id, teacher_id)
		VALUES ($1, $2, $3, NULLIF($4, 0), NULLIF($5, 0))`,
		username, passwordHash, role, studentID, teacherID)
	return err
}

// UsernameOfStudent gives the login name of a student ("" if there is none)
func UsernameOfStudent(studentID int) (string, error) {
	var name string
	err := DB.QueryRow(`SELECT username FROM users WHERE student_id = $1 LIMIT 1`, studentID).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return name, err
}

// UpdatePassword saves the new hash and adds 1 to token_version,
// so every old token (other devices) stops working
func UpdatePassword(userID int, passwordHash string) (newVersion int, err error) {
	err = DB.QueryRow(`UPDATE users SET password_hash = $1, token_version = token_version + 1
		WHERE id = $2 RETURNING token_version`, passwordHash, userID).Scan(&newVersion)
	return newVersion, err
}

func DeleteUser(id int) error {
	_, err := DB.Exec(`DELETE FROM users WHERE id = $1`, id)
	return err
}

// SetRole switches a teacher login between teacher and admin
// (to give someone head teacher rights)
func SetRole(userID int, role string) error {
	res, err := DB.Exec(`UPDATE users SET role = $2 WHERE id = $1 AND teacher_id IS NOT NULL`, userID, role)
	return mustAffect(res, err)
}

// CountAdmins: so the last admin cant be deleted
func CountAdmins() (int, error) {
	var n int
	err := DB.QueryRow(`SELECT COUNT(*) FROM users WHERE role = 'admin'`).Scan(&n)
	return n, err
}

// ---------- forgot password ----------

// AskNewPassword saves a "forgot password" request (only one open per user)
func AskNewPassword(userID int) error {
	_, err := DB.Exec(`INSERT INTO password_requests (user_id) VALUES ($1) ON CONFLICT DO NOTHING`, userID)
	return err
}

// PasswordRequests: open requests, oldest first (the head teacher sees them)
func PasswordRequests() ([]models.User, error) {
	rows, err := DB.Query(`SELECT ` + userColumns + userFrom + `
		JOIN password_requests p ON p.user_id = u.id AND NOT p.done
		ORDER BY p.created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []models.User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, u)
	}
	return list, rows.Err()
}

// SetPasswordFor: admin sets a new password, the open request is done too
func SetPasswordFor(userID int, passwordHash string) error {
	tx, err := DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.Exec(`UPDATE users SET password_hash = $1, token_version = token_version + 1 WHERE id = $2`, passwordHash, userID)
	if err := mustAffect(res, err); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE password_requests SET done = true WHERE user_id = $1 AND NOT done`, userID); err != nil {
		return err
	}
	return tx.Commit()
}
