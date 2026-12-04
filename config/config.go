// Package config reads all settings from environment variables (or a .env file)
// so the same code runs on a laptop, in Docker and on Vercel without edits.
package config

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // embeds the timezone database so TIMEZONE works in tiny Docker images and on Vercel
)

// Config holds every setting the app needs. Nothing else reads os.Getenv.
type Config struct {
	AppName     string
	Port        string
	DatabaseURL string
	JWTSecret   string
	SessionTTL  time.Duration

	// Location is the school's timezone. "Today" is always computed here,
	// never by the database server, so dates match the school's calendar.
	Location   *time.Location
	SchoolDays []string // e.g. Sun..Thu in Bangladesh, Mon..Fri elsewhere

	AdminUsername string
	AdminPassword string
	DemoMode      bool // seed demo data, show demo logins, allow "reset demo data"

	LoginMaxAttempts   int
	LoginLockDuration  time.Duration
	MaxLeaveDays       int
	RiskWindowDays     int
	AbsenceAlertStreak int
	DBMaxConns         int
}

var validDays = map[string]bool{"Sun": true, "Mon": true, "Tue": true, "Wed": true, "Thu": true, "Fri": true, "Sat": true}

// Load reads .env (if present) and the environment, then validates the result.
// All problems are reported together so they can be fixed in one go.
func Load() (Config, error) {
	loadDotEnv(".env")

	var problems []string
	intVar := func(key string, def, min int) int {
		raw := os.Getenv(key)
		if raw == "" {
			return def
		}
		n, err := strconv.Atoi(raw)
		if err != nil || n < min {
			problems = append(problems, fmt.Sprintf("%s must be a whole number >= %d (got %q)", key, min, raw))
			return def
		}
		return n
	}

	c := Config{
		AppName:            getenv("APP_NAME", "SchoolOS"),
		Port:               getenv("PORT", getenv("APP_PORT", "8080")), // PORT is what most hosts set
		DatabaseURL:        os.Getenv("DATABASE_URL"),
		JWTSecret:          os.Getenv("JWT_SECRET"),
		AdminUsername:      getenv("ADMIN_USERNAME", "admin"),
		AdminPassword:      os.Getenv("ADMIN_PASSWORD"),
		DemoMode:           getenv("DEMO_MODE", "false") == "true",
		SessionTTL:         time.Duration(intVar("SESSION_HOURS", 12, 1)) * time.Hour,
		LoginMaxAttempts:   intVar("LOGIN_MAX_ATTEMPTS", 5, 1),
		LoginLockDuration:  time.Duration(intVar("LOGIN_LOCK_MINUTES", 15, 1)) * time.Minute,
		MaxLeaveDays:       intVar("MAX_LEAVE_DAYS", 30, 1),
		RiskWindowDays:     intVar("RISK_WINDOW_DAYS", 30, 7),
		AbsenceAlertStreak: intVar("ABSENCE_ALERT_STREAK", 3, 2),
		DBMaxConns:         intVar("DB_MAX_CONNS", 10, 1),
	}

	if c.DatabaseURL == "" {
		problems = append(problems, "DATABASE_URL is required (see .env.example)")
	}
	// HS256 is only as strong as its key; a short or default key can be brute-forced.
	if len(c.JWTSecret) < 32 {
		problems = append(problems, "JWT_SECRET must be at least 32 characters (generate one with: openssl rand -hex 32)")
	}
	if len(c.AdminPassword) < 8 && !c.DemoMode {
		problems = append(problems, "ADMIN_PASSWORD must be at least 8 characters when DEMO_MODE is off")
	}
	if c.AdminPassword == "" {
		c.AdminPassword = "admin123" // demo mode only, checked above
	}

	loc, err := time.LoadLocation(getenv("TIMEZONE", "Asia/Dhaka"))
	if err != nil {
		problems = append(problems, "TIMEZONE is not a valid IANA name, e.g. Asia/Dhaka")
		loc = time.UTC
	}
	c.Location = loc

	for _, d := range strings.Split(getenv("SCHOOL_DAYS", "Sun,Mon,Tue,Wed,Thu"), ",") {
		d = strings.TrimSpace(d)
		if !validDays[d] {
			problems = append(problems, fmt.Sprintf("SCHOOL_DAYS has an unknown day %q (use Sun,Mon,...)", d))
			continue
		}
		c.SchoolDays = append(c.SchoolDays, d)
	}

	if len(problems) > 0 {
		return c, errors.New("invalid configuration:\n  - " + strings.Join(problems, "\n  - "))
	}
	return c, nil
}

// Now returns the current time in the school's timezone.
func (c Config) Now() time.Time { return time.Now().In(c.Location) }

// Today returns today's date (YYYY-MM-DD) in the school's timezone.
func (c Config) Today() string { return c.Now().Format(DateLayout) }

// IsSchoolDay reports whether the given date falls on a configured school day.
func (c Config) IsSchoolDay(t time.Time) bool {
	day := t.Format("Mon")
	for _, d := range c.SchoolDays {
		if d == day {
			return true
		}
	}
	return false
}

// DateLayout is the only date format used in URLs, forms and SQL parameters.
const DateLayout = "2006-01-02"

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// loadDotEnv copies KEY=VALUE lines from a file into the environment.
// Variables that are already set win, so Docker/Vercel settings override the file.
// A missing file is fine: production hosts provide real environment variables.
func loadDotEnv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.Trim(strings.TrimSpace(value), `"'`)
		if _, exists := os.LookupEnv(key); !exists {
			os.Setenv(key, value)
		}
	}
}
