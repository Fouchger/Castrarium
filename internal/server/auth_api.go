package server

import (
	"sync/atomic"
	"context"
	"log/slog"
	"net/http"
	"net/mail"
	"net/url"
	"regexp"
	"strings"
	"time"

	"castrarium/internal/auth"
	"castrarium/internal/scan"
	"castrarium/internal/secrets"
	"castrarium/internal/store"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

const resetTTL = 24 * time.Hour

type authAPI struct {
	users     *store.Users
	settings  *store.Settings
	sessions  *auth.Sessions
	login     *auth.Limiter // failed sign-ins and password checks
	reset     *auth.Limiter // reset requests and attempts
	probe     *auth.Limiter // server-info probes before setup
	poll      *auth.Limiter // Plex PIN polling
	plexTVURL string
	scanner   *scan.Scanner
	rdb       *redis.Client
	box       *secrets.Box
	mailer    Mailer
	imgDisk   *imageDisk // the on-disk image cache, switched by Settings > General
	trustSet  atomic.Bool // Settings > Network: believe X-Forwarded-For (a.trust is the environment variable)
	csrfOn    atomic.Bool // Settings > Network: CSRF protection, API-key requests are read-only
	onTags    func() // starts the blocklisted-tags job; set by server.New
	trust     bool
	log       *slog.Logger
}

func newAuthAPI(db *pgxpool.Pool, rdb *redis.Client, opts Options, log *slog.Logger) *authAPI {
	m := opts.Mailer
	if m == nil {
		m = &smtpMailer{settings: store.NewSettings(db), box: opts.Secrets}
	}
	return &authAPI{
		users: store.NewUsers(db), settings: store.NewSettings(db), sessions: auth.NewSessions(rdb),
		login: auth.NewLimiter(rdb, "login-fail:", 5, 15*time.Minute),
		reset: auth.NewLimiter(rdb, "reset-try:", 5, time.Hour),
		probe: auth.NewLimiter(rdb, "probe:", 30, 10*time.Minute),
		poll:  auth.NewLimiter(rdb, "poll:", 1000, 15*time.Minute), plexTVURL: opts.PlexTVURL, scanner: scan.New(db),
		rdb: rdb, box: opts.Secrets,
		mailer: m, trust: opts.TrustProxy, log: log,
	}
}

func (a *authAPI) routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/settings/public", a.publicSettings)
	mux.HandleFunc("POST /api/v1/auth/local", a.localLogin)
	mux.Handle("GET /api/v1/auth/me", need(a.me))
	mux.HandleFunc("POST /api/v1/auth/logout", a.logout)
	mux.HandleFunc("POST /api/v1/auth/reset-password", a.requestReset)
	mux.HandleFunc("POST /api/v1/auth/reset-password/{token}", a.completeReset)

	mux.Handle("POST /api/v1/settings/initialize", need(a.initialize, auth.Admin))
	mux.Handle("GET /api/v1/settings/main", need(a.getMain, auth.ManageSettings))
	mux.Handle("POST /api/v1/settings/main", need(a.saveMain, auth.ManageSettings))
	mux.Handle("POST /api/v1/settings/main/regenerate", need(a.regenerateKey, auth.Admin))

	a.mediaSettingsRoutes(mux)
	a.smtpRoutes(mux)
	a.networkRoutes(mux)
	a.jellyfinRoutes(mux)
	a.plexRoutes(mux)
	a.scanAPIRoutes(mux)
	mux.Handle("GET /api/v1/user", need(a.listUsers, auth.ManageUsers))
	mux.Handle("POST /api/v1/user", need(a.createUser, auth.ManageUsers))
	mux.Handle("PUT /api/v1/user", need(a.bulkUpdate, auth.ManageUsers))
	mux.Handle("GET /api/v1/user/{id}", need(a.getUser))
	mux.Handle("PUT /api/v1/user/{id}", need(a.updateUser, auth.ManageUsers))
	mux.Handle("DELETE /api/v1/user/{id}", need(a.deleteUser, auth.ManageUsers))
	mux.Handle("GET /api/v1/user/{id}/settings/password", need(a.passwordStatus))
	mux.Handle("POST /api/v1/user/{id}/settings/password", need(a.changePassword))
	mux.Handle("GET /api/v1/user/{id}/settings/main", need(a.getUserSettings))
	mux.Handle("POST /api/v1/user/{id}/settings/main", need(a.saveUserSettings))
	mux.Handle("GET /api/v1/user/{id}/settings/notifications", need(a.getUserNotifications))
	mux.Handle("POST /api/v1/user/{id}/settings/notifications", need(a.saveUserNotifications))
	mux.Handle("GET /api/v1/user/{id}/settings/permissions", need(a.getUserPermissions, auth.ManageUsers))
	mux.Handle("POST /api/v1/user/{id}/settings/permissions", need(a.saveUserPermissions, auth.ManageUsers))
	mux.Handle("DELETE /api/v1/user/{id}/settings/linked-accounts/{provider}", need(a.unlinkAccount))
	a.linkRoutes(mux)
}

