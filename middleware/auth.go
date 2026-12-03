package middleware

import (
	"context"
	"net/http"
	"strings"
)

type contextKey string

const userKey contextKey = "user"

// UserInfo is attached to every authenticated request context from the verified JWT.
type UserInfo struct {
	ID       int
	Username string
	Role     string
	RefID    int
}

// RequireLogin verifies the JWT from the session_user cookie (or Authorization: Bearer header).
func RequireLogin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var token string

		if authHeader := r.Header.Get("Authorization"); strings.HasPrefix(authHeader, "Bearer ") {
			token = strings.TrimPrefix(authHeader, "Bearer ")
		} else if cookie, err := r.Cookie("session_user"); err == nil {
			token = cookie.Value
		}

		if token == "" {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		u, ok := VerifyJWT(token)
		if !ok {
			http.SetCookie(w, &http.Cookie{Name: "session_user", MaxAge: -1, Path: "/"})
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		ctx := context.WithValue(r.Context(), userKey, u)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// GetUser pulls the logged-in user from the request context.
func GetUser(r *http.Request) UserInfo {
	u, _ := r.Context().Value(userKey).(UserInfo)
	return u
}

// WithTestUser returns a new context with the given user info (useful for tests).
func WithTestUser(ctx context.Context, u UserInfo) context.Context {
	return context.WithValue(ctx, userKey, u)
}

// RoleRequired returns middleware that only allows specific roles through.
func RoleRequired(roles ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			u := GetUser(r)
			for _, role := range roles {
				if u.Role == role {
					next.ServeHTTP(w, r)
					return
				}
			}
			http.Error(w, "You don't have permission to access this page.", http.StatusForbidden)
		})
	}
}
