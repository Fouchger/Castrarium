package server

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"castrarium/internal/auth"
	"castrarium/internal/dockerctl"
	"castrarium/internal/qbittorrent"
	"castrarium/internal/secrets"
	"castrarium/internal/store"
)

// Settings > Downloaders: the setup of the download pipeline, before anything is downloaded. The admin enters the VPN
// details (for gluetun) and qBittorrent's settings, then starts, stops, restarts and pulls the "downloaders" compose
// profile from the page. It needs the Manage Downloads permission.
//
// The VPN secrets are sealed in the database and are never sent back; they reach gluetun through the environment of the
// compose process, not through .env or any file. qBittorrent.conf holds only a salted hash of its Web UI password.
// No download is started here.

type downloadersAPI struct {
	set       *store.Settings
	box       *secrets.Box
	ctl       *dockerctl.Controller
	log       *slog.Logger
	dir       string // qBittorrent's settings folder as this container sees it
	downloads string // the downloads folder as this container sees it
	// canWrite says whether the app can write in a folder (it makes it when it is not there); a field so a test can say no.
	canWrite func(dir string) bool
	httpc    *http.Client
	mu       sync.Mutex // one action at a time
	job      downloaderJob
	jobMu    sync.Mutex
}

type downloaderJob struct {
	Action  string    `json:"action"`
	State   string    `json:"state"` // running, done, failed
	Output  string    `json:"output,omitempty"`
	Error   string    `json:"error,omitempty"`
	Started time.Time `json:"started"`
	Ended   time.Time `json:"ended,omitzero"`
}

func newDownloadersAPI(set *store.Settings, box *secrets.Box, ctl *dockerctl.Controller, log *slog.Logger) *downloadersAPI {
	dir := os.Getenv("CASTRARIUM_DOWNLOADERS_DIR")
	if dir == "" {
		dir = "/downloaders/qbittorrent"
	}
	downloads := os.Getenv("CASTRARIUM_DOWNLOADS_DIR")
	if downloads == "" {
		downloads = downloadsFolder
	}
	return &downloadersAPI{set: set, box: box, ctl: ctl, log: log, dir: dir, downloads: downloads, canWrite: folderWritable}
}

// folderWritable tries to make dir and to create a file in it.
func folderWritable(dir string) bool {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return false
	}
	f, err := os.CreateTemp(dir, ".castrarium-write-*")
	if err != nil {
		return false
	}
	name := f.Name()
	f.Close()
	_ = os.Remove(name)
	return true
}

func (a *downloadersAPI) routes(mux *http.ServeMux) {
	const p = auth.ManageDownloads
	mux.Handle("GET /api/v1/settings/downloaders", need(a.get, p))
	mux.Handle("PUT /api/v1/settings/downloaders", need(a.save, p))
	mux.Handle("GET /api/v1/settings/downloaders/status", need(a.status, p))
	mux.Handle("POST /api/v1/settings/downloaders/test", need(a.test, p))
	mux.Handle("POST /api/v1/settings/downloaders/categories", need(a.applyCategories, p))
	mux.Handle("POST /api/v1/settings/downloaders/{action}", need(a.act, p))
}

// ---- the settings, without their secrets ----

func downloadersView(d store.Downloaders) map[string]any {
	v := d.VPN
	return map[string]any{
		"vpn": map[string]any{
			"provider": v.Provider, "type": v.Type, "openvpnUser": v.OpenVPNUser, "openvpnPasswordSet": v.OpenVPNPassEnc != "",
			"wgPrivateKeySet": v.WGPrivateKeyEnc != "", "wgAddresses": v.WGAddresses, "wgPresharedKeySet": v.WGPresharedEnc != "",
			"wgPublicKey": v.WGPublicKey, "endpointIp": v.EndpointIP, "endpointPort": v.EndpointPort, "countries": v.Countries,
			"firewall": v.Firewall, "timezone": v.Timezone, "logLevel": v.LogLevel,
		},
		"qbittorrent": map[string]any{"url": d.QBT.URL, "user": d.QBT.User, "passwordSet": d.QBT.PassEnc != "", "savePath": d.QBT.SavePath,
			"tempPath": d.QBT.TempPath, "port": d.QBT.Port},
		"categories": d.Categories,
	}
}

func (a *downloadersAPI) get(w http.ResponseWriter, r *http.Request) {
	d, err := a.set.Downloaders(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to read settings")
		return
	}
	out := downloadersView(d)
	out["available"] = a.availability(r.Context())
	writeJSON(w, http.StatusOK, out)
}

