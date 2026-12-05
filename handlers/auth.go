package handlers

import (
	"errors"
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"school-monitor/db"
	"school-monitor/middleware"
	"school-monitor/models"
)

// if the username does not exist we still compare with this dummy hash,
// so a wrong username takes same time as a wrong password (no timing leak)
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("not-a-real-password"), bcrypt.DefaultCost)

// "remember me" keeps the login for 30 days, else it ends with the browser
// (or after SESSION_HOURS)
const rememberFor = 30 * 24 * time.Hour

func (s *Server) LoginPage(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(middleware.CookieName); err == nil {
		if _, err := middleware.ParseToken([]byte(s.Cfg.JWTSecret), c.Value, time.Now()); err == nil {
			http.Redirect(w, r, "/", http.StatusSeeOther) // already logged in
			return
		}
	}
	s.renderLogin(w, r, http.StatusOK, nil)
}

// renderLogin shows the login page with the notices + demo accounts
func (s *Server) renderLogin(w http.ResponseWriter, r *http.Request, status int, data map[string]any) {
	if data == nil {
		data = map[string]any{}
	}
	notices, err := db.PublicNotices(4)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	data["Notices"], data["SchoolName"], data["SchoolPhone"] = notices, s.Cfg.SchoolName, s.Cfg.SchoolPhone
	if s.Cfg.DemoMode {
		data["DemoAccounts"] = db.DemoAccounts
	}
	s.renderStatus(w, r, status, "login.html", "Log in", data)
}

