package models

// Roles a login account can have.
const (
	RoleAdmin   = "admin"
	RoleTeacher = "teacher"
	RoleStudent = "student"
)

// User is a login account. StudentID / TeacherID link the account to the person
// it belongs to (0 means "not linked", which is only allowed for admins).
type User struct {
	ID           int
	Username     string
	Role         string
	StudentID    int
	TeacherID    int
	TokenVersion int

	// Display name of the linked student or teacher (empty for admins).
	DisplayName string
}

// IsStaff is true for admins and teachers.
func (u User) IsStaff() bool { return u.Role == RoleAdmin || u.Role == RoleTeacher }

// IsAdmin is true for admins.
func (u User) IsAdmin() bool { return u.Role == RoleAdmin }

// IsStudent is true for student accounts.
func (u User) IsStudent() bool { return u.Role == RoleStudent }

// IsTeacher is true for teacher accounts.
func (u User) IsTeacher() bool { return u.Role == RoleTeacher }
