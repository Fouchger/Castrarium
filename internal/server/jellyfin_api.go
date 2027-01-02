package server

import (
	"crypto/sha256"
	"encoding/hex"
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"castrarium/internal/auth"
	"castrarium/internal/jellyfin"
	"castrarium/internal/store"
)

const (
	ownerDevice = "BOT_castrarium"
	appKeyName  = "Castrarium"
	setupLock   = "setup-lock"
)

var secretRe = regexp.MustCompile(`^[0-9a-fA-F]{8,128}$`)

func (a *authAPI) jellyfinRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/auth/jellyfin/server-info", a.jellyfinServerInfo)
	mux.HandleFunc("GET /api/v1/auth/jellyfin/links", a.jellyfinLinks)
	mux.HandleFunc("GET /avatarproxy/{id}", a.avatarProxy)
	mux.HandleFunc("POST /api/v1/auth/jellyfin", a.jellyfinLogin)
	mux.HandleFunc("POST /api/v1/auth/jellyfin/quickconnect/initiate", a.qcInitiate)
	mux.HandleFunc("GET /api/v1/auth/jellyfin/quickconnect/check", a.qcCheck)
	mux.HandleFunc("POST /api/v1/auth/jellyfin/quickconnect/authenticate", a.qcAuthenticate)

	mux.Handle("GET /api/v1/settings/jellyfin", need(a.getJellyfin, auth.ManageSettings))
	mux.Handle("POST /api/v1/settings/jellyfin", need(a.saveJellyfin, auth.ManageSettings))
	mux.Handle("POST /api/v1/settings/jellyfin/signin", need(a.jellyfinResignin, auth.Admin))
	mux.Handle("GET /api/v1/settings/jellyfin/library", need(a.jellyfinLibraries, auth.ManageSettings))
	mux.Handle("GET /api/v1/settings/jellyfin/users", need(a.jellyfinUsers, auth.ManageUsers))
	mux.Handle("POST /api/v1/user/import-from-jellyfin", need(a.importJellyfin, auth.ManageUsers))
}

// jfErr answers with a media-server error code and the HTTP status that fits it.
func jfErr(w http.ResponseWriter, err error) {
	code := jellyfin.ErrorCode(err)
	status := http.StatusBadGateway
	switch code {
	case jellyfin.CodeInvalidURL:
		status = http.StatusBadRequest
	case jellyfin.CodeInvalidCredentials, jellyfin.CodeNotAdmin:
		status = http.StatusForbidden
	case jellyfin.CodeInvalidAuthToken:
		status = http.StatusBadGateway
	}
	writeErr(w, status, code)
}

func serverTypeOK(t int) bool { return t == store.MediaServerJellyfin || t == store.MediaServerEmby }

func userTypeFor(serverType int) int {
	if serverType == store.MediaServerEmby {
		return store.UserTypeEmby
	}
	return store.UserTypeJellyfin
}

func (a *authAPI) needBox(w http.ResponseWriter) bool {
	if a.box == nil {
		writeErr(w, http.StatusServiceUnavailable, "secret storage is not available")
		return false
	}
	return true
}

// setupOpen reports whether first-run setup may still choose a media server: the system is not
// initialised and no server has been configured yet.
func (a *authAPI) setupOpen(ctx context.Context) (store.Main, bool, error) {
	m, err := a.settings.Main(ctx)
	if err != nil {
		return m, false, err
	}
	init, err := a.settings.Initialized(ctx)
	return m, !init && m.MediaServerType == store.MediaServerNotConfigured, err
}

type addrBody struct {
	Hostname   string `json:"hostname"`
	Port       int    `json:"port"`
	URLBase    string `json:"urlBase"`
	UseSSL     bool   `json:"useSsl"`
	ServerType int    `json:"serverType"`
}

func (b addrBody) addr() jellyfin.Addr {
	return jellyfin.Addr{Host: b.Hostname, Port: b.Port, URLBase: b.URLBase, UseSSL: b.UseSSL}
}

