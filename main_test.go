package main

import (
	"encoding/csv"
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"school-monitor/db"
	"school-monitor/handlers"
	"school-monitor/middleware"
	"school-monitor/services"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/mux"
)

func TestMain(m *testing.M) {
	// Set up temporary test database
	dbPath := "test_school.db"
	_ = os.Remove(dbPath)
	db.Connect(dbPath)
	db.RunMigrations()
	db.SeedAdmin()

	code := m.Run()

	_ = os.Remove(dbPath)
	os.Exit(code)
}

func TestLoginPage(t *testing.T) {
	req := httptest.NewRequest("GET", "/login", nil)
	w := httptest.NewRecorder()
	handlers.LoginPage(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "SchoolOS Portal") {
		t.Fatalf("expected login page body to contain 'SchoolOS Portal'")
	}
}

func TestLoginPost_Success(t *testing.T) {
	form := url.Values{}
	form.Set("username", "admin")
	form.Set("password", "admin123")

	req := httptest.NewRequest("POST", "/login", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()

	handlers.LoginPost(w, req)

	if w.Code != http.StatusSeeOther {
		t.Fatalf("expected redirect 303, got %d, body: %s", w.Code, w.Body.String())
	}
	cookie := w.Result().Cookies()
	if len(cookie) == 0 || cookie[0].Name != "session_user" {
		t.Fatalf("expected session_user cookie to be set")
	}
}

func TestStudentCreateAndList(t *testing.T) {
	// 1. Create student
	form := url.Values{}
	form.Set("roll_no", "101")
	form.Set("name", "John Doe")
	form.Set("class", "10")
	form.Set("section", "A")
	form.Set("parent_phone", "1234567890")

	req := httptest.NewRequest("POST", "/students/create", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	handlers.StudentCreate(w, req)

	if w.Code != http.StatusSeeOther {
		t.Fatalf("expected 303 redirect after student create, got %d", w.Code)
	}

	// 2. List students (with simulated auth context)
	listReq := httptest.NewRequest("GET", "/students", nil)
	// Inject user info into context simulating auth middleware
	listReq = listReq.WithContext(
		middleware.WithTestUser(listReq.Context(), middleware.UserInfo{ID: 1, Username: "admin", Role: "admin"}),
	)
	listW := httptest.NewRecorder()
	handlers.StudentsPage(listW, listReq)

	if listW.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", listW.Code)
	}
	if !strings.Contains(listW.Body.String(), "John Doe") {
		t.Fatalf("expected student list to contain 'John Doe'")
	}

	if _, err := db.DB.Exec(
		"INSERT INTO students (roll_no, name, class, section, parent_phone) VALUES (?, ?, ?, ?, ?)",
		"SEARCH-OTHER", "Jane Example", "11", "B", "5550000",
	); err != nil {
		t.Fatalf("failed to create search fixture: %v", err)
	}
	if _, err := db.DB.Exec(
		"INSERT INTO students (roll_no, name, class, section, parent_phone) VALUES (?, ?, ?, ?, ?)",
		"CSV-TEST", "=2+2", "12", "A", "5551234",
	); err != nil {
		t.Fatalf("failed to create CSV fixture: %v", err)
	}

	for _, test := range []struct {
		query string
		want  string
		avoid string
	}{
		{query: "John", want: "John Doe", avoid: "Jane Example"},
		{query: "101", want: "John Doe", avoid: "Jane Example"},
		{query: "11", want: "Jane Example", avoid: "John Doe"},
		{query: "5550000", want: "Jane Example", avoid: "John Doe"},
		{query: "%", want: "No students match", avoid: "John Doe"},
	} {
		searchURL := "/students?q=" + url.QueryEscape(test.query)
		searchReq := httptest.NewRequest("GET", searchURL, nil)
		searchReq = searchReq.WithContext(
			middleware.WithTestUser(searchReq.Context(), middleware.UserInfo{ID: 1, Username: "admin", Role: "admin"}),
		)
		searchW := httptest.NewRecorder()
		handlers.StudentsPage(searchW, searchReq)
		if !strings.Contains(searchW.Body.String(), test.want) {
			t.Errorf("search %q did not contain %q", test.query, test.want)
		}
		if strings.Contains(searchW.Body.String(), test.avoid) {
			t.Errorf("search %q unexpectedly contained %q", test.query, test.avoid)
		}
	}

	exportReq := httptest.NewRequest("GET", "/students/export?q=Jane", nil)
	exportW := httptest.NewRecorder()
	handlers.StudentsExport(exportW, exportReq)
	if exportW.Code != http.StatusOK {
		t.Fatalf("expected CSV export status 200, got %d", exportW.Code)
	}
	if got := exportW.Header().Get("Content-Type"); got != "text/csv; charset=utf-8" {
		t.Errorf("unexpected CSV content type %q", got)
	}
	if got := exportW.Header().Get("Content-Disposition"); !strings.Contains(got, `filename="students.csv"`) {
		t.Errorf("unexpected CSV disposition %q", got)
	}
	csvRows, err := csv.NewReader(strings.NewReader(exportW.Body.String())).ReadAll()
	if err != nil {
		t.Fatalf("failed to read CSV export: %v", err)
	}
	if len(csvRows) != 2 || csvRows[1][1] != "Jane Example" {
		t.Fatalf("expected filtered export to contain only Jane Example, got %v", csvRows)
	}

	allExportW := httptest.NewRecorder()
	handlers.StudentsExport(allExportW, httptest.NewRequest("GET", "/students/export", nil))
	allRows, err := csv.NewReader(strings.NewReader(allExportW.Body.String())).ReadAll()
	if err != nil {
		t.Fatalf("failed to read full CSV export: %v", err)
	}
	foundSafeCell := false
	for _, row := range allRows[1:] {
		if row[0] == "CSV-TEST" {
			foundSafeCell = row[1] == "'=2+2"
		}
	}
	if !foundSafeCell {
		t.Fatal("expected formula-like student data to be neutralized in CSV export")
	}
}

func TestTeacherCreateAndList(t *testing.T) {
	// 1. Create teacher
	form := url.Values{}
	form.Set("name", "Dr. Jane Smith")
	form.Set("email", "jane@school.edu")
	form.Set("subject", "Physics")
	form.Set("phone", "9876543210")

	req := httptest.NewRequest("POST", "/teachers/create", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	handlers.TeacherCreate(w, req)

	if w.Code != http.StatusSeeOther {
		t.Fatalf("expected 303 redirect after teacher create, got %d", w.Code)
	}

	// 2. List teachers
	listReq := httptest.NewRequest("GET", "/teachers", nil)
	listReq = listReq.WithContext(
		middleware.WithTestUser(listReq.Context(), middleware.UserInfo{ID: 1, Username: "admin", Role: "admin"}),
	)
	listW := httptest.NewRecorder()
	handlers.TeachersPage(listW, listReq)

	if listW.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", listW.Code)
	}
	if !strings.Contains(listW.Body.String(), "Dr. Jane Smith") {
		t.Fatalf("expected teacher list to contain 'Dr. Jane Smith'")
	}
}

func TestAttendanceSaveAndPage(t *testing.T) {
	var studentID int
	if err := db.DB.QueryRow("SELECT id FROM students LIMIT 1").Scan(&studentID); err != nil {
		t.Fatalf("no student found: %v", err)
	}

	form := url.Values{}
	form.Set("class", "10")
	form.Set("date", "2026-10-21")
	form.Set(fmt.Sprintf("status_%d", studentID), "present")

	req := httptest.NewRequest("POST", "/attendance/save", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	handlers.AttendanceSave(w, req)

	if w.Code != http.StatusSeeOther {
		t.Fatalf("expected 303 redirect after attendance save, got %d", w.Code)
	}

	// Verify on attendance page
	pageReq := httptest.NewRequest("GET", "/attendance?class=10&date=2026-10-21", nil)
	pageReq = pageReq.WithContext(
		middleware.WithTestUser(pageReq.Context(), middleware.UserInfo{ID: 1, Username: "admin", Role: "admin"}),
	)
	pageW := httptest.NewRecorder()
	handlers.AttendancePage(pageW, pageReq)

	if pageW.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", pageW.Code)
	}
	if !strings.Contains(pageW.Body.String(), "Present") {
		t.Fatalf("expected attendance page to contain 'Present'")
	}
}

func TestMarksAndReportCard(t *testing.T) {
	var studentID int
	if err := db.DB.QueryRow("SELECT id FROM students LIMIT 1").Scan(&studentID); err != nil {
		t.Fatalf("no student found: %v", err)
	}

	// 1. Save marks
	form := url.Values{}
	form.Set("class", "10")
	form.Set("subject", "Physics")
	form.Set("exam", "final")
	form.Set(fmt.Sprintf("score_%d", studentID), "88.5")

	req := httptest.NewRequest("POST", "/marks/save", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	handlers.MarksSave(w, req)

	if w.Code != http.StatusSeeOther {
		t.Fatalf("expected 303 redirect after marks save, got %d", w.Code)
	}

	// 2. View Report Card
	cardReq := httptest.NewRequest("GET", fmt.Sprintf("/report-card?student_id=%d&exam=final", studentID), nil)
	cardReq = cardReq.WithContext(
		middleware.WithTestUser(cardReq.Context(), middleware.UserInfo{ID: 1, Username: "admin", Role: "admin"}),
	)
	cardW := httptest.NewRecorder()
	handlers.ReportCardPage(cardW, cardReq)

	if cardW.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", cardW.Code)
	}
	body := html.UnescapeString(cardW.Body.String())
	if !strings.Contains(body, "Official Academic Progress Transcript") {
		t.Fatalf("expected report card header")
	}
	if !strings.Contains(body, "88.5") {
		t.Fatalf("expected report card to contain score 88.5, got:\n%s", body)
	}
	if !strings.Contains(body, "A+") {
		t.Fatalf("expected grade A+ for score 88.5, got:\n%s", body)
	}
}

func TestRiskScorerAndDashboard(t *testing.T) {
	// 1. Verify formula output directly
	scoreGood, statusGood := services.ComputeRiskScore(90.0, 80.0)
	if statusGood != "Good" || scoreGood != 85.0 {
		t.Fatalf("expected 85.0 Good, got %.1f %s", scoreGood, statusGood)
	}

	scoreCrit, statusCrit := services.ComputeRiskScore(40.0, 30.0)
	if statusCrit != "Critical" || scoreCrit != 35.0 {
		t.Fatalf("expected 35.0 Critical, got %.1f %s", scoreCrit, statusCrit)
	}

	// 2. Test Dashboard handler renders risk tables
	dashReq := httptest.NewRequest("GET", "/", nil)
	dashReq = dashReq.WithContext(
		middleware.WithTestUser(dashReq.Context(), middleware.UserInfo{ID: 1, Username: "admin", Role: "admin"}),
	)
	dashW := httptest.NewRecorder()
	handlers.Dashboard(dashW, dashReq)

	if dashW.Code != http.StatusOK {
		t.Fatalf("expected 200 from dashboard, got %d", dashW.Code)
	}
	body := dashW.Body.String()
	if !strings.Contains(body, "Academic Risk Engine") {
		t.Fatalf("expected dashboard to contain 'Academic Risk Engine'")
	}
	if !strings.Contains(body, "John Doe") {
		t.Fatalf("expected student 'John Doe' in risk table")
	}
}

func TestTimetableGeneratorAndGrid(t *testing.T) {
	// 1. Generate timetable for Class 10
	form := url.Values{}
	form.Set("class", "10")

	req := httptest.NewRequest("POST", "/timetable/generate", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	handlers.TimetableGenerate(w, req)

	if w.Code != http.StatusSeeOther {
		t.Fatalf("expected 303 redirect after timetable generation, got %d", w.Code)
	}

	// 2. Verify slots were created in database (5 days * 5 periods = 25 slots)
	var count int
	err := db.DB.QueryRow("SELECT COUNT(*) FROM timetable WHERE class = '10'").Scan(&count)
	if err != nil || count != 25 {
		t.Fatalf("expected 25 timetable slots, got %d (err: %v)", count, err)
	}

	// 3. View timetable page
	pageReq := httptest.NewRequest("GET", "/timetable?class=10", nil)
	pageReq = pageReq.WithContext(
		middleware.WithTestUser(pageReq.Context(), middleware.UserInfo{ID: 1, Username: "admin", Role: "admin"}),
	)
	pageW := httptest.NewRecorder()
	handlers.TimetablePage(pageW, pageReq)

	if pageW.Code != http.StatusOK {
		t.Fatalf("expected 200 from timetable page, got %d", pageW.Code)
	}
	body := pageW.Body.String()
	if !strings.Contains(body, "Weekly Routine for") {
		t.Fatalf("expected timetable grid title")
	}
	if !strings.Contains(body, "Physics") {
		t.Fatalf("expected scheduled subject 'Physics' in timetable")
	}

	// 4. Test clearing timetable
	clearForm := url.Values{}
	clearForm.Set("class", "10")
	clearReq := httptest.NewRequest("POST", "/timetable/clear", strings.NewReader(clearForm.Encode()))
	clearReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	clearW := httptest.NewRecorder()
	handlers.TimetableClear(clearW, clearReq)

	if clearW.Code != http.StatusSeeOther {
		t.Fatalf("expected 303 redirect after clear, got %d", clearW.Code)
	}
	db.DB.QueryRow("SELECT COUNT(*) FROM timetable WHERE class = '10'").Scan(&count)
	if count != 0 {
		t.Fatalf("expected 0 slots after clear, got %d", count)
	}
}

func TestFeeLedgerAndPayments(t *testing.T) {
	var studentID int
	if err := db.DB.QueryRow("SELECT id FROM students LIMIT 1").Scan(&studentID); err != nil {
		t.Fatalf("no student found: %v", err)
	}

	// 1. Issue an invoice for $500
	form := url.Values{}
	form.Set("student_id", fmt.Sprintf("%d", studentID))
	form.Set("title", "Term 1 Tuition Fee")
	form.Set("amount", "500.00")
	form.Set("due_date", "2026-11-30")

	req := httptest.NewRequest("POST", "/fees/create", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	handlers.FeeCreate(w, req)

	if w.Code != http.StatusSeeOther {
		t.Fatalf("expected 303 redirect after fee creation, got %d", w.Code)
	}

	var feeID int
	var status string
	var amount, paidAmount float64
	err := db.DB.QueryRow("SELECT id, status, amount, paid_amount FROM fees WHERE student_id = ? AND title = 'Term 1 Tuition Fee'", studentID).
		Scan(&feeID, &status, &amount, &paidAmount)
	if err != nil || status != "pending" || amount != 500.0 || paidAmount != 0.0 {
		t.Fatalf("expected pending status and $500 amount, got status=%s, amount=%.2f, err=%v", status, amount, err)
	}

	// 2. Record partial payment of $200
	payForm := url.Values{}
	payForm.Set("fee_id", fmt.Sprintf("%d", feeID))
	payForm.Set("pay_amount", "200.00")

	payReq := httptest.NewRequest("POST", "/fees/pay", strings.NewReader(payForm.Encode()))
	payReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	payW := httptest.NewRecorder()
	handlers.FeeRecordPayment(payW, payReq)

	_ = db.DB.QueryRow("SELECT status, paid_amount FROM fees WHERE id = ?", feeID).Scan(&status, &paidAmount)
	if status != "partial" || paidAmount != 200.0 {
		t.Fatalf("expected partial status and $200 paid, got status=%s, paid=%.2f", status, paidAmount)
	}

	// 3. Record remaining payment of $300 -> status should transition to 'paid'
	payForm2 := url.Values{}
	payForm2.Set("fee_id", fmt.Sprintf("%d", feeID))
	payForm2.Set("pay_amount", "300.00")

	payReq2 := httptest.NewRequest("POST", "/fees/pay", strings.NewReader(payForm2.Encode()))
	payReq2.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	payW2 := httptest.NewRecorder()
	handlers.FeeRecordPayment(payW2, payReq2)

	_ = db.DB.QueryRow("SELECT status, paid_amount FROM fees WHERE id = ?", feeID).Scan(&status, &paidAmount)
	if status != "paid" || paidAmount != 500.0 {
		t.Fatalf("expected paid status and $500 paid, got status=%s, paid=%.2f", status, paidAmount)
	}

	// 4. View Fees ledger page
	pageReq := httptest.NewRequest("GET", "/fees", nil)
	pageReq = pageReq.WithContext(
		middleware.WithTestUser(pageReq.Context(), middleware.UserInfo{ID: 1, Username: "admin", Role: "admin"}),
	)
	pageW := httptest.NewRecorder()
	handlers.FeesPage(pageW, pageReq)

	if pageW.Code != http.StatusOK {
		t.Fatalf("expected 200 from fees page, got %d", pageW.Code)
	}
	body := pageW.Body.String()
	if !strings.Contains(body, "Fee Ledger & Dues Tracker") && !strings.Contains(body, "Fee Ledger") {
		t.Fatalf("expected fee ledger header in HTML")
	}
	if !strings.Contains(body, "Term 1 Tuition Fee") {
		t.Fatalf("expected fee invoice title in ledger")
	}
}

func TestNoticesAndParentPortal(t *testing.T) {
	// 1. Post a new announcement
	form := url.Values{}
	form.Set("title", "Midterm Examination Schedule & Guidelines")
	form.Set("content", "Exams start on Monday 9:00 AM sharp. Parents are requested to ensure attendance.")
	form.Set("class", "10")

	req := httptest.NewRequest("POST", "/notices/create", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	handlers.NoticeCreate(w, req)

	if w.Code != http.StatusSeeOther {
		t.Fatalf("expected 303 redirect after notice create, got %d", w.Code)
	}

	// 2. Verify announcement in database & retrieve share token
	var noticeID int
	var shareToken string
	err := db.DB.QueryRow(
		"SELECT id, share_token FROM notices WHERE title = ?",
		"Midterm Examination Schedule & Guidelines",
	).Scan(&noticeID, &shareToken)
	if err != nil {
		t.Fatalf("failed to retrieve created notice: %v", err)
	}
	if !strings.HasPrefix(shareToken, "p-") {
		t.Fatalf("expected share token to start with 'p-', got %s", shareToken)
	}

	// 3. Test Notice Board admin view
	boardReq := httptest.NewRequest("GET", "/notices", nil)
	boardReq = boardReq.WithContext(
		middleware.WithTestUser(boardReq.Context(), middleware.UserInfo{ID: 1, Username: "admin", Role: "admin"}),
	)
	boardW := httptest.NewRecorder()
	handlers.NoticesPage(boardW, boardReq)

	if boardW.Code != http.StatusOK {
		t.Fatalf("expected 200 from notice board page, got %d", boardW.Code)
	}
	boardBody := boardW.Body.String()
	if !strings.Contains(boardBody, "Midterm Examination Schedule") {
		t.Fatalf("expected notice title on notice board page")
	}
	if !strings.Contains(boardBody, shareToken) {
		t.Fatalf("expected share token link on notice board page")
	}

	// 4. Test Public Parent Portal (unauthenticated access via token)
	parentReq := httptest.NewRequest("GET", "/parent/"+shareToken, nil)
	parentReq = mux.SetURLVars(parentReq, map[string]string{"token": shareToken})
	parentW := httptest.NewRecorder()
	handlers.ParentPortal(parentW, parentReq)

	if parentW.Code != http.StatusOK {
		t.Fatalf("expected 200 from parent portal, got %d", parentW.Code)
	}
	parentBody := parentW.Body.String()
	if !strings.Contains(parentBody, "Public Parent & Guardian Portal") && !strings.Contains(parentBody, "Parent &amp; Guardian Portal") {
		t.Fatalf("expected parent portal branding in HTML")
	}
	if !strings.Contains(parentBody, "Midterm Examination Schedule") {
		t.Fatalf("expected announcement title in parent portal")
	}
	if !strings.Contains(parentBody, "Exams start on Monday 9:00 AM sharp") {
		t.Fatalf("expected announcement content in parent portal")
	}

	// 5. Delete announcement
	delForm := url.Values{}
	delForm.Set("id", fmt.Sprintf("%d", noticeID))
	delReq := httptest.NewRequest("POST", "/notices/delete", strings.NewReader(delForm.Encode()))
	delReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	delW := httptest.NewRecorder()
	handlers.NoticeDelete(delW, delReq)

	var count int
	_ = db.DB.QueryRow("SELECT COUNT(*) FROM notices WHERE id = ?", noticeID).Scan(&count)
	if count != 0 {
		t.Fatalf("expected notice to be deleted, but still exists")
	}
}

func TestHomeworkAndAssignmentsWorkflow(t *testing.T) {
	// 1. Ensure a student in Class 10 exists
	var studentID int
	err := db.DB.QueryRow("SELECT id FROM students WHERE class = '10' LIMIT 1").Scan(&studentID)
	if err != nil {
		res, _ := db.DB.Exec(
			"INSERT INTO students (roll_no, name, class, section) VALUES ('10-HW1', 'Homework Tester', '10', 'A')",
		)
		sID, _ := res.LastInsertId()
		studentID = int(sID)
	}

	// 2. Teacher assigns homework for Class 10
	form := url.Values{}
	form.Set("title", "Chapter 4 Physics Problems")
	form.Set("description", "Solve numerical exercises 1 to 10 on page 84")
	form.Set("class", "10")
	form.Set("subject", "Physics")
	form.Set("due_date", "2026-12-31")

	createReq := httptest.NewRequest("POST", "/homework/create", strings.NewReader(form.Encode()))
	createReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	createW := httptest.NewRecorder()
	handlers.HomeworkCreate(createW, createReq)

	if createW.Code != http.StatusSeeOther {
		t.Fatalf("expected 303 redirect after homework create, got %d", createW.Code)
	}

	// 3. Verify assignment exists in DB
	var assignmentID int
	err = db.DB.QueryRow(
		"SELECT id FROM assignments WHERE title = ?",
		"Chapter 4 Physics Problems",
	).Scan(&assignmentID)
	if err != nil {
		t.Fatalf("failed to query created assignment: %v", err)
	}

	// 4. View homework directory page
	hwPageReq := httptest.NewRequest("GET", "/homework?class=10", nil)
	hwPageReq = hwPageReq.WithContext(
		middleware.WithTestUser(hwPageReq.Context(), middleware.UserInfo{ID: 1, Username: "admin", Role: "admin"}),
	)
	hwPageW := httptest.NewRecorder()
	handlers.HomeworkPage(hwPageW, hwPageReq)

	if hwPageW.Code != http.StatusOK {
		t.Fatalf("expected 200 from homework overview, got %d", hwPageW.Code)
	}
	hwBody := hwPageW.Body.String()
	if !strings.Contains(hwBody, "Chapter 4 Physics Problems") {
		t.Fatalf("expected assignment title on overview page")
	}

	// 5. Student submits homework
	subForm := url.Values{}
	subForm.Set("assignment_id", fmt.Sprintf("%d", assignmentID))
	subForm.Set("student_id", fmt.Sprintf("%d", studentID))
	subForm.Set("submission_text", "Completed all 10 problems with work shown: https://schoolos.org/submissions/physics-ch4.pdf")

	subReq := httptest.NewRequest("POST", "/homework/submit", strings.NewReader(subForm.Encode()))
	subReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	subW := httptest.NewRecorder()
	handlers.HomeworkSubmit(subW, subReq)

	if subW.Code != http.StatusSeeOther {
		t.Fatalf("expected 303 redirect after submit, got %d", subW.Code)
	}

	// Verify submission status in DB is 'submitted'
	var subStatus string
	err = db.DB.QueryRow(
		"SELECT status FROM assignment_submissions WHERE assignment_id = ? AND student_id = ?",
		assignmentID, studentID,
	).Scan(&subStatus)
	if err != nil || subStatus != "submitted" {
		t.Fatalf("expected 'submitted' status in DB, got status=%s, err=%v", subStatus, err)
	}

	// 6. Teacher evaluates and grades submission
	gradeForm := url.Values{}
	gradeForm.Set("assignment_id", fmt.Sprintf("%d", assignmentID))
	gradeForm.Set("student_id", fmt.Sprintf("%d", studentID))
	gradeForm.Set("grade", "A+")
	gradeForm.Set("feedback", "Outstanding step-by-step derivations!")

	gradeReq := httptest.NewRequest("POST", "/homework/grade", strings.NewReader(gradeForm.Encode()))
	gradeReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	gradeW := httptest.NewRecorder()
	handlers.HomeworkGrade(gradeW, gradeReq)

	if gradeW.Code != http.StatusSeeOther {
		t.Fatalf("expected 303 redirect after grading, got %d", gradeW.Code)
	}

	// Verify submission status in DB is 'graded'
	var gradeValue, feedbackValue string
	err = db.DB.QueryRow(
		"SELECT status, grade, feedback FROM assignment_submissions WHERE assignment_id = ? AND student_id = ?",
		assignmentID, studentID,
	).Scan(&subStatus, &gradeValue, &feedbackValue)
	if err != nil || subStatus != "graded" || gradeValue != "A+" {
		t.Fatalf("expected 'graded' status and 'A+' grade, got status=%s, grade=%s, err=%v", subStatus, gradeValue, err)
	}

	// 7. View homework detail review page
	detailReq := httptest.NewRequest("GET", fmt.Sprintf("/homework/detail?id=%d", assignmentID), nil)
	detailReq = detailReq.WithContext(
		middleware.WithTestUser(detailReq.Context(), middleware.UserInfo{ID: 1, Username: "admin", Role: "admin"}),
	)
	detailW := httptest.NewRecorder()
	handlers.HomeworkDetail(detailW, detailReq)

	if detailW.Code != http.StatusOK {
		t.Fatalf("expected 200 from homework detail page, got %d", detailW.Code)
	}
	detailBody := html.UnescapeString(detailW.Body.String())
	if !strings.Contains(detailBody, "Outstanding step-by-step derivations!") {
		t.Fatalf("expected teacher feedback in detail body")
	}
	if !strings.Contains(detailBody, "A+") {
		t.Fatalf("expected 'A+' grade in detail body")
	}

	// 8. Delete assignment and verify cascade
	delForm := url.Values{}
	delForm.Set("id", fmt.Sprintf("%d", assignmentID))
	delReq := httptest.NewRequest("POST", "/homework/delete", strings.NewReader(delForm.Encode()))
	delReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	delW := httptest.NewRecorder()
	handlers.HomeworkDelete(delW, delReq)

	var remainingCount int
	_ = db.DB.QueryRow("SELECT COUNT(*) FROM assignments WHERE id = ?", assignmentID).Scan(&remainingCount)
	if remainingCount != 0 {
		t.Fatalf("expected assignment to be deleted")
	}
}

func TestUserManagementAndRoleMiddleware(t *testing.T) {
	// 1. Create a teacher user via UserCreate
	form := url.Values{}
	form.Set("username", "teacher_demo")
	form.Set("password", "pass1234")
	form.Set("role", "teacher")

	req := httptest.NewRequest("POST", "/settings/users/create", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	handlers.UserCreate(w, req)
	if w.Code != http.StatusSeeOther {
		t.Fatalf("expected 303 after user create, got %d", w.Code)
	}

	var userID int
	var role string
	err := db.DB.QueryRow("SELECT id, role FROM users WHERE username = 'teacher_demo'").Scan(&userID, &role)
	if err != nil || role != "teacher" {
		t.Fatalf("expected teacher_demo with role teacher, got role=%s err=%v", role, err)
	}

	// 2. Verify RoleRequired middleware blocks student on admin-only handler
	protected := middleware.RoleRequired("admin")(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		rw.WriteHeader(http.StatusOK)
	}))

	studentReq := httptest.NewRequest("POST", "/students/create", nil)
	studentReq = studentReq.WithContext(
		middleware.WithTestUser(studentReq.Context(), middleware.UserInfo{ID: 99, Username: "stud", Role: "student"}),
	)
	studentW := httptest.NewRecorder()
	protected.ServeHTTP(studentW, studentReq)
	if studentW.Code != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden for student on admin route, got %d", studentW.Code)
	}

	// 3. Verify RoleRequired allows admin
	adminReq := httptest.NewRequest("POST", "/students/create", nil)
	adminReq = adminReq.WithContext(
		middleware.WithTestUser(adminReq.Context(), middleware.UserInfo{ID: 1, Username: "admin", Role: "admin"}),
	)
	adminW := httptest.NewRecorder()
	protected.ServeHTTP(adminW, adminReq)
	if adminW.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for admin on admin route, got %d", adminW.Code)
	}

	// 4. SettingsPage renders for admin
	settingsReq := httptest.NewRequest("GET", "/settings", nil)
	settingsReq = settingsReq.WithContext(
		middleware.WithTestUser(settingsReq.Context(), middleware.UserInfo{ID: 1, Username: "admin", Role: "admin"}),
	)
	settingsW := httptest.NewRecorder()
	handlers.SettingsPage(settingsW, settingsReq)
	if settingsW.Code != http.StatusOK || !strings.Contains(settingsW.Body.String(), "teacher_demo") {
		t.Fatalf("expected settings page to list teacher_demo, got status %d", settingsW.Code)
	}
}

func TestLeaveWorkflowAndExcusedSync(t *testing.T) {
	// 1. Ensure a student exists
	var studentID int
	err := db.DB.QueryRow("SELECT id FROM students LIMIT 1").Scan(&studentID)
	if err != nil {
		res, insertErr := db.DB.Exec(
			"INSERT INTO students (roll_no, name, class, section) VALUES ('10-LV1', 'Leave Tester', '10', 'A')",
		)
		if insertErr != nil {
			t.Fatalf("failed to create test student for leave test: %v", insertErr)
		}
		id64, _ := res.LastInsertId()
		studentID = int(id64)
	}

	// 2. Submit a 2-day student leave request
	form := url.Values{}
	form.Set("applicant", fmt.Sprintf("student:%d", studentID))
	form.Set("start_date", "2026-11-10")
	form.Set("end_date", "2026-11-11")
	form.Set("reason", "Medical checkup")

	applyReq := httptest.NewRequest("POST", "/leaves/apply", strings.NewReader(form.Encode()))
	applyReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	applyW := httptest.NewRecorder()
	handlers.LeaveApply(applyW, applyReq)
	if applyW.Code != http.StatusSeeOther {
		t.Fatalf("expected 303 after leave apply, got %d", applyW.Code)
	}

	var leaveID int
	err = db.DB.QueryRow(
		"SELECT id FROM leaves WHERE applicant_type = 'student' AND applicant_id = ? AND reason = 'Medical checkup' ORDER BY id DESC LIMIT 1",
		studentID,
	).Scan(&leaveID)
	if err != nil {
		t.Fatalf("failed to find created leave request: %v", err)
	}

	// 3. Approve the leave request
	revForm := url.Values{}
	revForm.Set("id", fmt.Sprintf("%d", leaveID))
	revForm.Set("decision", "approved")

	revReq := httptest.NewRequest("POST", "/leaves/review", strings.NewReader(revForm.Encode()))
	revReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	revReq = revReq.WithContext(
		middleware.WithTestUser(revReq.Context(), middleware.UserInfo{ID: 1, Username: "admin", Role: "admin"}),
	)
	revW := httptest.NewRecorder()
	handlers.LeaveReview(revW, revReq)
	if revW.Code != http.StatusSeeOther {
		t.Fatalf("expected 303 after leave review, got %d", revW.Code)
	}

	// 4. Verify attendance for 2026-11-10 and 2026-11-11 was auto-marked 'excused'
	for _, d := range []string{"2026-11-10", "2026-11-11"} {
		var status string
		err = db.DB.QueryRow("SELECT status FROM attendance WHERE student_id = ? AND date = ?", studentID, d).Scan(&status)
		if err != nil || status != "excused" {
			t.Fatalf("expected attendance on %s to be 'excused', got %q (err: %v)", d, status, err)
		}
	}

	// 5. Verify LeavesPage renders the approved request
	pageReq := httptest.NewRequest("GET", "/leaves", nil)
	pageReq = pageReq.WithContext(
		middleware.WithTestUser(pageReq.Context(), middleware.UserInfo{ID: 1, Username: "admin", Role: "admin"}),
	)
	pageW := httptest.NewRecorder()
	handlers.LeavesPage(pageW, pageReq)
	if pageW.Code != http.StatusOK || !strings.Contains(pageW.Body.String(), "Medical checkup") {
		t.Fatalf("expected leaves page to render approved request, got status %d", pageW.Code)
	}
}

func TestSeedDemoData(t *testing.T) {
	// Since previous tests already created students, SeedDemoData should safely skip
	if db.SeedDemoData() {
		t.Fatalf("expected SeedDemoData to skip when students already exist")
	}

	// Clear students and verify SeedDemoData populates cleanly
	_, _ = db.DB.Exec("DELETE FROM students")
	if !db.SeedDemoData() {
		t.Fatalf("expected SeedDemoData to return true on empty students table")
	}

	var count int
	_ = db.DB.QueryRow("SELECT COUNT(*) FROM students").Scan(&count)
	if count < 5 {
		t.Fatalf("expected at least 5 seeded students, got %d", count)
	}
}

func TestCameraAndBiometricAttendance(t *testing.T) {
	var studentID int
	err := db.DB.QueryRow("SELECT id FROM students LIMIT 1").Scan(&studentID)
	if err != nil {
		res, insertErr := db.DB.Exec(
			"INSERT INTO students (roll_no, name, class, section) VALUES ('10-CB1', 'Camera Tester', '10', 'A')",
		)
		if insertErr != nil {
			t.Fatalf("failed to create test student: %v", insertErr)
		}
		id64, _ := res.LastInsertId()
		studentID = int(id64)
	}

	// 1. Render Camera Attendance Page
	camPageReq := httptest.NewRequest("GET", "/attendance/camera", nil)
	camPageReq = camPageReq.WithContext(
		middleware.WithTestUser(camPageReq.Context(), middleware.UserInfo{ID: 1, Username: "admin", Role: "admin"}),
	)
	camPageW := httptest.NewRecorder()
	handlers.CameraAttendancePage(camPageW, camPageReq)
	if camPageW.Code != http.StatusOK || !strings.Contains(camPageW.Body.String(), "Camera Attendance") {
		t.Fatalf("expected 200 from camera attendance page, got %d", camPageW.Code)
	}

	// 2. Register Face Signature & Mark Camera Attendance
	regPayload := fmt.Sprintf(`{"student_id":%d,"face_token":"[0.1,0.2,0.3]"}`, studentID)
	regReq := httptest.NewRequest("POST", "/attendance/camera/register", strings.NewReader(regPayload))
	regW := httptest.NewRecorder()
	handlers.CameraRegisterFace(regW, regReq)
	if regW.Code != http.StatusOK {
		t.Fatalf("expected 200 from CameraRegisterFace, got %d", regW.Code)
	}

	markPayload := fmt.Sprintf(`{"student_id":%d,"date":"2026-12-03"}`, studentID)
	markReq := httptest.NewRequest("POST", "/attendance/camera/mark", strings.NewReader(markPayload))
	markW := httptest.NewRecorder()
	handlers.CameraMarkAttendance(markW, markReq)
	if markW.Code != http.StatusOK {
		t.Fatalf("expected 200 from CameraMarkAttendance, got %d", markW.Code)
	}

	var status, method string
	err = db.DB.QueryRow("SELECT status, method FROM attendance WHERE student_id = ? AND date = '2026-12-03'", studentID).Scan(&status, &method)
	if err != nil || status != "present" || method != "camera" {
		t.Fatalf("expected present/camera in DB, got %s/%s (err: %v)", status, method, err)
	}

	// 3. Render Biometric Attendance Page
	bioPageReq := httptest.NewRequest("GET", "/attendance/biometric", nil)
	bioPageReq = bioPageReq.WithContext(
		middleware.WithTestUser(bioPageReq.Context(), middleware.UserInfo{ID: 1, Username: "admin", Role: "admin"}),
	)
	bioPageW := httptest.NewRecorder()
	handlers.BiometricAttendancePage(bioPageW, bioPageReq)
	if bioPageW.Code != http.StatusOK || !strings.Contains(bioPageW.Body.String(), "Biometric Attendance") {
		t.Fatalf("expected 200 from biometric attendance page, got %d", bioPageW.Code)
	}

	// 4. Register WebAuthn Credential & Verify Mismatch vs Match
	bioRegPayload := fmt.Sprintf(`{"student_id":%d,"cred_id":"cred-abc-123"}`, studentID)
	bioRegReq := httptest.NewRequest("POST", "/attendance/biometric/register", strings.NewReader(bioRegPayload))
	bioRegW := httptest.NewRecorder()
	handlers.BiometricRegisterCred(bioRegW, bioRegReq)
	if bioRegW.Code != http.StatusOK {
		t.Fatalf("expected 200 from BiometricRegisterCred, got %d", bioRegW.Code)
	}

	badPayload := fmt.Sprintf(`{"student_id":%d,"cred_id":"wrong-cred","date":"2026-12-04"}`, studentID)
	badReq := httptest.NewRequest("POST", "/attendance/biometric/mark", strings.NewReader(badPayload))
	badW := httptest.NewRecorder()
	handlers.BiometricMarkAttendance(badW, badReq)
	if badW.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on credential mismatch, got %d", badW.Code)
	}

	goodPayload := fmt.Sprintf(`{"student_id":%d,"cred_id":"cred-abc-123","date":"2026-12-04"}`, studentID)
	goodReq := httptest.NewRequest("POST", "/attendance/biometric/mark", strings.NewReader(goodPayload))
	goodW := httptest.NewRecorder()
	handlers.BiometricMarkAttendance(goodW, goodReq)
	if goodW.Code != http.StatusOK {
		t.Fatalf("expected 200 on matching biometric credential, got %d", goodW.Code)
	}

	err = db.DB.QueryRow("SELECT status, method FROM attendance WHERE student_id = ? AND date = '2026-12-04'", studentID).Scan(&status, &method)
	if err != nil || status != "present" || method != "biometric" {
		t.Fatalf("expected present/biometric in DB, got %s/%s (err: %v)", status, method, err)
	}
}

