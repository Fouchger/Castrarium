package upgrade

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type fake struct {
	calls   []string
	health  []string // answers of the health poll of the app, consumed in order; the last one repeats
	image   string   // what the app container reports as its image
	fail    map[string]string // a command containing the key fails with this output
	onUp    func()
	pgImage string
}

func (f *fake) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	line := name + " " + strings.Join(args, " ")
	f.calls = append(f.calls, line)
	for k, out := range f.fail {
		if strings.Contains(line, k) {
			return []byte(out), errors.New("failed")
		}
	}
	switch {
	case strings.Contains(line, "inspect -f {{.Config.Image}} castrarium-postgres"):
		return []byte(f.pgImage + "\n"), nil
	case strings.Contains(line, "{{.NetworkSettings.Networks}}") || strings.Contains(line, "NetworkSettings.Networks"):
		return []byte("castrarium_castrarium \n"), nil
	case strings.Contains(line, "{{.Config.Image}} castrarium"):
		return []byte(f.image + "\n"), nil
	case strings.Contains(line, "State.Running"):
		return []byte("true\n"), nil
	case strings.Contains(line, "State.Health"):
		h := "healthy|running"
		if len(f.health) > 0 {
			h = f.health[0]
			if len(f.health) > 1 {
				f.health = f.health[1:]
			}
		}
		return []byte(h + "\n"), nil
	case strings.Contains(line, " up -d"):
		if f.onUp != nil {
			f.onUp()
		}
	case strings.Contains(line, "docker run --rm --user 65532"):
		// the backup: write the file the container would have written
		i := strings.Index(line, "/backups/")
		name := line[i+len("/backups/"):]
		name = name[:strings.Index(name, ".partial")]
		dir := BackupDir(f.ws())
		_ = os.WriteFile(filepath.Join(dir, name+".partial"), []byte("PGDMP"), 0o600)
	}
	return nil, nil
}

var wsDir string

func (f *fake) ws() string { return wsDir }

const composeOld = "services:\n  castrarium:\n    image: ghcr.io/fouchger/castrarium:${CASTRARIUM_VERSION:-0.0.3}\n  postgres:\n    image: postgres:19-alpine\n"
const composeNew = "services:\n  castrarium:\n    image: ghcr.io/fouchger/castrarium:${CASTRARIUM_VERSION:-0.0.4}\n  postgres:\n    image: postgres:19-alpine\n"

func setup(t *testing.T) (Env, *fake, Fetch) {
	ws := t.TempDir()
	wsDir = ws
	os.WriteFile(filepath.Join(ws, "docker-compose.yml"), []byte(composeOld), 0o644)
	os.WriteFile(filepath.Join(ws, ".env"), []byte("A=1\nCASTRARIUM_VERSION=0.0.3\nB=2\n"), 0o600)
	f := &fake{image: "ghcr.io/fouchger/castrarium:0.0.3", pgImage: "postgres:19-alpine"}
	body := map[string]string{"http://x/RELEASE": "version=0.0.4\nsource=abc\n", "http://x/docker-compose.yml": composeNew}
	fetch := func(_ context.Context, u string) ([]byte, error) {
		if b, ok := body[u]; ok {
			return []byte(b), nil
		}
		return nil, errors.New("404")
	}
	e := Env{Workspace: ws, HostDir: "/srv/castrarium", Project: "castrarium", ReleaseURL: "http://x/RELEASE", From: "0.0.3", By: "admin", Helper: "castrarium-upgrade-1",
		DBHost: "postgres", DBUser: "castrarium", DBName: "castrarium", DBPassword: "secret", DBSize: 1 << 20, Wait: 2 * time.Second, Poll: time.Millisecond,
		Free: func(string) int64 { return 100 << 30 }}
	// once the app is recreated it reports the new image
	f.onUp = func() {
		b, _ := os.ReadFile(filepath.Join(ws, "docker-compose.yml"))
		if strings.Contains(string(b), "0.0.4") {
			f.image = "ghcr.io/fouchger/castrarium:0.0.4"
		} else {
			f.image = "ghcr.io/fouchger/castrarium:0.0.3"
		}
	}
	return e, f, fetch
}

func TestVersions(t *testing.T) {
	if v, err := ParseRelease("version=0.0.4\nsource=x"); err != nil || v != "0.0.4" {
		t.Fatal(v, err)
	}
	for _, bad := range []string{"", "version=latest", "version=1.2.3; x", "version=1.2"} {
		if _, err := ParseRelease(bad); err == nil {
			t.Fatalf("%q", bad)
		}
	}
	if !Newer("0.0.9", "0.0.10") || Newer("0.0.4", "0.0.4") || Newer("dev", "1.0.0") || Newer("1.0.0", "0.9.9") {
		t.Fatal("Newer")
	}
	if ComposePostgresMajor(composeNew) != 19 || ImagePostgresMajor("postgres:18-alpine") != 18 || ImagePostgresMajor("postgres@sha256:abc") != 0 {
		t.Fatal("majors")
	}
}

