package services

import (
	"math"
	"time"
)

// check-in times (school starts with the 9:00 bell, tiffin at 11:15)
const (
	CheckInFrom  = 7 * 60     // 7:00, gate opens
	LateFrom     = 9 * 60     // after the first bell = late
	CheckInUntil = 11*60 + 15 // after tiffin: closed, ask the teacher
	FaceMatchMin = 0.95       // how alike two face pictures must be
	FaceSize     = 16 * 16    // the face is a 16x16 grey picture
)

// CheckInStatus says what a student gets for checking in at this time.
// open = false before 7:00 and after 11:15
func CheckInStatus(now time.Time) (status string, open bool) {
	m := now.Hour()*60 + now.Minute()
	if m < LateFrom {
		return "present", m >= CheckInFrom
	}
	return "late", m < CheckInUntil
}

// FaceSimilarity compares 2 face pictures (cosine similarity, 1 = same).
// only a demo: real face recognition needs a trained model
func FaceSimilarity(a, b []float64) float64 {
	if len(a) != len(b) || len(a) == 0 {
		return 0
	}
	var dot, na, nb float64
	for i := range a {
		dot += a[i] * b[i]
		na += a[i] * a[i]
		nb += b[i] * b[i]
	}
	if na == 0 || nb == 0 {
		return 0
	}
	return dot / math.Sqrt(na*nb)
}
