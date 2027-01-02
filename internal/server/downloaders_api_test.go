package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"castrarium/internal/auth"
	"castrarium/internal/dockerctl"
)

// dlFake stands in for the docker CLI: it records the compose calls with their environment and answers `docker inspect`.
type dlFake struct {
	mu     sync.Mutex
	calls  []string
	env    [][]string
	states map[string]string // container -> "status health"
}

func (f *dlFake) LookPath(string) (string, error) { return "/usr/bin/docker", nil }

func (f *dlFake) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	return f.RunEnv(ctx, nil, name, args...)
}

func (f *dlFake) RunEnv(_ context.Context, env []string, _ string, args ...string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if args[0] == "inspect" {
		c := args[len(args)-1]
		if s, ok := f.states[c]; ok {
			return []byte(s + "\n"), nil
		}
		return []byte("Error: No such object: " + c), os.ErrNotExist
	}
	f.calls = append(f.calls, strings.Join(args, " "))
	f.env = append(f.env, env)
	return []byte("done"), nil
}

func (f *dlFake) last() (string, []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.calls) == 0 {
		return "", nil
	}
	return f.calls[len(f.calls)-1], f.env[len(f.env)-1]
}

func TestDownloadersSetup(t *testing.T) {
	conf := t.TempDir()
	t.Setenv("CASTRARIUM_DOWNLOADERS_DIR", conf)
	t.Setenv("CASTRARIUM_DOWNLOADS_DIR", t.TempDir())
	fake := &dlFake{states: map[string]string{}}
	project := t.TempDir()
	if err := os.WriteFile(filepath.Join(project, "docker-compose.yml"), []byte("services: {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := dockerctl.Config{ProjectDir: project, ProjectName: "castrarium", HostDir: "/srv/castrarium", DockerHost: "tcp://socket-proxy:2375"}
	e := setupWith(t, func(o *Options) { o.Docker = dockerctl.New(cfg, fake) })
	o := e.admin(t)
	dl, _ := e.member(t, o, "dl@example.com", auth.Request|auth.ManageDownloads)
	plain, _ := e.member(t, o, "plain@example.com", auth.Request|auth.ManageSettings)

	code, _ := plain.do("GET", "/api/v1/settings/downloaders", nil)
	want(t, "Manage Settings alone is not enough", code, 403)
	code, d := dl.do("GET", "/api/v1/settings/downloaders", nil)
	want(t, "get", code, 200)
	if cats := d["categories"].([]any); len(cats) != 6 || d["qbittorrent"].(map[string]any)["savePath"] != "/data/downloads/torrents/others/" {
		t.Fatalf("defaults: %v", d)
	}

	save := func(mut func(map[string]any)) (int, map[string]any) {
		body := map[string]any{
			"vpn": map[string]any{"provider": "custom", "type": "wireguard", "wgPrivateKey": "SECRETKEYSECRETKEYSECRETKEYSECRETKEYSECRET0=", "wgAddresses": "10.64.222.21/32",
				"wgPublicKey": "PUBLICKEYPUBLICKEYPUBLICKEYPUBLICKEYPUBLI0=", "endpointIp": "203.0.113.5", "endpointPort": 51820, "countries": []string{"Sweden"},
				"firewall": true, "timezone": "Pacific/Auckland", "logLevel": "info"},
			"qbittorrent": map[string]any{"url": "http://gluetun:8080", "user": "castrarium", "password": "webui-pass-1", "savePath": "/data/downloads/torrents/others/",
				"tempPath": "/data/downloads/torrents/incomplete/", "port": 6881},
			"categories": []map[string]string{{"name": "radarr-download", "savePath": "/data/downloads/radarr/download"}},
		}
		mut(body)
		return dl.do("PUT", "/api/v1/settings/downloaders", body)
	}
	vpn := func(b map[string]any) map[string]any { return b["vpn"].(map[string]any) }
	qb := func(b map[string]any) map[string]any { return b["qbittorrent"].(map[string]any) }
	for name, mut := range map[string]func(map[string]any){
		"type":       func(b map[string]any) { vpn(b)["type"] = "pptp" },
		"address":    func(b map[string]any) { vpn(b)["wgAddresses"] = "not an address" },
		"endpoint":   func(b map[string]any) { vpn(b)["endpointIp"] = "host.example" },
		"key":        func(b map[string]any) { vpn(b)["wgPrivateKey"] = "has space" },
		"timezone":   func(b map[string]any) { vpn(b)["timezone"] = "a b" },
		"url":        func(b map[string]any) { qb(b)["url"] = "ftp://gluetun" },
		"short pass": func(b map[string]any) { qb(b)["password"] = "short" },
		"save path":  func(b map[string]any) { qb(b)["savePath"] = "/etc" },
		"traversal":  func(b map[string]any) { qb(b)["tempPath"] = "/data/downloads/../../etc" },
		"category": func(b map[string]any) {
			b["categories"] = []map[string]string{{"name": "Bad Name", "savePath": "/data/downloads/x"}}
		},
	} {
		if code, _ := save(mut); code != 400 {
			t.Errorf("%s: want 400, got %d", name, code)
		}
	}
	// Without the password and key there is nothing to start with.
	code, _ = save(func(b map[string]any) { vpn(b)["wgPrivateKey"] = ""; qb(b)["password"] = "" })
	want(t, "save without secrets", code, 200)
	code, _ = dl.do("POST", "/api/v1/settings/downloaders/start", nil)
	want(t, "start needs the secrets", code, 409)

	code, saved := save(func(b map[string]any) {})
	want(t, "save", code, 200)
	raw, _ := json.Marshal(saved)
	for _, secret := range []string{"SECRETKEY", "webui-pass-1"} {
		if strings.Contains(string(raw), secret) {
			t.Fatalf("the save answer leaked a secret: %s", raw)
		}
	}
	if v := saved["vpn"].(map[string]any); v["wgPrivateKeySet"] != true || saved["qbittorrent"].(map[string]any)["passwordSet"] != true {
		t.Fatalf("the *Set flags: %v", saved)
	}
	_, again := dl.do("GET", "/api/v1/settings/downloaders", nil)
	raw, _ = json.Marshal(again)
	if strings.Contains(string(raw), "SECRETKEY") || strings.Contains(string(raw), "webui-pass-1") {
		t.Fatalf("the settings leaked a secret: %s", raw)
	}
	var stored string
	if err := e.pool.QueryRow(context.Background(), `SELECT value::text FROM settings WHERE key='downloaders'`).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(stored, "SECRETKEY") || strings.Contains(stored, "webui-pass-1") {
		t.Fatalf("the secrets must be sealed in the database: %s", stored)
	}
	// An empty secret on a later save keeps the stored one.
	code, _ = save(func(b map[string]any) { vpn(b)["wgPrivateKey"] = ""; qb(b)["password"] = "" })
	want(t, "save keeping secrets", code, 200)

	// start: the conf file is written, the secrets go through the environment, and compose gets the profile
	code, _ = dl.do("POST", "/api/v1/settings/downloaders/start", nil)
	want(t, "start", code, 202)
	var job map[string]any
	for i := 0; i < 50; i++ {
		_, st := dl.do("GET", "/api/v1/settings/downloaders/status", nil)
		if j, ok := st["job"].(map[string]any); ok && j["state"] != "running" {
			job = j
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if job == nil || job["state"] != "done" {
		t.Fatalf("job: %v", job)
	}
	call, env := fake.last()
	if !strings.Contains(call, "--profile downloaders up -d gluetun qbittorrent") {
		t.Fatalf("compose call: %s", call)
	}
	joined := strings.Join(env, "\n")
	if !strings.Contains(joined, "CASTRARIUM_VPN_WG_PRIVATE_KEY=SECRETKEYSECRETKEYSECRETKEYSECRETKEYSECRET0=") || !strings.Contains(joined, "CASTRARIUM_VPN_PROVIDER=custom") ||
		!strings.Contains(joined, "CASTRARIUM_VPN_COUNTRIES=Sweden") || !strings.Contains(joined, "CASTRARIUM_VPN_FIREWALL=on") {
		t.Fatalf("env: %s", joined)
	}
	text, err := os.ReadFile(filepath.Join(conf, "qBittorrent", "qBittorrent.conf"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(text), "WebUI\\Username=castrarium") || !strings.Contains(string(text), "WebUI\\Password_PBKDF2=@ByteArray(") ||
		!strings.Contains(string(text), "Session\\DefaultSavePath=/data/downloads/torrents/others/") || strings.Contains(string(text), "webui-pass-1") || strings.Contains(string(text), "SECRETKEY") {
		t.Fatalf("qBittorrent.conf:\n%s", text)
	}
	// stop and pull are plain compose verbs
	for action, verb := range map[string]string{"stop": "stop gluetun qbittorrent", "pull": "pull --quiet gluetun qbittorrent"} {
		code, _ = dl.do("POST", "/api/v1/settings/downloaders/"+action, nil)
		want(t, action, code, 202)
		for i := 0; i < 50; i++ {
			if c, _ := fake.last(); strings.HasSuffix(c, verb) {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		if c, _ := fake.last(); !strings.HasSuffix(c, verb) {
			t.Fatalf("%s ran %q", action, c)
		}
		time.Sleep(200 * time.Millisecond)
	}
	code, _ = dl.do("POST", "/api/v1/settings/downloaders/down", nil)
	want(t, "unknown action", code, 404)

	// test: the VPN down is said plainly; with the VPN up and a qBittorrent that answers it is ok
	test := func() map[string]any {
		code, r := dl.do("POST", "/api/v1/settings/downloaders/test", nil)
		want(t, "test", code, 200)
		return r
	}
	if r := test(); r["ok"] != false || !strings.Contains(r["message"].(string), "not created") {
		t.Fatalf("nothing created: %v", r)
	}
	fake.states = map[string]string{dockerctl.GluetunContainer: "running unhealthy", dockerctl.QBittorrentContainer: "created"}
	if r := test(); r["ok"] != false || r["vpnUp"] != false || !strings.Contains(r["message"].(string), "VPN is not up") {
		t.Fatalf("vpn down: %v", r)
	}
	cats := map[string]string{}
	qsrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v2/auth/login":
			r.ParseForm()
			if r.Form.Get("username") != "castrarium" || r.Form.Get("password") != "webui-pass-1" {
				w.Write([]byte("Fails."))
				return
			}
			http.SetCookie(w, &http.Cookie{Name: "SID", Value: "x", Path: "/"})
			w.Write([]byte("Ok."))
		case "/api/v2/app/version":
			w.Write([]byte("v5.1.2"))
		case "/api/v2/app/preferences":
			w.Write([]byte(`{"save_path":"/data/downloads/torrents/others/"}`))
		case "/api/v2/torrents/categories":
			w.Write([]byte(`{}`))
		case "/api/v2/torrents/createCategory":
			r.ParseForm()
			cats[r.Form.Get("category")] = r.Form.Get("savePath")
		}
	}))
	defer qsrv.Close()
	code, _ = save(func(b map[string]any) { qb(b)["url"] = qsrv.URL; qb(b)["password"] = "webui-pass-1" })
	want(t, "point at the fake qBittorrent", code, 200)
	fake.states = map[string]string{dockerctl.GluetunContainer: "running healthy", dockerctl.QBittorrentContainer: "running"}
	if r := test(); r["ok"] != true || r["vpnUp"] != true || r["version"] != "v5.1.2" || r["savePath"] != "/data/downloads/torrents/others/" {
		t.Fatalf("all up: %v", r)
	}
	code, res := dl.do("POST", "/api/v1/settings/downloaders/categories", nil)
	want(t, "categories", code, 200)
	if res["created"].(float64) != 1 || cats["radarr-download"] != "/data/downloads/radarr/download" {
		t.Fatalf("categories: %v %v", res, cats)
	}
}

// TestDownloadersPrepareFolders: an install upgraded by an old upgrade.sh has folders the app cannot write in (#573); a
// helper container makes them, and it is not started when the app can write already.
func TestDownloadersPrepareFolders(t *testing.T) {
	fake := &dlFake{states: map[string]string{"castrarium": "ghcr.io/x/castrarium:0.0.5"}}
	cfg := dockerctl.Config{ProjectDir: t.TempDir(), ProjectName: "castrarium", HostDir: "/srv/castrarium", DockerHost: "tcp://socket-proxy:2375"}
	ok := t.TempDir()
	a := &downloadersAPI{ctl: dockerctl.New(cfg, fake), dir: ok, downloads: ok, canWrite: folderWritable}
	if err := a.prepareFolders(context.Background()); err != nil {
		t.Fatal(err)
	}
	if last, _ := fake.last(); last != "" {
		t.Fatalf("nothing to prepare, yet: %s", last)
	}
	a.canWrite = func(string) bool { return false }
	if err := a.prepareFolders(context.Background()); err == nil || !strings.Contains(err.Error(), "appdata") {
		t.Fatalf("no mount to read the appdata path from must say so: %v", err)
	}
	fake.states["castrarium"] = "ghcr.io/x/castrarium:0.0.5"
	// the mount lookup answers with the same fake text: give the inspect of the mount its own answer
	fake2 := &mountFake{dlFake: fake, source: "/srv/appdata/qbittorrent"}
	a.ctl = dockerctl.New(cfg, fake2)
	if err := a.prepareFolders(context.Background()); err != nil {
		t.Fatal(err)
	}
	last, _ := fake.last()
	for _, w := range []string{"run --rm --user 0", "--network none", "--cap-drop ALL", "-v /srv/appdata:/appdata", "-v /srv/castrarium/data:/hostdata", "ghcr.io/x/castrarium:0.0.5",
		"chown -R 65532:65532 /appdata/qbittorrent", "mkdir -p /appdata/qbittorrent /appdata/gluetun /hostdata/downloads"} {
		if !strings.Contains(last, w) {
			t.Errorf("helper call lacks %q: %s", w, last)
		}
	}
}

type mountFake struct {
	*dlFake
	source string
}

func (m *mountFake) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	for _, a := range args {
		if strings.Contains(a, "/downloaders/qbittorrent") {
			return []byte(m.source + "\n"), nil
		}
	}
	return m.dlFake.Run(ctx, name, args...)
}

func (m *mountFake) RunEnv(ctx context.Context, env []string, name string, args ...string) ([]byte, error) {
	return m.Run(ctx, name, args...)
}
