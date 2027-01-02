package server

import (
	"errors"
	"net/http"
	"strings"

	"castrarium/internal/jellyfin"
	"castrarium/internal/plex"
	"castrarium/internal/store"
)

// Link Account (Seerr's Profile > Linked Accounts): a local user ties a Plex, Jellyfin or Emby account to their own
// Castrarium account. Only the person themselves may do it, the media server has to be the one Castrarium is set up
// with, and an account that another user already holds is refused (422), as in Seerr.

const errAlreadyLinked = "ALREADY_LINKED"

func (a *authAPI) linkRoutes(mux *http.ServeMux) {
	mux.Handle("POST /api/v1/user/{id}/settings/linked-accounts/plex", need(a.linkPlex))
	mux.Handle("POST /api/v1/user/{id}/settings/linked-accounts/plex/pin", need(a.linkPlexPin))
	mux.Handle("POST /api/v1/user/{id}/settings/linked-accounts/plex/pin/{handle}/check", need(a.linkPlexPinCheck))
	mux.Handle("POST /api/v1/user/{id}/settings/linked-accounts/jellyfin", need(a.linkJellyfin))
}

// linkTarget is the person whose account is being linked: the caller, with no account linked yet.
func (a *authAPI) linkTarget(w http.ResponseWriter, r *http.Request) (store.User, store.Main, bool) {
	u, ok := a.target(w, r)
	if !ok {
		return u, store.Main{}, false
	}
	if !isSelf(r, u) {
		writeErr(w, http.StatusForbidden, "You do not have permission to modify this user's linked accounts.")
		return u, store.Main{}, false
	}
	if u.PlexID != 0 || u.JellyfinUserID != "" {
		writeErr(w, http.StatusConflict, errAlreadyLinked)
		return u, store.Main{}, false
	}
	m, err := a.settings.Main(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to read settings")
		return u, m, false
	}
	return u, m, true
}

func (a *authAPI) linkPlexPin(w http.ResponseWriter, r *http.Request) {
	if _, m, ok := a.linkTarget(w, r); ok {
		if m.MediaServerType != store.MediaServerPlex {
			writeErr(w, http.StatusBadRequest, "NOT_CONFIGURED")
			return
		}
		a.plexPinCreate(w, r)
	}
}

func (a *authAPI) linkPlexPinCheck(w http.ResponseWriter, r *http.Request) {
	u, m, ok := a.linkTarget(w, r)
	if !ok {
		return
	}
	if m.MediaServerType != store.MediaServerPlex {
		writeErr(w, http.StatusBadRequest, "NOT_CONFIGURED")
		return
	}
	if token, ok := a.plexPinApproved(w, r); ok {
		a.finishPlexLink(w, r, u, token)
	}
}

// linkPlex links with a Plex token the caller already has (Seerr's API).
func (a *authAPI) linkPlex(w http.ResponseWriter, r *http.Request) {
	u, m, ok := a.linkTarget(w, r)
	if !ok {
		return
	}
	var body struct {
		AuthToken string `json:"authToken"`
	}
	if !decode(w, r, &body) {
		return
	}
	if m.MediaServerType != store.MediaServerPlex {
		writeErr(w, http.StatusBadRequest, "NOT_CONFIGURED")
		return
	}
	if !plex.ValidToken(body.AuthToken) {
		writeErr(w, http.StatusBadRequest, "INVALID_TOKEN")
		return
	}
	a.finishPlexLink(w, r, u, body.AuthToken)
}

func (a *authAPI) finishPlexLink(w http.ResponseWriter, r *http.Request, u store.User, token string) {
	if !a.needBox(w) {
		return
	}
	ctx := r.Context()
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
			writeErr(w, http.StatusForbidden, "INVALID_TOKEN")
			return
		}
		a.log.Error("Plex account lookup failed", "err", err)
		writeErr(w, http.StatusBadGateway, "CONNECTION_ERROR")
		return
	}
	if other, err := a.users.ByPlexID(ctx, acct.ID); err == nil && other.ID != u.ID {
		writeErr(w, http.StatusUnprocessableEntity, errAlreadyLinked)
		return
	}
	enc, err := a.box.Seal(token)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to protect the token")
		return
	}
	if err := a.users.LinkPlex(ctx, u.ID, acct.ID, acct.Username, acct.Thumb, enc); err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to link the account")
		return
	}
	a.linkedView(w, r, u.ID)
}

// linkJellyfin links a Jellyfin or Emby account by the name and password the person uses there; the password is
// checked by the media server and kept nowhere.
func (a *authAPI) linkJellyfin(w http.ResponseWriter, r *http.Request) {
	u, m, ok := a.linkTarget(w, r)
	if !ok {
		return
	}
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !decode(w, r, &body) {
		return
	}
	if !serverTypeOK(m.MediaServerType) {
		writeErr(w, http.StatusBadRequest, "NOT_CONFIGURED")
		return
	}
	if !a.needBox(w) {
		return
	}
	body.Username = strings.TrimSpace(body.Username)
	if body.Username == "" || len(body.Username) > 100 || len(body.Password) > 512 {
		writeErr(w, http.StatusBadRequest, "a username is required")
		return
	}
	ctx := r.Context()
	jf, err := a.settings.Jellyfin(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to read settings")
		return
	}
	ip, ident := "ip:"+clientIP(r, a.trustProxy()), idKey("jf:"+body.Username)
	if wait, blocked := a.login.Blocked(ctx, ip, ident); blocked {
		a.tooMany(w, wait)
		return
	}
	device := a.deviceFor(ctx, body.Username)
	c, err := jellyfin.New(jellyfin.Addr{Host: jf.Host, Port: jf.Port, URLBase: jf.URLBase, UseSSL: jf.UseSSL}, device, "")
	if err != nil {
		jfErr(w, err)
		return
	}
	acct, err := c.Login(ctx, body.Username, body.Password, clientIP(r, a.trustProxy()))
	if err != nil {
		if jellyfin.ErrorCode(err) == jellyfin.CodeInvalidCredentials {
			a.login.Fail(ctx, ip, ident)
		}
		jfErr(w, err)
		return
	}
	a.login.Reset(ctx, ident)
	if other, err := a.users.ByJellyfinID(ctx, acct.User.ID); err == nil && other.ID != u.ID {
		writeErr(w, http.StatusUnprocessableEntity, errAlreadyLinked)
		return
	}
	enc, err := a.box.Seal(acct.AccessToken)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to protect the token")
		return
	}
	if err := a.users.LinkJellyfin(ctx, u.ID, acct.User.ID, acct.User.Name, device, enc, userTypeFor(m.MediaServerType)); err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to link the account")
		return
	}
	a.linkedView(w, r, u.ID)
}

func (a *authAPI) linkedView(w http.ResponseWriter, r *http.Request, id int64) {
	u, err := a.users.ByID(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to read the user")
		return
	}
	writeJSON(w, http.StatusOK, view(u))
}
