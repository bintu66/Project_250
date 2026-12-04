package handlers

import (
	"errors"
	"fmt"
	"math"
	"net/http"
	"time"

	"golang.org/x/crypto/bcrypt"

	"school-monitor/db"
	"school-monitor/middleware"
	"school-monitor/models"
)

// dummyHash is compared against when the username does not exist, so a wrong
// username takes as long as a wrong password and cannot be detected by timing.
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("not-a-real-password"), bcrypt.DefaultCost)

// LoginPage shows the sign-in form.
func (s *Server) LoginPage(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(middleware.CookieName); err == nil {
		if _, err := middleware.ParseToken([]byte(s.Cfg.JWTSecret), c.Value, time.Now()); err == nil {
			http.Redirect(w, r, "/", http.StatusSeeOther) // already signed in
			return
		}
	}
	s.render(w, r, "login.html", "Sign in", nil)
}

// LoginPost checks the username and password and, if correct, issues a JWT cookie.
func (s *Server) LoginPost(w http.ResponseWriter, r *http.Request) {
	username, _ := text(r, "username", 50)
	password := r.FormValue("password")
	fail := func(status int, msg string) {
		s.renderStatus(w, r, status, "login.html", "Sign in", map[string]any{"FlashError": msg, "Username": username})
	}

	if username == "" || password == "" {
		fail(http.StatusBadRequest, "Enter your username and password.")
		return
	}
	if wait, locked := s.Limiter.Locked(username, time.Now()); locked {
		fail(http.StatusTooManyRequests, fmt.Sprintf("Too many failed attempts. Try again in %d minute(s).", int(math.Ceil(wait.Minutes()))))
		return
	}

	user, hash, err := db.UserForLogin(username)
	if err != nil && !errors.Is(err, db.ErrNotFound) {
		s.serverError(w, r, err)
		return
	}
	if errors.Is(err, db.ErrNotFound) {
		hash = string(dummyHash)
	}
	// bcrypt re-hashes the typed password with the salt stored inside the hash
	// and compares; the real password is never stored anywhere.
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil || errors.Is(err, db.ErrNotFound) {
		s.Limiter.Failed(username, time.Now())
		// Same message for "no such user" and "wrong password": don't reveal which usernames exist.
		fail(http.StatusUnauthorized, "Incorrect username or password.")
		return
	}
	s.Limiter.Succeeded(username)

	token, err := middleware.CreateToken([]byte(s.Cfg.JWTSecret), user.ID, user.Role, user.TokenVersion, s.Cfg.SessionTTL, time.Now())
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	middleware.SetSessionCookie(w, r, token, s.Cfg.SessionTTL)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// Logout deletes the cookie.
func (s *Server) Logout(w http.ResponseWriter, r *http.Request) {
	middleware.ClearSessionCookie(w, r)
	redirectMsg(w, r, "/login", "You have been signed out.")
}

// ---------- Settings ----------

// SettingsPage shows the password form and, for admins, user management.
func (s *Server) SettingsPage(w http.ResponseWriter, r *http.Request) {
	data := map[string]any{}
	if middleware.CurrentUser(r).IsAdmin() {
		users, err := db.ListUsers()
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		students, err := db.ListStudents("")
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		teachers, err := db.ListTeachers()
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		data["Accounts"], data["Students"], data["Teachers"] = users, students, teachers
	}
	s.render(w, r, "settings.html", "Settings", data)
}

// ChangePassword updates the signed-in user's password and logs out their other sessions.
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
	// Old tokens (other devices) are now invalid; give THIS browser a fresh one.
	token, err := middleware.CreateToken([]byte(s.Cfg.JWTSecret), user.ID, user.Role, version, s.Cfg.SessionTTL, time.Now())
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	middleware.SetSessionCookie(w, r, token, s.Cfg.SessionTTL)
	redirectMsg(w, r, "/settings", "Password changed. Other devices have been signed out.")
}

// passwordProblem returns a message if the password is too weak, else "".
func passwordProblem(p string) string {
	switch {
	case len(p) < 8:
		return "Password must be at least 8 characters."
	case len(p) > 72:
		return "Password must be at most 72 characters." // bcrypt ignores anything longer
	}
	return ""
}

// UserCreate adds an account (admin only). Student and teacher accounts must be
// linked to their record, which is what limits what they can see.
func (s *Server) UserCreate(w http.ResponseWriter, r *http.Request) {
	username, okLen := text(r, "username", 50)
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
	}
	if role != models.RoleStudent {
		studentID = 0
	}
	if role != models.RoleTeacher {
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

// UserDelete removes an account (admin only). You cannot delete yourself or the last admin.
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

// ResetDemo wipes everything and reloads fresh demo data (demo mode only).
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
	// Every account was recreated, so start a clean session.
	middleware.ClearSessionCookie(w, r)
	redirectMsg(w, r, "/login", "Demo data was reset. Sign in again.")
}