func TestJWTSessionToken(t *testing.T) {
	token, err := middleware.CreateJWT(middleware.UserInfo{
		ID:       1,
		Username: "admin",
		Role:     "admin",
		RefID:    0,
	}, time.Hour)
	if err != nil {
		t.Fatalf("failed to create JWT: %v", err)
	}

	// Must have standard 3-part JWT format: header.payload.signature
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("expected 3 JWT parts, got %d", len(parts))
	}

	user, ok := middleware.VerifyJWT(token)
	if !ok || user.ID != 1 || user.Username != "admin" || user.Role != "admin" {
		t.Fatalf("expected valid admin claims from JWT, got %+v ok=%v", user, ok)
	}

	// Raw unsigned value must be rejected
	if _, ok := middleware.VerifyJWT("1"); ok {
		t.Fatalf("expected raw unsigned token to be rejected")
	}

	// Tampered payload with original signature must be rejected
	tampered := parts[0] + ".eyJzdWIiOjJ9." + parts[2]
	if _, ok := middleware.VerifyJWT(tampered); ok {
		t.Fatalf("expected tampered JWT payload to be rejected")
	}

	// Expired JWT must be rejected
	expired, _ := middleware.CreateJWT(middleware.UserInfo{ID: 1, Username: "admin", Role: "admin"}, -time.Minute)
	if _, ok := middleware.VerifyJWT(expired); ok {
		t.Fatalf("expected expired JWT to be rejected")
	}

	// RequireLogin accepts valid JWT via session_user cookie and Authorization: Bearer header
	protected := middleware.RequireLogin(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u := middleware.GetUser(r)
		if u.Username != "admin" {
			t.Fatalf("expected admin in context, got %s", u.Username)
		}
		w.WriteHeader(http.StatusOK)
	}))

	cookieReq := httptest.NewRequest("GET", "/", nil)
	cookieReq.AddCookie(&http.Cookie{Name: "session_user", Value: token})
	cookieW := httptest.NewRecorder()
	protected.ServeHTTP(cookieW, cookieReq)
	if cookieW.Code != http.StatusOK {
		t.Fatalf("expected 200 with valid JWT cookie, got %d", cookieW.Code)
	}

	bearerReq := httptest.NewRequest("GET", "/", nil)
	bearerReq.Header.Set("Authorization", "Bearer "+token)
	bearerW := httptest.NewRecorder()
	protected.ServeHTTP(bearerW, bearerReq)
	if bearerW.Code != http.StatusOK {
		t.Fatalf("expected 200 with valid Authorization Bearer JWT, got %d", bearerW.Code)
	}

	// Invalid cookie redirects to /login
	badReq := httptest.NewRequest("GET", "/", nil)
	badReq.AddCookie(&http.Cookie{Name: "session_user", Value: "1"})
	badW := httptest.NewRecorder()
	protected.ServeHTTP(badW, badReq)
	if badW.Code != http.StatusSeeOther || badW.Header().Get("Location") != "/login" {
		t.Fatalf("expected redirect to /login for invalid JWT, got %d", badW.Code)
	}
}

