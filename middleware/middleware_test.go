package middleware

import (
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"school-monitor/models"
)

var secret = []byte("test-secret-that-is-at-least-32-characters")

func TestTokenRoundTrip(t *testing.T) {
	now := time.Now()
	tok, err := CreateToken(secret, 7, "teacher", 3, time.Hour, now)
	if err != nil {
		t.Fatal(err)
	}
	c, err := ParseToken(secret, tok, now)
	if err != nil || c.UserID != 7 || c.Role != "teacher" || c.Version != 3 {
		t.Fatalf("claims=%+v err=%v", c, err)
	}
}

func TestTokenExpired(t *testing.T) {
	issued := time.Now().Add(-2 * time.Hour)
	tok, _ := CreateToken(secret, 7, "admin", 1, time.Hour, issued)
	if _, err := ParseToken(secret, tok, time.Now()); !errors.Is(err, ErrTokenExpired) {
		t.Fatalf("err = %v, want ErrTokenExpired", err)
	}
}

func TestTokenTamperedPayloadRejected(t *testing.T) {
	tok, _ := CreateToken(secret, 7, "student", 1, time.Hour, time.Now())
	parts := strings.Split(tok, ".")
	// student changes payload to admin but cant sign it again
	parts[1] = base64.RawURLEncoding.EncodeToString([]byte(`{"sub":7,"role":"admin","ver":1,"exp":9999999999}`))
	if _, err := ParseToken(secret, strings.Join(parts, "."), time.Now()); !errors.Is(err, ErrTokenInvalid) {
		t.Fatalf("err = %v, want ErrTokenInvalid", err)
	}
}

func TestTokenWrongSecretOrAlgNoneRejected(t *testing.T) {
	tok, _ := CreateToken(secret, 7, "admin", 1, time.Hour, time.Now())
	if _, err := ParseToken([]byte("another-secret-of-at-least-32-chars!!"), tok, time.Now()); !errors.Is(err, ErrTokenInvalid) {
		t.Errorf("wrong secret: err = %v", err)
	}
	parts := strings.Split(tok, ".")
	none := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","typ":"JWT"}`))
	if _, err := ParseToken(secret, none+"."+parts[1]+".", time.Now()); !errors.Is(err, ErrTokenInvalid) {
		t.Errorf("alg none: err = %v", err)
	}
	if _, err := ParseToken(secret, "garbage", time.Now()); !errors.Is(err, ErrTokenInvalid) {
		t.Errorf("garbage: err = %v", err)
	}
}

// fake db with one user
func newAuth(user models.User) *Auth {
	return &Auth{
		Secret: secret,
		LoadUser: func(id int) (models.User, error) {
			if id == user.ID {
				return user, nil
			}
			return models.User{}, errors.New("not found")
		},
		Forbidden: func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusForbidden) },
	}
}

func request(token string) *http.Request {
	r := httptest.NewRequest("GET", "/", nil)
	if token != "" {
		r.AddCookie(&http.Cookie{Name: CookieName, Value: token})
	}
	return r
}

func TestRequireLogin(t *testing.T) {
	user := models.User{ID: 1, Username: "kamal", Role: "teacher", TokenVersion: 2}
	auth := newAuth(user)
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if CurrentUser(r).Username != "kamal" {
			t.Error("user not stored in context")
		}
	})
	h := auth.RequireLogin(ok)

	valid, _ := CreateToken(secret, 1, "teacher", 2, time.Hour, time.Now())
	oldVersion, _ := CreateToken(secret, 1, "teacher", 1, time.Hour, time.Now())
	expired, _ := CreateToken(secret, 1, "teacher", 2, time.Hour, time.Now().Add(-2*time.Hour))
	deletedUser, _ := CreateToken(secret, 99, "admin", 1, time.Hour, time.Now())

	cases := []struct {
		name, token string
		wantCode    int
		wantInURL   string
	}{
		{"valid token", valid, 200, ""},
		{"no cookie", "", 303, "sign+in"},
		{"expired", expired, 303, "expired"},
		{"password changed since token was issued", oldVersion, 303, "sign+in"},
		{"account deleted", deletedUser, 303, "sign+in"},
	}
	for _, c := range cases {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, request(c.token))
		if w.Code != c.wantCode {
			t.Errorf("%s: status %d, want %d", c.name, w.Code, c.wantCode)
		}
		if c.wantInURL != "" && !strings.Contains(w.Header().Get("Location"), c.wantInURL) {
			t.Errorf("%s: redirect %q should mention %q", c.name, w.Header().Get("Location"), c.wantInURL)
		}
	}
}

