// Package handlers turns HTTP requests into calls to the db and services
// packages and renders the result. Handlers contain no SQL.
package handlers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"school-monitor/config"
	"school-monitor/middleware"
	"school-monitor/services"
	"school-monitor/web"
)

// Server holds the dependencies every handler needs.
type Server struct {
	Cfg     config.Config
	Limiter *middleware.LoginLimiter
	pages   map[string]*template.Template
}

// standalonePages have their own <html> and do not use layout.html.
var standalonePages = map[string]bool{"login.html": true, "parent_portal.html": true, "error.html": true}

// NewServer parses every template ONCE at startup (not on every request),
// so a broken template stops the app immediately instead of failing later.
func NewServer(cfg config.Config) (*Server, error) {
	s := &Server{
		Cfg:     cfg,
		Limiter: middleware.NewLoginLimiter(cfg.LoginMaxAttempts, cfg.LoginLockDuration),
		pages:   make(map[string]*template.Template),
	}

	names, err := fs.Glob(web.Templates, "templates/*.html")
	if err != nil {
		return nil, err
	}
	for _, path := range names {
		name := strings.TrimPrefix(path, "templates/")
		if name == "layout.html" {
			continue
		}
		files := []string{path}
		if !standalonePages[name] {
			files = []string{"templates/layout.html", path}
		}
		t, err := template.New(name).Funcs(templateFuncs).ParseFS(web.Templates, files...)
		if err != nil {
			return nil, fmt.Errorf("template %s: %w", name, err)
		}
		s.pages[name] = t
	}
	return s, nil
}

// templateFuncs are small formatting helpers available in every template.
var templateFuncs = template.FuncMap{
	"money":      formatMoney,
	"pct":        func(x float64) string { return strconv.FormatFloat(x, 'f', 1, 64) },
	"periodTime": services.PeriodTime,
	"json": func(v any) (string, error) { // for data-* attributes read by JavaScript
		b, err := json.Marshal(v)
		return string(b), err
	},
	"title": func(s string) string {
		if s == "" {
			return s
		}
		return strings.ToUpper(s[:1]) + s[1:]
	},
}

// formatMoney renders 12500.5 as "12,500.50".
func formatMoney(x float64) string {
	s := strconv.FormatFloat(x, 'f', 2, 64)
	whole, frac, _ := strings.Cut(s, ".")
	neg := strings.HasPrefix(whole, "-")
	whole = strings.TrimPrefix(whole, "-")
	var b strings.Builder
	for i, c := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	if neg {
		return "-" + b.String() + "." + frac
	}
	return b.String() + "." + frac
}

// render shows a page inside the shared layout. Every page automatically gets
// the user, app name, title and any flash message from the URL (?msg= / ?err=).
func (s *Server) render(w http.ResponseWriter, r *http.Request, page, title string, data map[string]any) {
	s.renderStatus(w, r, http.StatusOK, page, title, data)
}

func (s *Server) renderStatus(w http.ResponseWriter, r *http.Request, status int, page, title string, data map[string]any) {
	if data == nil {
		data = map[string]any{}
	}
	data["User"] = middleware.CurrentUser(r)
	data["AppName"] = s.Cfg.AppName
	data["PageTitle"] = title
	data["Path"] = r.URL.Path
	data["Today"] = s.Cfg.Today()
	data["DemoMode"] = s.Cfg.DemoMode
	if _, ok := data["Flash"]; !ok {
		data["Flash"] = r.URL.Query().Get("msg")
	}
	if _, ok := data["FlashError"]; !ok {
		data["FlashError"] = r.URL.Query().Get("err")
	}

	t, ok := s.pages[page]
	if !ok {
		s.serverError(w, r, fmt.Errorf("unknown page %q", page))
		return
	}
	entry := "layout"
	if standalonePages[page] {
		entry = page
	}
	// Render into a buffer first: if the template fails halfway, the user gets a
	// clean error page instead of half a page.
	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, entry, data); err != nil {
		s.serverError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	buf.WriteTo(w)
}

