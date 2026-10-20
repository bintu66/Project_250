package models

// User represents a login account.
// Each user has a role and optionally links to a student or teacher record.
type User struct {
	ID           int
	Username     string
	PasswordHash string
	Role         string // "admin", "teacher", "student", "parent"
	RefID        int    // points to students.id or teachers.id depending on role
}

// Student is a single student record.
type Student struct {
	ID           int
	RollNo       string
	Name         string
	Class        string
	Section      string
	ParentPhone  string
	FaceToken    string // stored face descriptor (for camera attendance later)
	WebAuthnCred string // stored credential ID (for fingerprint later)
	CreatedAt    string
}
