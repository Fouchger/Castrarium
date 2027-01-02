// Parts of this file are a translation of Seerr (MIT), https://github.com/seerr-team/seerr: the Plex PIN and token
// sign-in and the rule for who may sign in (server/routes/auth.ts, server/api/plextv.ts).
// See THIRD_PARTY_LICENSES/seerr/NOTICE.md.

package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"castrarium/internal/auth"
	"castrarium/internal/plex"
	"castrarium/internal/store"
)

const (
	pinPrefix = "plexpin:"
	pinTTL    = 15 * time.Minute
	maxProbes = 16
)

func (a *authAPI) plexRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/auth/plex/pin", a.plexPinCreate)
	mux.HandleFunc("POST /api/v1/auth/plex/pin/{handle}/check", a.plexPinCheck)
	mux.HandleFunc("POST /api/v1/auth/plex", a.plexToken)

	mux.Handle("GET /api/v1/settings/plex", need(a.getPlex, auth.ManageSettings))
	mux.Handle("POST /api/v1/settings/plex", need(a.savePlex, auth.ManageSettings))
	mux.Handle("GET /api/v1/settings/plex/devices/servers", need(a.plexServers, auth.ManageSettings))
	mux.Handle("GET /api/v1/settings/plex/library", need(a.plexLibraries, auth.ManageSettings))
	mux.Handle("GET /api/v1/settings/plex/users", need(a.plexUsers, auth.ManageUsers))
	mux.Handle("POST /api/v1/user/import-from-plex", need(a.importPlex, auth.ManageUsers))
}

func (a *authAPI) tv(ctx context.Context) (*plex.TV, error) {
	id, err := a.settings.ClientID(ctx, func() string { t, _ := auth.RandomToken(18); return t })
	if err != nil {
		return nil, err
	}
	return plex.NewTV(id, a.plexTVURL), nil
}

// ---- PIN sign-in ------------------------------------------------------------------------

// plexPinCreate starts a sign-in. The PIN stays on the server, bound to a random handle that only
// this browser holds, so nobody else can collect the token that results from the user's approval.
func (a *authAPI) plexPinCreate(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	ip := "ip:" + clientIP(r, a.trustProxy()) + "|pin"
	if wait, blocked := a.probe.Blocked(ctx, ip); blocked {
		a.tooMany(w, wait)
		return
	}
	a.probe.Fail(ctx, ip)
	tv, err := a.tv(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to read settings")
		return
	}
	pin, err := tv.CreatePin(ctx)
	if err != nil {
		a.log.Error("creating a Plex PIN failed", "err", err)
		writeErr(w, http.StatusBadGateway, "CONNECTION_ERROR")
		return
	}
	handle, err := auth.RandomToken(24)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to start sign-in")
		return
	}
	b, _ := json.Marshal(pin)
	if err := a.rdb.Set(ctx, pinPrefix+handle, b, pinTTL).Err(); err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to start sign-in")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"handle": handle, "authUrl": tv.AuthURL(pin.Code), "expiresIn": int(pinTTL.Seconds())})
}

// plexPinCheck is polled by the browser while the Plex window is open. When the user has approved
// the PIN it signs them in, so the Plex token never reaches the browser.
func (a *authAPI) plexPinCheck(w http.ResponseWriter, r *http.Request) {
	if token, ok := a.plexPinApproved(w, r); ok {
		a.plexSignIn(w, r, token)
	}
}

// plexPinApproved answers the poll of a PIN: it returns the Plex token once the person has approved the PIN. While the
// PIN is pending, expired or unknown it has already written the answer and returns false.
func (a *authAPI) plexPinApproved(w http.ResponseWriter, r *http.Request) (string, bool) {
	ctx := r.Context()
	handle := r.PathValue("handle")
	if len(handle) < 20 || len(handle) > 64 {
		writeErr(w, http.StatusNotFound, "PIN_EXPIRED")
		return "", false
	}
	ip := "ip:" + clientIP(r, a.trustProxy()) + "|poll"
	pollLimit := a.poll
	if wait, blocked := pollLimit.Blocked(ctx, ip); blocked {
		a.tooMany(w, wait)
		return "", false
	}
	pollLimit.Fail(ctx, ip) // every poll counts
	raw, err := a.rdb.Get(ctx, pinPrefix+handle).Bytes()
	var pin plex.Pin
	if err != nil || json.Unmarshal(raw, &pin) != nil {
		writeErr(w, http.StatusNotFound, "PIN_EXPIRED")
		return "", false
	}
	tv, err := a.tv(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to read settings")
		return "", false
	}
	token, expired, err := tv.PinToken(ctx, pin.ID, pin.Code)
	switch {
	case expired:
		a.rdb.Del(ctx, pinPrefix+handle)
		writeErr(w, http.StatusNotFound, "PIN_EXPIRED")
		return "", false
	case err != nil:
		writeErr(w, http.StatusBadGateway, "CONNECTION_ERROR")
		return "", false
	case token == "":
		writeJSON(w, http.StatusOK, map[string]bool{"authenticated": false})
		return "", false
	}
	a.rdb.Del(ctx, pinPrefix+handle) // a PIN is used once
	return token, true
}

