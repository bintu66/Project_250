// Package handlers: read request -> call db / services -> show page
// no sql here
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
	"school-monitor/models"
	"school-monitor/services"
	"school-monitor/web"
)

// Server has what every handler needs
type Server struct {
	Cfg     config.Config
	Limiter *middleware.LoginLimiter
	pages   map[string]*template.Template
}

// these pages have their own <html> (no layout)
var standalonePages = map[string]bool{"login.html": true, "forgot.html": true, "parent_portal.html": true, "error.html": true}

// NewServer parses all templates once at start.
// if one is broken the app wont start, better than crashing later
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

// small helpers we can use in templates
var templateFuncs = template.FuncMap{
	"money":      formatMoney,
	"pct":        func(x float64) string { return strconv.FormatFloat(x, 'f', 1, 64) },
	"periodTime": services.PeriodTime,
	"examName":   models.ExamName,
	"howName":    models.MethodName,
	"json": func(v any) (string, error) { // for data-* attributes (js reads them)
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

// formatMoney: 12500.5 -> "12,500.50"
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

// render shows a page inside layout.html. every page gets user, app name,
// title and the green/red message from the url (?msg= / ?err=)
func (s *Server) render(w http.ResponseWriter, r *http.Request, page, title string, data map[string]any) {
	s.renderStatus(w, r, http.StatusOK, page, title, data)
}

func (s *Server) renderStatus(w http.ResponseWriter, r *http.Request, status int, page, title string, data map[string]any) {
	if data == nil {
		data = map[string]any{}
	}
	data["User"] = middleware.CurrentUser(r)
	data["AppName"] = s.Cfg.AppName
	if _, ok := data["SchoolName"]; !ok {
		data["SchoolName"] = s.Cfg.SchoolName
	}
	data["PageTitle"] = title
	data["Path"] = r.URL.Path
	data["Today"] = s.Cfg.Today()
	// same day but easy to read, for the top bar
	if t, ok := parseDate(s.Cfg.Today()); ok {
		data["TodayLong"] = t.Format("Monday, 2 January 2006")
	}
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
	// render into a buffer first, so if it fails halfway
	// the user gets an error page and not half a page
	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, entry, data); err != nil {
		s.serverError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	buf.WriteTo(w)
}

func (s *Server) errorPage(w http.ResponseWriter, r *http.Request, status int, heading, message string) {
	s.renderStatus(w, r, status, "error.html", heading, map[string]any{
		"Status": status, "Heading": heading, "Message": message,
	})
}

// serverError logs the real error but shows a normal message,
// sql errors and paths should never reach the user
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

// Forbidden: logged in but not allowed
func (s *Server) Forbidden(w http.ResponseWriter, r *http.Request) {
	s.errorPage(w, r, http.StatusForbidden, "Access denied", "Your account does not have permission to open this page.")
}

func (s *Server) NotFound(w http.ResponseWriter, r *http.Request) {
	s.errorPage(w, r, http.StatusNotFound, "Page not found", "This page or record does not exist (it may have been deleted).")
}

// too many requests from one ip
func (s *Server) TooManyRequests(w http.ResponseWriter, r *http.Request) {
	s.errorPage(w, r, http.StatusTooManyRequests, "Too many requests", "You have made too many requests. Please wait a minute and try again.")
}

// redirectMsg goes to path with a green message
func redirectMsg(w http.ResponseWriter, r *http.Request, path, msg string) {
	http.Redirect(w, r, withParam(path, "msg", msg), http.StatusSeeOther)
}

// redirectErr goes to path with a red message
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

// ---- form helpers ----

// text gives the trimmed value, false if longer than maxLen
func text(r *http.Request, key string, maxLen int) (string, bool) {
	v := strings.TrimSpace(r.FormValue(key))
	return v, utf8.RuneCountInString(v) <= maxLen
}

// positiveInt for ids (number > 0)
func positiveInt(value string) (int, bool) {
	n, err := strconv.Atoi(value)
	return n, err == nil && n > 0
}

// parseDate only takes YYYY-MM-DD
func parseDate(value string) (time.Time, bool) {
	t, err := time.Parse(config.DateLayout, value)
	return t, err == nil
}

// query makes "path?k=v&..." with escaping
func query(path string, pairs ...string) string {
	v := url.Values{}
	for i := 0; i+1 < len(pairs); i += 2 {
		v.Set(pairs[i], pairs[i+1])
	}
	return path + "?" + v.Encode()
}

// school days between start and end (max maxDays)
func (s *Server) schoolDaysBetween(start, end time.Time, maxDays int) []time.Time {
	var days []time.Time
	for d := start; !d.After(end) && len(days) < maxDays; d = d.AddDate(0, 0, 1) {
		if s.Cfg.IsSchoolDay(d) {
			days = append(days, d)
		}
	}
	return days
}

// todayDate = today 00:00 in school timezone
func (s *Server) todayDate() time.Time {
	t, _ := parseDate(s.Cfg.Today())
	return t
}
