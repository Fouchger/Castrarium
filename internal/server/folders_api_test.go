package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"castrarium/internal/auth"
	"castrarium/internal/dockerctl"
)

type dockerFake struct {
	mu       sync.Mutex
	calls    []string
	startErr error // makes `docker run` (the helper container) fail
	version  bool  // makes `docker version` (the proxy check) fail
}

func (d *dockerFake) Run(_ context.Context, _ string, args ...string) ([]byte, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.calls = append(d.calls, strings.Join(args, " "))
	switch args[0] {
	case "version":
		if d.version {
			return []byte("Cannot connect"), errors.New("exit 1")
		}
	case "inspect":
		if strings.Contains(strings.Join(args, " "), "Config.Image") {
			return []byte("castrarium:test\n"), nil
		}
		return []byte("proj\n"), nil
	case "network":
		return nil, errors.New("none")
	case "run":
		if d.startErr != nil {
			return []byte("daemon said no"), d.startErr
		}
	}
	return nil, nil
}
func (d *dockerFake) LookPath(string) (string, error) { return "/usr/bin/docker", nil }

func (d *dockerFake) runs() (n int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, c := range d.calls {
		if strings.HasPrefix(c, "run ") {
			n++
		}
	}
	return
}

type foldersEnv struct {
	*env
	data    string // stands in for /data
	project string // stands in for /workspace
	fake    *dockerFake
}

