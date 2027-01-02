package cardigann

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The download block: the link a search gives is a detail page, and the selectors find the torrent or the magnet on it.
func TestDownloadFromDetailPage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/login":
			http.SetCookie(w, &http.Cookie{Name: "sid", Value: "ok", Path: "/"})
			http.Redirect(w, r, "/home", http.StatusFound)
		case "/home":
			_, _ = w.Write([]byte(`<a class="logout">out</a>`))
		case "/details/1": // a torrent link, relative
			if c, err := r.Cookie("sid"); err != nil || c.Value != "ok" {
				http.Redirect(w, r, "/login", http.StatusFound)
				return
			}
			_, _ = w.Write([]byte(`<html><a class="ad" href="/buy">Buy</a><a class="t" href="../get/1.torrent">Download</a></html>`))
		case "/details/2": // a magnet
			_, _ = w.Write([]byte(`<html><a class="t" href="magnet:?xt=urn:btih:3A3A0679B8DFEA662662EB7FBDED03A7DC8E6210&amp;dn=x">Magnet</a></html>`))
		case "/details/3": // nothing to find
			_, _ = w.Write([]byte(`<html><p>gone</p></html>`))
		case "/get/1.torrent":
			if c, err := r.Cookie("sid"); err != nil || c.Value != "ok" {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			_, _ = w.Write([]byte("d4:infod6:lengthi5eee"))
		default:
			_, _ = w.Write([]byte("ok"))
		}
	}))
	defer srv.Close()
	def := func(download string) *Definition {
		d, err := Parse([]byte(strings.ReplaceAll(`
id: x
name: X
type: private
links: [SITE]
caps: {categorymappings: [{id: 1, cat: Other}], modes: {search: [q]}}
login:
  path: /login
  method: get
  test: {path: /home, selector: a.logout}
`+download+`
search: {paths: [{path: s}], rows: {selector: tr}, fields: {title: {selector: td}, download: {selector: a, attribute: href}}}
`, "SITE", srv.URL)))
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	ctx := context.Background()
	with := def("download:\n  selectors:\n    - {selector: a.t, attribute: href}")

	got, err := New(with, nil).Download(ctx, srv.URL+"/details/1")
	if err != nil || string(got.File) != "d4:infod6:lengthi5eee" || got.Magnet != "" {
		t.Fatalf("a torrent behind a detail page, with the session: %+v %v", got, err)
	}
	got, err = New(with, nil).Download(ctx, srv.URL+"/details/2")
	if err != nil || !strings.HasPrefix(got.Magnet, "magnet:?xt=urn:btih:3A3A") || got.File != nil {
		t.Fatalf("a magnet on the detail page: %+v %v", got, err)
	}
	if _, err = New(with, nil).Download(ctx, srv.URL+"/details/3"); err == nil || !strings.Contains(err.Error(), "no download link") {
		t.Fatalf("a page without a link: %v", err)
	}
	got, err = New(with, nil).Download(ctx, "magnet:?xt=urn:btih:3A3A0679B8DFEA662662EB7FBDED03A7DC8E6210")
	if err != nil || got.Magnet == "" {
		t.Fatalf("a magnet link needs no page: %+v %v", got, err)
	}

	// no download block: the link is the torrent itself, fetched with the session
	got, err = New(def(""), nil).Download(ctx, srv.URL+"/get/1.torrent")
	if err != nil || string(got.File) != "d4:infod6:lengthi5eee" {
		t.Fatalf("a direct link with the session: %+v %v", got, err)
	}
}
