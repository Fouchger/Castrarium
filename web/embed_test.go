package web

import (
	"io/fs"
	"strings"
	"testing"
)

func read(t *testing.T, name string) string {
	t.Helper()
	b, err := fs.ReadFile(Static(), name)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return strings.ReplaceAll(string(b), "\r\n", "\n")
}

// The notices that TMDB, IMDb and Jellyfin require (issue #162) are in the UI files, on every page that shows their
// data or logo.
func TestRequiredNotices(t *testing.T) {
	credits := read(t, "js/credits.js")
	for _, s := range []string{
		"This product uses TMDB and the TMDB APIs but is not endorsed, certified, or otherwise approved by TMDB.",
		"/img/ext/tmdb.svg",
		"licensed under",
		"https://creativecommons.org/licenses/by-sa/4.0/",
		"Jellyfin",
	} {
		if !strings.Contains(credits, s) {
			t.Errorf("js/credits.js is missing %q", s)
		}
	}
	// every page that shows TMDB data or the sign-in backdrops loads the footer and its styles
	for _, page := range []string{"index.html", "login.html", "setup.html", "resetpassword.html"} {
		h := read(t, page)
		if !strings.Contains(h, `<script src="/js/credits.js"></script>`) || !strings.Contains(h, `href="/css/credits.css"`) {
			t.Errorf("%s does not load the credits footer", page)
		}
	}
	// the IMDb line is shown with the IMDb score
	title := read(t, "js/title.js")
	if !strings.Contains(title, "Information courtesy of IMDb (") || !strings.Contains(title, "https://www.imdb.com") || !strings.Contains(title, "). Used with permission.") {
		t.Error("js/title.js does not show the IMDb line with the IMDb score")
	}
	// the Jellyfin icon keeps its CC BY-SA 4.0 header
	icon := read(t, "img/jellyfin-icon.svg")
	if !strings.Contains(icon, "Creative Commons Attribution-ShareAlike 4.0") || !strings.Contains(icon, "Jellyfin contributors") {
		t.Error("img/jellyfin-icon.svg lost its licence header")
	}
	// one copy of each media server logo: the duplicates in img/ext are gone and nothing points at them
	for _, n := range []string{"plex", "jellyfin", "emby"} {
		if _, err := fs.Stat(Static(), "img/ext/"+n+".svg"); err == nil {
			t.Errorf("img/ext/%s.svg is a duplicate of img/%s.svg", n, n)
		}
		if _, err := fs.Stat(Static(), "img/"+n+".svg"); err != nil {
			t.Errorf("img/%s.svg: %v", n, err)
		}
	}
	if !strings.Contains(title, "/^(plex|jellyfin|emby)$/") {
		t.Error("js/title.js does not take the media server logos from img/")
	}
}
