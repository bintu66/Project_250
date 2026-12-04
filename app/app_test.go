package app

// Integration tests: the real router, middleware and a real PostgreSQL database.
// They run only when TEST_DATABASE_URL is set, e.g.
//   docker compose up -d db
//   TEST_DATABASE_URL=postgres://school:school@localhost:5432/school_test?sslmode=disable go test ./...
// WARNING: every test wipes that database, so never point it at real data.

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"school-monitor/config"
	"school-monitor/db"
	"school-monitor/middleware"
)

var (
	setupOnce sync.Once
	testApp   *App
	setupErr  error
)

// newTestApp returns the app with a freshly seeded demo database.
func newTestApp(t *testing.T) *App {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping database tests")
	}
	setupOnce.Do(func() {
		loc, _ := time.LoadLocation("Asia/Dhaka")
		testApp, setupErr = NewWithConfig(config.Config{
			AppName: "SchoolOS", DatabaseURL: url, JWTSecret: strings.Repeat("s", 40),
			SessionTTL: time.Hour, Location: loc, SchoolDays: []string{"Sun", "Mon", "Tue", "Wed", "Thu"},
			AdminUsername: "admin", AdminPassword: "admin123", DemoMode: true,
			LoginMaxAttempts: 3, LoginLockDuration: time.Minute, MaxLeaveDays: 30,
			RiskWindowDays: 30, AbsenceAlertStreak: 3, DBMaxConns: 5,
		})
	})
	if setupErr != nil {
		t.Fatal(setupErr)
	}
	if err := db.ResetAll(); err != nil {
		t.Fatal(err)
	}
	if err := db.EnsureAdmin("admin", "admin123"); err != nil {
		t.Fatal(err)
	}
	today, _ := time.Parse(config.DateLayout, testApp.Config.Today())
	if _, err := db.SeedDemo(today, testApp.Config.SchoolDays); err != nil {
		t.Fatal(err)
	}
	return testApp
}

// send performs a request against the app. form != nil makes it a POST.
func send(a *App, method, path, cookie string, form url.Values) *httptest.ResponseRecorder {
	var body *strings.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	} else {
		body = strings.NewReader("")
	}
	r := httptest.NewRequest(method, path, body)
	if form != nil {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if cookie != "" {
		r.AddCookie(&http.Cookie{Name: middleware.CookieName, Value: cookie})
	}
	w := httptest.NewRecorder()
	a.Handler.ServeHTTP(w, r)
	return w
}

// login signs in and returns the session cookie value.
func login(t *testing.T, a *App, user, pass string) string {
	t.Helper()
	w := send(a, "POST", "/login", "", url.Values{"username": {user}, "password": {pass}})
	for _, c := range w.Result().Cookies() {
		if c.Name == middleware.CookieName && c.Value != "" {
			if !c.HttpOnly {
				t.Error("session cookie must be HttpOnly")
			}
			return c.Value
		}
	}
	t.Fatalf("login %s failed: %d %s", user, w.Code, w.Body.String())
	return ""
}

