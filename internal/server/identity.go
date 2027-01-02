package server

import (
	"castrarium/internal/cardigann"
	"context"
	"crypto/subtle"
	"encoding/json"
	"net"
	"net/http"
	"strconv"
	"strings"

	"castrarium/internal/auth"
	"castrarium/internal/cache"
	"castrarium/internal/dockerctl"
	"castrarium/internal/indexers"
	"castrarium/internal/musicbrainz"
	"castrarium/internal/secrets"
	"castrarium/internal/store"
)

// Mailer sends the account e-mails. Until SMTP settings exist, the default Mailer reports
// Configured() == false and nothing is sent.
type Mailer interface {
	Configured() bool
	SendPasswordReset(ctx context.Context, to, link string) error
}

type noMailer struct{}

func (noMailer) Configured() bool                                        { return false }
func (noMailer) SendPasswordReset(context.Context, string, string) error { return nil }

// Options carries the runtime choices that are not services.
type Options struct {
	TrustProxy     bool                  // believe X-Forwarded-For (set only behind a proxy you control)
	Mailer         Mailer                // nil means no e-mail
	Secrets        *secrets.Box          // encrypts stored tokens; the media-server features need it
	PlexTVURL      string                // plex.tv address; empty means the real one (tests point it at a stub)
	PlexDiscoverURL string               // Plex watchlist service address; empty means the real one (tests point it at a stub)
	Docker         *dockerctl.Controller // maps external folders; nil means the real docker CLI (tests inject a fake)
	MusicBrainz    *musicbrainz.Client   // music metadata; nil means the real service (tests point it at a stub)
	CoverDir       string                // where album covers are kept (a folder that survives restarts); empty means a temporary one
	ImageCacheDir  string                // where Enable Image Caching keeps images; empty means the switch has no effect
	Indexers       *indexers.Client      // talks to the indexers; nil means the real one (tests can shorten its time limits)
	Definitions    *cardigann.Catalog    // indexer definitions; nil means none are installed
	Solver         cardigann.Solver      // passes browser checks for definition-based indexers; nil (an empty interface) means none
	UpdateURL      string                // RELEASE file the update notice reads; empty means main's on GitHub (tests and a faked newer version point it elsewhere)
	UpdateCheckOff bool                  // CASTRARIUM_UPDATE_CHECK=false: never ask GitHub for a newer version
	SeedProfiles   bool                  // a real start (not a test): give a fresh install the stock quality profiles
	CurrentVersion string                // the version the notice compares with; empty means Version
	ConfigDir      string                // the data directory shown under System > About (the /config volume)
	Caches         *cache.Counted        // the counted metadata and image caches System > Cache shows; nil means none
}

type identity struct {
	User      store.User
	SessionID string // cookie value, empty for API-key requests
	CSRF      string
	ViaKey    bool
}

type ctxKey struct{}

func identityOf(r *http.Request) *identity {
	id, _ := r.Context().Value(ctxKey{}).(*identity)
	return id
}

// Version is the build the server runs (set at build time with -ldflags -X); it goes into the User-Agent of the
// services Castrarium calls.
var Version = "dev"

const maxJSONBody = 16 << 10

// decode reads a small JSON body. It writes the 400 itself and reports whether to continue.
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBody)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request body")
		return false
	}
	return true
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func isUnsafe(method string) bool {
	return method != http.MethodGet && method != http.MethodHead && method != http.MethodOptions
}

func clientIP(r *http.Request, trustProxy bool) string {
	if trustProxy {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			parts := strings.Split(xff, ",")
			if ip := strings.TrimSpace(parts[len(parts)-1]); net.ParseIP(ip) != nil {
				return ip
			}
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func isSecure(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

func (a *authAPI) setSessionCookie(w http.ResponseWriter, r *http.Request, id string) {
	http.SetCookie(w, &http.Cookie{
		Name: auth.CookieName, Value: id, Path: "/", HttpOnly: true,
		SameSite: http.SameSiteStrictMode, Secure: isSecure(r), MaxAge: int(auth.SessionTTL.Seconds()),
	})
}

func (a *authAPI) clearSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name: auth.CookieName, Value: "", Path: "/", HttpOnly: true,
		SameSite: http.SameSiteStrictMode, Secure: isSecure(r), MaxAge: -1,
	})
}

// identify resolves who is calling /api/ and stores it in the request context. An invalid
// API key is a 401. A session-authenticated state-changing request must carry the CSRF token
// that belongs to its session.
func (a *authAPI) identify(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/") {
			next.ServeHTTP(w, r)
			return
		}
		ctx := r.Context()
		if key := r.Header.Get("X-API-Key"); key != "" {
			u, ok := a.userForAPIKey(ctx, key, r.Header.Get("X-API-User"))
			if !ok {
				writeErr(w, http.StatusUnauthorized, "invalid API key")
				return
			}
			if a.csrfOn.Load() && isUnsafe(r.Method) {
				writeErr(w, http.StatusForbidden, "CSRF protection is on: API-key access is read-only")
				return
			}
			r = r.WithContext(context.WithValue(ctx, ctxKey{}, &identity{User: u, ViaKey: true}))
		} else if c, err := r.Cookie(auth.CookieName); err == nil {
			if sess, ok := a.sessions.Get(ctx, c.Value); ok {
				if u, err := a.users.ByID(ctx, sess.UserID); err == nil {
					if isUnsafe(r.Method) && subtle.ConstantTimeCompare([]byte(r.Header.Get("X-CSRF-Token")), []byte(sess.CSRF)) != 1 {
						writeErr(w, http.StatusForbidden, "missing or invalid CSRF token")
						return
					}
					r = r.WithContext(context.WithValue(ctx, ctxKey{}, &identity{User: u, SessionID: c.Value, CSRF: sess.CSRF}))
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (a *authAPI) userForAPIKey(ctx context.Context, key, asUser string) (store.User, bool) {
	m, err := a.settings.Main(ctx)
	if err != nil || m.APIKeyHash == "" || !auth.TokenEqual(auth.HashToken(key), m.APIKeyHash) {
		return store.User{}, false
	}
	id := int64(store.OwnerID)
	if asUser != "" {
		n, err := strconv.ParseInt(asUser, 10, 64)
		if err != nil {
			return store.User{}, false
		}
		id = n
	}
	u, err := a.users.ByID(ctx, id)
	return u, err == nil
}

// need wraps a handler so it needs a signed-in caller holding every listed permission.
func need(h http.HandlerFunc, perms ...auth.Permission) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := identityOf(r)
		if id == nil {
			writeErr(w, http.StatusUnauthorized, "not signed in")
			return
		}
		if !auth.Has(id.User.Permissions, perms...) {
			writeErr(w, http.StatusForbidden, "you do not have permission to do this")
			return
		}
		h(w, r)
	})
}