// errorPage renders a friendly error page with the given status.
func (s *Server) errorPage(w http.ResponseWriter, r *http.Request, status int, heading, message string) {
	s.renderStatus(w, r, status, "error.html", heading, map[string]any{
		"Status": status, "Heading": heading, "Message": message,
	})
}

// serverError logs the real error for the developer but shows the user a
// generic message: internal details (SQL, file paths) must not leak.
func (s *Server) serverError(w http.ResponseWriter, r *http.Request, err error) {
	logError(r, err)
	if t := s.pages["error.html"]; t != nil {
		var buf bytes.Buffer
		if t.ExecuteTemplate(&buf, "error.html", map[string]any{
			"AppName": s.Cfg.AppName, "Status": 500, "Heading": "Something went wrong",
			"Message": "The server could not complete this request. Please try again.",
		}) == nil {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusInternalServerError)
			buf.WriteTo(w)
			return
		}
	}
	http.Error(w, "Internal server error", http.StatusInternalServerError)
}

func logError(r *http.Request, err error) {
	log.Printf("ERROR %s %s: %v", r.Method, r.URL.Path, err)
}

// Forbidden is shown when a signed-in user opens a page their role may not use.
func (s *Server) Forbidden(w http.ResponseWriter, r *http.Request) {
	s.errorPage(w, r, http.StatusForbidden, "Access denied", "Your account does not have permission to open this page.")
}

// NotFound is shown for unknown URLs and missing records.
func (s *Server) NotFound(w http.ResponseWriter, r *http.Request) {
	s.errorPage(w, r, http.StatusNotFound, "Page not found", "This page or record does not exist (it may have been deleted).")
}

// redirectMsg sends the browser to path with a green success message.
func redirectMsg(w http.ResponseWriter, r *http.Request, path, msg string) {
	http.Redirect(w, r, withParam(path, "msg", msg), http.StatusSeeOther)
}

// redirectErr sends the browser to path with a red error message.
func redirectErr(w http.ResponseWriter, r *http.Request, path, msg string) {
	http.Redirect(w, r, withParam(path, "err", msg), http.StatusSeeOther)
}

func withParam(path, key, value string) string {
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	return path + sep + key + "=" + url.QueryEscape(value)
}

// ---------- Input helpers: every form value goes through one of these ----------

// text returns a trimmed form value, and false if it is longer than maxLen characters.
func text(r *http.Request, key string, maxLen int) (string, bool) {
	v := strings.TrimSpace(r.FormValue(key))
	return v, utf8.RuneCountInString(v) <= maxLen
}

// positiveInt parses a form or query value that must be an ID-like number > 0.
func positiveInt(value string) (int, bool) {
	n, err := strconv.Atoi(value)
	return n, err == nil && n > 0
}

// parseDate accepts only YYYY-MM-DD dates.
func parseDate(value string) (time.Time, bool) {
	t, err := time.Parse(config.DateLayout, value)
	return t, err == nil
}

// query builds "path?k=v&..." with every value escaped.
func query(path string, pairs ...string) string {
	v := url.Values{}
	for i := 0; i+1 < len(pairs); i += 2 {
		v.Set(pairs[i], pairs[i+1])
	}
	return path + "?" + v.Encode()
}

// schoolDaysBetween lists the school days in [start, end], at most maxDays of them.
func (s *Server) schoolDaysBetween(start, end time.Time, maxDays int) []time.Time {
	var days []time.Time
	for d := start; !d.After(end) && len(days) < maxDays; d = d.AddDate(0, 0, 1) {
		if s.Cfg.IsSchoolDay(d) {
			days = append(days, d)
		}
	}
	return days
}

// todayDate returns today's date (midnight) in the school timezone.
func (s *Server) todayDate() time.Time {
	t, _ := parseDate(s.Cfg.Today())
	return t
}