// availability says whether this install can start containers at all, and why not.
func (a *downloadersAPI) availability(ctx context.Context) map[string]any {
	if err := a.ctl.Configured(); err != nil {
		return map[string]any{"ok": false, "reason": "Starting the downloaders from here needs the socket proxy and CASTRARIUM_HOST_DIR: " + err.Error() + "."}
	}
	return map[string]any{"ok": true}
}

var (
	providerRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ._-]{0,63}$`)
	tzRe       = regexp.MustCompile(`^[A-Za-z0-9_+\-/]{1,64}$`)
	userRe     = regexp.MustCompile(`^[A-Za-z0-9_.@-]{1,64}$`)
	b64Re      = regexp.MustCompile(`^[A-Za-z0-9+/=_-]{1,128}$`)
	catRe      = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)
	countryRe  = regexp.MustCompile(`^[A-Za-z][A-Za-z .'()-]{0,63}$`)
)

func noControl(s string) bool { return !strings.ContainsFunc(s, unicode.IsControl) }

// downloadsPath checks a path inside qBittorrent's container: it mounts only /data/downloads.
func downloadsPath(p string) (string, bool) {
	if p == "" || !noControl(p) || !strings.HasPrefix(p, "/data/downloads") {
		return "", false
	}
	clean := path.Clean(p)
	if clean != "/data/downloads" && !strings.HasPrefix(clean, "/data/downloads/") {
		return "", false
	}
	if strings.HasSuffix(p, "/") && clean != "/" {
		clean += "/"
	}
	return clean, true
}