func setupFolders(t *testing.T, withDocker bool) *foldersEnv {
	t.Helper()
	data, project := t.TempDir(), t.TempDir()
	old := dataRoot
	dataRoot = data
	t.Cleanup(func() { dataRoot = old })
	fake := &dockerFake{}
	if err := os.WriteFile(filepath.Join(project, "docker-compose.yml"), []byte("services: {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := dockerctl.Config{ProjectDir: project, HostDir: "/srv/castrarium", DockerHost: "tcp://socket-proxy:2375"}
	if !withDocker {
		cfg.DockerHost = ""
	}
	e := setupWith(t, func(o *Options) { o.Docker = dockerctl.New(cfg, fake) })
	return &foldersEnv{env: e, data: data, project: project, fake: fake}
}

func (e *foldersEnv) mkdir(t *testing.T, rel string) string {
	t.Helper()
	p := filepath.Join(e.data, rel)
	if err := os.MkdirAll(p, 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestRootFolderCRUDAndRules(t *testing.T) {
	e := setupFolders(t, true)
	o := e.admin(t)
	movies, movies2, tv := e.mkdir(t, "movies"), e.mkdir(t, "movies2"), e.mkdir(t, "series")
	e.mkdir(t, "movies/sub")
	e.mkdir(t, "music/a")
	if err := os.WriteFile(filepath.Join(e.data, "file.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	// many folders per type
	code, rf := o.do("POST", "/api/v1/rootfolder", map[string]any{"path": movies, "mediaType": "movie", "label": " Main "})
	want(t, "add movies", code, 201)
	if rf["label"] != "Main" || rf["accessible"] != true || rf["mediaType"] != "movie" || rf["path"] != movies {
		t.Fatalf("view: %v", rf)
	}
	for _, k := range []string{"id", "freeSpace", "totalSpace"} {
		if _, ok := rf[k]; !ok {
			t.Fatalf("no %s: %v", k, rf)
		}
	}
	if rf["totalSpace"].(float64) <= 0 || rf["freeSpace"].(float64) <= 0 {
		t.Fatalf("space: %v", rf)
	}
	id := fmt.Sprint(int64(rf["id"].(float64)))
	want(t, "second movie folder", func() int {
		c, _ := o.do("POST", "/api/v1/rootfolder", map[string]any{"path": movies2, "mediaType": "movie"})
		return c
	}(), 201)
	want(t, "series folder", func() int {
		c, _ := o.do("POST", "/api/v1/rootfolder", map[string]any{"path": tv, "mediaType": "tv"})
		return c
	}(), 201)

	bad := []struct {
		what string
		body map[string]any
		code int
	}{
		{"duplicate", map[string]any{"path": movies, "mediaType": "movie"}, 409},
		{"duplicate other type", map[string]any{"path": movies, "mediaType": "tv"}, 409},
		{"inside another", map[string]any{"path": movies + "/sub", "mediaType": "movie"}, 409},
		{"trailing slash duplicate", map[string]any{"path": movies + "/", "mediaType": "movie"}, 409},
		{"outside /data", map[string]any{"path": "/etc", "mediaType": "movie"}, 400},
		{"dotdot escape", map[string]any{"path": movies + "/../../etc", "mediaType": "movie"}, 400},
		{"sibling prefix", map[string]any{"path": e.data + "-other", "mediaType": "movie"}, 400},
		{"the data root itself", map[string]any{"path": e.data, "mediaType": "movie"}, 400},
		{"missing", map[string]any{"path": e.data + "/nope", "mediaType": "movie"}, 400},
		{"a file", map[string]any{"path": e.data + "/file.txt", "mediaType": "movie"}, 400},
		{"bad type", map[string]any{"path": e.data + "/music", "mediaType": "games"}, 400},
		{"no path", map[string]any{"mediaType": "movie"}, 400},
	}
	for _, b := range bad {
		code, out := o.do("POST", "/api/v1/rootfolder", b.body)
		if code != b.code || out["error"] == "" {
			t.Errorf("%s: got %d %v, want %d", b.what, code, out, b.code)
		}
	}
	// containing an existing one (a parent of /data/movies): cannot be done inside /data/x/y, so register a child first
	e.mkdir(t, "box/inner")
	want(t, "inner", func() int {
		c, _ := o.do("POST", "/api/v1/rootfolder", map[string]any{"path": e.data + "/box/inner", "mediaType": "other"})
		return c
	}(), 201)
	code, out := o.do("POST", "/api/v1/rootfolder", map[string]any{"path": e.data + "/box", "mediaType": "music"})
	want(t, "contains another", code, 409)
	if !strings.Contains(out["error"].(string), "contains") {
		t.Fatalf("message: %v", out)
	}

	// a symlink inside /data that points outside is refused
	if err := os.Symlink(t.TempDir(), filepath.Join(e.data, "escape")); err == nil {
		code, _ := o.do("POST", "/api/v1/rootfolder", map[string]any{"path": e.data + "/escape", "mediaType": "movie"})
		want(t, "symlink out of /data", code, 400)
	}

	// list and filter
	code, _ = o.do("GET", "/api/v1/rootfolder?mediaType=bad", nil)
	want(t, "bad filter", code, 400)
	if n := countRoots(t, o, "?mediaType=movie"); n != 2 {
		t.Fatalf("movie roots: %d", n)
	}
	if n := countRoots(t, o, ""); n != 4 {
		t.Fatalf("all roots: %d", n)
	}
	// an empty folder is flagged (a host path Docker cannot see is mounted as an empty folder); one with content is not
	if got := rootByPath(t, o, movies); got["empty"] != false {
		t.Fatalf("folder with content: %v", got)
	}
	if got := rootByPath(t, o, tv); got["accessible"] != true || got["empty"] != true {
		t.Fatalf("empty folder: %v", got)
	}
	// a folder that vanished is listed as not accessible
	if err := os.RemoveAll(movies2); err != nil {
		t.Fatal(err)
	}
	if got := rootByPath(t, o, movies2); got["accessible"] != false || got["freeSpace"].(float64) != 0 {
		t.Fatalf("missing folder: %v", got)
	}

	// edit, then the in-use hook
	code, out = o.do("PUT", "/api/v1/rootfolder/"+id, map[string]any{"mediaType": "other", "label": "Archive"})
	want(t, "put", code, 200)
	if out["mediaType"] != "other" || out["label"] != "Archive" || out["path"] != movies {
		t.Fatalf("put: %v", out)
	}
	code, _ = o.do("PUT", "/api/v1/rootfolder/"+id, map[string]any{"mediaType": "nope"})
	want(t, "put bad type", code, 400)
	code, _ = o.do("PUT", "/api/v1/rootfolder/99999", map[string]any{"mediaType": "movie"})
	want(t, "put missing", code, 404)

	old := rootFolderInUse
	rootFolderInUse = func(_ context.Context, p string) (bool, error) { return p == movies, nil }
	t.Cleanup(func() { rootFolderInUse = old })
	code, out = o.do("DELETE", "/api/v1/rootfolder/"+id, nil)
	want(t, "delete in use", code, 409)
	if out["error"] == "" {
		t.Fatalf("no message")
	}
	code, _ = o.do("PUT", "/api/v1/rootfolder/"+id, map[string]any{"mediaType": "movie"})
	want(t, "retype in use", code, 409)
	rootFolderInUse = old
	code, _ = o.do("DELETE", "/api/v1/rootfolder/"+id, nil)
	want(t, "delete", code, 204)
	code, _ = o.do("DELETE", "/api/v1/rootfolder/"+id, nil)
	want(t, "delete again", code, 404)
}

func countRoots(t *testing.T, c *client, q string) int {
	t.Helper()
	return len(listRoots(t, c, q))
}

func listRoots(t *testing.T, c *client, q string) []any {
	t.Helper()
	code, list := getList(t, c, "/api/v1/rootfolder"+q)
	want(t, "list roots", code, 200)
	return list
}

func rootByPath(t *testing.T, c *client, p string) map[string]any {
	t.Helper()
	for _, x := range listRoots(t, c, "") {
		if m := x.(map[string]any); m["path"] == p {
			return m
		}
	}
	t.Fatalf("no root folder %s", p)
	return nil
}

func TestFolderEndpointsNeedManageSettings(t *testing.T) {
	e := setupFolders(t, true)
	o := e.admin(t)
	plain, _ := e.member(t, o, "plain@example.com", auth.Request)
	mgr, _ := e.member(t, o, "mgr@example.com", auth.ManageSettings)
	anon := e.client()
	calls := []struct{ method, path string }{
		{"GET", "/api/v1/rootfolder"}, {"POST", "/api/v1/rootfolder"}, {"PUT", "/api/v1/rootfolder/1"}, {"DELETE", "/api/v1/rootfolder/1"},
		{"GET", "/api/v1/filesystem"}, {"GET", "/api/v1/settings/externalmounts"}, {"POST", "/api/v1/settings/externalmounts"},
		{"GET", "/api/v1/settings/externalmounts/status"}, {"GET", "/api/v1/settings/externalmounts/browse"},
		{"PATCH", "/api/v1/settings/externalmounts/1"}, {"DELETE", "/api/v1/settings/externalmounts/1"},
	}
	for _, c := range calls {
		if code, _ := plain.do(c.method, c.path, map[string]any{}); code != 403 {
			t.Errorf("member %s %s: %d", c.method, c.path, code)
		}
		if code, _ := anon.do(c.method, c.path, map[string]any{}); code != 401 {
			t.Errorf("anonymous %s %s: %d", c.method, c.path, code)
		}
		if code, _ := mgr.do(c.method, c.path, map[string]any{}); code == 401 || code == 403 {
			t.Errorf("manager %s %s: %d", c.method, c.path, code)
		}
	}
}

func TestFilesystemBrowseIsLimitedToData(t *testing.T) {
	e := setupFolders(t, true)
	o := e.admin(t)
	e.mkdir(t, "b/inner")
	e.mkdir(t, "a")
	e.mkdir(t, ".hidden")
	_ = os.WriteFile(filepath.Join(e.data, "f.txt"), nil, 0o644)

	code, out := o.do("GET", "/api/v1/filesystem", nil)
	want(t, "root", code, 200)
	if out["path"] != e.data || out["parent"] != nil || fmt.Sprint(out["directories"]) != "[a b]" {
		t.Fatalf("root listing: %v", out)
	}
	code, out = o.do("GET", "/api/v1/filesystem?path="+e.data+"/b", nil)
	want(t, "sub", code, 200)
	if out["parent"] != e.data || fmt.Sprint(out["directories"]) != "[inner]" {
		t.Fatalf("sub listing: %v", out)
	}
	for _, p := range []string{"/", "/etc", e.data + "/../", e.data + "/b/../../x", e.data + "-x", "relative"} {
		if code, _ := o.do("GET", "/api/v1/filesystem?path="+p, nil); code != 400 {
			t.Errorf("path %q: %d", p, code)
		}
	}
	if code, _ := o.do("GET", "/api/v1/filesystem?path="+e.data+"/missing", nil); code != 400 {
		t.Errorf("missing: %d", code)
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(e.data, "escape")); err == nil {
		if code, _ := o.do("GET", "/api/v1/filesystem?path="+e.data+"/escape", nil); code != 400 {
			t.Errorf("symlink out of /data: %d", code)
		}
	}
}

func TestHostBrowse(t *testing.T) {
	e := setupFolders(t, true)
	o := e.admin(t)
	old := hostFSRoot
	hostFSRoot = t.TempDir()
	t.Cleanup(func() { hostFSRoot = old })

	// nothing mounted (Windows dev): a clear message
	code, out := o.do("GET", "/api/v1/settings/externalmounts/browse", nil)
	want(t, "not mounted", code, 400)
	if !strings.Contains(out["error"].(string), "not mounted") {
		t.Fatalf("message: %v", out)
	}
	for _, d := range []string{"mnt/nas/movies", "mnt/nas/tv", "mnt/.hidden", "srv"} {
		_ = os.MkdirAll(filepath.Join(hostFSRoot, d), 0o755)
	}
	_ = os.Symlink(t.TempDir(), filepath.Join(hostFSRoot, "mnt", "escape"))
	code, out = o.do("GET", "/api/v1/settings/externalmounts/browse?path=/", nil)
	want(t, "roots", code, 200)
	if fmt.Sprint(out["directories"]) != "[mnt srv]" {
		t.Fatalf("roots: %v", out)
	}
	code, out = o.do("GET", "/api/v1/settings/externalmounts/browse?path=/mnt/nas", nil)
	want(t, "nas", code, 200)
	if fmt.Sprint(out["directories"]) != "[movies tv]" || out["parent"] != "/mnt" || out["path"] != "/mnt/nas" {
		t.Fatalf("nas: %v", out)
	}
	for _, p := range []string{"/etc", "/mnt/../etc", "/mnt/escape", "/home"} {
		code, _ := o.do("GET", "/api/v1/settings/externalmounts/browse?path="+p, nil)
		if code != 400 {
			t.Errorf("host path %q: %d", p, code)
		}
	}
	if code, out = o.do("GET", "/api/v1/settings/externalmounts/browse?path=/mnt/../srv", nil); code != 200 || out["path"] != "/srv" {
		t.Errorf("cleaned path: %d %v", code, out)
	}
}

func TestExternalMountLifecycle(t *testing.T) {
	e := setupFolders(t, true)
	o := e.admin(t)

	code, st := o.do("GET", "/api/v1/settings/externalmounts/status", nil)
	want(t, "status", code, 200)
	if st["available"] != true || st["hostDir"] != "/srv/castrarium" {
		t.Fatalf("status: %v", st)
	}

	// validation
	for what, body := range map[string]map[string]any{
		"bad name":    {"name": "Movies", "hostPath": "/mnt/m", "mediaType": "movie"},
		"slash name":  {"name": "a/b", "hostPath": "/mnt/m", "mediaType": "movie"},
		"relative":    {"name": "movies", "hostPath": "mnt/m", "mediaType": "movie"},
		"colon":       {"name": "movies", "hostPath": "/mnt/m:/etc", "mediaType": "movie"},
		"dotdot":      {"name": "movies", "hostPath": "/mnt/../etc", "mediaType": "movie"},
		"bad type":    {"name": "movies", "hostPath": "/mnt/m", "mediaType": "games"},
		"windows bad": {"name": "movies", "hostPath": `D:\media`, "mediaType": "movie"},
		"empty":       {},
	} {
		if code, out := o.do("POST", "/api/v1/settings/externalmounts", body); code != 400 || out["error"] == "" {
			t.Errorf("%s: %d %v", what, code, out)
		}
	}
	if n := e.fake.runs(); n != 0 {
		t.Fatalf("a rejected request recreated the app: %d", n)
	}

	// add three folders of one type (several per type), one Windows style
	for _, m := range []map[string]any{
		{"name": "movies", "hostPath": "/mnt/nas/movies", "mediaType": "movie"},
		{"name": "movies2", "hostPath": "/mnt/nas/movies2", "mediaType": "movie"},
		{"name": "music", "hostPath": "D:/media/music", "mediaType": "music"},
	} {
		code, out := o.do("POST", "/api/v1/settings/externalmounts", m)
		want(t, "add "+m["name"].(string), code, 201)
		if out["applied"] != true || out["containerPath"] != e.data+"/"+m["name"].(string) || out["rootFolderId"] == nil || out["message"] == "" {
			t.Fatalf("add result: %v", out)
		}
	}
	if e.fake.runs() != 3 {
		t.Fatalf("each change starts one helper container: %d", e.fake.runs())
	}
	// the root folder was registered at /data/<name> with its type
	if rf := rootByPath(t, o, e.data+"/movies2"); rf["mediaType"] != "movie" || rf["label"] != "movies2" || rf["accessible"] != false {
		t.Fatalf("root folder: %v", rf)
	}
	b, err := os.ReadFile(filepath.Join(e.project, "docker-compose.override.yml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{"castrarium:", `"/mnt/nas/movies:/data/movies"`, `"/mnt/nas/movies2:/data/movies2"`, `"D:/media/music:/data/music"`} {
		if !strings.Contains(string(b), w) {
			t.Fatalf("override lacks %s:\n%s", w, b)
		}
	}
	// the helper is told to recreate only our service, with the override
	last := e.fake.calls[len(e.fake.calls)-1]
	if !strings.Contains(last, "-f docker-compose.override.yml") || !strings.Contains(last, "up -d --no-deps castrarium") || !strings.Contains(last, "-p proj") {
		t.Fatalf("helper command: %s", last)
	}

	// conflicts
	code, _ = o.do("POST", "/api/v1/settings/externalmounts", map[string]any{"name": "movies", "hostPath": "/mnt/other", "mediaType": "movie"})
	want(t, "same name", code, 409)
	code, out := o.do("POST", "/api/v1/settings/externalmounts", map[string]any{"name": "again", "hostPath": "/mnt/nas/movies", "mediaType": "movie"})
	want(t, "same host path", code, 409)
	if !strings.Contains(out["error"].(string), "movies") {
		t.Fatalf("message: %v", out)
	}
	// a root folder already holding /data/<name> blocks the name (nesting), whatever its type
	e.mkdir(t, "taken/deep")
	_, _ = o.do("POST", "/api/v1/rootfolder", map[string]any{"path": e.data + "/taken/deep", "mediaType": "other"})
	// /data/taken is a parent of that root folder: the name "taken" would contain it
	code, _ = o.do("POST", "/api/v1/settings/externalmounts", map[string]any{"name": "taken", "hostPath": "/mnt/t", "mediaType": "other"})
	want(t, "overlaps a root folder", code, 409)

	// list
	code, ms := getList(t, o, "/api/v1/settings/externalmounts")
	want(t, "list", code, 200)

	if len(ms) != 3 || ms[0].(map[string]any)["name"] != "movies" {
		t.Fatalf("list: %v", ms)
	}
	id := fmt.Sprint(int64(ms[0].(map[string]any)["id"].(float64)))
	music := fmt.Sprint(int64(ms[2].(map[string]any)["id"].(float64)))

	// PATCH the type: no restart; the host path: restart
	before := e.fake.runs()
	code, out = o.do("PATCH", "/api/v1/settings/externalmounts/"+id, map[string]any{"mediaType": "tv"})
	want(t, "patch type", code, 200)
	if out["mediaType"] != "tv" || out["applied"] != true || e.fake.runs() != before {
		t.Fatalf("patch type: %v runs=%d", out, e.fake.runs())
	}
	if rf := rootByPath(t, o, e.data+"/movies"); rf["mediaType"] != "tv" {
		t.Fatalf("root folder not retagged: %v", rf)
	}
	code, out = o.do("PATCH", "/api/v1/settings/externalmounts/"+id, map[string]any{"hostPath": "/mnt/nas/films"})
	want(t, "patch path", code, 200)
	if e.fake.runs() != before+1 || out["hostPath"] != "/mnt/nas/films" {
		t.Fatalf("patch path: %v", out)
	}
	if b, _ := os.ReadFile(filepath.Join(e.project, "docker-compose.override.yml")); !strings.Contains(string(b), `"/mnt/nas/films:/data/movies"`) {
		t.Fatalf("override not updated:\n%s", b)
	}
	code, _ = o.do("PATCH", "/api/v1/settings/externalmounts/"+id, map[string]any{"hostPath": "/mnt/nas/movies2"})
	want(t, "patch to a used path", code, 409)
	code, _ = o.do("PATCH", "/api/v1/settings/externalmounts/"+id, map[string]any{"hostPath": "/a:b"})
	want(t, "patch bad path", code, 400)
	code, _ = o.do("PATCH", "/api/v1/settings/externalmounts/"+id, map[string]any{})
	want(t, "patch nothing", code, 400)
	code, _ = o.do("PATCH", "/api/v1/settings/externalmounts/9999", map[string]any{"mediaType": "tv"})
	want(t, "patch missing", code, 404)

	// delete: blocked while the library uses it
	old := rootFolderInUse
	rootFolderInUse = func(_ context.Context, p string) (bool, error) { return p == e.data+"/music", nil }
	t.Cleanup(func() { rootFolderInUse = old })
	runs := e.fake.runs()
	code, _ = o.do("DELETE", "/api/v1/settings/externalmounts/"+music, nil)
	want(t, "delete in use", code, 409)
	if e.fake.runs() != runs {
		t.Fatal("blocked delete recreated the app")
	}
	rootFolderInUse = old
	code, out = o.do("DELETE", "/api/v1/settings/externalmounts/"+music, nil)
	want(t, "delete", code, 200)
	if out["applied"] != true || e.fake.runs() != runs+1 {
		t.Fatalf("delete: %v", out)
	}
	if b, _ := os.ReadFile(filepath.Join(e.project, "docker-compose.override.yml")); strings.Contains(string(b), "music") {
		t.Fatalf("override still has music:\n%s", b)
	}
	for _, x := range listRoots(t, o, "") {
		if x.(map[string]any)["path"] == e.data+"/music" {
			t.Fatal("root folder of the removed mapping is still registered")
		}
	}
	code, _ = o.do("DELETE", "/api/v1/settings/externalmounts/"+music, nil)
	want(t, "delete again", code, 404)
}

func TestExternalMountHelperFailureIsReported(t *testing.T) {
	e := setupFolders(t, true)
	o := e.admin(t)
	e.fake.startErr = errors.New("exit 125")
	code, out := o.do("POST", "/api/v1/settings/externalmounts", map[string]any{"name": "movies", "hostPath": "/mnt/m", "mediaType": "movie"})
	want(t, "add", code, 201)
	if out["applied"] != false || !strings.Contains(out["message"].(string), "daemon said no") {
		t.Fatalf("result: %v", out)
	}
	// the mapping and override are kept so a later `docker compose up -d` applies them
	if b, _ := os.ReadFile(filepath.Join(e.project, "docker-compose.override.yml")); !strings.Contains(string(b), "/data/movies") {
		t.Fatalf("override:\n%s", b)
	}
}

func TestExternalFoldersUnavailable(t *testing.T) {
	for _, name := range []string{"no proxy", "proxy down"} {
		e := setupFolders(t, name == "proxy down") // dataRoot is global: set up one at a time
		e.fake.version = true
		o := e.admin(t)
		code, st := o.do("GET", "/api/v1/settings/externalmounts/status", nil)
		want(t, name+": status", code, 200)
		if st["available"] != false || !strings.HasPrefix(st["reason"].(string), "External Folders not available: ") {
			t.Fatalf("%s: status %v", name, st)
		}
		// nothing is saved and nothing is restarted
		code, out := o.do("POST", "/api/v1/settings/externalmounts", map[string]any{"name": "movies", "hostPath": "/mnt/m", "mediaType": "movie"})
		want(t, name+": add", code, 503)
		if !strings.Contains(out["error"].(string), "not available") {
			t.Fatalf("%s: %v", name, out)
		}
		code, ms := getList(t, o, "/api/v1/settings/externalmounts")
		want(t, name+": list", code, 200)
		if len(ms) != 0 || e.fake.runs() != 0 {
			t.Fatalf("%s: state changed", name)
		}
		if _, err := os.Stat(filepath.Join(e.project, "docker-compose.override.yml")); err == nil {
			t.Fatalf("%s: override written", name)
		}
		// root folders still work without Docker
		e.mkdir(t, "movies")
		code, _ = o.do("POST", "/api/v1/rootfolder", map[string]any{"path": e.data + "/movies", "mediaType": "movie"})
		want(t, name+": root folder", code, 201)
	}
}

// getList is GET for endpoints that answer with a JSON array (client.do only decodes objects).
func getList(t *testing.T, c *client, path string) (int, []any) {
	t.Helper()
	req, _ := http.NewRequest("GET", c.e.srv.URL+path, nil)
	resp, err := c.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out []any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

// The page waits for the app to restart before it calls an added or removed folder live. A mount point left behind by
// an earlier mapping already looks Accessible in the old process, so the page needs something that changes on restart.
func TestExternalMountBootID(t *testing.T) {
	e := setupFolders(t, true)
	o := e.admin(t)
	e.mkdir(t, "again") // the mount point an earlier mapping with this name left behind

	code, st := o.do("GET", "/api/v1/settings/externalmounts/status", nil)
	want(t, "status", code, 200)
	boot, _ := st["bootId"].(string)
	if boot == "" {
		t.Fatalf("status has no bootId: %v", st)
	}

	code, add := o.do("POST", "/api/v1/settings/externalmounts", map[string]any{"name": "again", "hostPath": "/mnt/again", "mediaType": "movie"})
	want(t, "add", code, 201)
	if add["bootId"] != boot {
		t.Fatalf("add answered with bootId %v, status said %v", add["bootId"], boot)
	}
	// Before the restart the old process already lists the name as accessible: that alone must not be taken as live.
	code, st = o.do("GET", "/api/v1/settings/externalmounts/status", nil)
	want(t, "status after add", code, 200)
	ms, _ := st["mounts"].([]any)
	if len(ms) != 1 || ms[0].(map[string]any)["accessible"] != true || st["bootId"] != boot {
		t.Fatalf("status after add: %v", st)
	}

	code, del := o.do("DELETE", "/api/v1/settings/externalmounts/"+fmt.Sprint(int64(add["id"].(float64))), nil)
	want(t, "remove", code, 200)
	if del["bootId"] != boot {
		t.Fatalf("remove answered with bootId %v, status said %v", del["bootId"], boot)
	}

	// A new process (the restarted app) names itself differently.
	if a, b := newBootID(), newBootID(); a == b || a == boot || len(a) != 16 {
		t.Fatalf("boot ids: %q %q %q", a, b, boot)
	}
}
