package handlers

import (
	"fmt"
	"html/template"
	"net/http"
	"school-monitor/db"

	"golang.org/x/crypto/bcrypt"
)

// LoginPage shows the login form.
func LoginPage(w http.ResponseWriter, r *http.Request) {
	tmpl := template.Must(template.ParseFiles("templates/login.html"))
	tmpl.Execute(w, nil)
}

// LoginPost handles the form submission — checks username/password against DB.
func LoginPost(w http.ResponseWriter, r *http.Request) {
	username := r.FormValue("username")
	password := r.FormValue("password")

	var id int
	var hash string
	err := db.DB.QueryRow(
		"SELECT id, password_hash FROM users WHERE username = ?", username,
	).Scan(&id, &hash)

	if err != nil {
		// User not found
		tmpl := template.Must(template.ParseFiles("templates/login.html"))
		tmpl.Execute(w, map[string]string{"Error": "Invalid username or password"})
		return
	}

	// Compare the typed password against the stored bcrypt hash
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		tmpl := template.Must(template.ParseFiles("templates/login.html"))
		tmpl.Execute(w, map[string]string{"Error": "Invalid username or password"})
		return
	}

	// Login success — set a cookie with the user ID
	http.SetCookie(w, &http.Cookie{
		Name:     "session_user",
		Value:    fmt.Sprintf("%d", id),
		Path:     "/",
		HttpOnly: true,
	})
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// Logout clears the session cookie and sends the user back to login.
func Logout(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: "session_user", MaxAge: -1, Path: "/"})
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}