// jellyfinServerInfo lets the setup wizard confirm which server an address points at before any
// credentials are sent. It only works while setup is open.
func (a *authAPI) jellyfinServerInfo(w http.ResponseWriter, r *http.Request) {
	var body addrBody
	if !decode(w, r, &body) {
		return
	}
	ctx := r.Context()
	if _, open, err := a.setupOpen(ctx); err != nil || !open {
		writeErr(w, http.StatusForbidden, "SETUP_CLOSED")
		return
	}
	ip := "ip:" + clientIP(r, a.trustProxy())
	if wait, blocked := a.probe.Blocked(ctx, ip); blocked {
		a.tooMany(w, wait)
		return
	}
	a.probe.Fail(ctx, ip) // every probe counts
	c, err := jellyfin.New(body.addr(), "", "")
	if err != nil {
		jfErr(w, err)
		return
	}
	info, err := c.PublicInfo(ctx)
	if err != nil {
		jfErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"name": info.ServerName, "version": info.Version, "serverId": info.ID})
}

// deviceFor picks the device id this user always signs in with.
func (a *authAPI) deviceFor(ctx context.Context, username string) string {
	id, dev, err := a.users.JellyfinDeviceFor(ctx, username)
	switch {
	case err == nil && id == store.OwnerID:
		return ownerDevice
	case err == nil && dev != "":
		return dev
	}
	return base64.StdEncoding.EncodeToString([]byte(ownerDevice + "_" + username))
}

func (a *authAPI) jellyfinLogin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		addrBody
		Username string `json:"username"`
		Password string `json:"password"`
		Email    string `json:"email"`
	}
	if !decode(w, r, &body) {
		return
	}
	if !a.needBox(w) {
		return
	}
	ctx := r.Context()
	m, open, err := a.setupOpen(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to read settings")
		return
	}
	setup := m.MediaServerType == store.MediaServerNotConfigured
	if setup && !open {
		writeErr(w, http.StatusForbidden, "SETUP_CLOSED") // initialised without a media server: nobody may attach one
		return
	}
	if !setup && (!m.MediaServerLogin || !serverTypeOK(m.MediaServerType)) {
		writeErr(w, http.StatusForbidden, "MEDIA_SERVER_LOGIN_DISABLED")
		return
	}
	body.Username = strings.TrimSpace(body.Username)
	if body.Username == "" || len(body.Username) > 100 || len(body.Password) > 512 {
		writeErr(w, http.StatusBadRequest, "a username is required")
		return
	}
	jf, err := a.settings.Jellyfin(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to read settings")
		return
	}
	var addr jellyfin.Addr
	switch {
	case setup:
		if body.Hostname == "" {
			writeErr(w, http.StatusBadRequest, "NO_HOSTNAME")
			return
		}
		if !serverTypeOK(body.ServerType) {
			writeErr(w, http.StatusBadRequest, "INVALID_SERVER_TYPE")
			return
		}
		addr = body.addr()
	case body.Hostname != "":
		writeErr(w, http.StatusBadRequest, "HOSTNAME_ALREADY_CONFIGURED") // no redirecting sign-in elsewhere
		return
	default:
		addr = jellyfin.Addr{Host: jf.Host, Port: jf.Port, URLBase: jf.URLBase, UseSSL: jf.UseSSL}
	}
	if body.Email = strings.TrimSpace(body.Email); body.Email != "" && !validEmail(store.NormalizeEmail(body.Email)) {
		writeErr(w, http.StatusBadRequest, "a valid email address is required")
		return
	}
	// The setup form asks for the owner's email and requires it; the server requires it too. (Later sign-ins of
	// Jellyfin users need none: their email defaults to the user name.)
	if setup && body.Email == "" {
		writeErr(w, http.StatusBadRequest, "a valid email address is required")
		return
	}

	ip, ident := "ip:"+clientIP(r, a.trustProxy()), idKey("jf:"+body.Username)
	if wait, blocked := a.login.Blocked(ctx, ip, ident); blocked {
		a.tooMany(w, wait)
		return
	}
	if setup {
		// One first-run attempt at a time, so two visitors cannot interleave.
		if ok, _ := a.rdb.SetNX(ctx, setupLock, "1", time.Minute).Result(); !ok {
			writeErr(w, http.StatusConflict, "SETUP_IN_PROGRESS")
			return
		}
		defer a.rdb.Del(context.WithoutCancel(ctx), setupLock)
	}

	device := ownerDevice
	if !setup {
		device = a.deviceFor(ctx, body.Username)
	}
	c, err := jellyfin.New(addr, device, "")
	if err != nil {
		jfErr(w, err)
		return
	}
	acct, err := c.Login(ctx, body.Username, body.Password, clientIP(r, a.trustProxy()))
	if err != nil {
		if jellyfin.ErrorCode(err) == jellyfin.CodeInvalidCredentials {
			a.login.Fail(ctx, ip, ident)
			a.log.Warn("media-server sign-in failed", "ip", clientIP(r, a.trustProxy()), "id", ident)
		} else {
			a.log.Error("media-server sign-in error", "code", jellyfin.ErrorCode(err))
		}
		jfErr(w, err)
		return
	}
	a.login.Reset(ctx, ident)

	if setup {
		a.firstRun(w, r, body.addrBody, addr, acct, device, body.Email)
		return
	}
	u, code, msg := a.jellyfinUser(ctx, m, acct, device, body.Email, body.Password)
	if msg != "" {
		writeErr(w, code, msg)
		return
	}
	a.startSession(w, r, u)
}

