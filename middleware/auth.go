package middleware

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"school-monitor/models"
)

// CookieName is the cookie that carries the JWT. It is HttpOnly, so JavaScript
// (and therefore an XSS attack) cannot read it.
const CookieName = "session"

type contextKey struct{}

// Auth holds what the authentication middleware needs.
type Auth struct {
	Secret []byte
	// LoadUser fetches the account from the database on every request, so a
	// deleted user or a changed role takes effect immediately, not when the token expires.
	LoadUser func(id int) (models.User, error)
	// Forbidden renders the "no permission" page.
	Forbidden func(w http.ResponseWriter, r *http.Request)
}

// RequireLogin lets the request through only with a valid, unexpired token
// whose version matches the account. Otherwise the browser is sent to /login
// (or gets 401 JSON for fetch() calls).
func (a *Auth) RequireLogin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := ""
		if c, err := r.Cookie(CookieName); err == nil {
			token = c.Value
		} else if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
			token = strings.TrimPrefix(h, "Bearer ") // lets API clients / tests send the token directly
		}

		claims, err := ParseToken(a.Secret, token, time.Now())
		var user models.User
		if err == nil {
			user, err = a.LoadUser(claims.UserID)
			if err == nil && user.TokenVersion != claims.Version {
				err = ErrTokenInvalid // password was changed after this token was issued
			}
		}

		if err != nil {
			ClearSessionCookie(w, r)
			reason := "Please sign in to continue."
			if errors.Is(err, ErrTokenExpired) {
				reason = "Your session expired. Please sign in again."
			}
			if wantsJSON(r) {
				http.Error(w, `{"ok":false,"error":"not signed in"}`, http.StatusUnauthorized)
				return
			}
			http.Redirect(w, r, "/login?err="+url.QueryEscape(reason), http.StatusSeeOther)
			return
		}

		next.ServeHTTP(w, r.WithContext(WithUser(r.Context(), user)))
	})
}

// RequireRole allows only the listed roles; everyone else gets 403.
func (a *Auth) RequireRole(roles ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !slices.Contains(roles, CurrentUser(r).Role) {
				a.Forbidden(w, r)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// CurrentUser returns the signed-in user stored by RequireLogin.
func CurrentUser(r *http.Request) models.User {
	u, _ := r.Context().Value(contextKey{}).(models.User)
	return u
}

// WithUser stores a user in a context.
func WithUser(ctx context.Context, u models.User) context.Context {
	return context.WithValue(ctx, contextKey{}, u)
}

// SetSessionCookie stores the JWT in the browser.
func SetSessionCookie(w http.ResponseWriter, r *http.Request, token string, ttl time.Duration) {
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   int(ttl.Seconds()),
		HttpOnly: true,                 // not readable from JavaScript
		Secure:   isHTTPS(r),           // only sent over HTTPS when the site uses HTTPS
		SameSite: http.SameSiteLaxMode, // not sent with cross-site form posts
	})
}

// ClearSessionCookie removes the JWT from the browser.
func ClearSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: CookieName, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: isHTTPS(r), SameSite: http.SameSiteLaxMode})
}

// isHTTPS is true for direct TLS or behind a proxy that terminated TLS (Vercel, most hosts).
func isHTTPS(r *http.Request) bool {
	return r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"
}

func wantsJSON(r *http.Request) bool {
	return strings.Contains(r.Header.Get("Accept"), "application/json") ||
		strings.HasPrefix(r.Header.Get("Content-Type"), "application/json")
}