func (a *downloadersAPI) save(w http.ResponseWriter, r *http.Request) {
	var in struct {
		VPN struct {
			Provider     string   `json:"provider"`
			Type         string   `json:"type"`
			OpenVPNUser  string   `json:"openvpnUser"`
			OpenVPNPass  string   `json:"openvpnPassword"`
			WGPrivateKey string   `json:"wgPrivateKey"`
			WGAddresses  string   `json:"wgAddresses"`
			WGPreshared  string   `json:"wgPresharedKey"`
			WGPublicKey  string   `json:"wgPublicKey"`
			EndpointIP   string   `json:"endpointIp"`
			EndpointPort int      `json:"endpointPort"`
			Countries    []string `json:"countries"`
			Firewall     bool     `json:"firewall"`
			Timezone     string   `json:"timezone"`
			LogLevel     string   `json:"logLevel"`
		} `json:"vpn"`
		QBT struct {
			URL      string `json:"url"`
			User     string `json:"user"`
			Password string `json:"password"`
			SavePath string `json:"savePath"`
			TempPath string `json:"tempPath"`
			Port     int    `json:"port"`
		} `json:"qbittorrent"`
		Categories []store.DownloaderCategory `json:"categories"`
	}
	if !decode(w, r, &in) {
		return
	}
	if a.box == nil {
		writeErr(w, http.StatusServiceUnavailable, "secret storage is not available")
		return
	}
	bad := func(msg string) { writeErr(w, http.StatusBadRequest, msg) }
	ctx := r.Context()
	d, err := a.set.Downloaders(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to read settings")
		return
	}
	v := &d.VPN
	v.Provider = strings.TrimSpace(in.VPN.Provider)
	if v.Provider != "" && !providerRe.MatchString(v.Provider) {
		bad("The VPN provider can only have letters, digits, spaces, dots, dashes and underscores (for example: mullvad, private internet access, custom).")
		return
	}
	switch in.VPN.Type {
	case "openvpn", "wireguard":
		v.Type = in.VPN.Type
	default:
		bad("The VPN type is openvpn or wireguard.")
		return
	}
	v.OpenVPNUser = strings.TrimSpace(in.VPN.OpenVPNUser)
	if len(v.OpenVPNUser) > 254 || !noControl(v.OpenVPNUser) {
		bad("The OpenVPN user name is not valid.")
		return
	}
	for name, s := range map[string]string{"OpenVPN password": in.VPN.OpenVPNPass, "WireGuard private key": in.VPN.WGPrivateKey, "WireGuard preshared key": in.VPN.WGPreshared} {
		if len(s) > 512 || !noControl(s) {
			bad("The " + name + " is not valid.")
			return
		}
	}
	for _, s := range []string{strings.TrimSpace(in.VPN.WGPrivateKey), strings.TrimSpace(in.VPN.WGPreshared)} {
		if s != "" && !b64Re.MatchString(s) {
			bad("WireGuard keys are base64 text (44 characters).")
			return
		}
	}
	addrs := strings.TrimSpace(in.VPN.WGAddresses)
	if addrs != "" {
		for _, p := range strings.Split(addrs, ",") {
			if _, err := netip.ParsePrefix(strings.TrimSpace(p)); err != nil {
				bad("WireGuard addresses are a comma separated list such as 10.64.222.21/32.")
				return
			}
		}
	}
	v.WGAddresses = addrs
	pub := strings.TrimSpace(in.VPN.WGPublicKey)
	if pub != "" && !b64Re.MatchString(pub) {
		bad("The WireGuard public key is base64 text.")
		return
	}
	v.WGPublicKey = pub
	ip := strings.TrimSpace(in.VPN.EndpointIP)
	if ip != "" {
		if _, err := netip.ParseAddr(ip); err != nil {
			bad("The VPN endpoint address is not a valid IP address.")
			return
		}
	}
	if in.VPN.EndpointPort < 0 || in.VPN.EndpointPort > 65535 {
		bad("The VPN endpoint port is not valid.")
		return
	}
	v.EndpointIP, v.EndpointPort = ip, in.VPN.EndpointPort
	v.Countries = v.Countries[:0]
	for _, c := range in.VPN.Countries {
		if c = strings.TrimSpace(c); c != "" {
			if !countryRe.MatchString(c) || len(v.Countries) >= 50 {
				bad("A server country is not valid.")
				return
			}
			v.Countries = append(v.Countries, c)
		}
	}
	v.Firewall = in.VPN.Firewall
	if v.Timezone = strings.TrimSpace(in.VPN.Timezone); !tzRe.MatchString(v.Timezone) {
		bad("The time zone is like Pacific/Auckland or UTC.")
		return
	}
	switch in.VPN.LogLevel {
	case "debug", "info", "warning", "error":
		v.LogLevel = in.VPN.LogLevel
	default:
		bad("The log level is debug, info, warning or error.")
		return
	}
	seal := func(into *string, plain string) bool {
		if strings.TrimSpace(plain) == "" {
			return true // keep the one already stored
		}
		enc, err := a.box.Seal(strings.TrimSpace(plain))
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "unable to store the secret")
			return false
		}
		*into = enc
		return true
	}
	if !seal(&v.OpenVPNPassEnc, in.VPN.OpenVPNPass) || !seal(&v.WGPrivateKeyEnc, in.VPN.WGPrivateKey) || !seal(&v.WGPresharedEnc, in.VPN.WGPreshared) {
		return
	}
	q := &d.QBT
	u, err := url.Parse(strings.TrimSpace(in.QBT.URL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" {
		bad("The qBittorrent address is like http://gluetun:8080.")
		return
	}
	q.URL = strings.TrimRight(u.String(), "/")
	if q.User = strings.TrimSpace(in.QBT.User); !userRe.MatchString(q.User) {
		bad("The qBittorrent user name is 1 to 64 letters, digits, dots, dashes or underscores.")
		return
	}
	if in.QBT.Password != "" {
		if len(in.QBT.Password) < 8 || len(in.QBT.Password) > 128 || !noControl(in.QBT.Password) {
			bad("The qBittorrent password is 8 to 128 characters.")
			return
		}
		if !seal(&q.PassEnc, in.QBT.Password) {
			return
		}
	}
	var ok bool
	if q.SavePath, ok = downloadsPath(in.QBT.SavePath); !ok {
		bad("The default save path has to be inside /data/downloads.")
		return
	}
	if q.TempPath, ok = downloadsPath(in.QBT.TempPath); !ok {
		bad("The incomplete downloads path has to be inside /data/downloads.")
		return
	}
	if in.QBT.Port < 1024 || in.QBT.Port > 65535 {
		bad("The torrent port is between 1024 and 65535.")
		return
	}
	q.Port = in.QBT.Port
	if len(in.Categories) > 50 {
		bad("Up to 50 categories.")
		return
	}
	seen := map[string]bool{}
	d.Categories = d.Categories[:0]
	for _, c := range in.Categories {
		c.Name = strings.TrimSpace(c.Name)
		sp, ok := downloadsPath(c.SavePath)
		if !catRe.MatchString(c.Name) || seen[c.Name] || !ok {
			bad("A category needs a lower case name (letters, digits, dashes) and a save path inside /data/downloads.")
			return
		}
		seen[c.Name] = true
		d.Categories = append(d.Categories, store.DownloaderCategory{Name: c.Name, SavePath: sp})
	}
	if err := a.set.SaveDownloaders(ctx, d); err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to save settings")
		return
	}
	a.log.Info("downloaders: settings saved", "user", identityOf(r).User.ID)
	out := downloadersView(d)
	out["available"] = a.availability(ctx)
	writeJSON(w, http.StatusOK, out)
}

