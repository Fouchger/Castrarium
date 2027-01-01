package server

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"castrarium/internal/musicbrainz"
)

// ---- a tagged file: an MP3 whose ID3v2.3 block names an artist by MusicBrainz id ----

func id3Text(id, text string) []byte {
	body := append([]byte{0}, text...)
	n := make([]byte, 4)
	binary.BigEndian.PutUint32(n, uint32(len(body)))
	return append(append(append([]byte(id), n...), 0, 0), body...)
}

func id3Described(desc, val string) []byte {
	body := append(append(append([]byte{0}, desc...), 0), val...)
	n := make([]byte, 4)
	binary.BigEndian.PutUint32(n, uint32(len(body)))
	return append(append(append([]byte("TXXX"), n...), 0, 0), body...)
}

func taggedMP3(artistID, artist string) []byte {
	frames := append(id3Text("TPE2", artist), id3Described("MusicBrainz Album Artist Id", artistID)...)
	n := len(frames)
	h := []byte{'I', 'D', '3', 3, 0, 0, byte(n >> 21 & 0x7f), byte(n >> 14 & 0x7f), byte(n >> 7 & 0x7f), byte(n & 0x7f)}
	return append(append(h, frames...), 0xFF, 0xFB, 0x90, 0)
}

func writeBytes(t *testing.T, p string, b []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestReadFolderTagsTakesTheMajorityAlbumArtist(t *testing.T) {
	dir := t.TempDir()
	other := "dddddddd-0001-4000-8000-000000000009"
	writeBytes(t, filepath.Join(dir, "A1", "01 a.mp3"), taggedMP3(mbBand1, "Band One"))
	writeBytes(t, filepath.Join(dir, "A2", "01 a.mp3"), taggedMP3(mbBand1, "Band One"))
	writeBytes(t, filepath.Join(dir, "A3", "01 a.mp3"), taggedMP3(other, "Guest"))
	writeBytes(t, filepath.Join(dir, "A4", "01 a.flac"), []byte("not a flac"))
	files, _ := findTrackFiles(dir)
	tg := readFolderTags(dir, files)
	if tg == nil || tg.MBID != mbBand1 || tg.Name != "Band One" || tg.Albums != 2 || tg.Tagged != 3 {
		t.Fatalf("%+v", tg)
	}
	plain := t.TempDir()
	writeBytes(t, filepath.Join(plain, "A", "01 a.mp3"), []byte{0xFF, 0xFB, 0x90, 0, 0, 0, 0, 0})
	files, _ = findTrackFiles(plain)
	if readFolderTags(plain, files) != nil {
		t.Fatal("an untagged folder has no tags")
	}
}

func TestFolderKind(t *testing.T) {
	root := t.TempDir()
	// an artist: albums (one with disc folders) hold the audio
	writeFile(t, filepath.Join(root, "Artist", "Album One", "01 a.flac"), 10)
	writeFile(t, filepath.Join(root, "Artist", "Album Two", "CD1", "01 a.flac"), 10)
	writeFile(t, filepath.Join(root, "Artist", "Album Two", "CD2", "01 a.flac"), 10)
	// the library itself, one level up: music/<artist>/<album>/<track>
	writeFile(t, filepath.Join(root, "music", "Artist A", "Album", "01 a.flac"), 10)
	writeFile(t, filepath.Join(root, "music", "Artist B", "Album", "01 a.flac"), 10)
	// no usable audio, and audio straight in the artist folder
	writeFile(t, filepath.Join(root, "Empty", "readme.txt"), 1)
	writeFile(t, filepath.Join(root, "Loose", "01 a.flac"), 10)
	for name, want := range map[string]string{"Artist": kindArtist, "music": kindLibrary, "Empty": kindEmpty, "Loose": kindEmpty} {
		dir := filepath.Join(root, name)
		files, _ := findTrackFiles(dir)
		if got := folderKind(dir, files); got != want {
			t.Errorf("%s: got %s, want %s", name, got, want)
		}
	}
	if n := looseAudioFiles(root); n != 0 {
		t.Errorf("loose files in the root: %d", n)
	}
	writeFile(t, filepath.Join(root, "stray.mp3"), 1)
	if n := looseAudioFiles(root); n != 1 {
		t.Errorf("loose files in the root: %d", n)
	}
}

func TestDuplicateFolders(t *testing.T) {
	got := duplicateFolders([]string{"Bryan Adams", "Bryan Adams & Hans Zimmer", "Bryan Adams; Hans Zimmer", "Hans Zimmer & Bryan Adams",
		"Bryan Adams (" + mbBand1 + ")", "Coldplay", "P!nk", "Pink"})
	want := map[string]string{"Bryan Adams; Hans Zimmer": "Bryan Adams & Hans Zimmer", "Hans Zimmer & Bryan Adams": "Bryan Adams & Hans Zimmer",
		"Bryan Adams (" + mbBand1 + ")": "Bryan Adams"}
	if len(got) != len(want) {
		t.Fatalf("%v", got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%q: %q, want %q", k, got[k], v)
		}
	}
}

func TestMusicBrainzErrorKinds(t *testing.T) {
	for code, kind := range map[int]musicbrainz.Kind{503: musicbrainz.KindBusy, 429: musicbrainz.KindRateLimited, 403: musicbrainz.KindBlocked, 500: musicbrainz.KindOther} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "x", code) }))
		c := musicbrainz.New(srv.URL, "test")
		c.Interval, c.RetryWait = 0, time.Millisecond
		_, err := c.Artist(context.Background(), mbBand1)
		srv.Close()
		if musicbrainz.KindOf(err) != kind || musicbrainz.StatusOf(err) != code {
			t.Errorf("%d: kind %q status %d (%v)", code, musicbrainz.KindOf(err), musicbrainz.StatusOf(err), err)
		}
		if p := mbProblem(err); p == nil || p.Message == "" || (code == 503 && !strings.Contains(p.Message, "busy")) {
			t.Errorf("%d: problem %+v", code, p)
		}
	}
	gone := httptest.NewServer(http.NotFoundHandler())
	url := gone.URL
	gone.Close()
	c := musicbrainz.New(url, "test")
	c.Interval = 0
	if _, err := c.Artist(context.Background(), mbBand1); musicbrainz.KindOf(err) != musicbrainz.KindNetwork {
		t.Errorf("unreachable: %v", err)
	}
	if mbProblem(musicbrainz.ErrNotFound).Kind != "other" || mbProblem(nil) != nil || errors.Is(musicbrainz.ErrNotFound, &musicbrainz.Error{}) {
		t.Error("not found and nil are not request failures")
	}
}

