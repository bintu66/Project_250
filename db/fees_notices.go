package db

import (
	"school-monitor/models"
)

// ---------- fees ----------

// ListFees, latest due date first, then by class and roll. studentID != 0 = only that student
func ListFees(studentID int) ([]models.Fee, error) {
	rows, err := DB.Query(`
		SELECT f.id, f.student_id, s.name, s.roll_no, s.class, f.title,
		       f.amount::float8, f.paid_amount::float8, f.due_date::text
		FROM fees f
		JOIN students s ON s.id = f.student_id
		WHERE ($1 = 0 OR f.student_id = $1)
		ORDER BY f.due_date DESC, f.title, s.class::int DESC, s.roll_no, f.id`, studentID)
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

func CreateFee(studentID int, title string, amount float64, dueDate string) error {
	_, err := DB.Exec(`INSERT INTO fees (student_id, title, amount, due_date) VALUES ($1, $2, $3, $4)`,
		studentID, title, amount, dueDate)
	return err
}

// CreateClassFee bills every student of a class at once, gives how many got it
func CreateClassFee(class, title string, amount float64, dueDate string) (int64, error) {
	res, err := DB.Exec(`INSERT INTO fees (student_id, title, amount, due_date)
		SELECT id, $2, $3, $4 FROM students WHERE class = $1`, class, title, amount, dueDate)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// RecordPayment adds the payment in ONE statement, so 2 people paying at the
// same time cant overwrite each other. paying too much fails on the CHECK
func RecordPayment(feeID int, amount float64) error {
	res, err := DB.Exec(`UPDATE fees SET paid_amount = paid_amount + $2 WHERE id = $1`, feeID, amount)
	return mustAffect(res, err)
}

func DeleteFee(id int) error {
	res, err := DB.Exec(`DELETE FROM fees WHERE id = $1`, id)
	return mustAffect(res, err)
}

// ---------- notices ----------

const noticeColumns = `id, title, content, class, share_token, to_char(created_at, 'YYYY-MM-DD HH24:MI')`

// ListNotices, newest first. class != "" = only for everyone + that class (student view)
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

func CreateNotice(n models.Notice) error {
	_, err := DB.Exec(`INSERT INTO notices (title, content, class, share_token) VALUES ($1, $2, $3, $4)`,
		n.Title, n.Content, n.Class, n.ShareToken)
	return err
}

func DeleteNotice(id int) error {
	res, err := DB.Exec(`DELETE FROM notices WHERE id = $1`, id)
	return mustAffect(res, err)
}

// PublicNotices: the newest notices for everyone (shown on the login page)
func PublicNotices(limit int) ([]models.Notice, error) {
	rows, err := DB.Query(`SELECT `+noticeColumns+` FROM notices WHERE class = 'All'
		ORDER BY created_at DESC, id DESC LIMIT $1`, limit)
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

// NoticeByToken finds the notice of a parent link
func NoticeByToken(token string) (models.Notice, error) {
	var n models.Notice
	err := DB.QueryRow(`SELECT `+noticeColumns+` FROM notices WHERE share_token = $1`, token).
		Scan(&n.ID, &n.Title, &n.Content, &n.Class, &n.ShareToken, &n.CreatedAt)
	return n, notFound(err)
}
