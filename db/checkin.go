package db

import (
	"database/sql"
	"errors"

	"school-monitor/models"
)

// ---------- students checking in themselves ----------

// ErrAlreadySaved: a face / fingerprint is saved, only a teacher can remove it
var ErrAlreadySaved = errors.New("already saved")

// FaceAndFinger gives the saved face picture and fingerprint id ("" if none)
func FaceAndFinger(studentID int) (face, finger string, err error) {
	var f, c sql.NullString
	err = DB.QueryRow(`SELECT face_signature, webauthn_cred_id FROM students WHERE id = $1`, studentID).Scan(&f, &c)
	return f.String, c.String, notFound(err)
}

// SaveFaceOnce saves the face only if there is none yet (the student can't
// change it later, a teacher has to remove it first)
func SaveFaceOnce(studentID int, signature string) error {
	res, err := DB.Exec(`UPDATE students SET face_signature = $1 WHERE id = $2 AND face_signature IS NULL`, signature, studentID)
	if err := mustAffect(res, err); errors.Is(err, ErrNotFound) {
		return ErrAlreadySaved
	} else if err != nil {
		return err
	}
	return nil
}

// SaveFingerOnce: same for the fingerprint
func SaveFingerOnce(studentID int, credID string) error {
	res, err := DB.Exec(`UPDATE students SET webauthn_cred_id = $1 WHERE id = $2 AND webauthn_cred_id IS NULL`, credID, studentID)
	if err := mustAffect(res, err); errors.Is(err, ErrNotFound) {
		return ErrAlreadySaved
	} else if err != nil {
		return err
	}
	return nil
}

// ClearFace / ClearFinger: teacher removes it so it can be saved again
func ClearFace(studentID int) error {
	res, err := DB.Exec(`UPDATE students SET face_signature = NULL WHERE id = $1`, studentID)
	return mustAffect(res, err)
}

func ClearFinger(studentID int) error {
	res, err := DB.Exec(`UPDATE students SET webauthn_cred_id = NULL WHERE id = $1`, studentID)
	return mustAffect(res, err)
}

// CheckIn marks the student for the day. it only writes when the day is not
// marked yet or marked absent (came late). present / late / leave stay as they are.
// gives back what the day says after it
func CheckIn(studentID int, date, status, method string) (nowStatus, nowMethod string, err error) {
	_, err = DB.Exec(`
		INSERT INTO attendance (student_id, date, status, method) VALUES ($1, $2, $3, $4)
		ON CONFLICT (student_id, date) DO UPDATE
		SET status = EXCLUDED.status, method = EXCLUDED.method, marked_at = now()
		WHERE attendance.status = 'absent'`, studentID, date, status, method)
	if err != nil {
		return "", "", err
	}
	return DayOf(studentID, date)
}

// DayOf gives the status and method of one day ("" if not marked)
func DayOf(studentID int, date string) (status, method string, err error) {
	err = DB.QueryRow(`SELECT status, method FROM attendance WHERE student_id = $1 AND date = $2`, studentID, date).Scan(&status, &method)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", nil
	}
	return status, method, err
}

// StudentDays: the marked days of a student from a date, newest first
func StudentDays(studentID int, from string) ([]models.DayRecord, error) {
	rows, err := DB.Query(`SELECT date::text, status, method FROM attendance
		WHERE student_id = $1 AND date >= $2 ORDER BY date DESC`, studentID, from)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.DayRecord
	for rows.Next() {
		var d models.DayRecord
		if err := rows.Scan(&d.Date, &d.Status, &d.Method); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// ---------- "please mark me present" requests ----------

const requestColumns = `
	r.id, r.student_id, s.name, s.class, s.roll_no, r.date::text, r.note, r.status,
	COALESCE(r.decided_by, ''), COALESCE(a.status, '')
	FROM attendance_requests r
	JOIN students s ON s.id = r.student_id
	LEFT JOIN attendance a ON a.student_id = r.student_id AND a.date = r.date`

func scanRequests(rows *sql.Rows, err error) ([]models.AttendanceRequest, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.AttendanceRequest
	for rows.Next() {
		var q models.AttendanceRequest
		if err := rows.Scan(&q.ID, &q.StudentID, &q.StudentName, &q.Class, &q.RollNo, &q.Date,
			&q.Note, &q.Status, &q.DecidedBy, &q.NowStatus); err != nil {
			return nil, err
		}
		out = append(out, q)
	}
	return out, rows.Err()
}

// AskPresent saves a request. one per student per day (unique)
func AskPresent(studentID int, date, note string) error {
	_, err := DB.Exec(`INSERT INTO attendance_requests (student_id, date, note) VALUES ($1, $2, $3)`, studentID, date, note)
	return err
}

// MyRequests: requests of one student from a date
func MyRequests(studentID int, from string) ([]models.AttendanceRequest, error) {
	return scanRequests(DB.Query(`SELECT `+requestColumns+`
		WHERE r.student_id = $1 AND r.date >= $2 ORDER BY r.date DESC`, studentID, from))
}

// ClassRequests: pending ones first, then the decided ones from a date.
// class = "" gives every class (head teacher)
func ClassRequests(class, from string) ([]models.AttendanceRequest, error) {
	return scanRequests(DB.Query(`SELECT `+requestColumns+`
		WHERE ($1 = '' OR s.class = $1) AND (r.status = 'pending' OR r.date >= $2)
		ORDER BY r.status <> 'pending', r.date DESC, s.class::int, s.roll_no`, class, from))
}

// PendingRequests counts the open ones (class "" = every class)
func PendingRequests(class string) (int, error) {
	var n int
	err := DB.QueryRow(`SELECT COUNT(*) FROM attendance_requests r JOIN students s ON s.id = r.student_id
		WHERE r.status = 'pending' AND ($1 = '' OR s.class = $1)`, class).Scan(&n)
	return n, err
}

func RequestByID(id int) (models.AttendanceRequest, error) {
	list, err := scanRequests(DB.Query(`SELECT `+requestColumns+` WHERE r.id = $1`, id))
	if err != nil {
		return models.AttendanceRequest{}, err
	}
	if len(list) == 0 {
		return models.AttendanceRequest{}, ErrNotFound
	}
	return list[0], nil
}

// DecideRequest: decision is present, late or refused. present / late also
// write the register for that day (method "request"), in one transaction.
// leave days are not changed
func DecideRequest(id int, decision, by string) error {
	tx, err := DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var studentID int
	var date string
	err = tx.QueryRow(`UPDATE attendance_requests SET status = $2, decided_by = $3
		WHERE id = $1 AND status = 'pending' RETURNING student_id, date::text`, id, decision, by).Scan(&studentID, &date)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound // gone or decided already
	} else if err != nil {
		return err
	}
	if decision != "refused" {
		if _, err := tx.Exec(`
			INSERT INTO attendance (student_id, date, status, method) VALUES ($1, $2, $3, 'request')
			ON CONFLICT (student_id, date) DO UPDATE
			SET status = EXCLUDED.status, method = EXCLUDED.method, marked_at = now()
			WHERE attendance.status <> 'excused'`, studentID, date, decision); err != nil {
			return err
		}
	}
	return tx.Commit()
}