func TestStudentUpdateAndTeacherDelete(t *testing.T) {
	// 1. Insert student and update it
	res, err := db.DB.Exec("INSERT INTO students (roll_no, name, class, section, parent_phone) VALUES ('9-UPD1', 'Old Name', '9', 'A', '0170000')")
	if err != nil {
		t.Fatalf("failed to insert test student: %v", err)
	}
	sid, _ := res.LastInsertId()

	updForm := url.Values{}
	updForm.Set("id", fmt.Sprintf("%d", sid))
	updForm.Set("name", "Updated Name")
	updForm.Set("class", "10")
	updForm.Set("section", "B")
	updForm.Set("parent_phone", "0189999")

	updReq := httptest.NewRequest("POST", "/students/update", strings.NewReader(updForm.Encode()))
	updReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	updW := httptest.NewRecorder()
	handlers.StudentUpdate(updW, updReq)

	var newName, newClass, newSec string
	_ = db.DB.QueryRow("SELECT name, class, section FROM students WHERE id = ?", sid).Scan(&newName, &newClass, &newSec)
	if newName != "Updated Name" || newClass != "10" || newSec != "B" {
		t.Fatalf("expected updated student fields, got %s %s-%s", newName, newClass, newSec)
	}

	// 2. Duplicate teacher email surfaces ?err= instead of silent redirect
	tForm := url.Values{}
	tForm.Set("name", "Prof. Unique")
	tForm.Set("email", "unique-test@schoolos.edu")
	tForm.Set("subject", "Chemistry")

	tReq1 := httptest.NewRequest("POST", "/teachers/create", strings.NewReader(tForm.Encode()))
	tReq1.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	tW1 := httptest.NewRecorder()
	handlers.TeacherCreate(tW1, tReq1)

	tReq2 := httptest.NewRequest("POST", "/teachers/create", strings.NewReader(tForm.Encode()))
	tReq2.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	tW2 := httptest.NewRecorder()
	handlers.TeacherCreate(tW2, tReq2)
	if !strings.Contains(tW2.Header().Get("Location"), "err=") {
		t.Fatalf("expected ?err= redirect on duplicate teacher email, got %s", tW2.Header().Get("Location"))
	}

	// 3. Delete teacher
	var tid int
	_ = db.DB.QueryRow("SELECT id FROM teachers WHERE email = 'unique-test@schoolos.edu'").Scan(&tid)
	delForm := url.Values{}
	delForm.Set("id", fmt.Sprintf("%d", tid))
	delReq := httptest.NewRequest("POST", "/teachers/delete", strings.NewReader(delForm.Encode()))
	delReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	delW := httptest.NewRecorder()
	handlers.TeacherDelete(delW, delReq)

	var tCount int
	_ = db.DB.QueryRow("SELECT COUNT(*) FROM teachers WHERE id = ?", tid).Scan(&tCount)
	if tCount != 0 {
		t.Fatalf("expected teacher to be deleted")
	}
}

