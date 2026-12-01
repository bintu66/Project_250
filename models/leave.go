package models

// LeaveRequest represents a student or teacher leave application.
type LeaveRequest struct {
	ID            int    `json:"id"`
	ApplicantType string `json:"applicant_type"` // "student" or "teacher"
	ApplicantID   int    `json:"applicant_id"`
	ApplicantName string `json:"applicant_name"`
	ApplicantMeta string `json:"applicant_meta"` // e.g. "Grade 10-A" or "Mathematics"
	StartDate     string `json:"start_date"`
	EndDate       string `json:"end_date"`
	Reason        string `json:"reason"`
	Status        string `json:"status"` // "pending", "approved", "rejected"
	ReviewedBy    string `json:"reviewed_by"`
	CreatedAt     string `json:"created_at"`
}
