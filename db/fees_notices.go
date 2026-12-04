package db

import (
	"school-monitor/models"
)

// ---------- Fees ----------

// ListFees returns invoices, newest due date first. studentID != 0 limits it to one student.
func ListFees(studentID int) ([]models.Fee, error) {
	rows, err := DB.Query(`
		SELECT f.id, f.student_id, s.name, s.roll_no, s.class, f.title,
		       f.amount::float8, f.paid_amount::float8, f.due_date::text
		FROM fees f
		JOIN students s ON s.id = f.student_id
		WHERE ($1 = 0 OR f.student_id = $1)
		ORDER BY f.due_date DESC, f.id DESC`, studentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []models.Fee
	for rows.Next() {
		var f models.Fee
		if err := rows.Scan(&f.ID, &f.StudentID, &f.StudentName, &f.RollNo, &f.Class, &f.Title,
			&f.Amount, &f.Paid, &f.DueDate); err != nil {
			return nil, err
		}
		list = append(list, f)
	}
	return list, rows.Err()
}

// CreateFee bills a student.
func CreateFee(studentID int, title string, amount float64, dueDate string) error {
	_, err := DB.Exec(`INSERT INTO fees (student_id, title, amount, due_date) VALUES ($1, $2, $3, $4)`,
		studentID, title, amount, dueDate)
	return err
}

// RecordPayment adds a payment in ONE statement, so two clerks paying at the
// same moment cannot overwrite each other. Paying more than is owed is refused
// (the CHECK constraint fails) instead of being silently capped.
func RecordPayment(feeID int, amount float64) error {
	res, err := DB.Exec(`UPDATE fees SET paid_amount = paid_amount + $2 WHERE id = $1`, feeID, amount)
	return mustAffect(res, err)
}

// DeleteFee removes an invoice.
func DeleteFee(id int) error {
	res, err := DB.Exec(`DELETE FROM fees WHERE id = $1`, id)
	return mustAffect(res, err)
}

// ---------- Notices ----------

const noticeColumns = `id, title, content, class, share_token, to_char(created_at, 'YYYY-MM-DD HH24:MI')`

// ListNotices returns notices, newest first. class != "" shows only notices for
// everyone plus that class (what a student should see).
func ListNotices(class string) ([]models.Notice, error) {
	rows, err := DB.Query(`SELECT `+noticeColumns+` FROM notices
		WHERE ($1 = '' OR class = 'All' OR class = $1)
		ORDER BY created_at DESC, id DESC`, class)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []models.Notice
	for rows.Next() {
		var n models.Notice
		if err := rows.Scan(&n.ID, &n.Title, &n.Content, &n.Class, &n.ShareToken, &n.CreatedAt); err != nil {
			return nil, err
		}
		list = append(list, n)
	}
	return list, rows.Err()
}

// CreateNotice publishes a notice with its parent share token.
func CreateNotice(n models.Notice) error {
	_, err := DB.Exec(`INSERT INTO notices (title, content, class, share_token) VALUES ($1, $2, $3, $4)`,
		n.Title, n.Content, n.Class, n.ShareToken)
	return err
}

// DeleteNotice removes a notice; its share link stops working.
func DeleteNotice(id int) error {
	res, err := DB.Exec(`DELETE FROM notices WHERE id = $1`, id)
	return mustAffect(res, err)
}

// NoticeByToken finds the notice behind a parent share link.
func NoticeByToken(token string) (models.Notice, error) {
	var n models.Notice
	err := DB.QueryRow(`SELECT `+noticeColumns+` FROM notices WHERE share_token = $1`, token).
		Scan(&n.ID, &n.Title, &n.Content, &n.Class, &n.ShareToken, &n.CreatedAt)
	return n, notFound(err)
}
