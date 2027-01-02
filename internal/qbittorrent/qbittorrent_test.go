package qbittorrent

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMergeConfKeepsOtherKeys(t *testing.T) {
	existing := "[BitTorrent]\nSession\\Port=1111\nSession\\Interface=tun0\n\n[Preferences]\nWebUI\\Username=old\nWebUI\\Password_PBKDF2=@ByteArray(x:y)\nGeneral\\Locale=fr\n"
	out, err := MergeConf(existing, ConfInput{User: "castrarium", Password: "secret-pass", SavePath: "/data/downloads/torrents/others/", TempPath: "/data/downloads/torrents/incomplete/", Port: 6881})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Session\\Port=6881", "Session\\Interface=tun0", "WebUI\\Username=castrarium", "General\\Locale=en", "[LegalNotice]\nAccepted=true", "[WebUI]\nAddress=*", "Session\\DefaultSavePath=/data/downloads/torrents/others/"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "Password_PBKDF2=@ByteArray(x:y)") || !strings.Contains(out, "Password_PBKDF2=@ByteArray(") {
		t.Errorf("the password hash must be replaced:\n%s", out)
	}
	if strings.Contains(out, "secret-pass") {
		t.Error("the plain password must never be written")
	}
	// No password given keeps the hash the file has.
	out2, _ := MergeConf(out, ConfInput{User: "castrarium", SavePath: "/a/", TempPath: "/b/", Port: 6881})
	if !strings.Contains(out2, "WebUI\\Password_PBKDF2=@ByteArray(") || strings.Count(out2, "Password_PBKDF2") != 1 {
		t.Errorf("an empty password keeps the old hash:\n%s", out2)
	}
	// From nothing.
	out3, _ := MergeConf("", ConfInput{User: "u", Password: "p", SavePath: "/a/", TempPath: "/b/", Port: 6881})
	if !strings.HasPrefix(out3, "[Application]") || strings.Count(out3, "[BitTorrent]") != 1 {
		t.Errorf("new file:\n%s", out3)
	}
}

func TestPasswordHashFormat(t *testing.T) {
	a, _ := passwordHashWith("adminadmin", []byte("0123456789abcdef"))
	b, _ := passwordHashWith("adminadmin", []byte("0123456789abcdef"))
	c, _ := passwordHashWith("other", []byte("0123456789abcdef"))
	if a != b || a == c || !strings.HasPrefix(a, "@ByteArray(MDEyMzQ1Njc4OWFiY2RlZg==:") || !strings.HasSuffix(a, ")") {
		t.Fatalf("hash: %s", a)
	}
}

func fakeQBT(t *testing.T, cats map[string]string, noContent bool) *httptest.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v2/auth/login", func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		if r.Form.Get("username") != "u" || r.Form.Get("password") != "p" {
			if noContent {
				w.WriteHeader(http.StatusUnauthorized)
			} else {
				w.Write([]byte("Fails."))
			}
			return
		}
		http.SetCookie(w, &http.Cookie{Name: "SID", Value: "x", Path: "/"})
		if noContent {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.Write([]byte("Ok."))
	})
	authed := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if _, err := r.Cookie("SID"); err != nil {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			h(w, r)
		}
	}
	mux.HandleFunc("/api/v2/app/version", authed(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("v5.1.2")) }))
	mux.HandleFunc("/api/v2/app/webapiVersion", authed(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("2.11.2")) }))
	mux.HandleFunc("/api/v2/app/preferences", authed(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"save_path":"/data/downloads/torrents/others/"}`))
	}))
	mux.HandleFunc("/api/v2/torrents/categories", authed(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"radarr-download":{"name":"radarr-download","savePath":"` + cats["radarr-download"] + `"}}`))
	}))
	mux.HandleFunc("/api/v2/torrents/createCategory", authed(func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		cats[r.Form.Get("category")] = r.Form.Get("savePath")
	}))
	mux.HandleFunc("/api/v2/torrents/editCategory", authed(func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		cats[r.Form.Get("category")] = r.Form.Get("savePath")
	}))
	return httptest.NewServer(mux)
}

func TestClient(t *testing.T) {
	cats := map[string]string{"radarr-download": "/old"}
	newer := fakeQBT(t, map[string]string{}, true) // qBittorrent 5.x answers 204 to a good sign-in and 401 to a bad one
	defer newer.Close()
	if _, err := New(newer.URL, "u", "p", nil).Test(context.Background()); err != nil {
		t.Fatalf("204 sign-in: %v", err)
	}
	if _, err := New(newer.URL, "u", "bad", nil).Test(context.Background()); !errors.Is(err, ErrLogin) {
		t.Fatalf("401 sign-in: %v", err)
	}
	srv := fakeQBT(t, cats, false)
	defer srv.Close()
	ctx := context.Background()
	in, err := New(srv.URL, "u", "p", nil).Test(ctx)
	if err != nil || in.Version != "v5.1.2" || in.SavePath != "/data/downloads/torrents/others/" || in.APIVersion != "2.11.2" {
		t.Fatalf("test: %+v %v", in, err)
	}
	if _, err := New(srv.URL, "u", "wrong", nil).Test(ctx); !errors.Is(err, ErrLogin) {
		t.Fatalf("a wrong password must be ErrLogin: %v", err)
	}
	created, changed, err := New(srv.URL, "u", "p", nil).EnsureCategories(ctx, []Category{{"radarr-download", "/data/downloads/radarr/download"}, {"sonarr-download", "/data/downloads/sonarr/download"}})
	if err != nil || created != 1 || changed != 1 || cats["sonarr-download"] != "/data/downloads/sonarr/download" || cats["radarr-download"] != "/data/downloads/radarr/download" {
		t.Fatalf("categories: created=%d changed=%d %v %v", created, changed, err, cats)
	}
	srv.Close()
	if _, err := New(srv.URL, "u", "p", nil).Test(ctx); !errors.Is(err, ErrUnreachable) {
		t.Fatalf("a closed server must be ErrUnreachable: %v", err)
	}
}

func TestTrackerCategories(t *testing.T) {
	got := TrackerCategories("torrentleech")
	m := map[string]string{}
	for _, c := range got {
		m[c.Name] = c.SavePath
	}
	// the layout of Castrarium V1
	exp := map[string]string{
		"torrentleech_radarr-download": "/data/downloads/torrentleech/download", "torrentleech_radarr-complete": "/data/downloads/torrentleech/complete-movie",
		"torrentleech_sonarr-download": "/data/downloads/torrentleech/download", "torrentleech_sonarr-complete": "/data/downloads/torrentleech/complete-tv",
		"torrentleech_lidarr-download": "/data/downloads/torrentleech/download", "torrentleech_lidarr-complete": "/data/downloads/torrentleech/complete-music",
	}
	if len(got) != 6 || len(m) != 6 {
		t.Fatalf("torrentleech: %v", got)
	}
	for n, p := range exp {
		if m[n] != p {
			t.Errorf("%s: want %q, got %q", n, p, m[n])
		}
	}
	if TrackerCategories("fixture") != nil || TrackerCategories("") != nil {
		t.Fatal("a tracker without its own categories must get none")
	}
}