// firstRun turns the signed-in media-server administrator into the owner and stores the server.
func (a *authAPI) firstRun(w http.ResponseWriter, r *http.Request, b addrBody, addr jellyfin.Addr, acct jellyfin.LoginResponse, device, email string) {
	ctx := r.Context()
	if !acct.User.Policy.IsAdministrator {
		writeErr(w, http.StatusForbidden, jellyfin.CodeNotAdmin)
		return
	}
	token, err := a.box.Seal(acct.AccessToken)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to protect the token")
		return
	}
	log := a.log.With("ip", clientIP(r, a.trustProxy()), "jellyfinUser", acct.User.Name)
	owner, err := a.users.BecomeOwner(ctx, store.User{
		Email: email, UserType: userTypeFor(b.ServerType), Permissions: int64(auth.Admin),
		JellyfinUserID: acct.User.ID, JellyfinUsername: acct.User.Name, JellyfinDeviceID: device, JellyfinToken: token,
	}, func(existing store.User) bool { return existing.JellyfinUserID == acct.User.ID })
	switch {
	case errors.Is(err, store.ErrOwnerExists):
		writeErr(w, http.StatusForbidden, "SETUP_CLOSED")
		return
	case errors.Is(err, store.ErrEmailTaken):
		writeErr(w, http.StatusConflict, "EMAIL_IN_USE")
		return
	case err != nil:
		log.Error("creating the owner failed", "err", err)
		writeErr(w, http.StatusInternalServerError, "unable to create the owner")
		return
	}
	log.Info("owner created from media-server administrator")

	// From here a failure leaves the system "owner exists, server not configured, not initialised",
	// which a repeat of this sign-in repairs.
	authed, err := jellyfin.New(addr, device, acct.AccessToken)
	if err != nil {
		jfErr(w, err)
		return
	}
	info, err := authed.PublicInfo(ctx)
	if err != nil {
		jfErr(w, err)
		return
	}
	key, err := authed.CreateAPIKey(ctx, appKeyName)
	if err != nil {
		log.Error("creating the media-server API key failed", "code", jellyfin.ErrorCode(err))
		jfErr(w, err)
		return
	}
	keyEnc, err := a.box.Seal(key)
	if err == nil {
		port := addr.Port
		if port == 0 {
			port = 8096
		}
		err = a.settings.SaveJellyfin(ctx, store.Jellyfin{
			Name: info.ServerName, ServerID: acct.User.ServerID, Host: strings.TrimSpace(addr.Host), Port: port,
			URLBase: strings.Trim(addr.URLBase, "/"), UseSSL: addr.UseSSL, APIKeyEnc: keyEnc, Libraries: []store.JellyfinLibrary{},
		})
	}
	if err == nil {
		var m store.Main
		if m, err = a.settings.Main(ctx); err == nil {
			m.MediaServerType = b.ServerType
			err = a.settings.SaveMain(ctx, m)
		}
	}
	if err != nil {
		log.Error("saving the media-server settings failed", "err", err)
		writeErr(w, http.StatusInternalServerError, "unable to save the server settings")
		return
	}
	a.startSession(w, r, owner)
}

