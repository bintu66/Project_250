package db

import (
	"database/sql"
	"time"

	"school-monitor/models"
)

// In every query below, "attended" = present or late, and rates are divided by
// present + late + absent. Excused days count neither way.

// AttendanceSheet returns the students of a class with their status on a date.
func AttendanceSheet(class, date string) ([]models.AttendanceRow, error) {
	rows, err := DB.Query(`
		SELECT s.id, s.roll_no, s.name, s.section, COALESCE(a.status, ''), COALESCE(a.method, '')
		FROM students s
		LEFT JOIN attendance a ON a.student_id = s.id AND a.date = $2
		WHERE s.class = $1
		ORDER BY s.roll_no`, class, date)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []models.AttendanceRow
	for rows.Next() {
		var r models.AttendanceRow
		if err := rows.Scan(&r.StudentID, &r.RollNo, &r.Name, &r.Section, &r.Status, &r.Method); err != nil {
			return nil, err
		}
		list = append(list, r)
	}
	return list, rows.Err()
}

// SaveAttendance stores statuses for many students on one date in a single
// transaction: either every row is saved or none is.
// It is the one place attendance is written, for manual, camera and biometric modes.
func SaveAttendance(date, method string, statuses map[int]string) error {
	tx, err := DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() // does nothing after a successful Commit

	for studentID, status := range statuses {
		if err := upsertAttendance(tx, studentID, date, status, method); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// upsertAttendance inserts the day's record, or updates it if one already exists.
func upsertAttendance(tx *sql.Tx, studentID int, date, status, method string) error {
	_, err := tx.Exec(`
		INSERT INTO attendance (student_id, date, status, method)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (student_id, date)
		DO UPDATE SET status = EXCLUDED.status, method = EXCLUDED.method, marked_at = now()`,
		studentID, date, status, method)
	return err
}

// AttendanceSummary returns per-student totals for a class between two dates.
func AttendanceSummary(class, from, to string) ([]models.AttendanceSummary, error) {
	rows, err := DB.Query(`
		SELECT s.roll_no, s.name,
		       COUNT(*) FILTER (WHERE a.status = 'present'),
		       COUNT(*) FILTER (WHERE a.status = 'absent'),
		       COUNT(*) FILTER (WHERE a.status = 'late'),
		       COUNT(*) FILTER (WHERE a.status = 'excused')
		FROM students s
		LEFT JOIN attendance a ON a.student_id = s.id AND a.date BETWEEN $2 AND $3
		WHERE s.class = $1
		GROUP BY s.id
		ORDER BY s.roll_no`, class, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []models.AttendanceSummary
	for rows.Next() {
		var r models.AttendanceSummary
		if err := rows.Scan(&r.RollNo, &r.Name, &r.Present, &r.Absent, &r.Late, &r.Excused); err != nil {
			return nil, err
		}
		if counted := r.Present + r.Late + r.Absent; counted > 0 {
			r.HasRate = true
			r.Rate = float64(r.Present+r.Late) / float64(counted) * 100
		}
		list = append(list, r)
	}
	return list, rows.Err()
}

// DailyRates returns the school-wide attendance rate for each day in [from, to]
// that has records (dashboard trend chart).
func DailyRates(from, to string) ([]models.DailyRate, error) {
	rows, err := DB.Query(`
		SELECT date::text,
		       COUNT(*) FILTER (WHERE status IN ('present', 'late')),
		       COUNT(*) FILTER (WHERE status IN ('present', 'late', 'absent'))
		FROM attendance
		WHERE date BETWEEN $1 AND $2
		GROUP BY date
		ORDER BY date`, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []models.DailyRate
	for rows.Next() {
		var d string
		var attended, counted int
		if err := rows.Scan(&d, &attended, &counted); err != nil {
			return nil, err
		}
		if counted > 0 {
			list = append(list, models.DailyRate{Date: d, Rate: float64(attended) / float64(counted) * 100})
		}
	}
	return list, rows.Err()
}

// DayCounts returns how many students were marked on a date and how many attended.
func DayCounts(date string) (marked, attended int, err error) {
	err = DB.QueryRow(`
		SELECT COUNT(*), COUNT(*) FILTER (WHERE status IN ('present', 'late'))
		FROM attendance WHERE date = $1`, date).Scan(&marked, &attended)
	return marked, attended, err
}

// StudentAttendance returns attended and counted days for one student (report card).
func StudentAttendance(studentID int) (attended, counted int, err error) {
	err = DB.QueryRow(`
		SELECT COUNT(*) FILTER (WHERE status IN ('present', 'late')),
		       COUNT(*) FILTER (WHERE status IN ('present', 'late', 'absent'))
		FROM attendance WHERE student_id = $1`, studentID).Scan(&attended, &counted)
	return attended, counted, err
}

// RecentStatuses returns each student's statuses since a date, newest first,
// so the absence-streak rule can be applied in Go.
func RecentStatuses(since string) (map[int][]string, error) {
	rows, err := DB.Query(`
		SELECT student_id, status FROM attendance
		WHERE date >= $1
		ORDER BY student_id, date DESC`, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[int][]string)
	for rows.Next() {
		var id int
		var status string
		if err := rows.Scan(&id, &status); err != nil {
			return nil, err
		}
		out[id] = append(out[id], status)
	}
	return out, rows.Err()
}

// ---------- Camera and biometric demo modes ----------

// Roster returns every student with their enrolled demo credentials and today's status.
func Roster(date string) ([]models.RosterEntry, error) {
	rows, err := DB.Query(`
		SELECT s.id, s.roll_no, s.name, s.class,
		       COALESCE(s.face_signature, ''), COALESCE(s.webauthn_cred_id, ''),
		       COALESCE(a.status, ''), COALESCE(a.method, '')
		FROM students s
		LEFT JOIN attendance a ON a.student_id = s.id AND a.date = $1
		ORDER BY s.class, s.roll_no`, date)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []models.RosterEntry
	for rows.Next() {
		var r models.RosterEntry
		if err := rows.Scan(&r.ID, &r.RollNo, &r.Name, &r.Class, &r.FaceSignature, &r.WebAuthnCredID, &r.TodayStatus, &r.TodayMethod); err != nil {
			return nil, err
		}
		list = append(list, r)
	}
	return list, rows.Err()
}

// SetFaceSignature stores a student's camera signature.
func SetFaceSignature(studentID int, signature string) error {
	res, err := DB.Exec(`UPDATE students SET face_signature = $1 WHERE id = $2`, signature, studentID)
	return mustAffect(res, err)
}

// SetWebAuthnCredential stores a student's biometric credential ID.
func SetWebAuthnCredential(studentID int, credID string) error {
	res, err := DB.Exec(`UPDATE students SET webauthn_cred_id = $1 WHERE id = $2`, credID, studentID)
	return mustAffect(res, err)
}

// WebAuthnCredential returns a student's stored credential ID ("" if none).
func WebAuthnCredential(studentID int) (string, error) {
	var cred sql.NullString
	err := DB.QueryRow(`SELECT webauthn_cred_id FROM students WHERE id = $1`, studentID).Scan(&cred)
	return cred.String, notFound(err)
}

// markExcusedTx marks a student excused for each school day of an approved leave.
func markExcusedTx(tx *sql.Tx, studentID int, days []time.Time) error {
	for _, d := range days {
		if err := upsertAttendance(tx, studentID, d.Format("2006-01-02"), models.StatusExcused, "leave"); err != nil {
			return err
		}
	}
	return nil
}
