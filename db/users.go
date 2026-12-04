package db

import (
	"database/sql"
	"errors"

	"school-monitor/models"
)

// userColumns is shared by every user query so they all fill models.User the same way.
const userColumns = `
	u.id, u.username, u.role, COALESCE(u.student_id, 0), COALESCE(u.teacher_id, 0), u.token_version,
	COALESCE(s.name, t.name, '')`

const userFrom = `
	FROM users u
	LEFT JOIN students s ON s.id = u.student_id
	LEFT JOIN teachers t ON t.id = u.teacher_id`

func scanUser(row interface{ Scan(...any) error }) (models.User, error) {
	var u models.User
	err := row.Scan(&u.ID, &u.Username, &u.Role, &u.StudentID, &u.TeacherID, &u.TokenVersion, &u.DisplayName)
	if errors.Is(err, sql.ErrNoRows) {
		return u, ErrNotFound
	}
	return u, err
}

// UserByID loads an account (used on every request to check the token is still valid).
func UserByID(id int) (models.User, error) {
	return scanUser(DB.QueryRow(`SELECT `+userColumns+userFrom+` WHERE u.id = $1`, id))
}

// UserForLogin loads an account and its password hash by username.
func UserForLogin(username string) (models.User, string, error) {
	var hash string
	row := DB.QueryRow(`SELECT `+userColumns+`, u.password_hash`+userFrom+` WHERE u.username = $1`, username)
	var u models.User
	err := row.Scan(&u.ID, &u.Username, &u.Role, &u.StudentID, &u.TeacherID, &u.TokenVersion, &u.DisplayName, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		return u, "", ErrNotFound
	}
	return u, hash, err
}

// PasswordHash returns the stored bcrypt hash for a user.
func PasswordHash(userID int) (string, error) {
	var hash string
	err := DB.QueryRow(`SELECT password_hash FROM users WHERE id = $1`, userID).Scan(&hash)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return hash, err
}

// ListUsers returns all accounts for the admin settings page.
func ListUsers() ([]models.User, error) {
	rows, err := DB.Query(`SELECT ` + userColumns + userFrom + ` ORDER BY u.role, u.username`)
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

// CreateUser stores a new account. studentID / teacherID are 0 when not linked;
// the database CHECK constraints make sure the link matches the role.
func CreateUser(username, passwordHash, role string, studentID, teacherID int) error {
	_, err := DB.Exec(`INSERT INTO users (username, password_hash, role, student_id, teacher_id)
		VALUES ($1, $2, $3, NULLIF($4, 0), NULLIF($5, 0))`,
		username, passwordHash, role, studentID, teacherID)
	return err
}

// UpdatePassword stores a new hash and bumps token_version, which logs the user
// out on every other device (their old tokens no longer match).
func UpdatePassword(userID int, passwordHash string) (newVersion int, err error) {
	err = DB.QueryRow(`UPDATE users SET password_hash = $1, token_version = token_version + 1
		WHERE id = $2 RETURNING token_version`, passwordHash, userID).Scan(&newVersion)
	return newVersion, err
}

// DeleteUser removes an account.
func DeleteUser(id int) error {
	_, err := DB.Exec(`DELETE FROM users WHERE id = $1`, id)
	return err
}

// CountAdmins is used to stop the last admin account from being deleted.
func CountAdmins() (int, error) {
	var n int
	err := DB.QueryRow(`SELECT COUNT(*) FROM users WHERE role = 'admin'`).Scan(&n)
	return n, err
}