// ---- status and test ----

func (a *downloadersAPI) status(w http.ResponseWriter, r *http.Request) {
	a.jobMu.Lock()
	job := a.job
	a.jobMu.Unlock()
	out := map[string]any{"job": nil}
	if job.Action != "" {
		out["job"] = job
	}
	states, err := a.ctl.DownloaderStates(r.Context())
	if err != nil {
		out["containersError"] = err.Error()
	} else {
		out["containers"] = states
	}
	writeJSON(w, http.StatusOK, out)
}

// test reads the containers and then asks qBittorrent; it changes nothing. The message says which part is down.
func (a *downloadersAPI) test(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	d, err := a.set.Downloaders(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to read settings")
		return
	}
	res := map[string]any{"ok": false, "vpnUp": false, "reachable": false}
	states, serr := a.ctl.DownloaderStates(ctx)
	var gl, qb dockerctl.State
	if serr == nil {
		gl, qb = states[0], states[1]
		res["containers"] = states
		res["vpnUp"] = gl.Running && gl.Health == "healthy"
	}
	switch {
	case serr == nil && !gl.Exists:
		res["message"] = "gluetun is not created yet. Press Start to create the VPN and qBittorrent containers."
	case serr == nil && !gl.Running:
		res["message"] = "gluetun is " + gl.Status + ". Press Start."
	case serr == nil && gl.Health != "healthy":
		res["message"] = "The VPN is not up: gluetun is " + orDash(gl.Health) + ". qBittorrent has no route until it is. Check the VPN details and gluetun's log."
	case serr == nil && !qb.Running:
		res["message"] = "qBittorrent is " + orDash(qb.Status) + ". Press Start."
	default:
		pass := ""
		if d.QBT.PassEnc != "" && a.box != nil {
			pass, _ = a.box.Open(d.QBT.PassEnc)
		}
		info, err := qbittorrent.New(d.QBT.URL, d.QBT.User, pass, a.httpc).Test(ctx)
		switch {
		case errors.Is(err, qbittorrent.ErrUnreachable):
			res["message"] = "qBittorrent does not answer at " + d.QBT.URL + ". If the VPN is down it cannot. " + err.Error()
		case err != nil:
			res["message"] = err.Error() + ". Save the user name and password on this page, then Restart."
			res["reachable"] = true
		default:
			res["ok"], res["reachable"] = true, true
			res["version"], res["apiVersion"], res["savePath"] = info.Version, info.APIVersion, info.SavePath
			res["message"] = "qBittorrent " + info.Version + " answers, and the VPN is up."
			if serr != nil {
				res["message"] = "qBittorrent " + info.Version + " answers."
			}
		}
	}
	writeJSON(w, http.StatusOK, res)
}

func orDash(s string) string {
	if s == "" {
		return "not ready"
	}
	return s
}

// applyCategories creates Castrarium's categories in qBittorrent and corrects their save paths. It touches nothing else.
func (a *downloadersAPI) applyCategories(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	d, err := a.set.Downloaders(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to read settings")
		return
	}
	pass := ""
	if d.QBT.PassEnc != "" && a.box != nil {
		pass, _ = a.box.Open(d.QBT.PassEnc)
	}
	want := make([]qbittorrent.Category, 0, len(d.Categories))
	for _, c := range d.Categories {
		want = append(want, qbittorrent.Category{Name: c.Name, SavePath: c.SavePath})
	}
	created, changed, err := qbittorrent.New(d.QBT.URL, d.QBT.User, pass, a.httpc).EnsureCategories(ctx, want)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "Could not set the categories: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"created": created, "changed": changed})
}

// ---- start, stop, restart, pull ----