func TestRequireRole(t *testing.T) {
	auth := newAuth(models.User{})
	h := auth.RequireRole("admin")(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	for role, want := range map[string]int{"admin": 200, "teacher": 403, "student": 403} {
		r := request("")
		r = r.WithContext(WithUser(r.Context(), models.User{Role: role}))
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Errorf("role %s: status %d, want %d", role, w.Code, want)
		}
	}
}

func TestLoginLimiterLocksAfterMaxAttempts(t *testing.T) {
	l := NewLoginLimiter(3, 10*time.Minute)
	now := time.Now()
	for i := 0; i < 2; i++ {
		l.Failed("Admin", now)
	}
	if _, locked := l.Locked("admin", now); locked {
		t.Fatal("locked too early")
	}
	l.Failed("admin", now) // 3rd fail
	if _, locked := l.Locked("ADMIN", now); !locked {
		t.Fatal("should be locked after 3 failures")
	}
	if _, locked := l.Locked("admin", now.Add(11*time.Minute)); locked {
		t.Fatal("lock should expire")
	}
	l.Failed("bob", now)
	l.Succeeded("bob")
	l.Failed("bob", now)
	l.Failed("bob", now)
	if _, locked := l.Locked("bob", now); locked {
		t.Fatal("a successful login should reset the count")
	}
	// 2 wrong tries long ago + 1 now is not 3 in a row
	l.Failed("carol", now)
	l.Failed("carol", now)
	l.Failed("carol", now.Add(20*time.Minute))
	if _, locked := l.Locked("carol", now.Add(20*time.Minute)); locked {
		t.Fatal("old wrong tries should be forgotten")
	}
}

func TestIPRateLimiter(t *testing.T) {
	now := time.Now()
	l := NewIPRateLimiter(20, time.Minute)
	l.now = func() time.Time { return now }

	h := l.Limit(nil)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	// 20 from the same ip are ok
	for i := 0; i < 20; i++ {
		r := httptest.NewRequest("POST", "/login", nil)
		r.RemoteAddr = "203.0.113.10:1234"
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusOK {
			t.Fatalf("request %d: status %d, want 200", i+1, w.Code)
		}
	}

	// 21st one gets 429
	r := httptest.NewRequest("POST", "/login", nil)
	r.RemoteAddr = "203.0.113.10:5678"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("21st request: status %d, want 429", w.Code)
	}
	if w.Header().Get("Retry-After") != "60" {
		t.Errorf("Retry-After = %q, want 60", w.Header().Get("Retry-After"))
	}

	// other ip (also through X-Forwarded-For) still works
	r2 := httptest.NewRequest("POST", "/login", nil)
	r2.RemoteAddr = "10.0.0.1:1111"
	r2.Header.Set("X-Forwarded-For", "198.51.100.5, 10.0.0.1")
	w2 := httptest.NewRecorder()
	h.ServeHTTP(w2, r2)
	if w2.Code != http.StatusOK {
		t.Fatalf("different IP: status %d, want 200", w2.Code)
	}

	// 1 minute later it works again
	now = now.Add(time.Minute)
	w3 := httptest.NewRecorder()
	h.ServeHTTP(w3, r)
	if w3.Code != http.StatusOK {
		t.Fatalf("after window reset: status %d, want 200", w3.Code)
	}
}
