package main

import (
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"school-monitor/db"
	"school-monitor/handlers"
	"school-monitor/middleware"
	"strings"
	"testing"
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
