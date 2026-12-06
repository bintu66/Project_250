package app

// tests with the real router + a real postgres db.
// they only run when TEST_DATABASE_URL is set:
//   docker compose up -d db
//   TEST_DATABASE_URL=postgres://school:school@localhost:5432/school_test?sslmode=disable go test ./...
// careful: every test wipes that db, never use the real one

import (
	"bytes"
	"encoding/json"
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

// newTestApp gives the app with a fresh demo db
func newTestApp(t *testing.T) *App {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping database tests")
	}
	setupOnce.Do(func() {
		loc, _ := time.LoadLocation("Asia/Dhaka")
		testApp, setupErr = NewWithConfig(config.Config{
			AppName: "Classtrail", SchoolName: "Sunrise High School", SchoolPhone: "02-9001234", DatabaseURL: url, JWTSecret: strings.Repeat("s", 40),
			SessionTTL: time.Hour, Location: loc, SchoolDays: []string{"Sun", "Mon", "Tue", "Wed", "Thu"},
			AdminUsername: "admin", AdminPassword: "admin123", DemoMode: true,
			LoginMaxAttempts: 3, LoginLockDuration: time.Minute, MaxLeaveDays: 30,
			FlagWindowDays: 30, FlagAbsentDays: 3, DBMaxConns: 5,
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

// send does a request. form != nil = POST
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

// login signs in and gives the session cookie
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
		if w.Code != http.StatusUnauthorized || !strings.Contains(w.Body.String(), "Incorrect user ID or password") {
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
	// even the right password is refused while locked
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
	student := login(t, a, "s1001", "student123")
	teacher := login(t, a, "kamal", "teacher123")

	cases := []struct {
		who, method, path string
		want              int
	}{
		{student, "GET", "/students", 403},
		{student, "GET", "/students/view?id=1", 403},
		{student, "GET", "/attendance", 403},
		{student, "GET", "/marks", 403},
		{student, "GET", "/fees", 403},
		{student, "POST", "/students/delete", 403},
		{student, "POST", "/marks/save", 403},
		{teacher, "GET", "/fees", 403},
		{teacher, "POST", "/students/create", 403},
		{teacher, "POST", "/timetable/generate", 403},
		{teacher, "POST", "/timetable/set", 403},
		{teacher, "POST", "/leaves/review", 403},
		{teacher, "POST", "/settings/users/role", 403},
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
	student := login(t, a, "s1001", "student123") // Ayesha, student 1
	w := send(a, "GET", "/report-card?student_id=4", student, nil)
	if !strings.Contains(w.Body.String(), "Ayesha Rahman") || strings.Contains(w.Body.String(), "Rafiq Hasan") {
		t.Fatal("asking for student 4 must still show the signed-in student's own card")
	}
}

func TestHomeworkSubmitIgnoresStudentIDInForm(t *testing.T) {
	a := newTestApp(t)
	student := login(t, a, "s1001", "student123")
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
	laptop := login(t, a, "kamal", "teacher123")
	phone := login(t, a, "kamal", "teacher123")

	w := send(a, "POST", "/settings/password", laptop, url.Values{
		"current_password": {"teacher123"}, "new_password": {"a-better-pass"}, "confirm_password": {"a-better-pass"},
	})
	if !strings.Contains(w.Header().Get("Location"), "msg=") {
		t.Fatalf("password change failed: %s", w.Header().Get("Location"))
	}
	if w := send(a, "GET", "/", phone, nil); w.Code != http.StatusSeeOther {
		t.Error("the old session on another device should be signed out")
	}
	login(t, a, "kamal", "a-better-pass")
}

func TestInvalidInputIsRejectedAndNothingSaved(t *testing.T) {
	a := newTestApp(t)
	admin := login(t, a, "admin", "admin123")
	today := a.Config.Today()

	// made up status: nothing saved
	w := send(a, "POST", "/attendance/save", admin, url.Values{
		"class": {"10"}, "date": {today}, "status_1": {"present"}, "status_2": {"partying"},
	})
	if !strings.Contains(w.Header().Get("Location"), "err=") || scalar(t, `SELECT COUNT(*) FROM attendance WHERE date = $1`, today) != 0 {
		t.Error("an invalid status must reject the whole sheet")
	}

	// date in the future
	future := time.Now().AddDate(0, 0, 3).Format(config.DateLayout)
	if w := send(a, "POST", "/attendance/save", admin, url.Values{"class": {"10"}, "date": {future}, "status_1": {"present"}}); !strings.Contains(w.Header().Get("Location"), "err=") {
		t.Error("future attendance must be refused")
	}

	// score more than max: nothing saved
	before := scalar(t, `SELECT COUNT(*) FROM marks`)
	w = send(a, "POST", "/marks/save", admin, url.Values{
		"class": {"10"}, "subject": {"Mathematics"}, "exam": {"final"}, "max_score": {"50"},
		"score_1": {"45"}, "score_2": {"51"},
	})
	if !strings.Contains(w.Header().Get("Location"), "err=") || scalar(t, `SELECT COUNT(*) FROM marks`) != before {
		t.Error("a score above the maximum must reject the whole sheet")
	}

	// paying more than owed (fee 2: 1800 billed, 900 paid)
	w = send(a, "POST", "/fees/pay", admin, url.Values{"fee_id": {"2"}, "amount": {"1000"}})
	if !strings.Contains(w.Header().Get("Location"), "err=") || scalar(t, `SELECT paid_amount::int FROM fees WHERE id = 2`) != 900 {
		t.Error("overpayment must be refused")
	}
	send(a, "POST", "/fees/pay", admin, url.Values{"fee_id": {"2"}, "amount": {"900"}})
	if scalar(t, `SELECT paid_amount::int FROM fees WHERE id = 2`) != 1800 {
		t.Error("a valid payment should be recorded")
	}
}

// only the head teacher (admin) approves leaves, a class teacher only sees them
func TestApprovedStudentLeaveMarksExcused(t *testing.T) {
	a := newTestApp(t)
	teacher := login(t, a, "kamal", "teacher123")
	// leave 2 = Tariq's pending leave, Kamal is his class teacher
	if w := send(a, "POST", "/leaves/review", teacher, url.Values{"id": {"2"}, "decision": {"approved"}}); w.Code != http.StatusForbidden {
		t.Errorf("class teacher approving: status %d, want 403", w.Code)
	}
	if !strings.Contains(send(a, "GET", "/leaves", teacher, nil).Body.String(), "Tariq Mahmud") {
		t.Error("class teacher should still see the leave of their student")
	}
	head := login(t, a, "head", "head123")
	send(a, "POST", "/leaves/review", head, url.Values{"id": {"2"}, "decision": {"approved"}})
	if n := scalar(t, `SELECT COUNT(*) FROM attendance WHERE student_id = 2 AND status = 'excused' AND method = 'leave'`); n != 1 {
		t.Fatalf("excused days = %d, want 1", n)
	}
	// nobody reviews their own leave, not even an admin (leave 3 is Kamal's, make him admin)
	send(a, "POST", "/settings/users/role", head, url.Values{"id": {strconv.Itoa(scalar(t, `SELECT id FROM users WHERE username = 'kamal'`))}, "role": {"admin"}})
	kamalAdmin := login(t, a, "kamal", "teacher123")
	w := send(a, "POST", "/leaves/review", kamalAdmin, url.Values{"id": {"3"}, "decision": {"approved"}})
	if w.Code != http.StatusForbidden || scalar(t, `SELECT COUNT(*) FROM leaves WHERE id = 3 AND status = 'pending'`) != 1 {
		t.Error("an admin must not approve their own leave")
	}
}

func TestCoverAssignmentOnlyAcceptsFreeTeachers(t *testing.T) {
	a := newTestApp(t)
	admin := login(t, a, "admin", "admin123")
	send(a, "POST", "/leaves/review", admin, url.Values{"id": {"3"}, "decision": {"approved"}})

	plan := send(a, "GET", "/leaves/cover?id=3", admin, nil).Body.String()
	// some weeks no maths teacher is free, so only check that free teachers come.
	// same subject first is checked in services_test
	if !strings.Contains(plan, "classes that day") {
		t.Error("free teachers should be suggested")
	}

	w := send(a, "POST", "/leaves/cover/assign", admin, url.Values{"leave_id": {"3"}, "auto": {"1"}})
	if !strings.Contains(w.Header().Get("Location"), "Assigned") {
		t.Fatalf("auto assign: %s", w.Header().Get("Location"))
	}
	// nobody covers 2 rooms at once or during their own class
	if n := scalar(t, `SELECT COUNT(*) FROM substitutions x JOIN timetable t
		ON t.teacher_id = x.substitute_teacher_id AND t.period_no = x.period_no AND t.day = to_char(x.date, 'Dy')`); n != 0 {
		t.Errorf("%d covers clash with the substitute's own lessons", n)
	}
	if n := scalar(t, `SELECT COUNT(*) FROM substitutions WHERE substitute_teacher_id = 1`); n != 0 {
		t.Error("the absent teacher must never cover")
	}

	// free one class again, then send a fake request with the absent teacher
	// (Kamal, id 1) as the substitute. must be refused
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
		"admin":   {"/", "/students", "/students/view?id=4", "/teachers", "/attendance", "/attendance/camera", "/attendance/biometric", "/marks", "/report-card", "/report-card?student_id=4", "/homework", "/homework/detail?id=1", "/timetable", "/fees", "/fees?status=overdue", "/notices", "/leaves", "/settings", "/settings?role=student", "/students?class=7&q=a", "/homework?class=10", "/timetable?class=1"},
		"teacher": {"/", "/students", "/students/view?id=4", "/attendance", "/marks", "/homework/detail?id=1", "/timetable", "/leaves", "/settings"},
		"student": {"/", "/report-card", "/homework", "/homework/detail?id=3", "/timetable", "/notices", "/leaves", "/teachers", "/settings"},
	}
	pages["head"] = append(pages["admin"], "/timetable?view=teacher:1", "/timetable?view=class:3")
	pages["teacher"] = append(pages["teacher"], "/timetable?view=class:10", "/homework")
	username := map[string]string{"admin": "admin", "head": "head", "teacher": "kamal", "student": "s1001"}
	pass := map[string]string{"admin": "admin123", "head": "head123", "teacher": "teacher123", "student": "student123"}
	for who, paths := range pages {
		cookie := login(t, a, username[who], pass[who])
		for _, p := range paths {
			if w := send(a, "GET", p, cookie, nil); w.Code != 200 {
				t.Errorf("%s %s: status %d", who, p, w.Code)
			}
		}
	}
}

// adding a student with a login makes both, and a used roll is refused
func TestAddStudentWithLogin(t *testing.T) {
	a := newTestApp(t)
	admin := login(t, a, "admin", "admin123")
	form := url.Values{
		"name": {"Test Student"}, "class": {"3"}, "section": {"A"}, "roll_no": {"50"},
		"make_login": {"on"}, "password": {"student123"},
	}
	w := send(a, "POST", "/students/create", admin, form)
	if strings.Contains(w.Header().Get("Location"), "err=") {
		t.Fatalf("add failed: %s", w.Header().Get("Location"))
	}
	id := scalar(t, `SELECT id FROM students WHERE class = '3' AND roll_no = 50`)
	user := "s" + strconv.Itoa(1000+id)
	if n := scalar(t, `SELECT COUNT(*) FROM users WHERE username = $1 AND student_id = $2`, user, id); n != 1 {
		t.Fatal("student and login should both be saved")
	}
	if loc, _ := url.QueryUnescape(w.Header().Get("Location")); !strings.Contains(loc, user) {
		t.Errorf("the new login id should be shown: %s", loc)
	}
	login(t, a, user, "student123")

	// same roll in the same class again
	form.Set("name", "Someone Else")
	before := scalar(t, `SELECT COUNT(*) FROM students`)
	usersBefore := scalar(t, `SELECT COUNT(*) FROM users`)
	w = send(a, "POST", "/students/create", admin, form)
	if !strings.Contains(w.Header().Get("Location"), "err=") || scalar(t, `SELECT COUNT(*) FROM students`) != before {
		t.Fatal("a used roll number must be refused")
	}
	if scalar(t, `SELECT COUNT(*) FROM users`) != usersBefore {
		t.Fatal("no login should be left behind when the student was not saved")
	}

	// 5 letter password is too short, 6 is fine
	form.Set("roll_no", "51")
	form.Set("password", "abcde")
	if w := send(a, "POST", "/students/create", admin, form); !strings.Contains(w.Header().Get("Location"), "err=") {
		t.Fatal("a 5 letter password must be refused")
	}

	// class 11 does not exist
	form.Set("class", "11")
	form.Set("roll_no", "60")
	if w := send(a, "POST", "/students/create", admin, form); !strings.Contains(w.Header().Get("Location"), "err=") {
		t.Fatal("class 11 must be refused")
	}
}

// a fee for a whole class goes to every student of that class
func TestFeeForWholeClass(t *testing.T) {
	a := newTestApp(t)
	admin := login(t, a, "admin", "admin123")
	inClass := scalar(t, `SELECT COUNT(*) FROM students WHERE class = '7'`)
	w := send(a, "POST", "/fees/create", admin, url.Values{
		"to": {"class:7"}, "title": {"Lab fee"}, "amount": {"300"}, "due_date": {"2030-01-10"},
	})
	if strings.Contains(w.Header().Get("Location"), "err=") {
		t.Fatalf("failed: %s", w.Header().Get("Location"))
	}
	if n := scalar(t, `SELECT COUNT(*) FROM fees WHERE title = 'Lab fee'`); n != inClass || n == 0 {
		t.Fatalf("%d fees made, want %d", n, inClass)
	}
	if w := send(a, "POST", "/fees/create", admin, url.Values{
		"to": {"class:99"}, "title": {"x"}, "amount": {"1"}, "due_date": {"2030-01-10"},
	}); !strings.Contains(w.Header().Get("Location"), "err=") {
		t.Fatal("class 99 must be refused")
	}
}

// admin gives a new password: old one stops working, new one works
func TestAdminResetsPassword(t *testing.T) {
	a := newTestApp(t)
	admin := login(t, a, "admin", "admin123")
	id := scalar(t, `SELECT id FROM users WHERE username = 's1004'`)
	old := login(t, a, "s1004", "student123")
	send(a, "POST", "/settings/users/password", admin, url.Values{"id": {strconv.Itoa(id)}, "password": {"new-pass-123"}})
	if w := send(a, "GET", "/", old, nil); w.Code != http.StatusSeeOther {
		t.Errorf("old session should be logged out, got %d", w.Code)
	}
	login(t, a, "s1004", "new-pass-123")
	if w := send(a, "POST", "/settings/users/password", login(t, a, "kamal", "teacher123"),
		url.Values{"id": {strconv.Itoa(id)}, "password": {"teacher-hack"}}); w.Code != http.StatusForbidden {
		t.Errorf("a teacher must not reset passwords, got %d", w.Code)
	}
}

// login works with the phone number too, typed any way
func TestLoginWithPhoneNumber(t *testing.T) {
	a := newTestApp(t)
	var phone string
	if err := db.DB.QueryRow(`SELECT phone FROM teachers WHERE id = 1`).Scan(&phone); err != nil {
		t.Fatal(err)
	}
	login(t, a, phone, "teacher123")
	login(t, a, strings.ReplaceAll(phone, "-", ""), "teacher123")

	// two kids with the same guardian phone: must use the user id
	db.DB.Exec(`UPDATE students SET parent_phone = '01711-000000' WHERE id IN (1, 2)`)
	w := send(a, "POST", "/login", "", url.Values{"username": {"01711000000"}, "password": {"student123"}})
	if w.Code != http.StatusUnauthorized || !strings.Contains(w.Body.String(), "more than one account") {
		t.Errorf("shared phone: status %d", w.Code)
	}
}

// remember me = cookie for 30 days, else it ends with the browser
func TestRememberMe(t *testing.T) {
	a := newTestApp(t)
	for _, remember := range []bool{false, true} {
		form := url.Values{"username": {"s1001"}, "password": {"student123"}}
		if remember {
			form.Set("remember", "on")
		}
		w := send(a, "POST", "/login", "", form)
		var c *http.Cookie
		for _, ck := range w.Result().Cookies() {
			if ck.Name == middleware.CookieName {
				c = ck
			}
		}
		if c == nil {
			t.Fatal("no cookie")
		}
		if remember && c.MaxAge < 29*24*3600 {
			t.Errorf("remember me: MaxAge %d, want 30 days", c.MaxAge)
		}
		if !remember && c.MaxAge != 0 {
			t.Errorf("no remember: MaxAge %d, want session cookie", c.MaxAge)
		}
	}
}

// forgot password: request shows up for the head teacher, new password closes it
func TestForgotPassword(t *testing.T) {
	a := newTestApp(t)
	// unknown user gets the same answer, so nobody can guess ids
	for _, who := range []string{"s1002", "nobody"} {
		if w := send(a, "POST", "/forgot", "", url.Values{"username": {who}}); w.Code != 200 || !strings.Contains(w.Body.String(), "Request sent") {
			t.Errorf("%s: status %d", who, w.Code)
		}
	}
	send(a, "POST", "/forgot", "", url.Values{"username": {"s1002"}}) // twice = still one request
	id := scalar(t, `SELECT id FROM users WHERE username = 's1002'`)
	if n := scalar(t, `SELECT COUNT(*) FROM password_requests WHERE user_id = $1 AND NOT done`, id); n != 1 {
		t.Fatalf("open requests = %d, want 1", n)
	}
	head := login(t, a, "head", "head123")
	if !strings.Contains(send(a, "GET", "/settings", head, nil).Body.String(), "Tariq Mahmud") {
		t.Error("the request should be listed in settings")
	}
	send(a, "POST", "/settings/users/password", head, url.Values{"id": {strconv.Itoa(id)}, "password": {"tariq1"}})
	if n := scalar(t, `SELECT COUNT(*) FROM password_requests WHERE user_id = $1 AND NOT done`, id); n != 0 {
		t.Error("setting a new password should close the request")
	}
	login(t, a, "s1002", "tariq1")
}

// a teacher only works with their own classes and subjects
func TestTeacherOnlyTouchesOwnSubjects(t *testing.T) {
	a := newTestApp(t)
	kamal := login(t, a, "kamal", "teacher123") // class 10 maths + class teacher of 10
	before := scalar(t, `SELECT COUNT(*) FROM marks`)
	w := send(a, "POST", "/marks/save", kamal, url.Values{
		"class": {"10"}, "subject": {"Bangla"}, "exam": {"final"}, "max_score": {"100"}, "score_1": {"99"},
	})
	if w.Code != http.StatusForbidden && !strings.Contains(w.Header().Get("Location"), "err=") {
		t.Errorf("bangla marks by the maths teacher: status %d", w.Code)
	}
	// a student of another class sneaked into the form
	other := scalar(t, `SELECT id FROM students WHERE class = '9' LIMIT 1`)
	send(a, "POST", "/marks/save", kamal, url.Values{
		"class": {"10"}, "subject": {"Mathematics"}, "exam": {"final"}, "max_score": {"100"},
		"score_" + strconv.Itoa(other): {"99"},
	})
	if scalar(t, `SELECT COUNT(*) FROM marks`) != before {
		t.Error("nothing should be saved")
	}
	send(a, "POST", "/marks/save", kamal, url.Values{
		"class": {"10"}, "subject": {"Mathematics"}, "exam": {"final"}, "max_score": {"100"}, "score_1": {"88"},
	})
	if scalar(t, `SELECT COUNT(*) FROM marks WHERE student_id = 1 AND exam_type = 'final'`) != 1 {
		t.Error("own subject should be saved")
	}
	// old exam names are gone
	if w := send(a, "POST", "/marks/save", kamal, url.Values{
		"class": {"10"}, "subject": {"Mathematics"}, "exam": {"midterm"}, "max_score": {"100"}, "score_1": {"50"},
	}); !strings.Contains(w.Header().Get("Location"), "err=") {
		t.Error("midterm is not an exam any more")
	}

	// attendance of a class he has nothing to do with
	cls := scalar(t, `SELECT MIN(c::int) FROM generate_series(1,10) c WHERE c::text NOT IN
		(SELECT class FROM class_subjects WHERE teacher_id = 1 UNION SELECT class FROM class_teachers WHERE teacher_id = 1)`)
	sid := scalar(t, `SELECT id FROM students WHERE class = $1 LIMIT 1`, strconv.Itoa(cls))
	w = send(a, "POST", "/attendance/save", kamal, url.Values{
		"class": {strconv.Itoa(cls)}, "date": {a.Config.Today()}, "status_" + strconv.Itoa(sid): {"present"},
	})
	if scalar(t, `SELECT COUNT(*) FROM attendance WHERE student_id = $1 AND date = $2`, sid, a.Config.Today()) != 0 {
		t.Errorf("attendance of class %d saved by a teacher who has no lesson there", cls)
	}
}

// the head teacher plans a class, changes one period by hand, and remakes all
func TestTimetablePlanAndEdit(t *testing.T) {
	a := newTestApp(t)
	head := login(t, a, "head", "head123")

	// every class has a full week, and no teacher is in 2 rooms
	if n := scalar(t, `SELECT COUNT(*) FROM timetable WHERE class = '10'`); n != 30 {
		t.Errorf("class 10 has %d periods, want 30", n)
	}
	if n := scalar(t, `SELECT COUNT(*) FROM (SELECT 1 FROM timetable WHERE teacher_id IS NOT NULL
		GROUP BY teacher_id, day, period_no HAVING COUNT(*) > 1) x`); n != 0 {
		t.Errorf("%d double booked periods", n)
	}

	// too many periods for class 1 (20 a week)
	form := url.Values{"class": {"1"}, "p_Bangla": {"10"}, "p_English": {"10"}, "p_Mathematics": {"10"}}
	if w := send(a, "POST", "/timetable/plan", head, form); !strings.Contains(w.Header().Get("Location"), "err=") {
		t.Error("30 periods in a 20 period week must be refused")
	}
	// same teachers as now, one more bangla period, one less maths
	form = url.Values{"class": {"1"}, "p_Bangla": {"8"}, "p_English": {"6"}, "p_Mathematics": {"6"}}
	for _, subj := range []string{"Bangla", "English", "Mathematics"} {
		form.Set("t_"+subj, strconv.Itoa(scalar(t, `SELECT teacher_id FROM class_subjects WHERE class = '1' AND subject = $1`, subj)))
	}
	if w := send(a, "POST", "/timetable/plan", head, form); strings.Contains(w.Header().Get("Location"), "err=") {
		t.Fatalf("plan: %s", w.Header().Get("Location"))
	}
	if scalar(t, `SELECT periods FROM class_subjects WHERE class = '1' AND subject = 'Bangla'`) != 8 {
		t.Error("plan not saved")
	}
	// all 8 fit, or the head teacher is told exactly how many did not
	w := send(a, "POST", "/timetable/generate", head, url.Values{"class": {"1"}})
	placed := scalar(t, `SELECT COUNT(*) FROM timetable WHERE class = '1' AND subject = 'Bangla' AND teacher_id IS NOT NULL`)
	if loc, _ := url.QueryUnescape(w.Header().Get("Location")); placed != 8 && !strings.Contains(loc, "Bangla "+strconv.Itoa(8-placed)) {
		t.Errorf("bangla: %d placed, message %q", placed, loc)
	}

	// put Kamal's maths in class 9 at a time he already teaches class 10: clash
	var day string
	var period int
	db.DB.QueryRow(`SELECT day, period_no FROM timetable WHERE class = '10' AND teacher_id = 1 LIMIT 1`).Scan(&day, &period)
	if scalar(t, `SELECT COUNT(*) FROM class_subjects WHERE class = '9' AND subject = 'Mathematics' AND teacher_id = 1`) == 1 {
		w := send(a, "POST", "/timetable/set", head, url.Values{"class": {"9"}, "day": {day}, "period": {strconv.Itoa(period)}, "subject": {"Mathematics"}})
		if !strings.Contains(w.Header().Get("Location"), "err=") {
			t.Error("a clash must be refused")
		}
	}
	// emptying a period works
	send(a, "POST", "/timetable/set", head, url.Values{"class": {"10"}, "day": {day}, "period": {strconv.Itoa(period)}, "subject": {""}})
	if scalar(t, `SELECT COUNT(*) FROM timetable WHERE class = '10' AND day = $1 AND period_no = $2`, day, period) != 0 {
		t.Error("period should be empty now")
	}

	send(a, "POST", "/timetable/generate-all", head, url.Values{})
	if n := scalar(t, `SELECT COUNT(*) FROM timetable`); n != 2*20+3*25+5*30 {
		t.Errorf("all routines: %d periods, want %d", n, 2*20+3*25+5*30)
	}
}

// head teacher can make a teacher admin and back, but the last admin stays
func TestMakeAndRemoveAdmin(t *testing.T) {
	a := newTestApp(t)
	head := login(t, a, "head", "head123")
	shirin := scalar(t, `SELECT id FROM users WHERE username = 'shirin'`)
	send(a, "POST", "/settings/users/role", head, url.Values{"id": {strconv.Itoa(shirin)}, "role": {"admin"}})
	if w := send(a, "GET", "/fees", login(t, a, "shirin", "teacher123"), nil); w.Code != 200 {
		t.Errorf("new admin opening fees: %d", w.Code)
	}
	send(a, "POST", "/settings/users/role", head, url.Values{"id": {strconv.Itoa(shirin)}, "role": {"teacher"}})
	if w := send(a, "GET", "/fees", login(t, a, "shirin", "teacher123"), nil); w.Code != http.StatusForbidden {
		t.Errorf("back to teacher, opening fees: %d", w.Code)
	}
	// a student login can not become admin
	w := send(a, "POST", "/settings/users/role", head, url.Values{"id": {strconv.Itoa(scalar(t, `SELECT id FROM users WHERE username = 's1001'`))}, "role": {"admin"}})
	if !strings.Contains(w.Header().Get("Location"), "err=") {
		t.Error("student made admin")
	}
	// not yourself
	w = send(a, "POST", "/settings/users/role", head, url.Values{"id": {strconv.Itoa(scalar(t, `SELECT id FROM users WHERE username = 'head'`))}, "role": {"teacher"}})
	if !strings.Contains(w.Header().Get("Location"), "err=") {
		t.Error("head teacher removed their own admin rights")
	}
}

// sendJSON posts json like the camera / fingerprint js does
func sendJSON(a *App, path, cookie string, body any) *httptest.ResponseRecorder {
	b, _ := json.Marshal(body)
	r := httptest.NewRequest("POST", path, bytes.NewReader(b))
	r.Header.Set("Content-Type", "application/json")
	r.AddCookie(&http.Cookie{Name: middleware.CookieName, Value: cookie})
	w := httptest.NewRecorder()
	a.Handler.ServeHTTP(w, r)
	return w
}

// a fake 16x16 face. bright on the left or on the right
func fakeFace(left bool) []float64 {
	out := make([]float64, 256)
	for i := range out {
		if (i%16 < 8) == left {
			out[i] = 0.9
		} else {
			out[i] = 0.1
		}
	}
	return out
}

// student saves the face once, then only their own face checks them in
func TestStudentChecksInWithFace(t *testing.T) {
	a := newTestApp(t)
	ayesha := login(t, a, "s1001", "student123")
	today := a.Config.Today()

	if w := sendJSON(a, "/my-attendance/check-in", ayesha, map[string]any{"method": "camera", "signature": fakeFace(true)}); w.Code != http.StatusConflict {
		t.Errorf("check in before saving a face: %d", w.Code)
	}
	if w := sendJSON(a, "/my-attendance/face", ayesha, map[string]any{"signature": fakeFace(true)}); w.Code != 200 {
		t.Fatalf("save face: %d %s", w.Code, w.Body.String())
	}
	if w := sendJSON(a, "/my-attendance/face", ayesha, map[string]any{"signature": fakeFace(false)}); w.Code != http.StatusConflict {
		t.Error("a saved face must not be replaced by the student")
	}
	// someone else's face
	if w := sendJSON(a, "/my-attendance/check-in", ayesha, map[string]any{"method": "camera", "signature": fakeFace(false)}); w.Code != http.StatusForbidden {
		t.Errorf("wrong face: %d", w.Code)
	}
	if n := scalar(t, `SELECT COUNT(*) FROM attendance WHERE student_id = 1 AND date = $1`, today); n != 0 {
		t.Fatal("a wrong face must not mark anything")
	}
	w := sendJSON(a, "/my-attendance/check-in", ayesha, map[string]any{"method": "camera", "signature": fakeFace(true)})
	if w.Code != 200 {
		t.Fatalf("right face: %d %s", w.Code, w.Body.String())
	}
	if n := scalar(t, `SELECT COUNT(*) FROM attendance WHERE student_id = 1 AND date = $1 AND status IN ('present', 'late') AND method = 'camera'`, today); n != 1 {
		t.Error("should be marked by face")
	}

	// teacher removes it, then the student can save again
	kamal := login(t, a, "kamal", "teacher123")
	send(a, "POST", "/attendance/face/remove", kamal, url.Values{"student_id": {"1"}, "class": {"10"}})
	if w := sendJSON(a, "/my-attendance/face", ayesha, map[string]any{"signature": fakeFace(false)}); w.Code != 200 {
		t.Errorf("save again after the teacher removed it: %d", w.Code)
	}
}

func TestStudentChecksInWithFingerprint(t *testing.T) {
	a := newTestApp(t)
	tariq := login(t, a, "s1002", "student123")
	sendJSON(a, "/my-attendance/fingerprint", tariq, map[string]any{"cred_id": "simulated-2-abcd"})
	if w := sendJSON(a, "/my-attendance/check-in", tariq, map[string]any{"method": "biometric", "cred_id": "simulated-1-ffff"}); w.Code != http.StatusForbidden {
		t.Errorf("other fingerprint: %d", w.Code)
	}
	if w := sendJSON(a, "/my-attendance/check-in", tariq, map[string]any{"method": "biometric", "cred_id": "simulated-2-abcd"}); w.Code != 200 {
		t.Errorf("own fingerprint: %d %s", w.Code, w.Body.String())
	}
}

// student asks, only their class teacher (or head teacher) answers
func TestAskTeacherToMarkPresent(t *testing.T) {
	a := newTestApp(t)
	ayesha := login(t, a, "s1001", "student123")
	today := a.Config.Today()
	w := send(a, "POST", "/my-attendance/ask", ayesha, url.Values{"date": {today}, "note": {"camera broken"}})
	if strings.Contains(w.Header().Get("Location"), "err=") {
		t.Fatalf("ask: %s", w.Header().Get("Location"))
	}
	if w := send(a, "POST", "/my-attendance/ask", ayesha, url.Values{"date": {today}}); !strings.Contains(w.Header().Get("Location"), "err=") {
		t.Error("asking twice for one day must be refused")
	}
	old := time.Now().AddDate(0, 0, -10).Format(config.DateLayout)
	if w := send(a, "POST", "/my-attendance/ask", ayesha, url.Values{"date": {old}}); !strings.Contains(w.Header().Get("Location"), "err=") {
		t.Error("10 days back is too old")
	}
	id := strconv.Itoa(scalar(t, `SELECT id FROM attendance_requests WHERE student_id = 1`))

	// a teacher who is not her class teacher
	other := login(t, a, "tania", "teacher123") // arif is locked by the lockout test
	if w := send(a, "POST", "/attendance/requests/decide", other, url.Values{"id": {id}, "decision": {"present"}}); w.Code != http.StatusForbidden {
		t.Errorf("other teacher deciding: %d", w.Code)
	}
	kamal := login(t, a, "kamal", "teacher123")
	if !strings.Contains(send(a, "GET", "/attendance/requests", kamal, nil).Body.String(), "camera broken") {
		t.Error("class teacher should see the request")
	}
	send(a, "POST", "/attendance/requests/decide", kamal, url.Values{"id": {id}, "decision": {"present"}})
	if n := scalar(t, `SELECT COUNT(*) FROM attendance WHERE student_id = 1 AND date = $1 AND status = 'present' AND method = 'request'`, today); n != 1 {
		t.Error("approving should mark her present")
	}
	if w := send(a, "POST", "/attendance/requests/decide", kamal, url.Values{"id": {id}, "decision": {"refused"}}); !strings.Contains(w.Header().Get("Location"), "err=") {
		t.Error("a decided request can't be decided again")
	}
}

// face / fingerprint pages: a teacher only works with their own classes
func TestStaffCheckInOnlyOwnClasses(t *testing.T) {
	a := newTestApp(t)
	kamal := login(t, a, "kamal", "teacher123")
	cls := scalar(t, `SELECT MIN(c::int) FROM generate_series(1,10) c WHERE c::text NOT IN
		(SELECT class FROM class_subjects WHERE teacher_id = 1 UNION SELECT class FROM class_teachers WHERE teacher_id = 1)`)
	sid := scalar(t, `SELECT id FROM students WHERE class = $1 LIMIT 1`, strconv.Itoa(cls))
	if w := sendJSON(a, "/attendance/face/enroll", kamal, map[string]any{"student_id": sid, "signature": fakeFace(true)}); w.Code != http.StatusForbidden {
		t.Errorf("save face in class %d: %d", cls, w.Code)
	}
	if w := sendJSON(a, "/attendance/check-in", kamal, map[string]any{"student_id": sid, "method": "camera"}); w.Code != http.StatusForbidden {
		t.Errorf("check in class %d: %d", cls, w.Code)
	}
	if w := sendJSON(a, "/attendance/check-in", kamal, map[string]any{"student_id": 1, "method": "camera"}); w.Code != 200 {
		t.Errorf("own class: %d", w.Code)
	}
	// a day already on leave is not changed by a check-in
	db.DB.Exec(`UPDATE attendance SET status = 'excused' WHERE student_id = 1 AND date = $1`, a.Config.Today())
	sendJSON(a, "/attendance/check-in", kamal, map[string]any{"student_id": 1, "method": "camera"})
	if n := scalar(t, `SELECT COUNT(*) FROM attendance WHERE student_id = 1 AND date = $1 AND status = 'excused'`, a.Config.Today()); n != 1 {
		t.Error("leave day was overwritten")
	}
}

// no "all" lists: one class at a time, search finds anyone
func TestListsShowOneClass(t *testing.T) {
	a := newTestApp(t)
	admin := login(t, a, "admin", "admin123")
	page := send(a, "GET", "/students", admin, nil).Body.String()
	if strings.Contains(page, "Ayesha Rahman") || !strings.Contains(page, "in class 1") {
		t.Error("students should open on one class")
	}
	if !strings.Contains(send(a, "GET", "/students?q=ayesha", admin, nil).Body.String(), "Ayesha Rahman") {
		t.Error("search should find a student of any class")
	}
	if strings.Contains(send(a, "GET", "/settings", admin, nil).Body.String(), "s1001") {
		t.Error("settings should open on teachers, not every login")
	}
	if !strings.Contains(send(a, "GET", "/settings?role=student&class=10", admin, nil).Body.String(), "s1001") {
		t.Error("students of class 10 should be listed")
	}
	kamal := login(t, a, "kamal", "teacher123")
	if !strings.Contains(send(a, "GET", "/students", kamal, nil).Body.String(), "Ayesha Rahman") {
		t.Error("a class teacher should open on their own class")
	}
}

// head teacher lands on the routine editor, a teacher on their own routine
func TestRoutinePageOpensRightView(t *testing.T) {
	a := newTestApp(t)
	if !strings.Contains(send(a, "GET", "/timetable", login(t, a, "head", "head123"), nil).Body.String(), `action="/timetable/generate"`) {
		t.Error("head teacher should see the make routine button")
	}
	if !strings.Contains(send(a, "GET", "/timetable", login(t, a, "kamal", "teacher123"), nil).Body.String(), "My routine") {
		t.Error("teacher should open their own routine")
	}
}

func TestTeacherGivesHomework(t *testing.T) {
	a := newTestApp(t)
	kamal := login(t, a, "kamal", "teacher123")
	due := time.Now().AddDate(0, 0, 5).Format(config.DateLayout)
	send(a, "POST", "/homework/create", kamal, url.Values{"title": {"Exercise 5.2"}, "class": {"10"}, "subject": {"Mathematics"}, "due_date": {due}})
	if n := scalar(t, `SELECT COUNT(*) FROM assignments WHERE title = 'Exercise 5.2' AND class = '10'`); n != 1 {
		t.Error("teacher's own subject should be saved")
	}
	send(a, "POST", "/homework/create", kamal, url.Values{"title": {"Rachana"}, "class": {"10"}, "subject": {"Bangla"}, "due_date": {due}})
	if n := scalar(t, `SELECT COUNT(*) FROM assignments WHERE title = 'Rachana'`); n != 0 {
		t.Error("a subject he doesn't teach must be refused")
	}
}
