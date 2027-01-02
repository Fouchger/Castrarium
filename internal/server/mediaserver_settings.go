package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"castrarium/internal/auth"
	"castrarium/internal/jellyfin"
	"castrarium/internal/store"
)

// Settings pages of the media server that setup does not have: the Jellyfin or Emby sign-in renewed later, and
// the optional Tautulli connection of Plex (Seerr: Settings > Plex > Tautulli). Secrets are only ever written.

func (a *authAPI) mediaSettingsRoutes(mux *http.ServeMux) {
	mux.Handle("GET /api/v1/settings/tautulli", need(a.getTautulli, auth.ManageSettings))
	mux.Handle("POST /api/v1/settings/tautulli", need(a.saveTautulli, auth.ManageSettings))
	mux.Handle("DELETE /api/v1/settings/tautulli", need(a.deleteTautulli, auth.ManageSettings))
}

// cleanHTTPURL trims an optional http(s) address. Empty stays empty (the field is cleared). Only a link to a page
// (loose) may carry a query or a fragment, as a Jellyfin forgot-password link does (.../web/#/forgotpassword).
func cleanHTTPURL(s string, loose bool) (string, bool) {
	s = strings.TrimRight(strings.TrimSpace(s), "/")
	if s == "" {
		return "", true
	}
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || (!loose && (u.RawQuery != "" || u.Fragment != "")) || len(s) > 512 {
		return "", false
	}
	return s, true
}

// jellyfinResignin signs the administrator in again at the stored address and keeps a fresh API key. The server
// must be the one that is stored (same server id) and the account must be an administrator there.
func (a *authAPI) jellyfinResignin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !decode(w, r, &body) {
		return
	}
	if !a.needBox(w) {
		return
	}
	ctx := r.Context()
	m, err1 := a.settings.Main(ctx)
	jf, err2 := a.settings.Jellyfin(ctx)
	if err1 != nil || err2 != nil {
		writeErr(w, http.StatusInternalServerError, "unable to read settings")
		return
	}
	if !serverTypeOK(m.MediaServerType) || !jf.Configured() {
		writeErr(w, http.StatusNotFound, "no Jellyfin or Emby server is configured")
		return
	}
	body.Username = strings.TrimSpace(body.Username)
	if body.Username == "" || len(body.Username) > 100 || len(body.Password) > 512 {
		writeErr(w, http.StatusBadRequest, "a username is required")
		return
	}
	ip, ident := "ip:"+clientIP(r, a.trustProxy()), idKey("jf:"+body.Username)
	if wait, blocked := a.login.Blocked(ctx, ip, ident); blocked {
		a.tooMany(w, wait)
		return
	}
	addr := jellyfin.Addr{Host: jf.Host, Port: jf.Port, URLBase: jf.URLBase, UseSSL: jf.UseSSL}
	c, err := jellyfin.New(addr, ownerDevice, "")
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
	if !acct.User.Policy.IsAdministrator {
		writeErr(w, http.StatusForbidden, jellyfin.CodeNotAdmin)
		return
	}
	if jf.ServerID != "" && acct.User.ServerID != "" && acct.User.ServerID != jf.ServerID {
		writeErr(w, http.StatusBadRequest, "SERVER_MISMATCH")
		return
	}
	authed, err := jellyfin.New(addr, ownerDevice, acct.AccessToken)
	if err != nil {
		jfErr(w, err)
		return
	}
	key, err := authed.CreateAPIKey(ctx, appKeyName)
	if err != nil {
		jfErr(w, err)
		return
	}
	enc, err := a.box.Seal(key)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to protect the key")
		return
	}
	jf.APIKeyEnc = enc
	if err := a.settings.SaveJellyfin(ctx, jf); err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to save")
		return
	}
	by := int64(0)
	if id := identityOf(r); id != nil {
		by = id.User.ID
	}
	a.log.Info("media-server API key renewed", "user", by, "jellyfinUser", acct.User.Name)
	writeJSON(w, http.StatusOK, jfView(jf, m.MediaServerType))
}

// ---- Tautulli ---------------------------------------------------------------------------

func tautulliView(t store.Tautulli) map[string]any {
	return map[string]any{"hostname": t.Host, "port": t.Port, "useSsl": t.UseSSL, "urlBase": t.URLBase,
		"externalUrl": t.ExternalURL, "apiKeySet": t.APIKeyEnc != ""}
}

