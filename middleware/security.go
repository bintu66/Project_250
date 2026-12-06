package middleware

import (
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// SecurityHeaders: basic security headers on every page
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

// IPRateLimiter: max requests from one ip in a time window (like 20 a minute).
// also only in memory
type IPRateLimiter struct {
	Max    int
	Window time.Duration

	mu      sync.Mutex
	clients map[string]*ipWindow
	now     func() time.Time // tests can change the clock
}

type ipWindow struct {
	count int
	start time.Time
}

func NewIPRateLimiter(max int, window time.Duration) *IPRateLimiter {
	return &IPRateLimiter{
		Max:     max,
		Window:  window,
		clients: make(map[string]*ipWindow),
		now:     time.Now,
	}
}

// Allow counts the request, false if this ip already used up its limit
func (l *IPRateLimiter) Allow(ip string, now time.Time) bool {
	if l.Max <= 0 {
		return true
	}
	l.mu.Lock()
	defer l.mu.Unlock()

	// remove old ips so the map doesnt grow forever
	if len(l.clients) > 1000 {
		for k, w := range l.clients {
			if now.Sub(w.start) >= l.Window {
				delete(l.clients, k)
			}
		}
	}

	w := l.clients[ip]
	if w == nil || now.Sub(w.start) >= l.Window {
		l.clients[ip] = &ipWindow{count: 1, start: now}
		return true
	}
	if w.count >= l.Max {
		return false
	}
	w.count++
	return true
}

// Limit sends 429 when an ip goes over the limit
func (l *IPRateLimiter) Limit(onLimit http.HandlerFunc) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !l.Allow(ClientIP(r), l.now()) {
				if secs := int(l.Window.Seconds()); secs > 0 {
					w.Header().Set("Retry-After", strconv.Itoa(secs))
				}
				if onLimit != nil {
					onLimit(w, r)
					return
				}
				http.Error(w, "Too many requests. Please wait a minute and try again.", http.StatusTooManyRequests)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// ClientIP: ip of the user. on vercel it comes in X-Forwarded-For
func ClientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		first, _, _ := strings.Cut(xff, ",")
		if ip := net.ParseIP(strings.TrimSpace(first)); ip != nil {
			return ip.String()
		}
	}
	if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
		if ip := net.ParseIP(xri); ip != nil {
			return ip.String()
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil && host != "" {
		return host
	}
	return r.RemoteAddr
}
