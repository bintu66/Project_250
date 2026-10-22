package handlers

import (
	"crypto/rand"
	"encoding/hex"
	"html/template"
	"net/http"
	"school-monitor/db"
	"school-monitor/middleware"
	"school-monitor/models"

	"github.com/gorilla/mux"
)

// generateToken creates a random URL-safe token for parent portal sharing.
func generateToken() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return "p-" + hex.EncodeToString(b)
}

// NoticesPage displays campus circulars and the notice creation form.
func NoticesPage(w http.ResponseWriter, r *http.Request) {
	user := middleware.GetUser(r)

	rows, err := db.DB.Query("SELECT id, title, content, COALESCE(class, 'All'), share_token, created_at FROM notices ORDER BY id DESC")
	if err != nil {
		http.Error(w, "Database error: "+err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	var notices []models.Notice
	for rows.Next() {
		var n models.Notice
		if err := rows.Scan(&n.ID, &n.Title, &n.Content, &n.Class, &n.ShareToken, &n.CreatedAt); err == nil {
			notices = append(notices, n)
		}
	}

	// Fetch classes for dropdown
	cRows, _ := db.DB.Query("SELECT DISTINCT class FROM students ORDER BY class")
	var classes []string
	if cRows != nil {
		defer cRows.Close()
		for cRows.Next() {
			var c string
			if cRows.Scan(&c) == nil {
				classes = append(classes, c)
			}
		}
	}

	data := map[string]interface{}{
		"User":      user,
		"PageTitle": "Notice Board & Announcements",
		"Notices":   notices,
		"Classes":   classes,
	}

	tmpl := template.Must(template.ParseFiles("templates/layout.html", "templates/notices.html"))
	tmpl.ExecuteTemplate(w, "layout", data)
}

// NoticeCreate creates and broadcasts a new circular with an auto-generated parent share link.
func NoticeCreate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Redirect(w, r, "/notices", http.StatusSeeOther)
		return
	}

	title := r.FormValue("title")
	content := r.FormValue("content")
	class := r.FormValue("class")
	if class == "" {
		class = "All"
	}

	if title != "" && content != "" {
		token := generateToken()
		_, _ = db.DB.Exec(
			"INSERT INTO notices (title, content, class, share_token) VALUES (?, ?, ?, ?)",
			title, content, class, token,
		)
	}

	http.Redirect(w, r, "/notices", http.StatusSeeOther)
}

// NoticeDelete removes a circular.
func NoticeDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Redirect(w, r, "/notices", http.StatusSeeOther)
		return
	}

	id := r.FormValue("id")
	if id != "" {
		_, _ = db.DB.Exec("DELETE FROM notices WHERE id = ?", id)
	}

	http.Redirect(w, r, "/notices", http.StatusSeeOther)
}

// ParentPortal renders a public, unauthenticated view of an announcement via share token.
func ParentPortal(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	token := vars["token"]

	var notice models.Notice
	err := db.DB.QueryRow(
		"SELECT id, title, content, COALESCE(class, 'All'), share_token, created_at FROM notices WHERE share_token = ?",
		token,
	).Scan(&notice.ID, &notice.Title, &notice.Content, &notice.Class, &notice.ShareToken, &notice.CreatedAt)

	if err != nil {
		http.Error(w, "Notice not found or expired link", http.StatusNotFound)
		return
	}

	data := map[string]interface{}{
		"Notice": notice,
	}

	tmpl := template.Must(template.ParseFiles("templates/parent_portal.html"))
	tmpl.Execute(w, data)
}