func (a *authAPI) getTautulli(w http.ResponseWriter, r *http.Request) {
	t, err := a.settings.Tautulli(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to read settings")
		return
	}
	writeJSON(w, http.StatusOK, tautulliView(t))
}

func (a *authAPI) deleteTautulli(w http.ResponseWriter, r *http.Request) {
	if err := a.settings.SaveTautulli(r.Context(), store.Tautulli{Port: 8181}); err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to save")
		return
	}
	writeJSON(w, http.StatusOK, tautulliView(store.Tautulli{Port: 8181}))
}

func (a *authAPI) saveTautulli(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Hostname    string `json:"hostname"`
		Port        int    `json:"port"`
		UseSSL      bool   `json:"useSsl"`
		URLBase     string `json:"urlBase"`
		ExternalURL string `json:"externalUrl"`
		APIKey      string `json:"apiKey"` // write-only; empty keeps the stored key
	}
	if !decode(w, r, &body) {
		return
	}
	if !a.needBox(w) {
		return
	}
	ctx := r.Context()
	cur, err := a.settings.Tautulli(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to read settings")
		return
	}
	host := strings.TrimSpace(body.Hostname)
	base := strings.TrimSpace(body.URLBase)
	if host == "" || len(host) > 253 || strings.ContainsAny(host, " /\\?#@") {
		writeErr(w, http.StatusBadRequest, "INVALID_URL")
		return
	}
	if body.Port < 1 || body.Port > 65535 {
		writeErr(w, http.StatusBadRequest, "INVALID_PORT")
		return
	}
	if base != "" && (base[0] != '/' || strings.HasSuffix(base, "/") || len(base) > 100 || strings.ContainsAny(base, " ?#")) {
		writeErr(w, http.StatusBadRequest, "INVALID_URL")
		return
	}
	ext, ok := cleanHTTPURL(body.ExternalURL, false)
	if !ok {
		writeErr(w, http.StatusBadRequest, "INVALID_URL")
		return
	}
	key := strings.TrimSpace(body.APIKey)
	if key == "" {
		key, _ = a.box.Open(cur.APIKeyEnc)
	}
	if key == "" || len(key) > 256 || strings.ContainsAny(key, " \r\n\t&#?") {
		writeErr(w, http.StatusBadRequest, "INVALID_AUTH_TOKEN")
		return
	}
	t := store.Tautulli{Host: host, Port: body.Port, UseSSL: body.UseSSL, URLBase: base, ExternalURL: ext}
	if code := tautulliCheck(ctx, t, key); code != "" {
		status := http.StatusBadGateway
		if code == "INVALID_AUTH_TOKEN" {
			status = http.StatusForbidden
		}
		writeErr(w, status, code)
		return
	}
	if t.APIKeyEnc, err = a.box.Seal(key); err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to protect the key")
		return
	}
	if err := a.settings.SaveTautulli(ctx, t); err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to save")
		return
	}
	writeJSON(w, http.StatusOK, tautulliView(t))
}

// tautulliCheck asks the Tautulli server who it is. It returns "" when the server answered and accepted the key,
// else CONNECTION_ERROR or INVALID_AUTH_TOKEN.
func tautulliCheck(ctx context.Context, t store.Tautulli, key string) string {
	scheme := "http"
	if t.UseSSL {
		scheme = "https"
	}
	u := url.URL{Scheme: scheme, Host: t.Host + ":" + strconv.Itoa(t.Port), Path: t.URLBase + "/api/v2"}
	q := url.Values{"apikey": {key}, "cmd": {"get_server_info"}}
	u.RawQuery = q.Encode()
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return "CONNECTION_ERROR"
	}
	cl := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := cl.Do(req)
	if err != nil {
		return "CONNECTION_ERROR"
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden {
		return "INVALID_AUTH_TOKEN"
	}
	if res.StatusCode != http.StatusOK {
		return "CONNECTION_ERROR"
	}
	var out struct {
		Response struct {
			Result  string `json:"result"`
			Message string `json:"message"`
		} `json:"response"`
	}
	b, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if json.Unmarshal(b, &out) != nil {
		return "CONNECTION_ERROR"
	}
	if out.Response.Result != "success" {
		if strings.Contains(strings.ToLower(out.Response.Message), "apikey") || strings.Contains(strings.ToLower(out.Response.Message), "api key") {
			return "INVALID_AUTH_TOKEN"
		}
		return "CONNECTION_ERROR"
	}
	return ""
}


