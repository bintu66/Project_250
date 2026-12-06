// Package config reads settings from env variables (or .env file),
// so same code works on pc, docker and vercel
package config

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // timezone data inside the binary (alpine / vercel dont have it)
)

// Config has all settings. only this file reads os.Getenv
type Config struct {
	AppName     string
	SchoolName  string // shown on the login page and report cards
	SchoolPhone string // office phone, for "need help?" and forgot password
	Port        string
	DatabaseURL string
	JWTSecret   string
	SessionTTL  time.Duration

	// school timezone. "today" is always worked out here, not by the db
	Location   *time.Location
	SchoolDays []string // Sun..Thu in bangladesh

	AdminUsername string
	AdminPassword string
	DemoMode      bool // load demo data, show demo logins on login page

	LoginMaxAttempts    int
	LoginLockDuration   time.Duration
	LoginIPMaxPerMinute int
	MaxLeaveDays        int
	FlagWindowDays      int // attendance of last N days is checked for flags
	FlagAbsentDays      int // absent this many days in a row = flag
	DBMaxConns          int
}

var validDays = map[string]bool{"Sun": true, "Mon": true, "Tue": true, "Wed": true, "Thu": true, "Fri": true, "Sat": true}

// Load reads .env + env vars and checks them.
// all problems are shown together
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
		AppName:             getenv("APP_NAME", "Classtrail"),
		SchoolName:          getenv("SCHOOL_NAME", "Sunrise High School"),
		SchoolPhone:         getenv("SCHOOL_PHONE", "02-9001234"),
		Port:                getenv("PORT", getenv("APP_PORT", "8080")), // hosting sites set PORT
		DatabaseURL:         os.Getenv("DATABASE_URL"),
		JWTSecret:           os.Getenv("JWT_SECRET"),
		AdminUsername:       getenv("ADMIN_USERNAME", "admin"),
		AdminPassword:       os.Getenv("ADMIN_PASSWORD"),
		DemoMode:            getenv("DEMO_MODE", "false") == "true",
		SessionTTL:          time.Duration(intVar("SESSION_HOURS", 12, 1)) * time.Hour,
		LoginMaxAttempts:    intVar("LOGIN_MAX_ATTEMPTS", 5, 1),
		LoginLockDuration:   time.Duration(intVar("LOGIN_LOCK_MINUTES", 3, 1)) * time.Minute,
		LoginIPMaxPerMinute: intVar("LOGIN_IP_MAX_PER_MINUTE", 20, 1),
		MaxLeaveDays:        intVar("MAX_LEAVE_DAYS", 30, 1),
		FlagWindowDays:      intVar("FLAG_WINDOW_DAYS", 30, 7),
		FlagAbsentDays:      intVar("FLAG_ABSENT_DAYS", 3, 2),
		DBMaxConns:          intVar("DB_MAX_CONNS", 10, 1),
	}

	if c.DatabaseURL == "" {
		problems = append(problems, "DATABASE_URL is required (see .env.example)")
	}
	// short secret = token can be brute forced
	if len(c.JWTSecret) < 32 {
		problems = append(problems, "JWT_SECRET must be at least 32 characters (generate one with: openssl rand -hex 32)")
	}
	if len(c.AdminPassword) < 6 && !c.DemoMode {
		problems = append(problems, "ADMIN_PASSWORD must be at least 6 characters when DEMO_MODE is off")
	}
	if c.AdminPassword == "" {
		c.AdminPassword = "admin123" // demo mode only, checked above
	}

	loc, err := time.LoadLocation(getenv("TIMEZONE", "Asia/Dhaka"))
	if err != nil {
		problems = append(problems, "TIMEZONE is not valid, use something like Asia/Dhaka")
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

// Now in school timezone
func (c Config) Now() time.Time { return time.Now().In(c.Location) }

// Today as YYYY-MM-DD in school timezone
func (c Config) Today() string { return c.Now().Format(DateLayout) }

func (c Config) IsSchoolDay(t time.Time) bool {
	day := t.Format("Mon")
	for _, d := range c.SchoolDays {
		if d == day {
			return true
		}
	}
	return false
}

// DateLayout is the date format we use everywhere
const DateLayout = "2006-01-02"

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// loadDotEnv puts KEY=VALUE lines of the file into env.
// if a var is already set it wins (docker / vercel settings).
// no file is ok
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
