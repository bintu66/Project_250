package handlers

import (
	"html/template"
	"net/http"
)

// renderPage parses the shared layout shell together with a page template.
// Returning an HTTP 500 error on failure avoids panicking the server with template.Must.
func renderPage(w http.ResponseWriter, pageTemplate string, data interface{}) {
	tmpl, err := template.ParseFiles("templates/layout.html", pageTemplate)
	if err != nil {
		http.Error(w, "Template error: "+err.Error(), http.StatusInternalServerError)
		return
	}
	if err := tmpl.ExecuteTemplate(w, "layout", data); err != nil {
		http.Error(w, "Render error: "+err.Error(), http.StatusInternalServerError)
	}
}

// renderStandalone parses and executes a standalone template (login, parent portal).
func renderStandalone(w http.ResponseWriter, tmplPath string, data interface{}) {
	tmpl, err := template.ParseFiles(tmplPath)
	if err != nil {
		http.Error(w, "Template error: "+err.Error(), http.StatusInternalServerError)
		return
	}
	if err := tmpl.Execute(w, data); err != nil {
		http.Error(w, "Render error: "+err.Error(), http.StatusInternalServerError)
	}
}
