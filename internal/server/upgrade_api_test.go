package server

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"castrarium/internal/auth"
	"castrarium/internal/dockerctl"
	"castrarium/internal/upgrade"
)

type upFake struct {
	mu      sync.Mutex
	calls   []string
	createE string // makes "create" fail with this output
}

func (f *upFake) Run(_ context.Context, _ string, args ...string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	line := strings.Join(args, " ")
	f.calls = append(f.calls, line)
	switch {
	case args[0] == "create" && f.createE != "":
		return []byte(f.createE), errors.New("exit 1")
	case args[0] == "inspect" && strings.Contains(line, "NetworkSettings.Networks"):
		return []byte("proj_castrarium proj_socket \n"), nil
	case args[0] == "inspect" && strings.Contains(line, "castrarium-postgres"):
		return []byte("postgres:19-alpine\n"), nil
	case args[0] == "inspect" && strings.Contains(line, "State.Running"):
		return []byte("true\n"), nil
	case args[0] == "inspect" && strings.Contains(line, "Config.Image"):
		return []byte("ghcr.io/fouchger/castrarium:0.0.3\n"), nil
	case args[0] == "inspect":
		return []byte("proj\n"), nil
	case args[0] == "network" && args[1] == "inspect":
		return nil, errors.New("none")
	}
	return nil, nil
}
func (f *upFake) LookPath(string) (string, error) { return "/usr/bin/docker", nil }
func (f *upFake) has(sub string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.calls {
		if strings.Contains(c, sub) {
			return true
		}
	}
	return false
}

func setupUpgrade(t *testing.T, current string, docker bool) (*env, *upFake, string) {
	t.Helper()
	t.Setenv("CASTRARIUM_DATABASE_URL", "postgres://castrarium:pw@postgres:5432/castrarium")
	rel := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/RELEASE"):
			_, _ = w.Write([]byte("version=0.0.4\nsource=abc\n"))
		case strings.HasSuffix(r.URL.Path, "/docker-compose.yml"):
			_, _ = w.Write([]byte("services:\n  postgres:\n    image: postgres:19-alpine\n"))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(rel.Close)
	project := t.TempDir()
	f := &upFake{}
	cfg := dockerctl.Config{ProjectDir: project, HostDir: "/srv/castrarium", DockerHost: "tcp://socket-proxy:2375"}
	if !docker {
		cfg.DockerHost = ""
	}
	e := setupWith(t, func(o *Options) {
		o.Docker = dockerctl.New(cfg, f)
		o.UpdateURL = rel.URL + "/RELEASE"
		o.CurrentVersion = current
	})
	e.owner("owner@example.com", "owner-password")
	return e, f, project
}

func TestUpgradeButtonPermissions(t *testing.T) {
	e, f, _ := setupUpgrade(t, "0.0.3", true)
	o := e.client()
	want(t, "login", o.login("owner@example.com", "owner-password"), 200)
	viewer, _ := e.member(t, o, "viewer@example.com", auth.Vote)
	code, _ := viewer.do("GET", "/api/v1/system/upgrade", nil)
	want(t, "viewer GET", code, 403)
	code, _ = viewer.do("POST", "/api/v1/system/upgrade", nil)
	want(t, "viewer POST", code, 403)
	if f.has("create") {
		t.Fatal("a refused request must not start a helper")
	}
}

