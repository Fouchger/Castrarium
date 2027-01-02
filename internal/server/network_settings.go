package server

import (
	"context"
	"net/http"
	"strings"

	"castrarium/internal/auth"
	"castrarium/internal/netcfg"
	"castrarium/internal/store"
)

// Settings > Network (Seerr has the same page): proxy support, CSRF protection, IPv4-first, DNS cache, API request timeout and the
// HTTP(S) proxy for outgoing requests. Changes apply at once. The proxy password is only ever written, never sent back.
// Where an environment variable exists (CASTRARIUM_TRUST_PROXY) the variable wins and the page says so.

func (a *authAPI) networkRoutes(mux *http.ServeMux) {
	mux.Handle("GET /api/v1/settings/network", need(a.getNetwork, auth.ManageSettings))
	mux.Handle("POST /api/v1/settings/network", need(a.saveNetwork, auth.ManageSettings))
}

// trustProxy reports whether X-Forwarded-For is believed: the environment variable or the setting.
func (a *authAPI) trustProxy() bool { return a.trust || a.trustSet.Load() }

// applyNetwork puts saved settings to work: the outgoing clients, the trust-proxy and CSRF switches.
func (a *authAPI) applyNetwork(n store.Network) {
	a.trustSet.Store(n.TrustProxy)
	a.csrfOn.Store(n.CSRFProtection)
	pw := ""
	if n.ProxyPassEnc != "" && a.box != nil {
		pw, _ = a.box.Open(n.ProxyPassEnc)
	}
	netcfg.Set(netcfg.Config{
		Proxy: netcfg.Proxy{Enabled: n.ProxyEnabled, Host: n.ProxyHost, Port: n.ProxyPort, SSL: n.ProxySSL, User: n.ProxyUser,
			Password: pw, Bypass: n.ProxyBypass, BypassLocal: n.ProxyBypassHome},
		ForceIPv4: n.ForceIPv4First, DNSCache: n.DNSCache, MinTTLms: n.DNSMinTTL, MaxTTLms: n.DNSMaxTTL, TimeoutMs: n.APIRequestMs,
	})
}

// loadNetwork applies the saved settings at start-up.
func (a *authAPI) loadNetwork(ctx context.Context) {
	if a.settings == nil {
		return
	}
	if n, err := a.settings.Network(ctx); err == nil {
		a.applyNetwork(n)
	}
}

func (a *authAPI) networkView(n store.Network) map[string]any {
	return map[string]any{
		"trustProxy": n.TrustProxy || a.trust, "trustProxyFromEnv": a.trust, "csrfProtection": n.CSRFProtection, "forceIpv4First": n.ForceIPv4First,
		"dnsCache":          map[string]any{"enabled": n.DNSCache, "forceMinTtl": n.DNSMinTTL, "forceMaxTtl": n.DNSMaxTTL},
		"apiRequestTimeout": n.APIRequestMs,
		"proxy": map[string]any{"enabled": n.ProxyEnabled, "hostname": n.ProxyHost, "port": n.ProxyPort, "useSsl": n.ProxySSL,
			"user": n.ProxyUser, "password": "", "passwordSet": n.ProxyPassEnc != "", "bypassFilter": n.ProxyBypass,
			"bypassLocalAddresses": n.ProxyBypassHome},
	}
}

func (a *authAPI) getNetwork(w http.ResponseWriter, r *http.Request) {
	n, err := a.settings.Network(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to read settings")
		return
	}
	writeJSON(w, http.StatusOK, a.networkView(n))
}

func (a *authAPI) saveNetwork(w http.ResponseWriter, r *http.Request) {
	var body struct {
		TrustProxy     bool `json:"trustProxy"`
		CSRFProtection bool `json:"csrfProtection"`
		ForceIPv4First bool `json:"forceIpv4First"`
		DNSCache       struct {
			Enabled     bool `json:"enabled"`
			ForceMinTTL int  `json:"forceMinTtl"`
			ForceMaxTTL int  `json:"forceMaxTtl"`
		} `json:"dnsCache"`
		APIRequestTimeout int `json:"apiRequestTimeout"`
		Proxy             struct {
			Enabled              bool   `json:"enabled"`
			Hostname             string `json:"hostname"`
			Port                 int    `json:"port"`
			UseSSL               bool   `json:"useSsl"`
			User                 string `json:"user"`
			Password             string `json:"password"` // write-only; empty keeps the stored one
			BypassFilter         string `json:"bypassFilter"`
			BypassLocalAddresses bool   `json:"bypassLocalAddresses"`
		} `json:"proxy"`
	}
	if !decode(w, r, &body) {
		return
	}
	p := body.Proxy
	host := strings.TrimSpace(p.Hostname)
	if host != "" && (len(host) > 253 || strings.ContainsAny(host, " /\\?#@")) {
		writeErr(w, http.StatusBadRequest, "INVALID_HOST")
		return
	}
	if p.Enabled && (host == "" || p.Port < 1 || p.Port > 65535) {
		writeErr(w, http.StatusBadRequest, "INVALID_PROXY")
		return
	}
	if body.APIRequestTimeout < 0 || body.APIRequestTimeout > 3600000 {
		writeErr(w, http.StatusBadRequest, "INVALID_TIMEOUT")
		return
	}
	if body.DNSCache.Enabled && (body.DNSCache.ForceMinTTL < 0 || body.DNSCache.ForceMaxTTL < -1) {
		writeErr(w, http.StatusBadRequest, "INVALID_TTL")
		return
	}
	if len(p.User) > 254 || len(p.Password) > 512 || len(p.BypassFilter) > 2000 {
		writeErr(w, http.StatusBadRequest, "TOO_LONG")
		return
	}
	ctx := r.Context()
	cur, err := a.settings.Network(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to read settings")
		return
	}
	n := store.Network{TrustProxy: body.TrustProxy, CSRFProtection: body.CSRFProtection, ForceIPv4First: body.ForceIPv4First,
		DNSCache: body.DNSCache.Enabled, DNSMinTTL: cur.DNSMinTTL, DNSMaxTTL: cur.DNSMaxTTL, APIRequestMs: body.APIRequestTimeout,
		ProxyEnabled: p.Enabled, ProxyHost: host, ProxyPort: p.Port, ProxySSL: p.UseSSL, ProxyUser: strings.TrimSpace(p.User),
		ProxyPassEnc: cur.ProxyPassEnc, ProxyBypass: strings.TrimSpace(p.BypassFilter), ProxyBypassHome: p.BypassLocalAddresses}
	if body.DNSCache.Enabled {
		n.DNSMinTTL, n.DNSMaxTTL = body.DNSCache.ForceMinTTL, body.DNSCache.ForceMaxTTL
	}
	if n.ProxyPort == 0 {
		n.ProxyPort = 8080
	}
	switch {
	case n.ProxyUser == "":
		n.ProxyPassEnc = "" // no sign-in, so no password to keep
	case p.Password != "":
		if !a.needBox(w) {
			return
		}
		if n.ProxyPassEnc, err = a.box.Seal(p.Password); err != nil {
			writeErr(w, http.StatusInternalServerError, "unable to protect the password")
			return
		}
	}
	if err := a.settings.SaveNetwork(ctx, n); err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to save")
		return
	}
	a.applyNetwork(n)
	writeJSON(w, http.StatusOK, a.networkView(n))
}