func TestMarksRangeValidation(t *testing.T) {
	var sid int
	_ = db.DB.QueryRow("SELECT id FROM students LIMIT 1").Scan(&sid)

	form := url.Values{}
	form.Set("class", "10")
	form.Set("subject", "ValidationTest")
	form.Set("exam", "quiz")
	form.Set(fmt.Sprintf("score_%d", sid), "150") // invalid > 100

	req := httptest.NewRequest("POST", "/marks/save", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	handlers.MarksSave(w, req)

	var count int
	_ = db.DB.QueryRow("SELECT COUNT(*) FROM marks WHERE student_id = ? AND subject = 'ValidationTest'", sid).Scan(&count)
	if count != 0 {
		t.Fatalf("expected out-of-range mark 150 to be rejected, found %d rows", count)
	}
}

func TestRoleTabLoginValidation(t *testing.T) {
	// 1. Admin credentials submitted on the "student" tab must be rejected
	badForm := url.Values{}
	badForm.Set("username", "admin")
	badForm.Set("password", "admin123")
	badForm.Set("expected_role", "student")

	badReq := httptest.NewRequest("POST", "/login", strings.NewReader(badForm.Encode()))
	badReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	badW := httptest.NewRecorder()
	handlers.LoginPost(badW, badReq)

	if badW.Code != http.StatusOK || !strings.Contains(badW.Body.String(), "belongs to") {
		t.Fatalf("expected role mismatch error page, got status %d", badW.Code)
	}

	// 2. Admin credentials submitted on the "admin" tab must succeed
	goodForm := url.Values{}
	goodForm.Set("username", "admin")
	goodForm.Set("password", "admin123")
	goodForm.Set("expected_role", "admin")

	goodReq := httptest.NewRequest("POST", "/login", strings.NewReader(goodForm.Encode()))
	goodReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	goodW := httptest.NewRecorder()
	handlers.LoginPost(goodW, goodReq)

	if goodW.Code != http.StatusSeeOther {
		t.Fatalf("expected 303 redirect on matching role tab, got %d", goodW.Code)
	}
}