// jellyfinUser finds or creates the Castrarium user for a signed-in media-server account.
// On refusal it returns the HTTP status and message to send.
func (a *authAPI) jellyfinUser(ctx context.Context, m store.Main, acct jellyfin.LoginResponse, device, email, password string) (store.User, int, string) {
	token, err := a.box.Seal(acct.AccessToken)
	if err != nil {
		return store.User{}, http.StatusInternalServerError, "unable to protect the token"
	}
	u, err := a.users.ByJellyfinID(ctx, acct.User.ID)
	if err == nil {
		if err := a.users.UpdateJellyfin(ctx, u.ID, acct.User.Name, device, token); err != nil {
			return u, http.StatusInternalServerError, "unable to update the user"
		}
		return u, 0, ""
	}
	if !errors.Is(err, store.ErrNotFound) {
		return u, http.StatusInternalServerError, "unable to look up the user"
	}
	if !m.NewMediaServerLogin {
		a.log.Warn("sign-in refused for a media-server user that was not imported", "jellyfinUser", acct.User.Name)
		return u, http.StatusForbidden, "ACCESS_DENIED"
	}
	if email == "" {
		email = acct.User.Name
	}
	nu := store.User{
		Email: email, UserType: userTypeFor(m.MediaServerType), Permissions: m.DefaultPermissions,
		JellyfinUserID: acct.User.ID, JellyfinUsername: acct.User.Name, JellyfinDeviceID: device, JellyfinToken: token,
	}
	// As in Seerr, a new media-server user can also sign in locally with the same password.
	if password != "" && auth.CheckPolicy(password) == nil {
		nu.PasswordHash, _ = auth.HashPassword(password)
	}
	created, err := a.users.Create(ctx, nu)
	if errors.Is(err, store.ErrEmailTaken) {
		return created, http.StatusConflict, "EMAIL_IN_USE"
	}
	if err != nil {
		return created, http.StatusInternalServerError, "unable to create the user"
	}
	a.log.Info("user created from media-server sign-in", "user", created.ID)
	return created, 0, ""
}

// ---- Quick Connect (Jellyfin only) ------------------------------------------------------

// storedClient opens a client to the configured Jellyfin server.
func (a *authAPI) storedClient(ctx context.Context, device, token string) (*jellyfin.Client, store.Jellyfin, error) {
	jf, err := a.settings.Jellyfin(ctx)
	if err != nil || !jf.Configured() {
		return nil, jf, &jellyfin.Error{Code: jellyfin.CodeInvalidURL}
	}
	c, err := jellyfin.New(jellyfin.Addr{Host: jf.Host, Port: jf.Port, URLBase: jf.URLBase, UseSSL: jf.UseSSL}, device, token)
	return c, jf, err
}

// qcAllowed checks Quick Connect is available. It is refused during setup and for Emby.
func (a *authAPI) qcAllowed(w http.ResponseWriter, r *http.Request) (store.Main, bool) {
	m, err := a.settings.Main(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to read settings")
		return m, false
	}
	init, _ := a.settings.Initialized(r.Context())
	if m.MediaServerType != store.MediaServerJellyfin || !m.MediaServerLogin || !init {
		writeErr(w, http.StatusForbidden, "Quick Connect is not available")
		return m, false
	}
	return m, true
}

func (a *authAPI) qcInitiate(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.qcAllowed(w, r); !ok {
		return
	}
	ctx := r.Context()
	ip := "ip:" + clientIP(r, a.trustProxy()) + "|qc"
	if wait, blocked := a.probe.Blocked(ctx, ip); blocked {
		a.tooMany(w, wait)
		return
	}
	a.probe.Fail(ctx, ip)
	c, _, err := a.storedClient(ctx, "", "")
	if err != nil {
		jfErr(w, err)
		return
	}
	code, secret, err := c.QuickConnectInitiate(ctx)
	if err != nil {
		jfErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"code": code, "secret": secret})
}

func (a *authAPI) qcCheck(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.qcAllowed(w, r); !ok {
		return
	}
	secret := r.URL.Query().Get("secret")
	if !secretRe.MatchString(secret) {
		writeErr(w, http.StatusBadRequest, "invalid secret")
		return
	}
	c, _, err := a.storedClient(r.Context(), "", "")
	if err != nil {
		jfErr(w, err)
		return
	}
	ok, err := c.QuickConnectCheck(r.Context(), secret)
	if err != nil {
		jfErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"authenticated": ok})
}

