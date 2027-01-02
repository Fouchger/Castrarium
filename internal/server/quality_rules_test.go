package server

import (
	"testing"
)

// The stock profiles are what Radarr and Sonarr start with, and every one of them passes the validation that
// a person's own profile must pass.
func TestStockProfiles(t *testing.T) {
	for _, kind := range []string{"movie", "tv"} {
		ps := stockProfiles(kind)
		if len(ps) != 6 || ps[0].Name != "Any" || ps[5].Name != "HD - 720p/1080p" || !ps[5].Upgrade || ps[0].Upgrade {
			t.Fatalf("%s: stock profiles %v", kind, ps)
		}
		for _, p := range ps {
			items, cutoff := stockItems(kind, p.Allowed, p.Cutoff)
			if msg := validateItems(kind, items, cutoff); msg != "" {
				t.Errorf("%s %s: %s", kind, p.Name, msg)
			}
		}
	}
	// HD - 720p/1080p: cutoff Bluray-1080p; the WEB pairs are groups, and a group's members follow it
	items, cutoff := stockItems("tv", stockProfiles("tv")[5].Allowed, stockProfiles("tv")[5].Cutoff)
	var web720 *qitem
	for i := range items {
		if items[i].Name == "WEB 720p" {
			web720 = &items[i]
		}
		if items[i].Quality != nil && items[i].Quality.Name == "Bluray-1080p" && items[i].itemID() != cutoff {
			t.Errorf("cutoff %d is not Bluray-1080p (%d)", cutoff, items[i].itemID())
		}
	}
	if web720 == nil || web720.ID < 1000 || len(web720.Items) != 2 || !web720.Allowed || !web720.Items[0].Allowed {
		t.Fatalf("WEB 720p group: %+v", web720)
	}
	// a quality in a group has the group as its cutoff
	_, cut := stockItems("movie", qids("movie", "WEBDL-720p", "WEBRip-720p"), qids("movie", "WEBDL-720p")[0])
	if cut < 1000 {
		t.Errorf("cutoff in a group must be the group id, got %d", cut)
	}
}

func TestValidateItems(t *testing.T) {
	good := func() ([]qitem, int) { return stockItems("movie", qids("movie", "Bluray-1080p", "Bluray-720p"), qids("movie", "Bluray-1080p")[0]) }
	items, cutoff := good()
	if msg := validateItems("movie", items, cutoff); msg != "" {
		t.Fatal(msg)
	}
	for name, f := range map[string]func(it []qitem, c int) ([]qitem, int, string){
		"no quality allowed": func(it []qitem, c int) ([]qitem, int, string) {
			for i := range it {
				it[i].Allowed = false
			}
			return it, c, "Must have at least one allowed quality."
		},
		"cutoff not allowed": func(it []qitem, c int) ([]qitem, int, string) { return it, qids("movie", "CAM")[0], "Cutoff must be an allowed quality." },
		"quality missing":    func(it []qitem, c int) ([]qitem, int, string) { return it[1:], c, "Every quality must be in the profile." },
		"quality twice":      func(it []qitem, c int) ([]qitem, int, string) { return append(it, it[len(it)-1]), c, "A quality can be in the profile only once." },
		"unknown quality":    func(it []qitem, c int) ([]qitem, int, string) { it[0].Quality = &qref{ID: 999}; return it, c, "Unknown quality 999." },
	} {
		it, c := good()
		it, c, want := f(it, c)
		if msg := validateItems("movie", it, c); msg != want {
			t.Errorf("%s: %q, want %q", name, msg, want)
		}
	}
	// groups: a name, at least two qualities, their own id
	it, c := good()
	for i := range it {
		if it[i].Name == "WEB 720p" {
			it[i].Name = "  "
		}
	}
	if msg := validateItems("movie", it, c); msg != "A group needs a name." {
		t.Errorf("unnamed group: %q", msg)
	}
	it, c = good()
	for i := range it {
		if it[i].Name == "WEB 720p" {
			it[i].Name = "web 1080p"
		}
	}
	if msg := validateItems("movie", it, c); msg != "Group names must be different." {
		t.Errorf("same group name: %q", msg)
	}
	it, c = good()
	for i := range it {
		if it[i].Name == "WEB 720p" {
			it[i].Items = it[i].Items[:1]
		}
	}
	if msg := validateItems("movie", it, c); msg != "A group needs at least two qualities." && msg != "Every quality must be in the profile." {
		t.Errorf("small group: %q", msg)
	}
}
