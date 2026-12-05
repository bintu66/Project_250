package models

// Leave is a leave request of a student or a teacher
type Leave struct {
	ID            int
	StudentID     int // only one of these is set
	TeacherID     int
	ApplicantName string
	ApplicantInfo string // "Class 10-A" or the teacher's subject
	StartDate     string
	EndDate       string
	Reason        string
	Status        string // pending, approved, rejected
	ReviewedBy    string
	CreatedAt     string

	// cover progress (teacher leaves only)
	LessonsToCover int
	LessonsCovered int
}

func (l Leave) IsTeacherLeave() bool { return l.TeacherID != 0 }