// plexToken signs in with a Plex token the caller already has (Seerr's API).
func (a *authAPI) plexToken(w http.ResponseWriter, r *http.Request) {
	var body struct {
		AuthToken string `json:"authToken"`
	}
	if !decode(w, r, &body) {
		return
	}
	if !plex.ValidToken(body.AuthToken) {
		writeErr(w, http.StatusBadRequest, "INVALID_TOKEN")
		return
	}
	a.plexSignIn(w, r, body.AuthToken)
}

// ---- sign-in rules (design section 2.1) -------------------------------------------------

func plexUserType() int { return store.UserTypePlex }

func (a *authAPI) plexSignIn(w http.ResponseWriter, r *http.Request, token string) {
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
		writeErr(w, http.StatusForbidden, "SETUP_CLOSED")
		return
	}
	if !setup && (!m.MediaServerLogin || m.MediaServerType != store.MediaServerPlex) {
		writeErr(w, http.StatusForbidden, "MEDIA_SERVER_LOGIN_DISABLED")
		return
	}
	ip := "ip:" + clientIP(r, a.trustProxy())
	if wait, blocked := a.login.Blocked(ctx, ip); blocked {
		a.tooMany(w, wait)
		return
	}
	tv, err := a.tv(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to read settings")
		return
	}
	acct, err := tv.Account(ctx, token)
	if err != nil {
		if errors.Is(err, plex.ErrInvalidToken) {
			a.login.Fail(ctx, ip)
			a.log.Warn("Plex sign-in refused: token not accepted", "ip", clientIP(r, a.trustProxy()))
			writeErr(w, http.StatusForbidden, "INVALID_TOKEN")
			return
		}
		a.log.Error("Plex account lookup failed", "err", err)
		writeErr(w, http.StatusBadGateway, "CONNECTION_ERROR")
		return
	}
	enc, err := a.box.Seal(token)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to protect the token")
		return
	}
	log := a.log.With("ip", clientIP(r, a.trustProxy()), "plexId", acct.ID, "plexUser", acct.Username)

	if setup {
		if ok, _ := a.rdb.SetNX(ctx, setupLock, "1", time.Minute).Result(); !ok {
			writeErr(w, http.StatusConflict, "SETUP_IN_PROGRESS")
			return
		}
		defer a.rdb.Del(context.WithoutCancel(ctx), setupLock)
		owner, err := a.users.BecomeOwner(ctx, store.User{
			Email: acct.Email, UserType: plexUserType(), Permissions: int64(auth.Admin), Avatar: acct.Thumb,
			PlexID: acct.ID, PlexUsername: acct.Username, PlexToken: enc,
		}, func(e store.User) bool { return e.PlexID == acct.ID || (e.PlexID == 0 && e.Email == acct.Email) })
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
		m.MediaServerType = store.MediaServerPlex
		if err := a.settings.SaveMain(ctx, m); err != nil {
			writeErr(w, http.StatusInternalServerError, "unable to save the settings")
			return
		}
		log.Info("owner created from a Plex account")
		a.startSession(w, r, owner)
		return
	}

	owner, err := a.users.ByID(ctx, store.OwnerID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to look up the owner")
		return
	}
	existing, findErr := a.users.ByPlexOrEmail(ctx, acct.ID, acct.Email)
	if findErr != nil && !errors.Is(findErr, store.ErrNotFound) {
		writeErr(w, http.StatusInternalServerError, "unable to look up the user")
		return
	}
	found := findErr == nil
	if found && existing.PlexID != 0 && existing.PlexID != acct.ID {
		// Same email, different Plex account: the address changed hands. Do not merge them.
		log.Warn("Plex sign-in refused: the email belongs to another Plex account")
		writeErr(w, http.StatusForbidden, "ACCESS_DENIED")
		return
	}
	if !a.plexHasAccess(ctx, tv, owner, acct) {
		log.Warn("Plex sign-in refused: no access to the server")
		writeErr(w, http.StatusForbidden, "ACCESS_DENIED")
		return
	}
	var u store.User
	switch {
	case found:
		if err := a.users.UpdatePlex(ctx, existing.ID, acct.ID, acct.Email, acct.Username, acct.Thumb, enc); err != nil {
			if errors.Is(err, store.ErrEmailTaken) {
				writeErr(w, http.StatusConflict, "EMAIL_IN_USE")
				return
			}
			writeErr(w, http.StatusInternalServerError, "unable to update the user")
			return
		}
		u, _ = a.users.ByID(ctx, existing.ID)
	case !m.NewMediaServerLogin:
		log.Warn("Plex sign-in refused: user was not imported")
		writeErr(w, http.StatusForbidden, "ACCESS_DENIED")
		return
	default:
		u, err = a.users.Create(ctx, store.User{
			Email: acct.Email, UserType: plexUserType(), Permissions: m.DefaultPermissions, Avatar: acct.Thumb,
			PlexID: acct.ID, PlexUsername: acct.Username, PlexToken: enc,
		})
		if errors.Is(err, store.ErrEmailTaken) {
			writeErr(w, http.StatusConflict, "EMAIL_IN_USE")
			return
		}
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "unable to create the user")
			return
		}
		log.Info("user created from a Plex sign-in", "user", u.ID)
	}
	a.startSession(w, r, u)
}