type userView struct {
	store.User
	DisplayName      string `json:"displayName"`
	HasPassword      bool   `json:"hasPassword"`
	PlexUsername     string `json:"plexUsername"`
	JellyfinUsername string `json:"jellyfinUsername"`
	JellyfinUserID   string `json:"jellyfinUserId"`
	RequestCount     int    `json:"requestCount"` // how many requests the user has made; filled in by withRequestCounts
}

func view(u store.User) userView {
	return userView{User: u, DisplayName: u.DisplayName(), HasPassword: u.PasswordHash != "",
		PlexUsername: u.PlexUsername, JellyfinUsername: u.JellyfinUsername, JellyfinUserID: u.JellyfinUserID}
}

func (a *authAPI) publicSettings(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	init, err1 := a.settings.Initialized(ctx)
	m, err2 := a.settings.Main(ctx)
	if err1 != nil || err2 != nil {
		writeErr(w, http.StatusInternalServerError, "unable to read settings")
		return
	}
	jf, _ := a.settings.Jellyfin(ctx)
	jfName := jf.Name
	if m.MediaServerType == store.MediaServerPlex {
		pl, _ := a.settings.Plex(ctx)
		jfName = pl.Name
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{
		"initialized":         init,
		"applicationTitle":    m.ApplicationTitle,
		"localLogin":          m.LocalLogin,
		"mediaServerLogin":    m.MediaServerLogin,
		"mediaServerType":     m.MediaServerType,
		"emailConfigured":     a.mailer.Configured(),
		"mediaServerName":     jfName,
		"newMediaServerLogin": m.NewMediaServerLogin,
		"applicationUrl":      m.ApplicationURL,
		"hideAvailable": m.HideAvailable, "hideBlocklisted": m.HideBlocklisted, "hideRequested": m.HideRequested,
		"partialRequestsEnabled": m.PartialRequests, "enableSpecialEpisodes": m.SpecialEpisodes, "youtubeUrl": m.YoutubeURL,
	})
}

// ---- sign in and out -------------------------------------------------------------------

func idKey(s string) string {
	return "id:" + auth.HashToken(strings.ToLower(strings.TrimSpace(s)))[:24]
}

func (a *authAPI) tooMany(w http.ResponseWriter, wait time.Duration) {
	secs := int(wait.Seconds()) + 1
	w.Header().Set("Retry-After", itoa(secs))
	writeErr(w, http.StatusTooManyRequests, "too many attempts, try again later")
}

