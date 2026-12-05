package models

// login roles
const (
	RoleAdmin   = "admin"
	RoleTeacher = "teacher"
	RoleStudent = "student"
)

// User is a login. StudentID / TeacherID say whose login it is
// (0 = none, only ok for admin)
type User struct {
	ID           int
	Username     string
	Role         string
	StudentID    int
	TeacherID    int
	TokenVersion int

	// name of the student / teacher (empty for admin)
	DisplayName string
	Designation string // only for teachers, like "Head Teacher"
}

// RoleLabel is shown under the name: Head Teacher, Teacher, Student...
func (u User) RoleLabel() string {
	switch {
	case u.Role == RoleStudent:
		return "Student"
	case u.Designation != "":
		return u.Designation
	case u.Role == RoleAdmin:
		return "Admin"
	}
	return "Teacher"
}

func (u User) IsStaff() bool { return u.Role == RoleAdmin || u.Role == RoleTeacher }

func (u User) IsAdmin() bool { return u.Role == RoleAdmin }

func (u User) IsStudent() bool { return u.Role == RoleStudent }

func (u User) IsTeacher() bool { return u.Role == RoleTeacher }
