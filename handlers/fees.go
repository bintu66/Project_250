package handlers

import (
	"fmt"
	"html/template"
	"net/http"
	"school-monitor/db"
	"school-monitor/middleware"
	"school-monitor/models"
	"strconv"
	"time"
)

// FeesPage displays the campus fee ledger and dues tracker.
func FeesPage(w http.ResponseWriter, r *http.Request) {
	user := middleware.GetUser(r)

	statusFilter := r.URL.Query().Get("status")

	query := `
		SELECT f.id, f.student_id, s.name, s.roll_no, s.class,
		       f.title, f.amount, f.paid_amount, f.due_date, f.status
		FROM fees f
		JOIN students s ON s.id = f.student_id
	`
	var args []interface{}
	if statusFilter != "" && statusFilter != "all" {
		query += " WHERE f.status = ?"
		args = append(args, statusFilter)
	}
	query += " ORDER BY f.due_date DESC, f.id DESC"

	rows, err := db.DB.Query(query, args...)
	if err != nil {
		http.Error(w, "Database error: "+err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	var fees []models.FeeRecord
	var totalBilled, totalCollected, totalDues float64
	today := time.Now().Format("2006-01-02")

	for rows.Next() {
		var f models.FeeRecord
		if err := rows.Scan(&f.ID, &f.StudentID, &f.StudentName, &f.RollNo, &f.Class,
			&f.Title, &f.Amount, &f.PaidAmount, &f.DueDate, &f.Status); err == nil {

			f.DueAmount = f.Amount - f.PaidAmount
			if f.DueAmount < 0 {
				f.DueAmount = 0
			}
			f.IsOverdue = f.DueDate < today && f.Status != "paid"

			totalBilled += f.Amount
			totalCollected += f.PaidAmount
			totalDues += f.DueAmount

			fees = append(fees, f)
		}
	}

	// Fetch all students for the "Assign New Fee" dropdown
	sRows, _ := db.DB.Query("SELECT id, roll_no, name, class, section FROM students ORDER BY class, roll_no")
	var students []models.Student
	if sRows != nil {
		defer sRows.Close()
		for sRows.Next() {
			var s models.Student
			if sRows.Scan(&s.ID, &s.RollNo, &s.Name, &s.Class, &s.Section) == nil {
				students = append(students, s)
			}
		}
	}

	data := map[string]interface{}{
		"User":           user,
		"PageTitle":      "Fee Ledger & Dues Tracker",
		"Fees":           fees,
		"Students":       students,
		"StatusFilter":   statusFilter,
		"TotalBilled":    fmt.Sprintf("%.2f", totalBilled),
		"TotalCollected": fmt.Sprintf("%.2f", totalCollected),
		"TotalDues":      fmt.Sprintf("%.2f", totalDues),
		"DefaultDueDate": time.Now().AddDate(0, 1, 0).Format("2006-01-02"), // 1 month from now
	}

	tmpl := template.Must(template.ParseFiles("templates/layout.html", "templates/fees.html"))
	tmpl.ExecuteTemplate(w, "layout", data)
}

// FeeCreate creates a new fee invoice for a student.
func FeeCreate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Redirect(w, r, "/fees", http.StatusSeeOther)
		return
	}

	studentID, _ := strconv.Atoi(r.FormValue("student_id"))
	title := r.FormValue("title")
	amount, _ := strconv.ParseFloat(r.FormValue("amount"), 64)
	dueDate := r.FormValue("due_date")

	if studentID > 0 && title != "" && amount > 0 {
		if dueDate == "" {
			dueDate = time.Now().AddDate(0, 1, 0).Format("2006-01-02")
		}
		_, _ = db.DB.Exec(
			"INSERT INTO fees (student_id, title, amount, paid_amount, due_date, status) VALUES (?, ?, ?, 0, ?, 'pending')",
			studentID, title, amount, dueDate,
		)
	}

	http.Redirect(w, r, "/fees", http.StatusSeeOther)
}

// FeeRecordPayment records an incoming payment against an existing fee invoice.
func FeeRecordPayment(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Redirect(w, r, "/fees", http.StatusSeeOther)
		return
	}

	feeID, _ := strconv.Atoi(r.FormValue("fee_id"))
	payAmount, _ := strconv.ParseFloat(r.FormValue("pay_amount"), 64)

	if feeID > 0 && payAmount > 0 {
		var currentAmount, currentPaid float64
		err := db.DB.QueryRow("SELECT amount, paid_amount FROM fees WHERE id = ?", feeID).Scan(&currentAmount, &currentPaid)
		if err == nil {
			newPaid := currentPaid + payAmount
			newStatus := "partial"
			if newPaid >= currentAmount {
				newStatus = "paid"
			}

			_, _ = db.DB.Exec("UPDATE fees SET paid_amount = ?, status = ? WHERE id = ?", newPaid, newStatus, feeID)
		}
	}

	http.Redirect(w, r, "/fees", http.StatusSeeOther)
}

// FeeDelete removes a fee invoice.
func FeeDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Redirect(w, r, "/fees", http.StatusSeeOther)
		return
	}

	id := r.FormValue("id")
	if id != "" {
		_, _ = db.DB.Exec("DELETE FROM fees WHERE id = ?", id)
	}

	http.Redirect(w, r, "/fees", http.StatusSeeOther)
}
