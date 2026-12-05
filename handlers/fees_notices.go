package handlers

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/gorilla/mux"

	"school-monitor/db"
	"school-monitor/middleware"
	"school-monitor/models"
)

// ---------- fees (admin only) ----------

// FeesPage: list (with status filter) and totals
func (s *Server) FeesPage(w http.ResponseWriter, r *http.Request) {
	all, err := db.ListFees(0)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	students, err := db.ListStudents("", "")
	if err != nil {
		s.serverError(w, r, err)
		return
	}

	// the list is one class at a time, and "to collect" (not fully paid) first.
	// the numbers on top are for the whole school
	q := r.URL.Query()
	class := pick(models.Classes, q.Get("class"))
	filter := q.Get("status")
	if filter != "overdue" && filter != "paid" {
		filter = "due"
	}
	today := s.Cfg.Today()
	var shown []models.Fee
	var billed, collected, overdue float64
	for _, f := range all {
		billed += f.Amount
		collected += f.Paid
		if f.IsOverdue(today) {
			overdue += f.Due()
		}
		ok := (filter == "due" && f.Status() != "paid") || (filter == "paid" && f.Status() == "paid") ||
			(filter == "overdue" && f.IsOverdue(today))
		if ok && f.Class == class {
			shown = append(shown, f)
		}
	}
	s.render(w, r, "fees.html", "Fees", map[string]any{
		"Fees": shown, "Students": students, "Filter": filter, "Class": class, "Classes": models.Classes,
		"Billed": billed, "Collected": collected, "Outstanding": billed - collected, "Overdue": overdue,
		"DefaultDue": s.todayDate().AddDate(0, 1, 0).Format("2006-01-02"),
	})
}

// feesBack: back to the same class and tab after paying / deleting
func feesBack(r *http.Request) string {
	return query("/fees", "class", r.FormValue("class"), "status", r.FormValue("status"))
}

// parseAmount: money, max 2 decimals
func parseAmount(raw string) (float64, bool) {
	x, err := strconv.ParseFloat(raw, 64)
	return x, err == nil && x > 0 && x <= 10_000_000 && x*100 == float64(int64(x*100))
}

// FeeCreate bills one student or a whole class.
// the "to" box sends "class:7" or "student:12"
func (s *Server) FeeCreate(w http.ResponseWriter, r *http.Request) {
	kind, value, _ := strings.Cut(r.FormValue("to"), ":")
	title, okT := text(r, "title", 100)
	amount, okA := parseAmount(r.FormValue("amount"))
	due := r.FormValue("due_date")
	_, okD := parseDate(due)
	studentID, okID := positiveInt(value)

	switch {
	case !(kind == "class" && models.IsClass(value)) && !(kind == "student" && okID):
		redirectErr(w, r, "/fees", "Choose a class or a student.")
	case title == "" || !okT:
		redirectErr(w, r, "/fees", "Write what the fee is for (max 100 characters).")
	case !okA:
		redirectErr(w, r, "/fees", "Amount must be a positive number (max 2 decimals).")
	case !okD:
		redirectErr(w, r, "/fees", "Choose a due date.")
	case kind == "class":
		n, err := db.CreateClassFee(value, title, amount, due)
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		redirectMsg(w, r, query("/fees", "class", value), fmt.Sprintf("%s added for %d students of class %s.", title, n, value))
	default:
		if err := db.CreateFee(studentID, title, amount, due); err != nil {
			s.serverError(w, r, err)
			return
		}
		redirectMsg(w, r, "/fees", "Fee added.")
	}
}

// FeePay saves a payment. paying more than what is left is refused
func (s *Server) FeePay(w http.ResponseWriter, r *http.Request) {
	id, okID := positiveInt(r.FormValue("fee_id"))
	amount, okA := parseAmount(r.FormValue("amount"))
	if !okID || !okA {
		redirectErr(w, r, feesBack(r), "Enter a positive payment amount.")
		return
	}
	err := db.RecordPayment(id, amount)
	switch {
	case errors.Is(err, db.ErrNotFound):
		redirectErr(w, r, feesBack(r), "That invoice no longer exists.")
	case db.IsCheckViolation(err):
		redirectErr(w, r, feesBack(r), "That payment is more than the amount still due.")
	case err != nil:
		s.serverError(w, r, err)
	default:
		redirectMsg(w, r, feesBack(r), "Payment of "+formatMoney(amount)+" recorded.")
	}
}

func (s *Server) FeeDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := positiveInt(r.FormValue("id"))
	if !ok {
		redirectErr(w, r, feesBack(r), "Invalid invoice.")
		return
	}
	if err := db.DeleteFee(id); errors.Is(err, db.ErrNotFound) {
		redirectErr(w, r, feesBack(r), "That invoice no longer exists.")
		return
	} else if err != nil {
		s.serverError(w, r, err)
		return
	}
	redirectMsg(w, r, feesBack(r), "Invoice deleted.")
}

// ---------- notices ----------

// NoticesPage. students only see notices for everyone or their class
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
	scheme := "http"
	if r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" {
		scheme = "https"
	}
	s.render(w, r, "notices.html", "Notices", map[string]any{
		"Notices": notices, "Classes": models.Classes, "BaseURL": scheme + "://" + r.Host,
	})
}

// NoticeCreate also makes a new parent link for it
func (s *Server) NoticeCreate(w http.ResponseWriter, r *http.Request) {
	var n models.Notice
	var ok1, ok2 bool
	n.Title, ok1 = text(r, "title", 150)
	n.Content, ok2 = text(r, "content", 5000)
	n.Class = r.FormValue("class")
	if !models.IsClass(n.Class) {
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

// NoticeDelete: the parent link stops working too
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

// ParentNotice opens a notice by its secret link, no login needed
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