func (a *authAPI) localLogin(w http.ResponseWriter, r *http.Request) {
	var body struct{ Email, Password string }
	if !decode(w, r, &body) {
		return
	}
	ctx := r.Context()
	m, err := a.settings.Main(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to read settings")
		return
	}
	if !m.LocalLogin {
		writeErr(w, http.StatusForbidden, "local sign-in is disabled")
		return
	}
	ip, ident := "ip:"+clientIP(r, a.trustProxy()), idKey(body.Email)
	if wait, blocked := a.login.Blocked(ctx, ip, ident); blocked {
		a.tooMany(w, wait)
		return
	}
	fail := func() {
		a.login.Fail(ctx, ip, ident)
		a.log.Warn("sign-in failed", "ip", clientIP(r, a.trustProxy()), "id", ident)
		writeErr(w, http.StatusForbidden, "incorrect email or password")
	}
	if len(body.Password) > auth.MaxPasswordLen {
		fail()
		return
	}
	u, err := a.users.ByEmail(ctx, body.Email)
	if err != nil || u.PasswordHash == "" {
		auth.SpendTime(body.Password) // same cost whether or not the account exists
		fail()
		return
	}
	if !auth.VerifyPassword(body.Password, u.PasswordHash) {
		fail()
		return
	}
	if auth.NeedsRehash(u.PasswordHash) {
		if h, err := auth.HashPassword(body.Password); err == nil {
			_ = a.users.SetPasswordHash(ctx, u.ID, h)
		}
	}
	a.login.Reset(ctx, ident)
	a.startSession(w, r, u)
}

// startSession always issues a new session id, sets the cookie and answers with the user.
func (a *authAPI) startSession(w http.ResponseWriter, r *http.Request, u store.User) {
	id, sess, err := a.sessions.Create(r.Context(), u.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to start a session")
		return
	}
	a.setSessionCookie(w, r, id)
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, struct {
		userView
		CSRFToken string `json:"csrfToken"`
	}{view(u), sess.CSRF})
}

func (a *authAPI) me(w http.ResponseWriter, r *http.Request) {
	id := identityOf(r)
	w.Header().Set("Cache-Control", "no-store")
	if id.SessionID != "" {
		a.setSessionCookie(w, r, id.SessionID) // keep the cookie as long-lived as the sliding session
	}
	mv := view(id.User)
	a.withRequestCounts(r.Context(), &mv)
	writeJSON(w, http.StatusOK, struct {
		userView
		CSRFToken string   `json:"csrfToken,omitempty"`
		Warnings  []string `json:"warnings"`
		Locale    string   `json:"effectiveLocale"`
	}{mv, id.CSRF, []string{}, a.effectiveLocale(r.Context(), id.User.ID)})
}

