package server

import (
	"fmt"
	"path/filepath"
	"testing"
)

// The quality profile of a library series: the default, import, edit, clearing and a bad id.
func TestSeriesQualityProfile(t *testing.T) {
	e := setupSeriesLibrary(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "owner login", o.login("owner@example.com", "owner-password"), 200)
	_, a := o.do("POST", "/api/v1/qualityprofile", map[string]any{"mediaType": "tv", "name": "Standard"})
	_, b := o.do("POST", "/api/v1/qualityprofile", map[string]any{"mediaType": "tv", "name": "Best"})
	bID := int64(b["id"].(float64))
	_ = a

	root := t.TempDir()
	e.addTVRoot(t, root)
	show := filepath.Join(root, "Game Show (2011)")
	writeFile(t, filepath.Join(show, "Season 1", "Game.Show.S01E01.1080p.WEB-DL.mkv"), 1000)
	code, out := o.do("POST", "/api/v1/libraryimport/series", []map[string]any{{"path": show, "tmdbId": 1399, "qualityProfileId": 99999}})
	want(t, "import", code, 200)
	if st := out["results"].([]any)[0].(map[string]any)["status"].(float64); st != 400 {
		t.Fatalf("an unknown profile must be refused: %v", out)
	}
	code, _ = o.do("POST", "/api/v1/libraryimport/series", []map[string]any{{"path": show, "tmdbId": 1399}})
	want(t, "import with the default", code, 200)
	code, body := o.do("GET", "/api/v1/library/series", nil)
	want(t, "list", code, 200)
	s := body["results"].([]any)[0].(map[string]any)
	if s["qualityProfileName"] != "Standard" {
		t.Fatalf("a new series takes the default profile: %v", s)
	}
	id := fmt.Sprint(int64(s["id"].(float64)))
	code, s = o.do("PUT", "/api/v1/library/series/"+id, map[string]any{"qualityProfileId": bID})
	want(t, "edit", code, 200)
	if s["qualityProfileName"] != "Best" {
		t.Fatalf("edited profile: %v", s)
	}
	code, _ = o.do("PUT", "/api/v1/library/series/"+id, map[string]any{"qualityProfileId": 99999})
	want(t, "bad profile", code, 400)
	code, s = o.do("PUT", "/api/v1/library/series/"+id, map[string]any{"monitored": true})
	want(t, "edit without a profile", code, 200)
	if s["qualityProfileName"] != "Best" {
		t.Fatalf("an edit that leaves the profile out keeps it: %v", s)
	}
	code, _ = o.do("PUT", "/api/v1/library/series/editor", map[string]any{"seriesIds": []int64{int64(s["id"].(float64))}, "qualityProfileId": 0})
	want(t, "editor clears", code, 200)
	code, s = o.do("GET", "/api/v1/library/series/"+id, nil)
	want(t, "get", code, 200)
	if s["qualityProfileId"] != nil {
		t.Fatalf("cleared profile: %v", s)
	}
}

// The same for a library movie.
func TestMovieQualityProfile(t *testing.T) {
	e := setupLibrary(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "owner login", o.login("owner@example.com", "owner-password"), 200)
	o.do("POST", "/api/v1/qualityprofile", map[string]any{"mediaType": "movie", "name": "Standard"})
	_, b := o.do("POST", "/api/v1/qualityprofile", map[string]any{"mediaType": "movie", "name": "Best"})
	bID := int64(b["id"].(float64))

	root := t.TempDir()
	e.addRoot(t, root)
	d1, d2 := filepath.Join(root, "Movie 603 (1999)"), filepath.Join(root, "Movie 949 (1995)")
	writeFile(t, filepath.Join(d1, "Movie.1999.1080p.WEB-DL.mkv"), 100)
	writeFile(t, filepath.Join(d2, "Movie.1995.1080p.WEB-DL.mkv"), 100)
	code, out := o.do("POST", "/api/v1/libraryimport/movies", []map[string]any{
		{"path": d1, "tmdbId": 603},
		{"path": d2, "tmdbId": 949, "qualityProfileId": bID},
	})
	want(t, "import", code, 200)
	for _, x := range out["results"].([]any) {
		if x.(map[string]any)["status"].(float64) != 201 {
			t.Fatalf("import: %v", out)
		}
	}
	code, body := o.do("GET", "/api/v1/library/movies?sort=qualityProfile", nil)
	want(t, "list", code, 200)
	names := []string{}
	ids := map[string]string{}
	for _, m := range body["results"].([]any) {
		mm := m.(map[string]any)
		names = append(names, fmt.Sprint(mm["qualityProfileName"]))
		ids[fmt.Sprint(mm["tmdbId"])] = fmt.Sprint(int64(mm["id"].(float64)))
	}
	if fmt.Sprint(names) != "[Best Standard]" {
		t.Fatalf("profiles (sorted by name): %v", names)
	}
	code, m := o.do("PUT", "/api/v1/library/movies/"+ids["603"], map[string]any{"qualityProfileId": bID})
	want(t, "edit", code, 200)
	if m["qualityProfileName"] != "Best" {
		t.Fatalf("edited: %v", m)
	}
	code, _ = o.do("PUT", "/api/v1/library/movies/"+ids["603"], map[string]any{"qualityProfileId": 99999})
	want(t, "bad profile", code, 400)
	code, m = o.do("PUT", "/api/v1/library/movies/"+ids["603"], map[string]any{"qualityProfileId": 0})
	want(t, "clear", code, 200)
	if m["qualityProfileId"] != nil {
		t.Fatalf("cleared: %v", m)
	}
}