// plexHasAccess applies Seerr's rule: the owner's own account, the owner's email before it has a
// Plex id, or a user the owner shared the configured server with.
func (a *authAPI) plexHasAccess(ctx context.Context, tv *plex.TV, owner store.User, acct plex.Account) bool {
	if acct.ID == owner.PlexID || (owner.PlexID == 0 && acct.Email != "" && acct.Email == owner.Email) {
		return true
	}
	cfg, err := a.settings.Plex(ctx)
	if err != nil || !cfg.Configured() {
		return false
	}
	ownerToken, err := a.box.Open(owner.PlexToken)
	if err != nil || ownerToken == "" {
		return false
	}
	shared, err := tv.SharedUsers(ctx, ownerToken)
	if err != nil {
		a.log.Error("Plex shared-user lookup failed", "err", err)
		return false
	}
	return plex.HasAccess(shared, acct.ID, cfg.MachineID)
}

// ---- settings ---------------------------------------------------------------------------

func plexView(p store.Plex) map[string]any {
	return map[string]any{"name": p.Name, "machineId": p.MachineID, "ip": p.Host, "port": p.Port, "useSsl": p.UseSSL, "webAppUrl": p.WebAppURL, "libraries": p.Libraries}
}

func (a *authAPI) getPlex(w http.ResponseWriter, r *http.Request) {
	p, err := a.settings.Plex(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to read settings")
		return
	}
	writeJSON(w, http.StatusOK, plexView(p))
}

// ownerToken returns the owner's Plex token, which all server-level calls use.
func (a *authAPI) ownerToken(w http.ResponseWriter, r *http.Request) (string, bool) {
	if !a.needBox(w) {
		return "", false
	}
	owner, err := a.users.ByID(r.Context(), store.OwnerID)
	if err != nil || owner.PlexToken == "" {
		writeErr(w, http.StatusConflict, "the owner has no Plex account linked")
		return "", false
	}
	tok, err := a.box.Open(owner.PlexToken)
	if err != nil || tok == "" {
		writeErr(w, http.StatusInternalServerError, "the stored Plex token cannot be read")
		return "", false
	}
	return tok, true
}