func (a *authAPI) logout(w http.ResponseWriter, r *http.Request) {
	if id := identityOf(r); id != nil && id.SessionID != "" {
		go a.removeDevice(id.User)
		_ = a.sessions.Destroy(r.Context(), id.SessionID, id.User.ID)
	}
	a.clearSessionCookie(w, r)
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// ---- password reset --------------------------------------------------------------------

func (a *authAPI) requestReset(w http.ResponseWriter, r *http.Request) {
	var body struct{ Email string }
	if !decode(w, r, &body) {
		return
	}
	ctx := r.Context()
	ip, ident := "ip:"+clientIP(r, a.trustProxy()), idKey(body.Email)
	if wait, blocked := a.reset.Blocked(ctx, ip, ident); blocked {
		a.tooMany(w, wait)
		return
	}
	a.reset.Fail(ctx, ip, ident) // every request counts, so this cannot be used to flood mail
	// The answer never depends on whether the account exists.
	if u, err := a.users.ByEmail(ctx, body.Email); err == nil {
		go a.sendReset(u)
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (a *authAPI) sendReset(u store.User) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	m, err := a.settings.Main(ctx)
	if err != nil || !a.mailer.Configured() || m.ApplicationURL == "" {
		a.log.Info("password reset requested but e-mail or the application URL is not configured", "user", u.ID)
		return
	}
	token, err := auth.RandomToken(32)
	if err != nil {
		return
	}
	if err := a.users.CreateReset(ctx, u.ID, auth.HashToken(token), time.Now().Add(resetTTL)); err != nil {
		a.log.Error("storing password reset", "err", err)
		return
	}
	link := strings.TrimRight(m.ApplicationURL, "/") + "/resetpassword/" + token
	if err := a.mailer.SendPasswordReset(ctx, u.Email, link); err != nil {
		a.log.Error("sending password reset", "user", u.ID, "err", err)
	}
}

func (a *authAPI) completeReset(w http.ResponseWriter, r *http.Request) {
	var body struct{ Password string }
	if !decode(w, r, &body) {
		return
	}
	ctx := r.Context()
	ip := "ip:" + clientIP(r, a.trustProxy())
	if wait, blocked := a.reset.Blocked(ctx, ip); blocked {
		a.tooMany(w, wait)
		return
	}
	if err := auth.CheckPolicy(body.Password); err != nil { // checked first so a typo does not burn the token
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	token := r.PathValue("token")
	uid, err := a.users.ConsumeReset(ctx, auth.HashToken(token))
	if err != nil {
		a.reset.Fail(ctx, ip)
		writeErr(w, http.StatusNotFound, "this reset link is invalid or has expired")
		return
	}
	hash, err := auth.HashPassword(body.Password)
	if err == nil {
		err = a.users.SetPasswordHash(ctx, uid, hash)
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to set the password")
		return
	}
	_ = a.sessions.DestroyAll(ctx, uid, "")
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// ---- settings --------------------------------------------------------------------------

// setupComplete says whether the wizard has what it needs to finish: a media server saved and at least one of its
// libraries enabled. The page only enables Finish Setup then; the server checks it too, so the API cannot end setup early.
func (a *authAPI) setupComplete(ctx context.Context) (bool, error) {
	m, err := a.settings.Main(ctx)
	if err != nil {
		return false, err
	}
	var libs []store.JellyfinLibrary
	switch m.MediaServerType {
	case store.MediaServerPlex:
		p, err := a.settings.Plex(ctx)
		if err != nil {
			return false, err
		}
		libs = p.Libraries
	case store.MediaServerJellyfin, store.MediaServerEmby:
		j, err := a.settings.Jellyfin(ctx)
		if err != nil {
			return false, err
		}
		if j.Host == "" {
			return false, nil
		}
		libs = j.Libraries
	default:
		return false, nil
	}
	for _, l := range libs {
		if l.Enabled {
			return true, nil
		}
	}
	return false, nil
}

func (a *authAPI) initialize(w http.ResponseWriter, r *http.Request) {
	ok, err := a.setupComplete(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to read settings")
		return
	}
	if !ok {
		writeErr(w, http.StatusBadRequest, "SETUP_INCOMPLETE") // no media server saved, or none of its libraries is enabled
		return
	}
	if err := a.settings.SetInitialized(r.Context(), true); err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to save")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"initialized": true})
}

func mainView(m store.Main) map[string]any {
	return map[string]any{
		"applicationTitle": m.ApplicationTitle, "applicationUrl": m.ApplicationURL,
		"localLogin": m.LocalLogin, "mediaServerLogin": m.MediaServerLogin,
		"newMediaServerLogin": m.NewMediaServerLogin, "defaultPermissions": m.DefaultPermissions,
		"mediaServerType": m.MediaServerType, "apiKeySet": m.APIKeyHash != "",
		"locale": m.Locale, "discoverRegion": m.DiscoverRegion, "streamingRegion": m.StreamingRegion, "originalLanguage": m.OriginalLanguage,
		"defaultQuotas": m.DefaultQuotas,
		"blocklistedTags": m.BlocklistedTags, "blocklistedTagsLimit": m.BlocklistedTagsLimit,
		"hideAvailable": m.HideAvailable, "hideBlocklisted": m.HideBlocklisted, "hideRequested": m.HideRequested,
		"cacheImages": m.CacheImages,
		"partialRequestsEnabled": m.PartialRequests, "enableSpecialEpisodes": m.SpecialEpisodes, "youtubeUrl": m.YoutubeURL,
	}
}

func (a *authAPI) getMain(w http.ResponseWriter, r *http.Request) {
	m, err := a.settings.Main(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to read settings")
		return
	}
	writeJSON(w, http.StatusOK, mainView(m))
}

func (a *authAPI) saveMain(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ApplicationTitle    *string `json:"applicationTitle"`
		ApplicationURL      *string `json:"applicationUrl"`
		LocalLogin          *bool   `json:"localLogin"`
		MediaServerLogin    *bool   `json:"mediaServerLogin"`
		NewMediaServerLogin *bool   `json:"newMediaServerLogin"`
		DefaultPermissions  *int64  `json:"defaultPermissions"`
		Locale              *string `json:"locale"`
		DiscoverRegion      *string `json:"discoverRegion"`
		StreamingRegion     *string `json:"streamingRegion"`
		OriginalLanguage    *string `json:"originalLanguage"`
		DefaultQuotas       *store.DefaultQuotas `json:"defaultQuotas"`
		PartialRequests     *bool   `json:"partialRequestsEnabled"`
		SpecialEpisodes     *bool   `json:"enableSpecialEpisodes"`
		YoutubeURL          *string `json:"youtubeUrl"`
		BlocklistedTags     *string `json:"blocklistedTags"`
		BlocklistedTagsLimit *int   `json:"blocklistedTagsLimit"`
		HideAvailable       *bool   `json:"hideAvailable"`
		HideBlocklisted     *bool   `json:"hideBlocklisted"`
		HideRequested       *bool   `json:"hideRequested"`
		CacheImages         *bool   `json:"cacheImages"`
	}
	if !decode(w, r, &body) {
		return
	}
	if q := body.DefaultQuotas; q != nil {
		for _, v := range []int{q.Movie.Limit, q.Movie.Days, q.TV.Limit, q.TV.Days} {
			if v < 0 || v > 100 {
				writeErr(w, http.StatusBadRequest, "request limits must be between 0 and 100")
				return
			}
		}
	}
	for _, f := range []struct {
		v  *string
		re *regexp.Regexp
	}{{body.Locale, reLocale}, {body.DiscoverRegion, reRegion}, {body.StreamingRegion, reRegion}, {body.OriginalLanguage, reLanguage}} {
		if f.v != nil && *f.v != "" && !f.re.MatchString(*f.v) {
			writeErr(w, http.StatusBadRequest, "invalid locale, region or language")
			return
		}
	}
	ctx := r.Context()
	m, err := a.settings.Main(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to read settings")
		return
	}
	if body.ApplicationTitle != nil {
		t := strings.TrimSpace(*body.ApplicationTitle)
		if t == "" || len(t) > 60 {
			writeErr(w, http.StatusBadRequest, "application title must be 1 to 60 characters")
			return
		}
		m.ApplicationTitle = t
	}
	if body.ApplicationURL != nil {
		u := strings.TrimRight(strings.TrimSpace(*body.ApplicationURL), "/")
		if u != "" {
			p, err := url.Parse(u)
			if err != nil || (p.Scheme != "http" && p.Scheme != "https") || p.Host == "" || p.RawQuery != "" || p.Fragment != "" {
				writeErr(w, http.StatusBadRequest, "application URL must be an http or https address")
				return
			}
		}
		m.ApplicationURL = u
	}
	if body.DefaultQuotas != nil {
		m.DefaultQuotas = *body.DefaultQuotas
	}
	if body.PartialRequests != nil {
		m.PartialRequests = *body.PartialRequests
	}
	tagsBefore, limitBefore := m.BlocklistedTags, m.BlocklistedTagsLimit
	if body.BlocklistedTags != nil {
		m.BlocklistedTags = strings.Join(cleanTagList(*body.BlocklistedTags), ",")
	}
	if body.BlocklistedTagsLimit != nil && *body.BlocklistedTagsLimit >= 1 && *body.BlocklistedTagsLimit <= 500 {
		m.BlocklistedTagsLimit = *body.BlocklistedTagsLimit
	}
	if body.HideAvailable != nil {
		m.HideAvailable = *body.HideAvailable
	}
	if body.HideBlocklisted != nil {
		m.HideBlocklisted = *body.HideBlocklisted
	}
	if body.HideRequested != nil {
		m.HideRequested = *body.HideRequested
	}
	if body.SpecialEpisodes != nil {
		m.SpecialEpisodes = *body.SpecialEpisodes
	}
	if body.CacheImages != nil {
		m.CacheImages = *body.CacheImages
	}
	if body.YoutubeURL != nil {
		// a base address that the video key is appended to (Seerr: https://www.youtube.com/watch?v=), so a query is allowed
		y, ok := cleanHTTPURL(*body.YoutubeURL, true)
		if !ok {
			writeErr(w, http.StatusBadRequest, "INVALID_URL")
			return
		}
		if *body.YoutubeURL != "" && strings.HasSuffix(strings.TrimSpace(*body.YoutubeURL), "/") {
			y += "/"
		}
		m.YoutubeURL = y
	}
	if body.Locale != nil {
		m.Locale = *body.Locale
	}
	if body.DiscoverRegion != nil {
		m.DiscoverRegion = *body.DiscoverRegion
	}
	if body.StreamingRegion != nil {
		m.StreamingRegion = *body.StreamingRegion
	}
	if body.OriginalLanguage != nil {
		m.OriginalLanguage = *body.OriginalLanguage
	}
	if body.LocalLogin != nil {
		m.LocalLogin = *body.LocalLogin
	}
	if body.MediaServerLogin != nil {
		m.MediaServerLogin = *body.MediaServerLogin
	}
	if body.NewMediaServerLogin != nil {
		m.NewMediaServerLogin = *body.NewMediaServerLogin
	}
	if !m.LocalLogin && m.MediaServerType == store.MediaServerNotConfigured {
		writeErr(w, http.StatusBadRequest, "local sign-in cannot be turned off until a media server is configured")
		return
	}
	if !m.LocalLogin && !m.MediaServerLogin {
		writeErr(w, http.StatusBadRequest, "at least one sign-in method must stay enabled")
		return
	}
	if body.DefaultPermissions != nil {
		// New users never start as administrators.
		m.DefaultPermissions = auth.Sanitize(*body.DefaultPermissions) &^ int64(auth.Admin)
	}
	if err := a.settings.SaveMain(ctx, m); err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to save")
		return
	}
	if a.onTags != nil && (m.BlocklistedTags != tagsBefore || m.BlocklistedTagsLimit != limitBefore) {
		a.onTags()
	}
	if a.imgDisk != nil {
		was := a.imgDisk.on.Swap(m.CacheImages)
		if was && !m.CacheImages {
			a.imgDisk.clear() // switched off: the stored images go
		}
	}
	writeJSON(w, http.StatusOK, mainView(m))
}

// regenerateKey creates a new API key. The key is shown once; only its hash is stored.
func (a *authAPI) regenerateKey(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	m, err := a.settings.Main(ctx)
	key, err2 := auth.RandomToken(32)
	if err != nil || err2 != nil {
		writeErr(w, http.StatusInternalServerError, "unable to generate a key")
		return
	}
	m.APIKeyHash = auth.HashToken(key)
	if err := a.settings.SaveMain(ctx, m); err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to save")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]string{"apiKey": key})
}

func validEmail(e string) bool {
	a, err := mail.ParseAddress(e)
	return err == nil && a.Address == e && len(e) <= 254
}

// effectiveLocale is the locale a person's pages use: their own setting, else the global one, else the default.
func (a *authAPI) effectiveLocale(ctx context.Context, userID int64) string {
	if us, err := a.users.Settings(ctx, userID); err == nil && reLocale.MatchString(us.Locale) {
		return us.Locale
	}
	if m, err := a.settings.Main(ctx); err == nil && reLocale.MatchString(m.Locale) {
		return m.Locale
	}
	return defaultLocale
}