func TestMusicImportLookupUsesTagsAndExplainsFailures(t *testing.T) {
	e, stub := setupMusicLibrary(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "owner login", o.login("owner@example.com", "owner-password"), 200)
	root := t.TempDir()
	rootID := e.addMusicRoot(t, root)
	// tagged but named nothing like the artist: the tag decides
	writeBytes(t, filepath.Join(root, "Some Folder", "Record", "01 a.mp3"), taggedMP3(mbBand1, "Band One"))
	writeBytes(t, filepath.Join(root, "Other Folder", "Record", "01 a.mp3"), taggedMP3(mbBand2, "Band Two"))
	writeFile(t, filepath.Join(root, "Untagged Act", "Album", "01 a.flac"), 10)
	writeFile(t, filepath.Join(root, "music", "Someone", "Album", "01 a.flac"), 10)
	writeFile(t, filepath.Join(root, "Empty Folder", "notes.txt"), 1)
	writeFile(t, filepath.Join(root, "Bryan Adams & Hans Zimmer", "A", "01 a.flac"), 10)
	writeFile(t, filepath.Join(root, "Bryan Adams; Hans Zimmer", "A", "01 a.flac"), 10)
	writeFile(t, filepath.Join(root, "stray.mp3"), 1)
	lookup := func(name string) map[string]any {
		t.Helper()
		code, v := o.do("GET", fmt.Sprintf("/api/v1/libraryimport/music/folders/%d/lookup?name=%s", rootID, strings.ReplaceAll(name, " ", "%20")), nil)
		want(t, "lookup "+name, code, 200)
		return v
	}

	// the list: a duplicate row is marked, loose files are counted
	code, list := o.do("GET", fmt.Sprintf("/api/v1/libraryimport/music/folders/%d/artists", rootID), nil)
	want(t, "list", code, 200)
	if list["looseFiles"].(float64) != 1 {
		t.Fatalf("looseFiles: %v", list["looseFiles"])
	}
	dupOf := map[string]any{}
	for _, r := range list["results"].([]any) {
		m := r.(map[string]any)
		dupOf[m["folderName"].(string)] = m["duplicateOf"]
	}
	if dupOf["Bryan Adams; Hans Zimmer"] != "Bryan Adams & Hans Zimmer" || dupOf["Bryan Adams & Hans Zimmer"] != nil {
		t.Fatalf("duplicates: %v", dupOf)
	}

	// MusicBrainz up: the tag id selects the artist whatever the folder is called
	v := lookup("Some Folder")
	sel := v["selected"].(map[string]any)
	if v["kind"] != "artist" || sel["mbid"] != mbBand1 || v["tagged"].(map[string]any)["mbid"] != mbBand1 || v["problem"] != nil {
		t.Fatalf("tagged: %v", v)
	}

	// MusicBrainz busy: the tagged folder is still offered, from its tags, with the reason; an untagged one has the reason only
	stub.down.Store(503)
	v = lookup("Other Folder") // not asked before, so not answered from the client cache
	sel = v["selected"].(map[string]any)
	pr := v["problem"].(map[string]any)
	if sel["mbid"] != mbBand2 || sel["fromTags"] != true || sel["name"] != "Band Two" || pr["kind"] != "busy" || pr["status"].(float64) != 503 {
		t.Fatalf("busy, tagged: %v", v)
	}
	v = lookup("Untagged Act")
	pr = v["problem"].(map[string]any)
	if v["selected"] != nil || len(v["candidates"].([]any)) != 0 || pr["kind"] != "busy" || !strings.Contains(pr["message"].(string), "busy") {
		t.Fatalf("busy, untagged: %v", v)
	}
	stub.down.Store(0)

	// the library folder and the empty folder are not artists, and need no MusicBrainz call
	before := stub.requests.Load()
	v = lookup("music")
	if v["kind"] != "library" || v["selected"] != nil || !strings.Contains(v["message"].(string), "artist folders") {
		t.Fatalf("library: %v", v)
	}
	v = lookup("Empty Folder")
	if v["kind"] != "empty" || !strings.Contains(v["message"].(string), "track number") {
		t.Fatalf("empty: %v", v)
	}
	if stub.requests.Load() != before {
		t.Fatal("a folder that is not an artist must not be looked up")
	}

	// search box: an honest reason instead of "could not be reached"
	stub.down.Store(429)
	code, body := o.do("GET", "/api/v1/libraryimport/music/lookup?term=Band", nil)
	want(t, "search while limited", code, 502)
	if msg, _ := body["error"].(string); !strings.Contains(msg, "too many requests") {
		t.Fatalf("search message: %v", body)
	}
	stub.down.Store(0)
}