func (a *authAPI) qcAuthenticate(w http.ResponseWriter, r *http.Request) {
	var body struct{ Secret string }
	if !decode(w, r, &body) {
		return
	}
	if !secretRe.MatchString(body.Secret) {
		writeErr(w, http.StatusBadRequest, "invalid secret")
		return
	}
	m, ok := a.qcAllowed(w, r)
	if !ok || !a.needBox(w) {
		return
	}
	ctx := r.Context()
	ip := "ip:" + clientIP(r, a.trustProxy())
	if wait, blocked := a.login.Blocked(ctx, ip); blocked {
		a.tooMany(w, wait)
		return
	}
	c, _, err := a.storedClient(ctx, "", "")
	if err != nil {
		jfErr(w, err)
		return
	}
	acct, err := c.QuickConnectAuthenticate(ctx, body.Secret)
	if err != nil {
		a.login.Fail(ctx, ip)
		a.log.Warn("quick connect sign-in failed", "ip", clientIP(r, a.trustProxy()))
		writeErr(w, http.StatusForbidden, jellyfin.CodeInvalidCredentials)
		return
	}
	u, code, msg := a.jellyfinUser(ctx, m, acct, a.deviceFor(ctx, acct.User.Name), "", "")
	if msg != "" {
		writeErr(w, code, msg)
		return
	}
	a.startSession(w, r, u)
}

// ---- sign-out --------------------------------------------------------------------------

// removeDevice deletes the user's device registration on the media server, using the stored API
// key. Failures are logged and never block sign-out.
func (a *authAPI) removeDevice(u store.User) {
	if a.box == nil || u.JellyfinUserID == "" || u.JellyfinDeviceID == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	jf, err := a.settings.Jellyfin(ctx)
	if err != nil || !jf.Configured() {
		return
	}
	key, err := a.box.Open(jf.APIKeyEnc)
	if err != nil || key == "" {
		return
	}
	c, _, err := a.storedClient(ctx, ownerDevice, key)
	if err == nil {
		err = c.DeleteDevice(ctx, u.JellyfinDeviceID)
	}
	if err != nil {
		a.log.Warn("could not remove the device registration at sign-out", "user", u.ID, "code", jellyfin.ErrorCode(err))
	}
}

// ---- settings, libraries, users ---------------------------------------------------------

func (a *authAPI) apiClient(w http.ResponseWriter, r *http.Request) (*jellyfin.Client, store.Jellyfin, bool) {
	if !a.needBox(w) {
		return nil, store.Jellyfin{}, false
	}
	ctx := r.Context()
	jf, err := a.settings.Jellyfin(ctx)
	if err != nil || !jf.Configured() {
		writeErr(w, http.StatusNotFound, "no Jellyfin or Emby server is configured")
		return nil, jf, false
	}
	key, err := a.box.Open(jf.APIKeyEnc)
	if err != nil || key == "" {
		writeErr(w, http.StatusInternalServerError, "the stored API key cannot be read")
		return nil, jf, false
	}
	c, _, err := a.storedClient(ctx, ownerDevice, key)
	if err != nil {
		jfErr(w, err)
		return nil, jf, false
	}
	return c, jf, true
}

func jfView(j store.Jellyfin, serverType int) map[string]any {
	return map[string]any{
		"name": j.Name, "serverId": j.ServerID, "hostname": j.Host, "port": j.Port, "urlBase": j.URLBase,
		"useSsl": j.UseSSL, "libraries": j.Libraries, "apiKeySet": j.APIKeyEnc != "", "mediaServerType": serverType,
		"externalUrl": j.ExternalURL, "forgotPasswordUrl": j.ForgotPasswordURL,
	}
}

func (a *authAPI) getJellyfin(w http.ResponseWriter, r *http.Request) {
	jf, err1 := a.settings.Jellyfin(r.Context())
	m, err2 := a.settings.Main(r.Context())
	if err1 != nil || err2 != nil {
		writeErr(w, http.StatusInternalServerError, "unable to read settings")
		return
	}
	writeJSON(w, http.StatusOK, jfView(jf, m.MediaServerType))
}