// plexServers lists the servers the owner's account owns and tests each connection.
func (a *authAPI) plexServers(w http.ResponseWriter, r *http.Request) {
	token, ok := a.ownerToken(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	tv, err := a.tv(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to read settings")
		return
	}
	servers, err := tv.OwnedServers(ctx, token)
	if err != nil {
		a.log.Error("Plex server list failed", "err", err)
		writeErr(w, http.StatusBadGateway, "CONNECTION_ERROR")
		return
	}
	// As Seerr does: a connection whose URI names a host other than its address (a plex.direct name)
	// is listed twice, the secure host name and the plain address over http.
	for si := range servers {
		var extra []plex.Connection
		for ci := range servers[si].Connection {
			c := &servers[si].Connection[ci]
			if u, err := url.Parse(c.URI); err == nil && u.Hostname() != "" && u.Hostname() != c.Address {
				secure := *c
				secure.Address = u.Hostname()
				extra = append(extra, secure)
				c.Protocol = "http"
			}
		}
		servers[si].Connection = append(servers[si].Connection, extra...)
	}
	clientID, _ := a.settings.ClientID(ctx, func() string { t, _ := auth.RandomToken(18); return t })
	var wg sync.WaitGroup
	probes := 0
	for si := range servers {
		for ci := range servers[si].Connection {
			c := &servers[si].Connection[ci]
			addr := connectionAddr(*c)
			if probes >= maxProbes {
				c.Status, c.Message = 0, "not tested"
				continue
			}
			probes++
			wg.Add(1)
			go func() {
				defer wg.Done()
				pms, err := plex.NewPMS(addr, clientID, token)
				if err == nil {
					_, err = pms.Status(ctx)
				}
				if err != nil {
					c.Status, c.Message = 500, "unreachable"
					return
				}
				c.Status, c.Message = 200, "OK"
			}()
		}
	}
	wg.Wait()
	writeJSON(w, http.StatusOK, servers)
}

// connectionAddr turns a plex.tv connection into an address to test. Secure connections use the
// host name of the URI (a *.plex.direct name that matches the certificate), plain ones the address.
func connectionAddr(c plex.Connection) plex.Addr {
	return plex.Addr{Host: c.Address, Port: c.Port, UseSSL: c.Protocol == "https"}
}

func (a *authAPI) savePlex(w http.ResponseWriter, r *http.Request) {
	var in struct {
		plex.Addr
		WebAppURL string `json:"webAppUrl"`
	}
	if !decode(w, r, &in) {
		return
	}
	body := in.Addr
	if body.Port < 0 || body.Port > 65535 { // 0 means the default, 32400
		writeErr(w, http.StatusBadRequest, "INVALID_PORT")
		return
	}
	if in.WebAppURL != "" {
		if u, err := url.Parse(in.WebAppURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			writeErr(w, http.StatusBadRequest, "INVALID_URL")
			return
		}
	}
	token, ok := a.ownerToken(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	clientID, _ := a.settings.ClientID(ctx, func() string { t, _ := auth.RandomToken(18); return t })
	pms, err := plex.NewPMS(body, clientID, token)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "INVALID_URL")
		return
	}
	id, err := pms.Status(ctx)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "CONNECTION_ERROR")
		return
	}
	tv, err := a.tv(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to read settings")
		return
	}
	owned, err := tv.OwnedServers(ctx, token)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "CONNECTION_ERROR")
		return
	}
	isOwned := false
	for _, s := range owned {
		if s.MachineID == id.MachineID {
			isOwned = true
		}
	}
	if !isOwned {
		writeErr(w, http.StatusForbidden, "NOT_OWNED") // the owner may only choose a server their account owns
		return
	}
	cur, _ := a.settings.Plex(ctx)
	p := store.Plex{Name: id.Name, MachineID: id.MachineID, Host: strings.TrimSpace(body.Host), Port: body.Port, UseSSL: body.UseSSL, WebAppURL: strings.TrimSpace(in.WebAppURL), Libraries: []store.JellyfinLibrary{}}
	if p.Port == 0 {
		p.Port = 32400
	}
	if cur.MachineID == id.MachineID {
		p.Libraries = cur.Libraries // same server: keep the library choices
	}
	if in.WebAppURL != "" {
		p.WebAppURL = strings.TrimRight(p.WebAppURL, "/")
	}
	if err := a.settings.SavePlex(ctx, p); err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to save")
		return
	}
	writeJSON(w, http.StatusOK, plexView(p))
}

func (a *authAPI) plexClient(w http.ResponseWriter, r *http.Request) (*plex.PMS, store.Plex, string, bool) {
	token, ok := a.ownerToken(w, r)
	if !ok {
		return nil, store.Plex{}, "", false
	}
	ctx := r.Context()
	cfg, err := a.settings.Plex(ctx)
	if err != nil || !cfg.Configured() {
		writeErr(w, http.StatusNotFound, "no Plex server is configured")
		return nil, cfg, "", false
	}
	clientID, _ := a.settings.ClientID(ctx, func() string { t, _ := auth.RandomToken(18); return t })
	pms, err := plex.NewPMS(plex.Addr{Host: cfg.Host, Port: cfg.Port, UseSSL: cfg.UseSSL}, clientID, token)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "INVALID_URL")
		return nil, cfg, "", false
	}
	return pms, cfg, token, true
}

