package middleware

import (
	"net/http"
	"strings"
	"sync"
	"time"
)

// SecurityHeaders adds standard browser protections to every response.
func SecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")                  // don't guess file types
		h.Set("X-Frame-Options", "DENY")                            // no embedding in other sites (clickjacking)
		h.Set("Referrer-Policy", "same-origin")                     // don't leak URLs (share tokens) to other sites
		h.Set("Permissions-Policy", "camera=(self), microphone=()") // camera only for our own pages
		next.ServeHTTP(w, r)
	})
}

// CSRF protection: Go's http.CrossOriginProtection (Go 1.25+) rejects
// state-changing requests (POST etc.) that a browser reports as coming from
// another website. Together with the SameSite=Lax cookie this stops a
// malicious page from submitting forms on a logged-in teacher's behalf.
func CrossOriginProtection(next http.Handler) http.Handler {
	return http.NewCrossOriginProtection().Handler(next)
}

// LoginLimiter blocks a username for a while after too many wrong passwords,
// which stops password-guessing scripts. It lives in memory: simple, and enough
// for one server (each serverless instance keeps its own count).
type LoginLimiter struct {
	MaxAttempts int
	LockFor     time.Duration

	mu       sync.Mutex
	attempts map[string]*loginAttempts
}

type loginAttempts struct {
	failures    int
	lockedUntil time.Time
}

// NewLoginLimiter creates a limiter.
func NewLoginLimiter(maxAttempts int, lockFor time.Duration) *LoginLimiter {
	return &LoginLimiter{MaxAttempts: maxAttempts, LockFor: lockFor, attempts: make(map[string]*loginAttempts)}
}

// Locked reports whether the username is locked and for how much longer.
func (l *LoginLimiter) Locked(username string, now time.Time) (time.Duration, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	a := l.attempts[strings.ToLower(username)]
	if a == nil || !now.Before(a.lockedUntil) {
		return 0, false
	}
	return a.lockedUntil.Sub(now), true
}

// Failed records a wrong password; after MaxAttempts the username is locked.
func (l *LoginLimiter) Failed(username string, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	key := strings.ToLower(username)
	a := l.attempts[key]
	if a == nil {
		a = &loginAttempts{}
		l.attempts[key] = a
	}
	a.failures++
	if a.failures >= l.MaxAttempts {
		a.lockedUntil = now.Add(l.LockFor)
		a.failures = 0
	}
}

// Succeeded clears the count after a correct password.
func (l *LoginLimiter) Succeeded(username string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.attempts, strings.ToLower(username))
}