// vpnEnv is the VPN setup as environment variables for compose. Nothing here is written to disk.
func (a *downloadersAPI) vpnEnv(d store.Downloaders) ([]string, error) {
	open := func(enc string) (string, error) {
		if enc == "" {
			return "", nil
		}
		return a.box.Open(enc)
	}
	v := d.VPN
	pass, err := open(v.OpenVPNPassEnc)
	if err != nil {
		return nil, err
	}
	key, err := open(v.WGPrivateKeyEnc)
	if err != nil {
		return nil, err
	}
	psk, err := open(v.WGPresharedEnc)
	if err != nil {
		return nil, err
	}
	fw := "off"
	if v.Firewall {
		fw = "on"
	}
	port := ""
	if v.EndpointPort > 0 {
		port = strconv.Itoa(v.EndpointPort)
	}
	return []string{
		"CASTRARIUM_VPN_PROVIDER=" + v.Provider, "CASTRARIUM_VPN_TYPE=" + v.Type,
		"CASTRARIUM_VPN_OPENVPN_USER=" + v.OpenVPNUser, "CASTRARIUM_VPN_OPENVPN_PASSWORD=" + pass,
		"CASTRARIUM_VPN_WG_PRIVATE_KEY=" + key, "CASTRARIUM_VPN_WG_ADDRESSES=" + v.WGAddresses, "CASTRARIUM_VPN_WG_PRESHARED_KEY=" + psk,
		"CASTRARIUM_VPN_WG_PUBLIC_KEY=" + v.WGPublicKey, "CASTRARIUM_VPN_ENDPOINT_IP=" + v.EndpointIP, "CASTRARIUM_VPN_ENDPOINT_PORT=" + port,
		"CASTRARIUM_VPN_COUNTRIES=" + strings.Join(v.Countries, ","), "CASTRARIUM_VPN_FIREWALL=" + fw,
		"CASTRARIUM_VPN_TZ=" + v.Timezone, "CASTRARIUM_VPN_LOG_LEVEL=" + v.LogLevel,
	}, nil
}

// missing says what the VPN setup still lacks before gluetun can start.
func missing(d store.Downloaders) string {
	v := d.VPN
	switch {
	case v.Provider == "":
		return "Choose the VPN provider first."
	case v.Type == "openvpn" && (v.OpenVPNUser == "" || v.OpenVPNPassEnc == ""):
		return "Enter the OpenVPN user name and password first."
	case v.Type == "wireguard" && v.WGPrivateKeyEnc == "":
		return "Enter the WireGuard private key first."
	case d.QBT.PassEnc == "":
		return "Set a qBittorrent password first."
	}
	return ""
}

func (a *downloadersAPI) act(w http.ResponseWriter, r *http.Request) {
	action := r.PathValue("action")
	if !dockerctl.DownloaderActions[action] {
		writeErr(w, http.StatusNotFound, "unknown action")
		return
	}
	if a.box == nil {
		writeErr(w, http.StatusServiceUnavailable, "secret storage is not available")
		return
	}
	if err := a.ctl.Configured(); err != nil {
		writeErr(w, http.StatusConflict, "Starting containers from here needs the socket proxy and CASTRARIUM_HOST_DIR: "+err.Error()+".")
		return
	}
	d, err := a.set.Downloaders(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to read settings")
		return
	}
	if action == "start" || action == "restart" {
		if m := missing(d); m != "" {
			writeErr(w, http.StatusConflict, m)
			return
		}
	}
	if !a.mu.TryLock() {
		writeErr(w, http.StatusConflict, "Another action is still running.")
		return
	}
	a.jobMu.Lock()
	a.job = downloaderJob{Action: action, State: "running", Started: time.Now()}
	a.jobMu.Unlock()
	user := identityOf(r).User.ID
	go func() {
		defer a.mu.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
		defer cancel()
		out, err := a.run(ctx, action, d)
		a.jobMu.Lock()
		a.job.Output, a.job.Ended = out, time.Now()
		if err != nil {
			a.job.State, a.job.Error = "failed", err.Error()
		} else {
			a.job.State = "done"
		}
		a.jobMu.Unlock()
		a.log.Info("downloaders: "+action, "user", user, "ok", err == nil)
	}()
	writeJSON(w, http.StatusAccepted, map[string]string{"action": action, "state": "running"})
}

