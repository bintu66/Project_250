package middleware

import (
	"net/http"
	"strings"
	"sync"
	"time"
)

// SecurityHeaders adds the usual browser protection headers
func SecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")                  // dont guess file types
		h.Set("X-Frame-Options", "DENY")                            // no iframe on other sites (clickjacking)
		h.Set("Referrer-Policy", "same-origin")                     // dont leak urls (share links) to other sites
		h.Set("Permissions-Policy", "camera=(self), microphone=()") // camera only on our pages
		next.ServeHTTP(w, r)
	})
}

// csrf: go's CrossOriginProtection (go 1.25+) blocks POSTs that the browser
// says came from another site. with the SameSite cookie, another site cant
// submit forms as a logged in teacher
func CrossOriginProtection(next http.Handler) http.Handler {
	return http.NewCrossOriginProtection().Handler(next)
}

// LoginLimiter locks a username for some time after too many wrong passwords.
// kept in memory, fine for one server
type LoginLimiter struct {
	MaxAttempts int
	LockFor     time.Duration

	mu       sync.Mutex
	attempts map[string]*loginAttempts
}

type loginAttempts struct {
	failures    int
	lastFail    time.Time
	lockedUntil time.Time
}

func NewLoginLimiter(maxAttempts int, lockFor time.Duration) *LoginLimiter {
	return &LoginLimiter{MaxAttempts: maxAttempts, LockFor: lockFor, attempts: make(map[string]*loginAttempts)}
}

// Locked: is the name locked and for how long
func (l *LoginLimiter) Locked(username string, now time.Time) (time.Duration, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	a := l.attempts[strings.ToLower(username)]
	if a == nil || !now.Before(a.lockedUntil) {
		return 0, false
	}
	return a.lockedUntil.Sub(now), true
}

// Failed counts a wrong password, locks after MaxAttempts
func (l *LoginLimiter) Failed(username string, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	key := strings.ToLower(username)
	a := l.attempts[key]
	if a == nil {
		a = &loginAttempts{}
		l.attempts[key] = a
	}
	// old wrong tries are forgotten after the lock time too
	if now.Sub(a.lastFail) > l.LockFor {
		a.failures = 0
	}
	a.failures++
	a.lastFail = now
	if a.failures >= l.MaxAttempts {
		a.lockedUntil = now.Add(l.LockFor)
		a.failures = 0
	}
}

// Succeeded resets the count
func (l *LoginLimiter) Succeeded(username string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.attempts, strings.ToLower(username))
}
