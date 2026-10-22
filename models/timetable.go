package models

// TimetableSlot represents a scheduled period in the weekly routine.
type TimetableSlot struct {
	ID          int    `json:"id"`
	Class       string `json:"class"`
	Day         string `json:"day"`       // "Mon", "Tue", "Wed", "Thu", "Fri"
	PeriodNo    int    `json:"period_no"` // 1, 2, 3, 4, 5
	StartTime   string `json:"start_time"`
	EndTime     string `json:"end_time"`
	Subject     string `json:"subject"`
	TeacherID   int    `json:"teacher_id"`
	TeacherName string `json:"teacher_name"`
}
