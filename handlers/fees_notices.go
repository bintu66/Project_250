package handlers

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gorilla/mux"

	"school-monitor/db"
	"school-monitor/middleware"
	"school-monitor/models"
)

// ---------- Fees (admin only) ----------

// FeesPage lists invoices, optionally filtered by status, with totals.
func (s *Server) FeesPage(w http.ResponseWriter, r *http.Request) {
	all, err := db.ListFees(0)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	students, err := db.ListStudents("")
	if err != nil {
		s.serverError(w, r, err)
		return
	}

	filter := r.URL.Query().Get("status")
	today := s.Cfg.Today()
	var shown []models.Fee
	var billed, collected, overdue float64
	for _, f := range all {
		billed += f.Amount
		collected += f.Paid
		if f.IsOverdue(today) {
			overdue += f.Due()
		}
		if filter == "" || filter == f.Status() || (filter == "overdue" && f.IsOverdue(today)) {
			shown = append(shown, f)
		}
	}
	s.render(w, r, "fees.html", "Fees", map[string]any{
		"Fees": shown, "Students": students, "Filter": filter,
		"Billed": billed, "Collected": collected, "Outstanding": billed - collected, "Overdue": overdue,
		"DefaultDue": s.todayDate().AddDate(0, 1, 0).Format("2006-01-02"),
	})
}

// parseAmount accepts a money amount with at most two decimals.
func parseAmount(raw string) (float64, bool) {
	x, err := strconv.ParseFloat(raw, 64)
	return x, err == nil && x > 0 && x <= 10_000_000 && x*100 == float64(int64(x*100))
}

// FeeCreate bills a student.
func (s *Server) FeeCreate(w http.ResponseWriter, r *http.Request) {
	studentID, okID := positiveInt(r.FormValue("student_id"))
	title, okT := text(r, "title", 100)
	amount, okA := parseAmount(r.FormValue("amount"))
	due := r.FormValue("due_date")
	_, okD := parseDate(due)

	switch {
	case !okID || title == "" || !okT:
		redirectErr(w, r, "/fees", "Choose a student and enter a title (at most 100 characters).")
	case !okA:
		redirectErr(w, r, "/fees", "Amount must be a positive number with at most 2 decimals.")
	case !okD:
		redirectErr(w, r, "/fees", "Choose a valid due date.")
	default:
		if err := db.CreateFee(studentID, title, amount, due); err != nil {
			s.serverError(w, r, err)
			return
		}
		redirectMsg(w, r, "/fees", "Invoice created.")
	}
}

// FeePay records a payment. Paying more than the amount due is refused.
func (s *Server) FeePay(w http.ResponseWriter, r *http.Request) {
	id, okID := positiveInt(r.FormValue("fee_id"))
	amount, okA := parseAmount(r.FormValue("amount"))
	if !okID || !okA {
		redirectErr(w, r, "/fees", "Enter a positive payment amount.")
		return
	}
	err := db.RecordPayment(id, amount)
	switch {
	case errors.Is(err, db.ErrNotFound):
		redirectErr(w, r, "/fees", "That invoice no longer exists.")
	case db.IsCheckViolation(err):
		redirectErr(w, r, "/fees", "That payment is more than the amount still due.")
	case err != nil:
		s.serverError(w, r, err)
	default:
		redirectMsg(w, r, "/fees", "Payment of "+formatMoney(amount)+" recorded.")
	}
}

// FeeDelete removes an invoice.
func (s *Server) FeeDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := positiveInt(r.FormValue("id"))
	if !ok {
		redirectErr(w, r, "/fees", "Invalid invoice.")
		return
	}
	if err := db.DeleteFee(id); errors.Is(err, db.ErrNotFound) {
		redirectErr(w, r, "/fees", "That invoice no longer exists.")
		return
	} else if err != nil {
		s.serverError(w, r, err)
		return
	}
	redirectMsg(w, r, "/fees", "Invoice deleted.")
}

// ---------- Notices ----------

// NoticesPage lists notices. Students see only notices for everyone or their class.
func (s *Server) NoticesPage(w http.ResponseWriter, r *http.Request) {
	user := middleware.CurrentUser(r)
	class := ""
	if user.IsStudent() {
		student, err := db.StudentByID(user.StudentID)
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		class = student.Class
	}
	notices, err := db.ListNotices(class)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	classes, err := db.Classes()
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	scheme := "http"
	if r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" {
		scheme = "https"
	}
	s.render(w, r, "notices.html", "Notices", map[string]any{
		"Notices": notices, "Classes": classes, "BaseURL": scheme + "://" + r.Host,
	})
}

// NoticeCreate publishes a notice with a fresh parent share link (admin only).
func (s *Server) NoticeCreate(w http.ResponseWriter, r *http.Request) {
	var n models.Notice
	var ok1, ok2 bool
	n.Title, ok1 = text(r, "title", 150)
	n.Content, ok2 = text(r, "content", 5000)
	n.Class = r.FormValue("class")
	if n.Class == "" {
		n.Class = "All"
	}
	if n.Title == "" || n.Content == "" || !ok1 || !ok2 {
		redirectErr(w, r, "/notices", "Title and message are required (title at most 150 characters).")
		return
	}
	n.ShareToken = db.NewShareToken()
	if err := db.CreateNotice(n); err != nil {
		s.serverError(w, r, err)
		return
	}
	redirectMsg(w, r, "/notices", "Notice published.")
}

// NoticeDelete removes a notice; its parent link stops working (admin only).
func (s *Server) NoticeDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := positiveInt(r.FormValue("id"))
	if !ok {
		redirectErr(w, r, "/notices", "Invalid notice.")
		return
	}
	if err := db.DeleteNotice(id); errors.Is(err, db.ErrNotFound) {
		redirectErr(w, r, "/notices", "That notice no longer exists.")
		return
	} else if err != nil {
		s.serverError(w, r, err)
		return
	}
	redirectMsg(w, r, "/notices", "Notice deleted.")
}

// ParentNotice shows one notice publicly via its unguessable share link.
func (s *Server) ParentNotice(w http.ResponseWriter, r *http.Request) {
	n, err := db.NoticeByToken(mux.Vars(r)["token"])
	if errors.Is(err, db.ErrNotFound) {
		s.errorPage(w, r, http.StatusNotFound, "Link not valid", "This notice link is wrong or the notice was removed.")
		return
	} else if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, "parent_portal.html", n.Title, map[string]any{"Notice": n})
}