func TestUpgradeButtonStarts(t *testing.T) {
	e, f, project := setupUpgrade(t, "0.0.3", true)
	o := e.client()
	want(t, "login", o.login("owner@example.com", "owner-password"), 200)

	code, d := o.do("GET", "/api/v1/system/upgrade", nil)
	want(t, "get", code, 200)
	if d["supported"] != true || d["status"] != nil {
		t.Fatalf("get: %v", d)
	}
	// a body naming a version is ignored: the target only ever comes from the RELEASE file
	code, d = o.do("POST", "/api/v1/system/upgrade", map[string]any{"version": "9.9.9", "image": "evil"})
	want(t, "start", code, 202)
	if !f.has("create --name castrarium-upgrade-") || !f.has("start castrarium-upgrade-") || !f.has("network connect proj_castrarium castrarium-upgrade-") {
		t.Fatalf("helper calls: %v", f.calls)
	}
	for _, c := range f.calls {
		if strings.Contains(c, "9.9.9") || strings.Contains(c, "evil") {
			t.Fatalf("request input reached a command: %s", c)
		}
	}
	if !f.has("upgrade-helper") || !f.has("-v /srv/castrarium:/workspace") || !f.has("CASTRARIUM_UPGRADE_FROM=0.0.3") {
		t.Fatalf("helper setup: %v", f.calls)
	}
	st, err := upgrade.ReadStatus(project)
	if err != nil || st.State != "running" || st.From != "0.0.3" {
		t.Fatalf("status: %+v %v", st, err)
	}
	code, d = o.do("GET", "/api/v1/system/upgrade", nil)
	want(t, "get after", code, 200)
	if d["status"].(map[string]any)["state"] != "running" {
		t.Fatalf("get: %v", d)
	}
	// a second press while the helper runs is refused
	code, d = o.do("POST", "/api/v1/system/upgrade", nil)
	want(t, "second start", code, 409)
	if !strings.Contains(d["error"].(string), "Another upgrade") {
		t.Fatalf("second: %v", d)
	}
}

func TestUpgradeButtonRefusals(t *testing.T) {
	// the running version is not older than main's
	e, f, _ := setupUpgrade(t, "0.0.4", true)
	o := e.client()
	want(t, "login", o.login("owner@example.com", "owner-password"), 200)
	code, _ := o.do("POST", "/api/v1/system/upgrade", nil)
	want(t, "not older", code, 409)
	if f.has("create") {
		t.Fatal("started a helper")
	}

	// a development build
	e2, _, _ := setupUpgrade(t, "dev-abc1234", true)
	o2 := e2.client()
	want(t, "login", o2.login("owner@example.com", "owner-password"), 200)
	code, d := o2.do("GET", "/api/v1/system/upgrade", nil)
	want(t, "dev get", code, 200)
	if d["supported"] != false {
		t.Fatalf("dev: %v", d)
	}
	code, _ = o2.do("POST", "/api/v1/system/upgrade", nil)
	want(t, "dev", code, 409)

	// not run through the socket proxy (for example a hand-made install): instructions, nothing started
	e3, f3, _ := setupUpgrade(t, "0.0.3", false)
	o3 := e3.client()
	want(t, "login", o3.login("owner@example.com", "owner-password"), 200)
	code, d = o3.do("POST", "/api/v1/system/upgrade", nil)
	want(t, "no proxy", code, 409)
	if f3.has("create") || !strings.Contains(d["error"].(string), "./upgrade.sh") {
		t.Fatalf("no proxy: %v %v", d, f3.calls)
	}
}

func TestUpgradeButtonProxyForbidsStart(t *testing.T) {
	e, f, project := setupUpgrade(t, "0.0.3", true)
	f.createE = "Error response from daemon: 403 Forbidden"
	o := e.client()
	want(t, "login", o.login("owner@example.com", "owner-password"), 200)
	code, d := o.do("POST", "/api/v1/system/upgrade", nil)
	want(t, "forbidden", code, 502)
	if !strings.Contains(d["error"].(string), "CONTAINERS: 1") {
		t.Fatalf("message: %v", d)
	}
	if _, err := os.Stat(filepath.Join(project, "backups", upgrade.LockFile)); err == nil {
		t.Fatal("the lock must be released")
	}
	// so the person can try again after changing the proxy
	f.mu.Lock()
	f.createE = ""
	f.mu.Unlock()
	code, _ = o.do("POST", "/api/v1/system/upgrade", nil)
	want(t, "retry", code, 202)
}