func TestUpgradeSucceeds(t *testing.T) {
	e, f, fetch := setup(t)
	st := Execute(context.Background(), e, f, fetch)
	if st.State != "done" || st.To != "0.0.4" || !strings.HasPrefix(st.Backup, "backups/castrarium-") {
		t.Fatalf("%+v", st)
	}
	cur, _ := os.ReadFile(filepath.Join(e.Workspace, "docker-compose.yml"))
	prev, _ := os.ReadFile(filepath.Join(e.Workspace, "docker-compose.yml.previous"))
	if !strings.Contains(string(cur), "0.0.4}") || string(prev) != composeOld {
		t.Fatalf("compose files: %s | %s", cur, prev)
	}
	env, _ := os.ReadFile(filepath.Join(e.Workspace, ".env"))
	if string(env) != "A=1\nCASTRARIUM_VERSION=0.0.4\nB=2\n" {
		t.Fatalf(".env: %q", env)
	}
	if _, err := os.Stat(filepath.Join(e.Workspace, st.Backup)); err != nil {
		t.Fatal("backup missing")
	}
	if _, err := os.Stat(filepath.Join(e.Workspace, "backups", LockFile)); err == nil {
		t.Fatal("lock left behind")
	}
	// recreated only the app, and the backup ran before the compose file was replaced
	var up, backup int = -1, -1
	for i, c := range f.calls {
		if strings.Contains(c, " up -d --no-deps castrarium") {
			up = i
		}
		if strings.Contains(c, "docker run --rm --user 65532") {
			backup = i
		}
		if strings.Contains(c, " up -d") && !strings.Contains(c, "--no-deps castrarium") {
			t.Fatalf("recreated more than the app: %s", c)
		}
	}
	if backup < 0 || up < 0 || backup > up {
		t.Fatalf("order: backup %d up %d", backup, up)
	}
	if s, err := ReadStatus(e.Workspace); err != nil || s.State != "done" {
		t.Fatal("status file", err)
	}
	if strings.Contains(strings.Join(st.Steps, "\n"), "secret") {
		t.Fatal("the password must not reach the status")
	}
}

func TestUpgradeRollsBackWhenUnhealthy(t *testing.T) {
	e, f, fetch := setup(t)
	f.health = []string{"unhealthy|running", "healthy|running"} // the new one fails, then the old one is fine
	st := Execute(context.Background(), e, f, fetch)
	if st.State != "rolledback" {
		t.Fatalf("%+v", st)
	}
	cur, _ := os.ReadFile(filepath.Join(e.Workspace, "docker-compose.yml"))
	env, _ := os.ReadFile(filepath.Join(e.Workspace, ".env"))
	if string(cur) != composeOld || string(env) != "A=1\nCASTRARIUM_VERSION=0.0.3\nB=2\n" {
		t.Fatalf("not put back: %s %q", cur, env)
	}
	if !strings.Contains(st.Message, "./upgrade.sh --restore backups/") {
		t.Fatalf("message: %s", st.Message)
	}
}

func TestUpgradeRollsBackWhenPullFails(t *testing.T) {
	e, f, fetch := setup(t)
	f.fail = map[string]string{" pull castrarium": "denied: unauthorized"}
	st := Execute(context.Background(), e, f, fetch)
	if st.State != "rolledback" || !strings.Contains(st.Message, "Pulling the new image failed") {
		t.Fatalf("%+v", st)
	}
}

func TestUpgradeRefusals(t *testing.T) {
	cases := []struct {
		name  string
		tweak func(*Env, *fake, *Fetch)
		want  string
	}{
		{"not older", func(e *Env, f *fake, _ *Fetch) { e.From = "0.0.4" }, "not older"},
		{"newer than main", func(e *Env, f *fake, _ *Fetch) { e.From = "0.1.0" }, "not older"},
		{"dev build", func(e *Env, f *fake, _ *Fetch) { e.From = "dev-abc" }, "development build"},
		{"postgres major changes", func(e *Env, f *fake, _ *Fetch) { f.pgImage = "postgres:18-alpine" }, "from PostgreSQL 18 to 19"},
		{"disk too small", func(e *Env, f *fake, _ *Fetch) { e.Free = func(string) int64 { return 10 << 20 }; e.DBSize = 500 << 20 }, "Not enough free space"},
		{"proxy forbids", func(e *Env, f *fake, _ *Fetch) { f.fail = map[string]string{"network ls": "403 Forbidden"} }, "set NETWORKS: 1"},
		{"proxy down", func(e *Env, f *fake, _ *Fetch) { f.fail = map[string]string{"ps -q": "connection refused"} }, "cannot be reached"},
		{"github unreachable", func(e *Env, f *fake, fe *Fetch) { *fe = func(context.Context, string) ([]byte, error) { return nil, errors.New("x") } }, "could not be read from GitHub"},
		{"junk release", func(e *Env, f *fake, fe *Fetch) {
			*fe = func(context.Context, string) ([]byte, error) { return []byte("version=0.0.4 && rm -rf /"), nil }
		}, "could not be read"},
	}
	for _, c := range cases {
		e, f, fetch := setup(t)
		c.tweak(&e, f, &fetch)
		st := Execute(context.Background(), e, f, fetch)
		if st.State != "refused" || !strings.Contains(st.Message, c.want) {
			t.Fatalf("%s: %+v", c.name, st)
		}
		for _, call := range f.calls {
			if strings.Contains(call, " up -d") || strings.Contains(call, "docker run") {
				t.Fatalf("%s: changed something: %s", c.name, call)
			}
		}
		b, _ := os.ReadFile(filepath.Join(e.Workspace, "docker-compose.yml"))
		if string(b) != composeOld {
			t.Fatalf("%s: compose file changed", c.name)
		}
	}
}

func TestLock(t *testing.T) {
	e, f, _ := setup(t)
	ctx := context.Background()
	if err := Lock(ctx, f, e.Workspace, "h1"); err != nil {
		t.Fatal(err)
	}
	// h1 still running: a second upgrade is refused
	if err := Lock(ctx, f, e.Workspace, "h2"); !errors.Is(err, ErrBusy) {
		t.Fatalf("second lock: %v", err)
	}
	// h1 gone: the stale lock is taken over
	f.fail = map[string]string{"inspect -f {{.State.Running}} h1": "no such container"}
	if err := Lock(ctx, f, e.Workspace, "h2"); err != nil {
		t.Fatalf("stale lock: %v", err)
	}
	Unlock(e.Workspace)
}
