package server

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"castrarium/internal/auth"
)

func TestMediaManagementSettings(t *testing.T) {
	e := setupWith(t, func(o *Options) {})
	o := e.admin(t)
	plain, _ := e.member(t, o, "mm@example.com", auth.Request)
	code, _ := plain.do("GET", "/api/v1/settings/media-management", nil)
	want(t, "needs Manage Settings", code, 403)

	code, res := o.do("GET", "/api/v1/settings/media-management", nil)
	want(t, "read", code, 200)
	s := res["settings"].(map[string]any)["series"].(map[string]any)
	if s["useHardlinks"] != false || s["minimumFreeSpaceMb"].(float64) != 100 || s["episodeTitleRequired"] != "always" || s["recycleCleanupDays"].(float64) != 7 ||
		s["propersAndRepacks"] != "preferAndUpgrade" || s["chmodFolder"] != "755" || s["importExtraFiles"] != false || s["setPermissions"] != false {
		t.Fatalf("defaults: %v", s)
	}

	bad := map[string]string{
		`{"chmodFolder":"999"}`:                              "octal",
		`{"minimumFreeSpaceMb":-1}`:                          "Minimum Free Space",
		`{"recycleBin":"relative/bin"}`:                      "full path",
		`{"importExtraFiles":true,"extraFileExtensions":""}`: "at least one extension",
		`{"rejectedExtensions":"exe;bat"}`:                   "Rejected",
		`{"propersAndRepacks":"sometimes"}`:                  "propersAndRepacks",
	}
	for body, frag := range bad {
		code, r := o.do("PUT", "/api/v1/settings/media-management/series", json.RawMessage(body))
		want(t, "refused "+body, code, 400)
		if msg, _ := r["error"].(string); !strings.Contains(msg, frag) {
			t.Fatalf("%s: %v", body, r)
		}
	}
	code, _ = o.do("PUT", "/api/v1/settings/media-management/music", json.RawMessage(`{}`))
	want(t, "unknown app", code, 404)

	code, r := o.do("PUT", "/api/v1/settings/media-management/movie", json.RawMessage(`{"useHardlinks":true,"rejectedExtensions":".EXE, bat","changeFileDate":"inCinemas","recycleBin":"/tmp/bin","minimumFreeSpaceMb":5}`))
	want(t, "save", code, 200)
	if r["rejectedExtensions"] != "exe,bat" || r["useHardlinks"] != true {
		t.Fatalf("saved: %v", r)
	}
	_, res = o.do("GET", "/api/v1/settings/media-management", nil)
	m := res["settings"].(map[string]any)["movie"].(map[string]any)
	if m["changeFileDate"] != "inCinemas" || m["minimumFreeSpaceMb"].(float64) != 5 {
		t.Fatalf("movie: %v", m)
	}
	if res["settings"].(map[string]any)["series"].(map[string]any)["useHardlinks"] != false {
		t.Fatal("series must keep its own settings")
	}
	code, _ = o.do("PUT", "/api/v1/settings/media-management/movie", json.RawMessage(`{"changeFileDate":"localAirDate"}`))
	want(t, "an episode choice is not a movie choice", code, 400)
}

func TestMediaMgmtImportFile(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "dl", "Movie.mkv")
	if err := os.MkdirAll(filepath.Dir(src), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src, []byte("video"), 0o644); err != nil {
		t.Fatal(err)
	}
	m := defaultMediaMgmt()
	m.UseHardlinks = true

	dst := filepath.Join(dir, "lib", "A", "Movie.mkv")
	if err := m.importFile(src, dst); err != nil {
		t.Fatal(err)
	}
	a, _ := os.Stat(src)
	b, _ := os.Stat(dst)
	if !os.SameFile(a, b) {
		t.Fatal("hardlinks are on: the library file must be the same file")
	}
	m.UseHardlinks = false
	dst2 := filepath.Join(dir, "lib", "B", "Movie.mkv")
	if err := m.importFile(src, dst2); err != nil {
		t.Fatal(err)
	}
	c, _ := os.Stat(dst2)
	if os.SameFile(a, c) {
		t.Fatal("hardlinks are off: the library file must be a copy")
	}
	if err := m.importFile(src, dst2); err == nil || !strings.Contains(err.Error(), "exists") && err.Error() == "" {
		t.Fatalf("an existing file is left alone: %v", err)
	}

	m.RejectedExtensions = "mkv"
	if err := m.importFile(src, filepath.Join(dir, "lib", "C", "Movie.mkv")); err != errRejected {
		t.Fatalf("rejected: %v", err)
	}
	m.RejectedExtensions = ""
	m.MinimumFreeSpaceMB = 1 << 30 // more than any disk has
	if err := m.importFile(src, filepath.Join(dir, "lib", "D", "Movie.mkv")); err == nil || !strings.Contains(err.Error(), "free space") {
		if _, ok := freeBytes(dir); ok {
			t.Fatalf("free space: %v", err)
		}
	}
	m.SkipFreeSpaceCheck = true
	m.SetPermissions, m.ChmodFolder = true, "750"
	dst3 := filepath.Join(dir, "lib", "E", "Movie.mkv")
	if err := m.importFile(src, dst3); err != nil {
		t.Fatalf("the free space check is off: %v", err)
	}
	if i, _ := os.Stat(dst3); i.Mode().Perm() != 0o640 {
		t.Fatalf("mode: %v", i.Mode().Perm())
	}
}

func TestMediaMgmtRecycleBin(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	f := filepath.Join(dir, "lib", "Movie.mkv")
	_ = os.MkdirAll(filepath.Dir(f), 0o755)
	_ = os.WriteFile(f, []byte("x"), 0o644)
	m := defaultMediaMgmt()
	if err := removeOrRecycle(m, f); err != nil {
		t.Fatal(err) // no bin: deleted
	}
	if _, err := os.Stat(f); !os.IsNotExist(err) {
		t.Fatal("deleted")
	}

	// an old entry in the bin is removed when something new goes in; a folder is moved whole
	old := filepath.Join(bin, "old.mkv")
	_ = os.MkdirAll(bin, 0o755)
	_ = os.WriteFile(old, []byte("o"), 0o644)
	past := time.Now().Add(-10 * 24 * time.Hour)
	_ = os.Chtimes(old, past, past)
	folder := filepath.Join(dir, "lib", "Show")
	_ = os.MkdirAll(filepath.Join(folder, "S1"), 0o755)
	_ = os.WriteFile(filepath.Join(folder, "S1", "e1.mkv"), []byte("e"), 0o644)
	m.RecycleBin = bin
	if err := removeOrRecycleAll(m, folder); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(folder); !os.IsNotExist(err) {
		t.Fatal("the folder must leave the library")
	}
	if _, err := os.Stat(filepath.Join(bin, "Show", "S1", "e1.mkv")); err != nil {
		t.Fatalf("in the bin: %v", err)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatal("an entry older than 7 days is cleaned up")
	}
	// the same name again does not overwrite
	_ = os.MkdirAll(folder, 0o755)
	_ = os.WriteFile(filepath.Join(folder, "n.mkv"), []byte("n"), 0o644)
	if err := removeOrRecycleAll(m, folder); err != nil {
		t.Fatal(err)
	}
	if es, _ := os.ReadDir(bin); len(es) != 2 {
		t.Fatalf("bin holds %d entries", len(es))
	}
}
