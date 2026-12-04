package models

// Leave is a leave request from one student or one teacher.
type Leave struct {
	ID            int
	StudentID     int // exactly one of StudentID / TeacherID is set
	TeacherID     int
	ApplicantName string
	ApplicantInfo string // "Class 10-A" or the teacher's subject
	StartDate     string
	EndDate       string
	Reason        string
	Status        string // pending, approved, rejected
	ReviewedBy    string
	CreatedAt     string

	// Cover progress for approved teacher leaves.
	LessonsToCover int
	LessonsCovered int
}

// IsTeacherLeave reports whether the applicant is a teacher.
func (l Leave) IsTeacherLeave() bool { return l.TeacherID != 0 }