// LoginPost checks user id (or phone) + password and gives the jwt cookie
func (s *Server) LoginPost(w http.ResponseWriter, r *http.Request) {
	login, _ := text(r, "username", 50)
	login = strings.ToLower(login)
	password := r.FormValue("password")
	remember := r.FormValue("remember") != ""
	fail := func(status int, msg string) {
		s.renderLogin(w, r, status, map[string]any{"FlashError": msg, "Username": login})
	}

	if login == "" || password == "" {
		fail(http.StatusBadRequest, "Enter your user ID (or phone number) and password.")
		return
	}
	if wait, locked := s.Limiter.Locked(login, time.Now()); locked {
		fail(http.StatusTooManyRequests, fmt.Sprintf("Too many failed attempts. Try again in %d minute(s).", int(math.Ceil(wait.Minutes()))))
		return
	}

	user, hash, err := db.UserForLogin(login)
	if errors.Is(err, db.ErrManyAccounts) {
		fail(http.StatusUnauthorized, "This phone number has more than one account (brothers or sisters). Use your user ID.")
		return
	}
	if err != nil && !errors.Is(err, db.ErrNotFound) {
		s.serverError(w, r, err)
		return
	}
	if errors.Is(err, db.ErrNotFound) {
		hash = string(dummyHash)
	}
	// bcrypt hashes the typed password with the salt inside the hash and compares.
	// real password is never saved anywhere
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil || errors.Is(err, db.ErrNotFound) {
		s.Limiter.Failed(login, time.Now())
		// same message for wrong user and wrong password, so nobody can find user ids
		fail(http.StatusUnauthorized, "Incorrect user ID or password.")
		return
	}
	s.Limiter.Succeeded(login)

	ttl := s.Cfg.SessionTTL
	if remember {
		ttl = rememberFor
	}
	token, err := middleware.CreateToken([]byte(s.Cfg.JWTSecret), user.ID, user.Role, user.TokenVersion, ttl, time.Now())
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	middleware.SetSessionCookie(w, r, token, ttl, remember)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// ForgotPage: we have no email / sms, so the request goes to the head teacher,
// who sets a new password and tells the person
func (s *Server) ForgotPage(w http.ResponseWriter, r *http.Request) {
	s.renderStatus(w, r, http.StatusOK, "forgot.html", "Forgot password", map[string]any{
		"SchoolName": s.Cfg.SchoolName, "SchoolPhone": s.Cfg.SchoolPhone,
	})
}

// ForgotPost always shows the same answer, so nobody can test which ids exist
func (s *Server) ForgotPost(w http.ResponseWriter, r *http.Request) {
	login, _ := text(r, "username", 50)
	login = strings.ToLower(login)
	data := map[string]any{"SchoolName": s.Cfg.SchoolName, "SchoolPhone": s.Cfg.SchoolPhone, "Username": login}
	if login == "" {
		data["FlashError"] = "Enter your user ID or phone number."
		s.renderStatus(w, r, http.StatusBadRequest, "forgot.html", "Forgot password", data)
		return
	}
	user, _, err := db.UserForLogin(login)
	if err == nil {
		err = db.AskNewPassword(user.ID)
	}
	if err != nil && !errors.Is(err, db.ErrNotFound) && !errors.Is(err, db.ErrManyAccounts) {
		s.serverError(w, r, err)
		return
	}
	data["Sent"] = true
	s.renderStatus(w, r, http.StatusOK, "forgot.html", "Forgot password", data)
}

func (s *Server) Logout(w http.ResponseWriter, r *http.Request) {
	middleware.ClearSessionCookie(w, r)
	redirectMsg(w, r, "/login", "You have been signed out.")
}

// ---------- settings ----------

// SettingsPage: password form, and for admin the login list
func (s *Server) SettingsPage(w http.ResponseWriter, r *http.Request) {
	data := map[string]any{}
	if middleware.CurrentUser(r).IsAdmin() {
		// one group at a time: teachers, students of one class, or admins.
		// a search looks at every login
		q := r.URL.Query()
		role, class := q.Get("role"), ""
		if role != models.RoleAdmin && role != models.RoleStudent {
			role = models.RoleTeacher
		}
		if role == models.RoleStudent {
			class = pick(models.Classes, q.Get("class"))
		}
		search := strings.ToLower(strings.TrimSpace(q.Get("q")))
		users, err := db.ListUsers(role, class, search)
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		students, err := db.ListStudents("", "") // for the "new login" dropdown, grouped by class
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		teachers, err := db.ListTeachers()
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		requests, err := db.PasswordRequests()
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		data["Search"], data["Class"], data["Classes"] = search, class, models.Classes
		data["Accounts"], data["Students"], data["Teachers"], data["Role"] = users, students, teachers, role
		data["Requests"] = requests
	}
	s.render(w, r, "settings.html", "Settings", data)
}

// ChangePassword changes own password and logs out the other devices
func (s *Server) ChangePassword(w http.ResponseWriter, r *http.Request) {
	user := middleware.CurrentUser(r)
	current, next, confirm := r.FormValue("current_password"), r.FormValue("new_password"), r.FormValue("confirm_password")

	if msg := passwordProblem(next); msg != "" {
		redirectErr(w, r, "/settings", msg)
		return
	}
	if next != confirm {
		redirectErr(w, r, "/settings", "The new passwords do not match.")
		return
	}
	hash, err := db.PasswordHash(user.ID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(current)) != nil {
		redirectErr(w, r, "/settings", "Your current password is incorrect.")
		return
	}
	newHash, err := bcrypt.GenerateFromPassword([]byte(next), bcrypt.DefaultCost)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	version, err := db.UpdatePassword(user.ID, string(newHash))
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	// old tokens are dead now, so give this browser a new one
	// (remembered again if the old one was)
	ttl, remember := s.Cfg.SessionTTL, false
	if c, err := r.Cookie(middleware.CookieName); err == nil {
		if old, err := middleware.ParseToken([]byte(s.Cfg.JWTSecret), c.Value, time.Now()); err == nil &&
			time.Duration(old.Expires-old.IssuedAt)*time.Second > s.Cfg.SessionTTL {
			ttl, remember = rememberFor, true
		}
	}
	token, err := middleware.CreateToken([]byte(s.Cfg.JWTSecret), user.ID, user.Role, version, ttl, time.Now())
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	middleware.SetSessionCookie(w, r, token, ttl, remember)
	redirectMsg(w, r, "/settings", "Password changed. Other devices have been signed out.")
}

// passwordProblem gives an error text if the password is too weak
func passwordProblem(p string) string {
	switch {
	case len(p) < 6:
		return "Password must be at least 6 characters."
	case len(p) > 72:
		return "Password must be at most 72 characters." // bcrypt ignores anything longer
	}
	return ""
}

// UserCreate makes a login (admin only).
// student / teacher logins must be linked to their record, that link decides what they see
func (s *Server) UserCreate(w http.ResponseWriter, r *http.Request) {
	username, okLen := text(r, "username", 50)
	username = strings.ToLower(username)
	password, role := r.FormValue("password"), r.FormValue("role")
	studentID, _ := positiveInt(r.FormValue("student_id"))
	teacherID, _ := positiveInt(r.FormValue("teacher_id"))

	switch {
	case username == "" || !okLen:
		redirectErr(w, r, "/settings", "Username is required (at most 50 characters).")
		return
	case passwordProblem(password) != "":
		redirectErr(w, r, "/settings", passwordProblem(password))
		return
	case role != models.RoleAdmin && role != models.RoleTeacher && role != models.RoleStudent:
		redirectErr(w, r, "/settings", "Choose a valid role.")
		return
	case role == models.RoleStudent && studentID == 0:
		redirectErr(w, r, "/settings", "Choose which student this account belongs to.")
		return
	case role == models.RoleTeacher && teacherID == 0:
		redirectErr(w, r, "/settings", "Choose which teacher this account belongs to.")
		return
	case strings.ContainsAny(username, " \t"):
		redirectErr(w, r, "/settings", "User ID can not have spaces.")
		return
	}
	if role != models.RoleStudent {
		studentID = 0
	}
	if role == models.RoleStudent {
		teacherID = 0
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if err := db.CreateUser(username, string(hash), role, studentID, teacherID); err != nil {
		if db.IsUniqueViolation(err) {
			redirectErr(w, r, "/settings", "That username is already taken.")
			return
		}
		s.serverError(w, r, err)
		return
	}
	redirectMsg(w, r, "/settings", "Account "+username+" created.")
}

// UserResetPassword: admin sets a new password (when someone forgot it).
// that user gets logged out everywhere
func (s *Server) UserResetPassword(w http.ResponseWriter, r *http.Request) {
	id, ok := positiveInt(r.FormValue("id"))
	password := r.FormValue("password")
	switch {
	case !ok:
		redirectErr(w, r, "/settings", "Invalid account.")
		return
	case passwordProblem(password) != "":
		redirectErr(w, r, "/settings", passwordProblem(password))
		return
	}
	target, err := db.UserByID(id)
	if errors.Is(err, db.ErrNotFound) {
		redirectErr(w, r, "/settings", "That account no longer exists.")
		return
	} else if err != nil {
		s.serverError(w, r, err)
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if err := db.SetPasswordFor(id, string(hash)); err != nil {
		s.serverError(w, r, err)
		return
	}
	redirectMsg(w, r, "/settings", "New password saved for "+target.Username+". Tell them the new password.")
}

// UserSetRole gives a teacher login admin rights or takes them back
func (s *Server) UserSetRole(w http.ResponseWriter, r *http.Request) {
	id, ok := positiveInt(r.FormValue("id"))
	role := r.FormValue("role")
	if !ok || (role != models.RoleAdmin && role != models.RoleTeacher) {
		redirectErr(w, r, "/settings", "Invalid request.")
		return
	}
	if id == middleware.CurrentUser(r).ID {
		redirectErr(w, r, "/settings", "You cannot change your own rights.")
		return
	}
	target, err := db.UserByID(id)
	if errors.Is(err, db.ErrNotFound) || (err == nil && target.TeacherID == 0) {
		redirectErr(w, r, "/settings", "Only a teacher's login can be changed like this.")
		return
	} else if err != nil {
		s.serverError(w, r, err)
		return
	}
	if role == models.RoleTeacher && target.IsAdmin() {
		if n, err := db.CountAdmins(); err != nil || n <= 1 {
			redirectErr(w, r, "/settings", "The school needs at least one admin.")
			return
		}
	}
	if err := db.SetRole(id, role); err != nil {
		s.serverError(w, r, err)
		return
	}
	msg := target.DisplayName + " is now an admin (can approve leaves, manage the school)."
	if role == models.RoleTeacher {
		msg = target.DisplayName + " is a normal teacher again."
	}
	redirectMsg(w, r, "/settings", msg)
}

// UserDelete removes a login. cant delete yourself or the last admin
func (s *Server) UserDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := positiveInt(r.FormValue("id"))
	if !ok {
		redirectErr(w, r, "/settings", "Invalid account.")
		return
	}
	if id == middleware.CurrentUser(r).ID {
		redirectErr(w, r, "/settings", "You cannot delete the account you are signed in with.")
		return
	}
	target, err := db.UserByID(id)
	if errors.Is(err, db.ErrNotFound) {
		redirectErr(w, r, "/settings", "That account no longer exists.")
		return
	} else if err != nil {
		s.serverError(w, r, err)
		return
	}
	if target.IsAdmin() {
		if n, err := db.CountAdmins(); err != nil || n <= 1 {
			redirectErr(w, r, "/settings", "The last admin account cannot be deleted.")
			return
		}
	}
	if err := db.DeleteUser(id); err != nil {
		s.serverError(w, r, err)
		return
	}
	redirectMsg(w, r, "/settings", "Account "+target.Username+" deleted.")
}

// ResetDemo deletes everything and loads the demo data again (demo mode only)
func (s *Server) ResetDemo(w http.ResponseWriter, r *http.Request) {
	if !s.Cfg.DemoMode {
		s.Forbidden(w, r)
		return
	}
	if err := db.ResetAll(); err != nil {
		s.serverError(w, r, err)
		return
	}
	if err := db.EnsureAdmin(s.Cfg.AdminUsername, s.Cfg.AdminPassword); err != nil {
		s.serverError(w, r, err)
		return
	}
	if _, err := db.SeedDemo(s.todayDate(), s.Cfg.SchoolDays); err != nil {
		s.serverError(w, r, err)
		return
	}
	// all logins were made again, so start a new session
	middleware.ClearSessionCookie(w, r)
	redirectMsg(w, r, "/login", "Demo data was reset. Sign in again.")
}
