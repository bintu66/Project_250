package handlers

import (
	"html/template"
	"net/http"
	"net/url"
	"strconv"

	"school-monitor/db"
	"school-monitor/middleware"

	"golang.org/x/crypto/bcrypt"
)

// AccountRow represents a user entry displayed in Settings.
type AccountRow struct {
	ID       int
	Username string
	Role     string
}

// SettingsPage displays password settings and (for admins) user management and demo seeding.
func SettingsPage(w http.ResponseWriter, r *http.Request) {
	user := middleware.GetUser(r)

	var accounts []AccountRow
	if user.Role == "admin" {
		rows, err := db.DB.Query("SELECT id, username, role FROM users ORDER BY id ASC")
		if err == nil {
			defer rows.Close()
			for rows.Next() {
				var a AccountRow
				if rows.Scan(&a.ID, &a.Username, &a.Role) == nil {
					accounts = append(accounts, a)
				}
			}
		}
	}

	data := map[string]interface{}{
		"User":      user,
		"PageTitle": "Settings & Users",
		"Accounts":  accounts,
		"Success":   r.URL.Query().Get("msg"),
		"Error":     r.URL.Query().Get("err"),
	}

	tmpl := template.Must(template.ParseFiles("templates/layout.html", "templates/settings.html"))
	tmpl.ExecuteTemplate(w, "layout", data)
}

// ChangePassword updates the currently logged-in user's password.
func ChangePassword(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Redirect(w, r, "/settings", http.StatusSeeOther)
		return
	}

	user := middleware.GetUser(r)
	current := r.FormValue("current_password")
	next := r.FormValue("new_password")

	if len(next) < 4 {
		http.Redirect(w, r, "/settings?err="+url.QueryEscape("New password must be at least 4 characters."), http.StatusSeeOther)
		return
	}

	var storedHash string
	if err := db.DB.QueryRow("SELECT password_hash FROM users WHERE id = ?", user.ID).Scan(&storedHash); err != nil {
		http.Redirect(w, r, "/settings?err="+url.QueryEscape("User account not found."), http.StatusSeeOther)
		return
	}

	if err := bcrypt.CompareHashAndPassword([]byte(storedHash), []byte(current)); err != nil {
		http.Redirect(w, r, "/settings?err="+url.QueryEscape("Current password is incorrect."), http.StatusSeeOther)
		return
	}

	newHash, err := bcrypt.GenerateFromPassword([]byte(next), bcrypt.DefaultCost)
	if err != nil {
		http.Redirect(w, r, "/settings?err="+url.QueryEscape("Could not hash password."), http.StatusSeeOther)
		return
	}

	_, _ = db.DB.Exec("UPDATE users SET password_hash = ? WHERE id = ?", string(newHash), user.ID)
	http.Redirect(w, r, "/settings?msg="+url.QueryEscape("Password updated."), http.StatusSeeOther)
}

// UserCreate adds a new user account with a bcrypt-hashed password (admin only).
func UserCreate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Redirect(w, r, "/settings", http.StatusSeeOther)
		return
	}

	username := r.FormValue("username")
	password := r.FormValue("password")
	role := r.FormValue("role")

	if username == "" || len(password) < 4 {
		http.Redirect(w, r, "/settings?err="+url.QueryEscape("Username and password (4+ chars) are required."), http.StatusSeeOther)
		return
	}

	if role != "admin" && role != "teacher" && role != "student" && role != "parent" {
		http.Redirect(w, r, "/settings?err="+url.QueryEscape("Invalid role selected."), http.StatusSeeOther)
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		http.Redirect(w, r, "/settings?err="+url.QueryEscape("Failed to hash password."), http.StatusSeeOther)
		return
	}

	if _, err := db.DB.Exec(
		"INSERT INTO users (username, password_hash, role) VALUES (?, ?, ?)",
		username, string(hash), role,
	); err != nil {
		http.Redirect(w, r, "/settings?err="+url.QueryEscape("Username already exists."), http.StatusSeeOther)
		return
	}

	http.Redirect(w, r, "/settings?msg="+url.QueryEscape("User account created."), http.StatusSeeOther)
}

// UserDelete removes a user account (admin only; cannot delete own account).
func UserDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Redirect(w, r, "/settings", http.StatusSeeOther)
		return
	}

	user := middleware.GetUser(r)
	id, err := strconv.Atoi(r.FormValue("id"))
	if err != nil || id <= 0 {
		http.Redirect(w, r, "/settings", http.StatusSeeOther)
		return
	}

	if id == user.ID {
		http.Redirect(w, r, "/settings?err="+url.QueryEscape("You cannot delete your own active account."), http.StatusSeeOther)
		return
	}

	_, _ = db.DB.Exec("DELETE FROM users WHERE id = ?", id)
	http.Redirect(w, r, "/settings?msg="+url.QueryEscape("User deleted."), http.StatusSeeOther)
}

// SeedDemoHandler populates sample school data when the database has no students yet.
func SeedDemoHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Redirect(w, r, "/settings", http.StatusSeeOther)
		return
	}

	if db.SeedDemoData() {
		http.Redirect(w, r, "/settings?msg="+url.QueryEscape("Sample school data loaded."), http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/settings?msg="+url.QueryEscape("Database already has students; sample seed skipped."), http.StatusSeeOther)
}