// saveJellyfin changes the server's address. The new address must answer with the same server id,
// so stored identities stay valid, and the stored API key must work there.
func (a *authAPI) saveJellyfin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		addrBody
		ExternalURL       *string `json:"externalUrl"`
		ForgotPasswordURL *string `json:"forgotPasswordUrl"`
		APIKey            string  `json:"apiKey"` // write-only: a new key to use, proven before it is kept
	}
	if !decode(w, r, &body) {
		return
	}
	if body.Port < 0 || body.Port > 65535 { // 0 means the default, 8096
		writeErr(w, http.StatusBadRequest, "INVALID_PORT")
		return
	}
	_, jf, ok := a.apiClient(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	for _, f := range []struct {
		in    *string
		out   *string
		loose bool
	}{{body.ExternalURL, &jf.ExternalURL, false}, {body.ForgotPasswordURL, &jf.ForgotPasswordURL, true}} {
		if f.in == nil {
			continue
		}
		u, ok := cleanHTTPURL(*f.in, f.loose)
		if !ok {
			writeErr(w, http.StatusBadRequest, "INVALID_URL")
			return
		}
		*f.out = u
	}
	key, _ := a.box.Open(jf.APIKeyEnc)
	if k := strings.TrimSpace(body.APIKey); k != "" {
		if len(k) > 256 || strings.ContainsAny(k, " \r\n\t") {
			writeErr(w, http.StatusBadRequest, "INVALID_AUTH_TOKEN")
			return
		}
		key = k
	}
	addr := body.addr()
	c, err := jellyfin.New(addr, ownerDevice, key)
	if err != nil {
		jfErr(w, err)
		return
	}
	info, err := c.PublicInfo(ctx)
	if err == nil {
		_, err = c.Users(ctx) // proves the API key is accepted at the new address
	}
	if err != nil {
		var je *jellyfin.Error
		if errors.As(err, &je) && (je.Status == http.StatusUnauthorized || je.Status == http.StatusForbidden) {
			writeErr(w, http.StatusForbidden, jellyfin.CodeInvalidAuthToken) // the key is not accepted
			return
		}
		jfErr(w, err)
		return
	}
	if jf.ServerID != "" && info.ID != "" && info.ID != jf.ServerID {
		writeErr(w, http.StatusBadRequest, "SERVER_MISMATCH")
		return
	}
	if k := strings.TrimSpace(body.APIKey); k != "" {
		enc, err := a.box.Seal(k)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "unable to protect the key")
			return
		}
		jf.APIKeyEnc = enc
	}
	jf.Name, jf.Host, jf.URLBase, jf.UseSSL = info.ServerName, strings.TrimSpace(addr.Host), strings.Trim(addr.URLBase, "/"), addr.UseSSL
	jf.Port = addr.Port
	if jf.Port == 0 {
		jf.Port = 8096
	}
	if err := a.settings.SaveJellyfin(ctx, jf); err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to save")
		return
	}
	m, _ := a.settings.Main(ctx)
	writeJSON(w, http.StatusOK, jfView(jf, m.MediaServerType))
}

// jellyfinLibraries lists libraries. ?sync=true re-reads them from the server (keeping what was
// enabled); ?enable=id1,id2 sets exactly which are enabled.
func (a *authAPI) jellyfinLibraries(w http.ResponseWriter, r *http.Request) {
	c, jf, ok := a.apiClient(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	q := r.URL.Query()
	if q.Get("sync") == "true" || len(jf.Libraries) == 0 {
		libs, err := c.Libraries(ctx)
		if err != nil {
			jfErr(w, err)
			return
		}
		was := map[string]bool{}
		for _, l := range jf.Libraries {
			was[l.ID] = l.Enabled
		}
		jf.Libraries = make([]store.JellyfinLibrary, 0, len(libs))
		for _, l := range libs {
			jf.Libraries = append(jf.Libraries, store.JellyfinLibrary{ID: l.ID, Name: l.Name, Type: l.Type, Enabled: was[l.ID]})
		}
	}
	if q.Has("enable") {
		on := map[string]bool{}
		for _, id := range strings.Split(q.Get("enable"), ",") {
			if id = strings.TrimSpace(id); id != "" {
				on[id] = true
			}
		}
		for i := range jf.Libraries {
			jf.Libraries[i].Enabled = on[jf.Libraries[i].ID]
		}
	}
	if err := a.settings.SaveJellyfin(ctx, jf); err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to save")
		return
	}
	writeJSON(w, http.StatusOK, jf.Libraries)
}

