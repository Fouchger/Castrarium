// Package auth provides session-cookie helpers and request middleware,
// mirroring Seerr's express-session + checkUser/isAuthenticated middleware.
package auth

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/jackc/pgx/v5/pgxpool"
)

const CookieName = "castrarium.sid"

type ctxKey string

const userCtxKey ctxKey = "user"

func SetSessionCookie(w http.ResponseWriter, sessionID string, expiresAt time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    sessionID,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Expires:  expiresAt,
	})
}

func ClearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

func SessionIDFromRequest(r *http.Request) string {
	c, err := r.Cookie(CookieName)
	if err != nil {
		return ""
	}
	return c.Value
}

// WithUser loads the signed-in user (via session cookie, or X-API-Key for
// automation) into the request context, equivalent to Seerr's checkUser.
func WithUser(pool *pgxpool.Pool, apiKey string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()

			if key := r.Header.Get("X-API-Key"); key != "" && apiKey != "" && key == apiKey {
				userID := 1
				if u := r.Header.Get("X-API-User"); u != "" {
					// best effort; invalid values fall back to the main admin
					if parsed, err := parseUserID(u); err == nil {
						userID = parsed
					}
				}
				if user, err := db.GetUserByID(ctx, pool, userID); err == nil {
					ctx = context.WithValue(ctx, userCtxKey, user)
				}
				next.ServeHTTP(w, r.WithContext(ctx))
				return
			}

			if sessionID := SessionIDFromRequest(r); sessionID != "" {
				if userID, err := db.GetSessionUserID(ctx, pool, sessionID); err == nil {
					if user, err := db.GetUserByID(ctx, pool, userID); err == nil {
						ctx = context.WithValue(ctx, userCtxKey, user)
					}
					if expiresAt, err := db.TouchSession(ctx, pool, sessionID); err == nil {
						SetSessionCookie(w, sessionID, expiresAt)
					}
				}
			}

			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func UserFromContext(ctx context.Context) (models.User, bool) {
	u, ok := ctx.Value(userCtxKey).(models.User)
	return u, ok
}

// RequirePermission is the equivalent of Seerr's isAuthenticated(permission).
func RequirePermission(permission int) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			user, ok := UserFromContext(r.Context())
			if !ok || !user.HasPermission(permission) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusForbidden)
				w.Write([]byte(`{"status":403,"error":"You do not have permission to access this endpoint"}`))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func parseUserID(s string) (int, error) {
	var id int
	_, err := fmt.Sscan(s, &id)
	return id, err
}
