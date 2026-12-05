package db

import (
	"database/sql"
	"time"

	"school-monitor/models"
)

// in all queries here: attended = present or late,
// rate = attended / (present + late + absent). excused days dont count at all

// AttendanceSheet: students of a class with their status on a date
func AttendanceSheet(class, date string) ([]models.AttendanceRow, error) {
	rows, err := DB.Query(`
		SELECT s.id, s.roll_no, s.name, s.section, COALESCE(a.status, ''), COALESCE(a.method, '')
		FROM students s
		LEFT JOIN attendance a ON a.student_id = s.id AND a.date = $2
		WHERE s.class = $1
		ORDER BY s.section, s.roll_no`, class, date)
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

// SaveAttendance saves many students for one date in one transaction
// (all or nothing). register, camera and fingerprint all save through here
func SaveAttendance(date, method string, statuses map[int]string) error {
	tx, err := DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() // does nothing after Commit

	for studentID, status := range statuses {
		if err := upsertAttendance(tx, studentID, date, status, method); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// upsertAttendance: insert, or update if the day already has a row
func upsertAttendance(tx *sql.Tx, studentID int, date, status, method string) error {
	_, err := tx.Exec(`
		INSERT INTO attendance (student_id, date, status, method)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (student_id, date)
		DO UPDATE SET status = EXCLUDED.status, method = EXCLUDED.method, marked_at = now()`,
		studentID, date, status, method)
	return err
}

// AttendanceSummary: totals per student of a class between 2 dates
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
		ORDER BY s.section, s.roll_no`, class, from, to)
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

// DailyRates: attendance % of the whole school per day (dashboard chart)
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

// DayCounts: how many marked on a date and how many came
func DayCounts(date string) (marked, attended int, err error) {
	err = DB.QueryRow(`
		SELECT COUNT(*), COUNT(*) FILTER (WHERE status IN ('present', 'late'))
		FROM attendance WHERE date = $1`, date).Scan(&marked, &attended)
	return marked, attended, err
}

// StudentAttendance: attended and counted days of one student (report card)
func StudentAttendance(studentID int) (attended, counted int, err error) {
	err = DB.QueryRow(`
		SELECT COUNT(*) FILTER (WHERE status IN ('present', 'late')),
		       COUNT(*) FILTER (WHERE status IN ('present', 'late', 'absent'))
		FROM attendance WHERE student_id = $1`, studentID).Scan(&attended, &counted)
	return attended, counted, err
}

// ---------- camera and fingerprint demo ----------

// Roster: students of one class with saved face / fingerprint and status today
func Roster(class, date string) ([]models.RosterEntry, error) {
	rows, err := DB.Query(`
		SELECT s.id, s.roll_no, s.name, s.class,
		       COALESCE(s.face_signature, ''), COALESCE(s.webauthn_cred_id, ''),
		       COALESCE(a.status, ''), COALESCE(a.method, '')
		FROM students s
		LEFT JOIN attendance a ON a.student_id = s.id AND a.date = $1
		WHERE s.class = $2
		ORDER BY s.section, s.roll_no`, date, class)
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

func SetFaceSignature(studentID int, signature string) error {
	res, err := DB.Exec(`UPDATE students SET face_signature = $1 WHERE id = $2`, signature, studentID)
	return mustAffect(res, err)
}

func SetWebAuthnCredential(studentID int, credID string) error {
	res, err := DB.Exec(`UPDATE students SET webauthn_cred_id = $1 WHERE id = $2`, credID, studentID)
	return mustAffect(res, err)
}

// WebAuthnCredential gives the saved credential id ("" if none)
func WebAuthnCredential(studentID int) (string, error) {
	var cred sql.NullString
	err := DB.QueryRow(`SELECT webauthn_cred_id FROM students WHERE id = $1`, studentID).Scan(&cred)
	return cred.String, notFound(err)
}

// markExcusedTx marks a student excused on every school day of the leave
func markExcusedTx(tx *sql.Tx, studentID int, days []time.Time) error {
	for _, d := range days {
		if err := upsertAttendance(tx, studentID, d.Format("2006-01-02"), models.StatusExcused, "leave"); err != nil {
			return err
		}
	}
	return nil
}

// ClassDayCounts: students in a class, how many are marked on a date and how many came
func ClassDayCounts(class, date string) (size, marked, attended int, err error) {
	err = DB.QueryRow(`
		SELECT COUNT(*), COUNT(a.id), COUNT(*) FILTER (WHERE a.status IN ('present', 'late'))
		FROM students s LEFT JOIN attendance a ON a.student_id = s.id AND a.date = $2
		WHERE s.class = $1`, class, date).Scan(&size, &marked, &attended)
	return size, marked, attended, err
}
