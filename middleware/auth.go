package middleware

import (
	"context"
	"net/http"
	"school-monitor/db"
)

// We use a simple cookie to track who is logged in.
// The cookie holds the user ID. On each request we look up the user from DB.
// (Simple and easy to explain to Sir — no extra session library needed for now.)

type contextKey string

const userKey contextKey = "user"

// UserInfo is what we attach to every authenticated request.
type UserInfo struct {
	ID       int
	Username string
	Role     string
	RefID    int
}

// RequireLogin is middleware that blocks unauthenticated users.
// Wrap any route group with this.
func RequireLogin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie("session_user")
		if err != nil || cookie.Value == "" {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		// Look up user from DB by ID stored in cookie
		var u UserInfo
		err = db.DB.QueryRow(
			"SELECT id, username, role, COALESCE(ref_id, 0) FROM users WHERE id = ?",
			cookie.Value,
		).Scan(&u.ID, &u.Username, &u.Role, &u.RefID)

		if err != nil {
			// Invalid cookie — clear it and redirect to login
			http.SetCookie(w, &http.Cookie{Name: "session_user", MaxAge: -1, Path: "/"})
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		// Attach user info to the request context so handlers can read it
		ctx := context.WithValue(r.Context(), userKey, u)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// GetUser pulls the logged-in user from the request context.
// Call this inside any handler that's behind RequireLogin.
func GetUser(r *http.Request) UserInfo {
	u, _ := r.Context().Value(userKey).(UserInfo)
	return u
}

// WithTestUser returns a new context with the given user info (useful for tests).
func WithTestUser(ctx context.Context, u UserInfo) context.Context {
	return context.WithValue(ctx, userKey, u)
}

// RoleRequired returns middleware that only allows specific roles through.
// Example: RoleRequired("admin", "teacher") blocks students and parents.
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
