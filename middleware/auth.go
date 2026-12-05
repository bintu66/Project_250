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

// cookie that keeps the jwt. HttpOnly so js (and xss) cant read it
const CookieName = "session"

type contextKey struct{}

type Auth struct {
	Secret []byte
	// LoadUser gets the user from db on every request, so a deleted
	// user or changed role works at once (not when the token expires)
	LoadUser  func(id int) (models.User, error)
	Forbidden func(w http.ResponseWriter, r *http.Request)
}

// RequireLogin only lets in requests with a valid token whose version
// matches the user. else go to /login (or 401 json for fetch calls)
func (a *Auth) RequireLogin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := ""
		if c, err := r.Cookie(CookieName); err == nil {
			token = c.Value
		} else if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
			token = strings.TrimPrefix(h, "Bearer ") // tests can send the token in a header
		}

		claims, err := ParseToken(a.Secret, token, time.Now())
		var user models.User
		if err == nil {
			user, err = a.LoadUser(claims.UserID)
			if err == nil && user.TokenVersion != claims.Version {
				err = ErrTokenInvalid // password changed after this token was made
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

// RequireRole: only these roles, others get 403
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

// CurrentUser = the logged in user (put there by RequireLogin)
func CurrentUser(r *http.Request) models.User {
	u, _ := r.Context().Value(contextKey{}).(models.User)
	return u
}

func WithUser(ctx context.Context, u models.User) context.Context {
	return context.WithValue(ctx, contextKey{}, u)
}

// SetSessionCookie saves the jwt in the browser
// SetSessionCookie: keep = false makes a browser-session cookie (gone when the
// browser closes), keep = true keeps it for ttl ("remember me")
func SetSessionCookie(w http.ResponseWriter, r *http.Request, token string, ttl time.Duration, keep bool) {
	maxAge := 0
	if keep {
		maxAge = int(ttl.Seconds())
	}
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,                 // js cant read it
		Secure:   isHTTPS(r),           // https only when site is https
		SameSite: http.SameSiteLaxMode, // not sent by forms from other sites
	})
}

func ClearSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: CookieName, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: isHTTPS(r), SameSite: http.SameSiteLaxMode})
}

// isHTTPS: direct tls or behind a proxy like vercel
func isHTTPS(r *http.Request) bool {
	return r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"
}

func wantsJSON(r *http.Request) bool {
	return strings.Contains(r.Header.Get("Accept"), "application/json") ||
		strings.HasPrefix(r.Header.Get("Content-Type"), "application/json")
}