func scalar(t *testing.T, query string, args ...any) int {
	t.Helper()
	var n int
	if err := db.DB.QueryRow(query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestWrongPasswordAndUnknownUserLookTheSame(t *testing.T) {
	a := newTestApp(t)
	wrong := send(a, "POST", "/login", "", url.Values{"username": {"admin"}, "password": {"nope"}})
	unknown := send(a, "POST", "/login", "", url.Values{"username": {"ghost"}, "password": {"nope"}})
	for name, w := range map[string]*httptest.ResponseRecorder{"wrong password": wrong, "unknown user": unknown} {
		if w.Code != http.StatusUnauthorized || !strings.Contains(w.Body.String(), "Incorrect username or password") {
			t.Errorf("%s: status %d", name, w.Code)
		}
		if len(w.Result().Cookies()) != 0 {
			t.Errorf("%s: no cookie should be set", name)
		}
	}
}

func TestLoginLockoutAfterRepeatedFailures(t *testing.T) {
	a := newTestApp(t)
	for i := 0; i < 3; i++ {
		send(a, "POST", "/login", "", url.Values{"username": {"arif"}, "password": {"guess"}})
	}
	// Even the RIGHT password is refused while locked.
	w := send(a, "POST", "/login", "", url.Values{"username": {"arif"}, "password": {"teacher123"}})
	if w.Code != http.StatusTooManyRequests || !strings.Contains(w.Body.String(), "Too many failed attempts") {
		t.Fatalf("status %d, want 429", w.Code)
	}
}

func TestExpiredAndTamperedTokensAreRejected(t *testing.T) {
	a := newTestApp(t)
	secret := []byte(a.Config.JWTSecret)

	expired, _ := middleware.CreateToken(secret, 1, "admin", 1, time.Hour, time.Now().Add(-3*time.Hour))
	w := send(a, "GET", "/", expired, nil)
	if w.Code != http.StatusSeeOther || !strings.Contains(w.Header().Get("Location"), "expired") {
		t.Errorf("expired token: %d %s", w.Code, w.Header().Get("Location"))
	}

	forged, _ := middleware.CreateToken([]byte(strings.Repeat("x", 40)), 1, "admin", 1, time.Hour, time.Now())
	if w := send(a, "GET", "/students", forged, nil); w.Code != http.StatusSeeOther {
		t.Errorf("token signed with another key: status %d, want redirect to login", w.Code)
	}
}

func TestRoleBasedAccess(t *testing.T) {
	a := newTestApp(t)
	student := login(t, a, "student", "student123")
	teacher := login(t, a, "teacher", "teacher123")

	cases := []struct {
		who, method, path string
		want              int
	}{
		{student, "GET", "/students", 403},
		{student, "GET", "/attendance", 403},
		{student, "GET", "/marks", 403},
		{student, "GET", "/fees", 403},
		{student, "POST", "/students/delete", 403},
		{student, "POST", "/marks/save", 403},
		{teacher, "GET", "/fees", 403},
		{teacher, "POST", "/students/create", 403},
		{teacher, "POST", "/timetable/generate", 403},
		{teacher, "GET", "/attendance", 200},
		{student, "GET", "/", 200},
		{"", "GET", "/", 303}, // not signed in -> login page
	}
	for _, c := range cases {
		var form url.Values
		if c.method == "POST" {
			form = url.Values{"id": {"1"}}
		}
		if w := send(a, c.method, c.path, c.who, form); w.Code != c.want {
			t.Errorf("%s %s: status %d, want %d", c.method, c.path, w.Code, c.want)
		}
	}
	if n := scalar(t, `SELECT COUNT(*) FROM students WHERE id = 1`); n != 1 {
		t.Error("a forbidden delete must not delete anything")
	}
}

func TestStudentSeesOnlyOwnReportCard(t *testing.T) {
	a := newTestApp(t)
	student := login(t, a, "student", "student123") // Ayesha, student 1
	w := send(a, "GET", "/report-card?student_id=4", student, nil)
	if !strings.Contains(w.Body.String(), "Ayesha Rahman") || strings.Contains(w.Body.String(), "Rafiq Hasan") {
		t.Fatal("asking for student 4 must still show the signed-in student's own card")
	}
}

func TestHomeworkSubmitIgnoresStudentIDInForm(t *testing.T) {
	a := newTestApp(t)
	student := login(t, a, "student", "student123")
	w := send(a, "POST", "/homework/submit", student, url.Values{
		"assignment_id": {"3"}, "student_id": {"4"}, "submission_text": {"my essay"},
	})
	if w.Code != http.StatusSeeOther {
		t.Fatalf("status %d", w.Code)
	}
	if n := scalar(t, `SELECT COUNT(*) FROM assignment_submissions WHERE assignment_id = 3 AND student_id = 4`); n != 0 {
		t.Fatal("a student submitted homework as someone else")
	}
	if n := scalar(t, `SELECT COUNT(*) FROM assignment_submissions WHERE assignment_id = 3 AND student_id = 1`); n != 1 {
		t.Fatal("the submission should belong to the signed-in student")
	}
}

func TestCrossSiteFormPostIsBlocked(t *testing.T) {
	a := newTestApp(t)
	admin := login(t, a, "admin", "admin123")
	r := httptest.NewRequest("POST", "/students/delete", strings.NewReader("id=1"))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Sec-Fetch-Site", "cross-site") // what a browser sends for a form on another website
	r.AddCookie(&http.Cookie{Name: middleware.CookieName, Value: admin})
	w := httptest.NewRecorder()
	a.Handler.ServeHTTP(w, r)
	if w.Code != http.StatusForbidden {
		t.Fatalf("status %d, want 403", w.Code)
	}
	if n := scalar(t, `SELECT COUNT(*) FROM students WHERE id = 1`); n != 1 {
		t.Fatal("cross-site request deleted a student")
	}
}

func TestPasswordChangeSignsOutOtherSessions(t *testing.T) {
	a := newTestApp(t)
	laptop := login(t, a, "teacher", "teacher123")
	phone := login(t, a, "teacher", "teacher123")

	w := send(a, "POST", "/settings/password", laptop, url.Values{
		"current_password": {"teacher123"}, "new_password": {"a-better-pass"}, "confirm_password": {"a-better-pass"},
	})
	if !strings.Contains(w.Header().Get("Location"), "msg=") {
		t.Fatalf("password change failed: %s", w.Header().Get("Location"))
	}
	if w := send(a, "GET", "/", phone, nil); w.Code != http.StatusSeeOther {
		t.Error("the old session on another device should be signed out")
	}
	login(t, a, "teacher", "a-better-pass")
}

func TestInvalidInputIsRejectedAndNothingSaved(t *testing.T) {
	a := newTestApp(t)
	admin := login(t, a, "admin", "admin123")
	today := a.Config.Today()

	// Attendance with a made-up status: nothing saved.
	w := send(a, "POST", "/attendance/save", admin, url.Values{
		"class": {"10"}, "date": {today}, "status_1": {"present"}, "status_2": {"partying"},
	})
	if !strings.Contains(w.Header().Get("Location"), "err=") || scalar(t, `SELECT COUNT(*) FROM attendance WHERE date = $1`, today) != 0 {
		t.Error("an invalid status must reject the whole sheet")
	}

	// Attendance in the future.
	future := time.Now().AddDate(0, 0, 3).Format(config.DateLayout)
	if w := send(a, "POST", "/attendance/save", admin, url.Values{"class": {"10"}, "date": {future}, "status_1": {"present"}}); !strings.Contains(w.Header().Get("Location"), "err=") {
		t.Error("future attendance must be refused")
	}

	// A score above the maximum: nothing saved.
	before := scalar(t, `SELECT COUNT(*) FROM marks`)
	w = send(a, "POST", "/marks/save", admin, url.Values{
		"class": {"10"}, "subject": {"Mathematics"}, "exam": {"final"}, "max_score": {"50"},
		"score_1": {"45"}, "score_2": {"51"},
	})
	if !strings.Contains(w.Header().Get("Location"), "err=") || scalar(t, `SELECT COUNT(*) FROM marks`) != before {
		t.Error("a score above the maximum must reject the whole sheet")
	}

	// Paying more than is owed (fee 2: 5000 billed, 2000 paid).
	w = send(a, "POST", "/fees/pay", admin, url.Values{"fee_id": {"2"}, "amount": {"3500"}})
	if !strings.Contains(w.Header().Get("Location"), "err=") || scalar(t, `SELECT paid_amount::int FROM fees WHERE id = 2`) != 2000 {
		t.Error("overpayment must be refused")
	}
	send(a, "POST", "/fees/pay", admin, url.Values{"fee_id": {"2"}, "amount": {"3000"}})
	if scalar(t, `SELECT paid_amount::int FROM fees WHERE id = 2`) != 5000 {
		t.Error("a valid payment should be recorded")
	}
}

func TestApprovedStudentLeaveMarksExcused(t *testing.T) {
	a := newTestApp(t)
	teacher := login(t, a, "teacher", "teacher123")
	// Leave 2 is Tariq's pending one-day leave.
	send(a, "POST", "/leaves/review", teacher, url.Values{"id": {"2"}, "decision": {"approved"}})
	if n := scalar(t, `SELECT COUNT(*) FROM attendance WHERE student_id = 2 AND status = 'excused' AND method = 'leave'`); n != 1 {
		t.Fatalf("excused days = %d, want 1", n)
	}
	// A teacher may not approve a TEACHER's leave (leave 3 is Kamal's own).
	if w := send(a, "POST", "/leaves/review", teacher, url.Values{"id": {"3"}, "decision": {"approved"}}); w.Code != http.StatusForbidden {
		t.Errorf("teacher reviewing a teacher leave: status %d, want 403", w.Code)
	}
}

func TestCoverAssignmentOnlyAcceptsFreeTeachers(t *testing.T) {
	a := newTestApp(t)
	admin := login(t, a, "admin", "admin123")
	send(a, "POST", "/leaves/review", admin, url.Values{"id": {"3"}, "decision": {"approved"}})

	plan := send(a, "GET", "/leaves/cover?id=3", admin, nil).Body.String()
	if !strings.Contains(plan, "same subject") {
		t.Error("the same-subject colleague should be suggested")
	}

	w := send(a, "POST", "/leaves/cover/assign", admin, url.Values{"leave_id": {"3"}, "auto": {"1"}})
	if !strings.Contains(w.Header().Get("Location"), "Assigned") {
		t.Fatalf("auto assign: %s", w.Header().Get("Location"))
	}
	// Nobody covers two rooms at once, and nobody covers during their own lesson.
	if n := scalar(t, `SELECT COUNT(*) FROM substitutions x JOIN timetable t
		ON t.teacher_id = x.substitute_teacher_id AND t.period_no = x.period_no AND t.day = to_char(x.date, 'Dy')`); n != 0 {
		t.Errorf("%d covers clash with the substitute's own lessons", n)
	}
	if n := scalar(t, `SELECT COUNT(*) FROM substitutions WHERE substitute_teacher_id = 1`); n != 0 {
		t.Error("the absent teacher must never cover")
	}

	// Free one lesson again, then send a hand-made request naming the absent
	// teacher (Kamal, ID 1) as the substitute: it must be refused.
	var lesson int
	var date string
	if err := db.DB.QueryRow(`SELECT timetable_id, date::text FROM substitutions LIMIT 1`).Scan(&lesson, &date); err != nil {
		t.Fatal(err)
	}
	form := url.Values{"leave_id": {"3"}, "date": {date}, "timetable_id": {strconv.Itoa(lesson)}}
	send(a, "POST", "/leaves/cover/remove", admin, form)
	form.Set("teacher_id", "1")
	w = send(a, "POST", "/leaves/cover/assign", admin, form)
	if !strings.Contains(w.Header().Get("Location"), "err=") {
		t.Errorf("assigning a busy teacher should fail: %s", w.Header().Get("Location"))
	}
}

func TestParentLinkIsPublicButUnguessable(t *testing.T) {
	a := newTestApp(t)
	var token string
	if err := db.DB.QueryRow(`SELECT share_token FROM notices LIMIT 1`).Scan(&token); err != nil {
		t.Fatal(err)
	}
	if w := send(a, "GET", "/parent/"+token, "", nil); w.Code != 200 {
		t.Errorf("valid link: status %d", w.Code)
	}
	if w := send(a, "GET", "/parent/not-a-real-token", "", nil); w.Code != 404 {
		t.Errorf("bad link: status %d, want 404", w.Code)
	}
}

func TestEveryPageRendersForEveryRole(t *testing.T) {
	a := newTestApp(t)
	pages := map[string][]string{
		"admin":   {"/", "/students", "/teachers", "/attendance", "/attendance/camera", "/attendance/biometric", "/marks", "/report-card", "/report-card?student_id=4", "/homework", "/homework/detail?id=1", "/timetable", "/fees", "/notices", "/leaves", "/settings"},
		"teacher": {"/", "/students", "/attendance", "/marks", "/homework/detail?id=1", "/timetable", "/leaves", "/settings"},
		"student": {"/", "/report-card", "/homework", "/homework/detail?id=3", "/timetable", "/notices", "/leaves", "/teachers", "/settings"},
	}
	pass := map[string]string{"admin": "admin123", "teacher": "teacher123", "student": "student123"}
	for who, paths := range pages {
		cookie := login(t, a, who, pass[who])
		for _, p := range paths {
			if w := send(a, "GET", p, cookie, nil); w.Code != 200 {
				t.Errorf("%s %s: status %d", who, p, w.Code)
			}
		}
	}
}