// jellyfinUsers lists media-server accounts that have not been imported yet.
func (a *authAPI) jellyfinUsers(w http.ResponseWriter, r *http.Request) {
	c, _, ok := a.apiClient(w, r)
	if !ok {
		return
	}
	list, err := c.Users(r.Context())
	if err != nil {
		jfErr(w, err)
		return
	}
	out := []map[string]string{}
	for _, u := range list {
		if _, err := a.users.ByJellyfinID(r.Context(), u.ID); err == nil {
			continue
		}
		out = append(out, map[string]string{"id": u.ID, "username": u.Name})
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *authAPI) importJellyfin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs []string `json:"jellyfinUserIds"`
	}
	if !decode(w, r, &body) {
		return
	}
	if len(body.IDs) == 0 || len(body.IDs) > 500 {
		writeErr(w, http.StatusBadRequest, "choose between 1 and 500 users")
		return
	}
	c, _, ok := a.apiClient(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	m, err := a.settings.Main(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to read settings")
		return
	}
	list, err := c.Users(ctx)
	if err != nil {
		jfErr(w, err)
		return
	}
	want := map[string]bool{}
	for _, id := range body.IDs {
		want[id] = true
	}
	out := []userView{}
	for _, ju := range list {
		if !want[ju.ID] {
			continue
		}
		if _, err := a.users.ByJellyfinID(ctx, ju.ID); err == nil {
			continue // already imported
		}
		u, err := a.users.Create(ctx, store.User{
			Email: ju.Name, UserType: userTypeFor(m.MediaServerType), Permissions: m.DefaultPermissions,
			JellyfinUserID: ju.ID, JellyfinUsername: ju.Name,
			JellyfinDeviceID: base64.StdEncoding.EncodeToString([]byte(ownerDevice + "_" + ju.Name)),
		})
		if err != nil {
			a.log.Warn("importing a media-server user failed", "jellyfinUser", ju.Name, "err", err)
			continue
		}
		out = append(out, view(u))
	}
	writeJSON(w, http.StatusCreated, out)
}

// jellyfinLinks is GET /auth/jellyfin/links: where the sign-in page sends someone who forgot their media-server
// password. As in Seerr (JellyfinLogin) the link shows only when an outside address is set; the page is the custom
// Forgot Password URL, else the server's own (Emby's sits under "startup/").
func (a *authAPI) jellyfinLinks(w http.ResponseWriter, r *http.Request) {
	m, err := a.settings.Main(r.Context())
	jf, err2 := a.settings.Jellyfin(r.Context())
	if err != nil || err2 != nil || jf.ExternalURL == "" {
		writeJSON(w, http.StatusOK, map[string]string{"forgotPasswordUrl": ""})
		return
	}
	u := jf.ForgotPasswordURL
	if u == "" {
		u = strings.TrimRight(jf.ExternalURL, "/") + "/web/index.html#!/"
		if m.MediaServerType == store.MediaServerEmby {
			u += "startup/"
		}
		u += "forgotpassword.html"
	}
	writeJSON(w, http.StatusOK, map[string]string{"forgotPasswordUrl": u})
}

// avatarProxy is GET /avatarproxy/{id}: the profile picture a media-server user has on the server, passed on so the
// browser never talks to the media server (Seerr's avatarproxy). Only ids of users Castrarium knows are served; a
// user without a picture gets 404 and the page keeps the initials.
func (a *authAPI) avatarProxy(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	ctx := r.Context()
	if _, err := a.users.ByJellyfinID(ctx, id); err != nil {
		http.NotFound(w, r)
		return
	}
	m, err := a.settings.Main(ctx)
	jf, err2 := a.settings.Jellyfin(ctx)
	if err != nil || err2 != nil || !serverTypeOK(m.MediaServerType) || !jf.Configured() {
		http.NotFound(w, r)
		return
	}
	c, err := jellyfin.New(jellyfin.Addr{Host: jf.Host, Port: jf.Port, URLBase: jf.URLBase, UseSSL: jf.UseSSL}, "", "")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	body, ct, found, err := c.Avatar(ctx, id, m.MediaServerType == store.MediaServerEmby)
	if err != nil || !found {
		http.NotFound(w, r)
		return
	}
	sum := sha256.Sum256(body)
	etag := `"` + hex.EncodeToString(sum[:8]) + `"`
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	w.Header().Set("ETag", etag)
	_, _ = w.Write(body)
}