func (a *authAPI) plexLibraries(w http.ResponseWriter, r *http.Request) {
	pms, cfg, _, ok := a.plexClient(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	q := r.URL.Query()
	if q.Get("sync") == "true" || len(cfg.Libraries) == 0 {
		libs, err := pms.Libraries(ctx)
		if err != nil {
			writeErr(w, http.StatusBadGateway, "CONNECTION_ERROR")
			return
		}
		was := map[string]bool{}
		for _, l := range cfg.Libraries {
			was[l.ID] = l.Enabled
		}
		cfg.Libraries = make([]store.JellyfinLibrary, 0, len(libs))
		for _, l := range libs {
			cfg.Libraries = append(cfg.Libraries, store.JellyfinLibrary{ID: l.ID, Name: l.Name, Type: l.Type, Enabled: was[l.ID]})
		}
	}
	if q.Has("enable") {
		on := map[string]bool{}
		for _, id := range strings.Split(q.Get("enable"), ",") {
			if id = strings.TrimSpace(id); id != "" {
				on[id] = true
			}
		}
		for i := range cfg.Libraries {
			cfg.Libraries[i].Enabled = on[cfg.Libraries[i].ID]
		}
	}
	if err := a.settings.SavePlex(ctx, cfg); err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to save")
		return
	}
	writeJSON(w, http.StatusOK, cfg.Libraries)
}

// plexFriends lists all the owner's Plex friends (the shared users) and the configured server, as Seerr's import and
// Sync read them: the dialog offers every friend who is not here yet, and Sync refreshes every friend who is.
func (a *authAPI) plexFriends(w http.ResponseWriter, r *http.Request) ([]plex.SharedUser, store.Plex, bool) {
	token, ok := a.ownerToken(w, r)
	if !ok {
		return nil, store.Plex{}, false
	}
	ctx := r.Context()
	cfg, err := a.settings.Plex(ctx)
	if err != nil || !cfg.Configured() {
		writeErr(w, http.StatusNotFound, "no Plex server is configured")
		return nil, store.Plex{}, false
	}
	tv, err := a.tv(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to read settings")
		return nil, store.Plex{}, false
	}
	all, err := tv.SharedUsers(ctx, token)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "CONNECTION_ERROR")
		return nil, store.Plex{}, false
	}
	friends := []plex.SharedUser{}
	for _, u := range all {
		if u.Email != "" {
			friends = append(friends, u)
		}
	}
	return friends, cfg, true
}

func (a *authAPI) plexUsers(w http.ResponseWriter, r *http.Request) {
	list, _, ok := a.plexFriends(w, r)
	if !ok {
		return
	}
	out := []map[string]any{}
	for _, u := range list {
		if _, err := a.users.ByPlexOrEmail(r.Context(), u.ID, u.Email); err == nil {
			continue // already here, by Plex id or by email, as Seerr matches them
		}
		out = append(out, map[string]any{"id": u.ID, "username": u.Username, "email": u.Email})
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *authAPI) importPlex(w http.ResponseWriter, r *http.Request) {
	// As in Seerr: an empty list imports nobody and still refreshes the Plex users who already exist (the Sync button
	// of the dialog), and the answer says how many users were created and how many were refreshed.
	var body struct {
		IDs []int64 `json:"plexIds"`
	}
	if !decode(w, r, &body) {
		return
	}
	if len(body.IDs) > 500 {
		writeErr(w, http.StatusBadRequest, "choose at most 500 users")
		return
	}
	list, cfg, ok := a.plexFriends(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	m, err := a.settings.Main(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to read settings")
		return
	}
	want := map[int64]bool{}
	for _, id := range body.IDs {
		want[id] = true
	}
	out, refreshed := []userView{}, 0
	for _, su := range list {
		if su.Email == "" {
			continue
		}
		thumb := ""
		if u, err := url.Parse(su.Thumb); err == nil && u.Scheme == "https" && u.Host != "" {
			thumb = su.Thumb
		}
		if have, err := a.users.ByPlexOrEmail(ctx, su.ID, su.Email); err == nil {
			// Someone who is already here: their avatar, email and Plex username are brought up to date, and a local
			// account with the same email becomes a Plex account.
			if err := a.users.RefreshPlex(ctx, have.ID, su.ID, su.Email, su.Username, thumb); err != nil {
				a.log.Warn("refreshing a Plex user failed", "plexId", su.ID, "err", err)
				continue
			}
			refreshed++
			continue
		}
		// Only someone who is chosen and who may use the server is created (Seerr checks the access per user).
		if !want[su.ID] || !plex.HasAccess(list, su.ID, cfg.MachineID) {
			continue
		}
		u, err := a.users.Create(ctx, store.User{
			Email: su.Email, UserType: plexUserType(), Permissions: m.DefaultPermissions, Avatar: thumb,
			PlexID: su.ID, PlexUsername: su.Username,
		})
		if err != nil {
			a.log.Warn("importing a Plex user failed", "plexId", su.ID, "err", err)
			continue
		}
		out = append(out, view(u))
	}
	writeJSON(w, http.StatusCreated, map[string]any{"createdUsers": out, "refreshedUsers": refreshed})
}
