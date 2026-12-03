package handlers

import (
	"net/http"
	"school-monitor/db"
	"school-monitor/middleware"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// LoginPage shows the role-aware login form (Student, Teacher, Administration).
func LoginPage(w http.ResponseWriter, r *http.Request) {
	renderStandalone(w, "templates/login.html", map[string]string{
		"SelectedRole": "admin",
	})
}

// LoginPost verifies username, password (bcrypt), and selected role tab, then issues an HS256 JWT cookie.
func LoginPost(w http.ResponseWriter, r *http.Request) {
	username := r.FormValue("username")
	password := r.FormValue("password")
	expectedRole := r.FormValue("expected_role")

	selectedTab := expectedRole
	if selectedTab == "" {
		selectedTab = "admin"
	}

	var id, refID int
	var hash, role string
	err := db.DB.QueryRow(
		"SELECT id, password_hash, role, COALESCE(ref_id, 0) FROM users WHERE username = ?", username,
	).Scan(&id, &hash, &role, &refID)

	if err != nil {
		renderStandalone(w, "templates/login.html", map[string]string{
			"Error":        "Invalid username or password",
			"SelectedRole": selectedTab,
		})
		return
	}

	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		renderStandalone(w, "templates/login.html", map[string]string{
			"Error":        "Invalid username or password",
			"SelectedRole": selectedTab,
		})
		return
	}

	if expectedRole != "" && role != expectedRole {
		renderStandalone(w, "templates/login.html", map[string]string{
			"Error":        "This account belongs to '" + role + "'. Please select the matching portal tab.",
			"SelectedRole": selectedTab,
		})
		return
	}

	token, err := middleware.CreateJWT(middleware.UserInfo{
		ID:       id,
		Username: username,
		Role:     role,
		RefID:    refID,
	}, 24*time.Hour)
	if err != nil {
		http.Error(w, "Failed to issue session token", http.StatusInternalServerError)
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     "session_user",
		Value:    token,
		Path:     "/",
		MaxAge:   86400,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// Logout clears the JWT session cookie and sends the user back to login.
func Logout(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: "session_user", MaxAge: -1, Path: "/"})
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}