func (a *downloadersAPI) run(ctx context.Context, action string, d store.Downloaders) (string, error) {
	env, err := a.vpnEnv(d)
	if err != nil {
		return "", errors.New("the stored VPN details cannot be read (was the secret key changed?)")
	}
	if action == "start" || action == "restart" {
		// The folders the downloaders write to must exist and belong to the app. An install that was upgraded by an older
		// upgrade.sh has none of them (or has appdata/qbittorrent owned by root), so a helper container sets them up (issue #573).
		if err := a.prepareFolders(ctx); err != nil {
			return "", err
		}
		// qBittorrent rewrites qBittorrent.conf when it stops, so it is written while qBittorrent is not running.
		if action == "restart" {
			if out, err := a.ctl.RunDownloaders(ctx, "stop", env); err != nil {
				return out, err
			}
		}
		states, _ := a.ctl.DownloaderStates(ctx)
		if len(states) == 2 && states[1].Running {
			// already running: its settings are not touched
		} else if err := a.writeConf(d); err != nil {
			return "", err
		}
	}
	return a.ctl.RunDownloaders(ctx, action, env)
}

// prepareFolders runs the helper container only when the app cannot write in the folders itself.
func (a *downloadersAPI) prepareFolders(ctx context.Context) error {
	if a.canWrite(filepath.Join(a.dir, "qBittorrent")) && a.canWrite(a.downloads) {
		return nil
	}
	if err := a.ctl.PrepareDownloaderFolders(ctx); err != nil {
		return errors.New("The downloader folders could not be prepared: " + err.Error())
	}
	return nil
}

// writeConf sets Castrarium's keys in qBittorrent's config file and leaves the rest of it as it is.
func (a *downloadersAPI) writeConf(d store.Downloaders) error {
	pass, err := a.box.Open(d.QBT.PassEnc)
	if err != nil {
		return errors.New("the stored qBittorrent password cannot be read")
	}
	file := filepath.Join(a.dir, "qBittorrent", "qBittorrent.conf")
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return errors.New("cannot create qBittorrent's settings folder (" + filepath.Dir(file) + "): " + err.Error())
	}
	old, _ := os.ReadFile(file)
	in := qbittorrent.ConfInput{User: d.QBT.User, Password: pass, SavePath: d.QBT.SavePath, TempPath: d.QBT.TempPath, Port: d.QBT.Port}
	text, err := qbittorrent.MergeConf(string(old), in)
	if err != nil {
		return err
	}
	tmp := file + ".tmp"
	if err := os.WriteFile(tmp, []byte(text), 0o644); err != nil {
		return errors.New("cannot write qBittorrent.conf: " + err.Error())
	}
	return os.Rename(tmp, file)
}

// ensureTrackerCategories is called when an indexer is saved. If its Cardigann definition is a tracker that has its own
// qBittorrent categories (torrentleech_movies and so on), they are added to the categories Castrarium manages, so the
// Downloaders page lists them, and are created in qBittorrent when it can be reached. Nothing is removed when an indexer
// is deleted: the folders may hold downloads. It never fails the indexer's save; a problem is logged and the categories
// are applied the next time Apply is pressed on the Downloaders page.
func ensureTrackerCategories(ctx context.Context, set *store.Settings, box *secrets.Box, httpc *http.Client, log *slog.Logger, definitionID string) {
	want := qbittorrent.TrackerCategories(definitionID)
	if len(want) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	d, err := set.Downloaders(ctx)
	if err != nil {
		log.Warn("tracker categories: reading the downloader settings failed", "err", err)
		return
	}
	have := map[string]bool{}
	for _, c := range d.Categories {
		have[c.Name] = true
	}
	added := false
	for _, c := range want {
		if !have[c.Name] {
			d.Categories = append(d.Categories, store.DownloaderCategory{Name: c.Name, SavePath: c.SavePath})
			added = true
		}
	}
	if added {
		if err := set.SaveDownloaders(ctx, d); err != nil {
			log.Warn("tracker categories: saving the downloader settings failed", "err", err)
			return
		}
	}
	// qBittorrent is only asked when it has been set up and its password is known.
	if d.QBT.PassEnc == "" || d.QBT.URL == "" || box == nil {
		return
	}
	pass, err := box.Open(d.QBT.PassEnc)
	if err != nil {
		return
	}
	if _, _, err := qbittorrent.New(d.QBT.URL, d.QBT.User, pass, httpc).EnsureCategories(ctx, want); err != nil {
		log.Info("tracker categories: qBittorrent was not reached; they are created when the categories are applied", "definition", definitionID, "err", err)
	}
}
