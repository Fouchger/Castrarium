package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// stubJellyfin imitates the parts of a Jellyfin server Castrarium talks to.
type stubJellyfin struct {
	srv       *httptest.Server
	mu        sync.Mutex
	failKeys  bool     // make POST /Auth/Keys fail once
	devices   []string // ids passed to DELETE /Devices
	forwarded []string // X-Forwarded-For seen on sign-in
	qcAuth    bool
	signIns   int
}

const stubAPIKey = "apikey1234567890"

// avatarUserID is a user id as Jellyfin writes them (32 hex characters); only this user has a picture on the stub.
const avatarUserID = "0123456789abcdef0123456789abcdef"

func newStub(t *testing.T) *stubJellyfin {
	s := &stubJellyfin{}
	users := map[string][3]string{ // name -> password, id, admin(yes/no)
		"admin": {"adminpw", "u-admin", "yes"},
		"bob":   {"bobpw1234", "u-bob", "no"},
		"carol": {"carolpw12", "u-carol", "no"},
		"dave":  {"davepw123", avatarUserID, "no"},
	}
	login := func(name string) map[string]any {
		u := users[name]
		return map[string]any{
			"User":        map[string]any{"Id": u[1], "Name": name, "ServerId": "srv1", "Policy": map[string]any{"IsAdministrator": u[2] == "yes"}},
			"AccessToken": "tok-" + name,
		}
	}
	mux := http.NewServeMux()
	js := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
	}
	mux.HandleFunc("GET /UserImage", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("UserId") != avatarUserID {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write([]byte("\x89PNG-dave"))
	})
	mux.HandleFunc("GET /System/Info/Public", func(w http.ResponseWriter, r *http.Request) {
		js(w, map[string]string{"ServerName": "Stub Server", "Id": "srv1", "Version": "10.9.0"})
	})
	mux.HandleFunc("POST /Users/AuthenticateByName", func(w http.ResponseWriter, r *http.Request) {
		var b struct{ Username, Pw string }
		_ = json.NewDecoder(r.Body).Decode(&b)
		s.mu.Lock()
		s.signIns++
		s.forwarded = append(s.forwarded, r.Header.Get("X-Forwarded-For"))
		s.mu.Unlock()
		u, ok := users[b.Username]
		if !ok || u[0] != b.Pw || !strings.Contains(r.Header.Get("Authorization"), "DeviceId=") {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		js(w, login(b.Username))
	})
	needKey := func(w http.ResponseWriter, r *http.Request) bool {
		a := r.Header.Get("Authorization")
		if strings.Contains(a, `Token="`+stubAPIKey+`"`) || strings.Contains(a, `Token="tok-admin"`) {
			return true
		}
		http.Error(w, "no", http.StatusUnauthorized)
		return false
	}
	mux.HandleFunc("POST /Auth/Keys", func(w http.ResponseWriter, r *http.Request) {
		if !needKey(w, r) {
			return
		}
		s.mu.Lock()
		fail := s.failKeys
		s.failKeys = false
		s.mu.Unlock()
		if fail {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /Auth/Keys", func(w http.ResponseWriter, r *http.Request) {
		if needKey(w, r) {
			js(w, map[string]any{"Items": []map[string]string{{"AppName": "Other", "AccessToken": "x"}, {"AppName": "Castrarium", "AccessToken": stubAPIKey}}})
		}
	})
	mux.HandleFunc("GET /Users", func(w http.ResponseWriter, r *http.Request) {
		if !needKey(w, r) {
			return
		}
		out := []map[string]any{}
		for n, u := range users {
			out = append(out, map[string]any{"Id": u[1], "Name": n, "Policy": map[string]any{"IsAdministrator": u[2] == "yes"}})
		}
		js(w, out)
	})
	mux.HandleFunc("GET /Library/MediaFolders", func(w http.ResponseWriter, r *http.Request) {
		if needKey(w, r) {
			js(w, map[string]any{"Items": []map[string]string{
				{"Id": "l1", "Name": "Movies", "Type": "CollectionFolder", "CollectionType": "movies"},
				{"Id": "l2", "Name": "Shows", "Type": "CollectionFolder", "CollectionType": "tvshows"},
				{"Id": "l3", "Name": "Music", "Type": "CollectionFolder", "CollectionType": "music"},
				{"Id": "l4", "Name": "Folder", "Type": "Folder", "CollectionType": "movies"},
			}})
		}
	})
	mux.HandleFunc("GET /Items", func(w http.ResponseWriter, r *http.Request) {
		if !needKey(w, r) {
			return
		}
		q := r.URL.Query()
		start, _ := strconv.Atoi(q.Get("StartIndex"))
		size, _ := strconv.Atoi(q.Get("Limit"))
		total := 60
		if q.Get("ParentId") == "l2" {
			total = 4
		}
		items := []map[string]any{}
		for i := start; i < start+size && i < total; i++ {
			items = append(items, map[string]any{"Id": fmt.Sprintf("%s-%d", q.Get("ParentId"), i), "Name": fmt.Sprintf("Item %d", i), "ProductionYear": 2010, "DateCreated": "2024-05-01T10:00:00.0000000Z", "ProviderIds": map[string]string{"Tmdb": fmt.Sprint(500 + i), "Imdb": "tt0000002"}})
		}
		js(w, map[string]any{"TotalRecordCount": total, "Items": items})
	})
	mux.HandleFunc("DELETE /Devices", func(w http.ResponseWriter, r *http.Request) {
		if needKey(w, r) {
			s.mu.Lock()
			s.devices = append(s.devices, r.URL.Query().Get("id"))
			s.mu.Unlock()
			w.WriteHeader(http.StatusNoContent)
		}
	})
	mux.HandleFunc("POST /QuickConnect/Initiate", func(w http.ResponseWriter, r *http.Request) {
		js(w, map[string]string{"Code": "123456", "Secret": "abcdef0123456789abcdef0123456789"})
	})
	mux.HandleFunc("GET /QuickConnect/Connect", func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		js(w, map[string]bool{"Authenticated": s.qcAuth})
	})
	mux.HandleFunc("POST /Users/AuthenticateWithQuickConnect", func(w http.ResponseWriter, r *http.Request) {
		var b struct{ Secret string }
		_ = json.NewDecoder(r.Body).Decode(&b)
		if b.Secret != "abcdef0123456789abcdef0123456789" {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		js(w, login("carol"))
	})
	s.srv = httptest.NewServer(mux)
	t.Cleanup(s.srv.Close)
	return s
}

func (s *stubJellyfin) addr() map[string]any {
	host, port, _ := net.SplitHostPort(strings.TrimPrefix(s.srv.URL, "http://"))
	p, _ := strconv.Atoi(port)
	return map[string]any{"hostname": host, "port": p, "serverType": 2}
}

func (s *stubJellyfin) setup(c *client, user, pw string) (int, map[string]any) {
	b := s.addr()
	b["username"], b["password"], b["email"] = user, pw, user+"@example.com"
	return c.do("POST", "/api/v1/auth/jellyfin", b)
}

func errOf(m map[string]any) string { e, _ := m["error"].(string); return e }

func TestFirstRunCreatesOwnerFromJellyfinAdmin(t *testing.T) {
	e := setup(t)
	jf := newStub(t)
	c := e.client()

	// the wizard first checks which server an address is
	code, info := c.do("POST", "/api/v1/auth/jellyfin/server-info", jf.addr())
	want(t, "server-info", code, 200)
	if info["name"] != "Stub Server" {
		t.Fatalf("info = %v", info)
	}
	code, out := c.do("POST", "/api/v1/auth/jellyfin/server-info", map[string]any{"hostname": "169.254.169.254"})
	want(t, "link-local is refused", code, 502)
	if errOf(out) != "CONNECTION_ERROR" {
		t.Fatalf("out = %v", out)
	}
	code, out = c.do("POST", "/api/v1/auth/jellyfin/server-info", map[string]any{"hostname": "a/b@c"})
	want(t, "bad host", code, 400)
	if errOf(out) != "INVALID_URL" {
		t.Fatalf("out = %v", out)
	}

	code, out = jf.setup(c, "bob", "bobpw1234")
	want(t, "non-admin cannot be owner", code, 403)
	if errOf(out) != "NOT_ADMIN" {
		t.Fatalf("out = %v", out)
	}
	if n, _ := e.users.Count(context.Background()); n != 0 {
		t.Fatal("no user may exist after a refused first run")
	}
	code, out = jf.setup(c, "admin", "wrong")
	want(t, "bad password", code, 403)
	if errOf(out) != "INVALID_CREDENTIALS" {
		t.Fatalf("out = %v", out)
	}

	// the owner's email is required, as the setup form requires it
	nb := jf.addr()
	nb["username"], nb["password"] = "admin", "adminpw"
	code, out = c.do("POST", "/api/v1/auth/jellyfin", nb)
	want(t, "first run without an email", code, 400)
	code, out = jf.setup(c, "admin", "adminpw")
	want(t, "first run", code, 200)
	c.csrf, _ = out["csrfToken"].(string)
	if out["id"].(float64) != 1 || int64(out["permissions"].(float64)) != 2 || out["userType"].(float64) != 3 {
		t.Fatalf("owner = %v", out)
	}
	if out["jellyfinAuthToken"] != nil || strings.Contains(fmt.Sprint(out), "tok-admin") {
		t.Fatalf("token leaked: %v", out)
	}
	// secrets are encrypted at rest
	var tokCol, settingsJSON string
	e.pool.QueryRow(context.Background(), `SELECT jellyfin_auth_token FROM users WHERE id=1`).Scan(&tokCol)
	e.pool.QueryRow(context.Background(), `SELECT value::text FROM settings WHERE key='jellyfin'`).Scan(&settingsJSON)
	if !strings.HasPrefix(tokCol, "v1:") || strings.Contains(tokCol, "tok-admin") ||
		strings.Contains(settingsJSON, stubAPIKey) || !strings.Contains(settingsJSON, `"apiKeyEnc": "v1:`) {
		t.Fatalf("not encrypted: %q / %s", tokCol, settingsJSON)
	}

	code, me := c.do("GET", "/api/v1/auth/me", nil)
	want(t, "signed in", code, 200)
	if me["email"] != "admin@example.com" {
		t.Fatalf("me = %v", me)
	}
	_, pub := c.do("GET", "/api/v1/settings/public", nil)
	if pub["mediaServerType"].(float64) != 2 || pub["mediaServerName"] != "Stub Server" || pub["initialized"] != false {
		t.Fatalf("public = %v", pub)
	}

	// finish the wizard: libraries, then initialise
	code, libs := c.doList("GET", "/api/v1/settings/jellyfin/library?sync=true&enable=l2")
	want(t, "libraries", code, 200)
	if len(libs) != 2 || libs[0]["enabled"] != false || libs[1]["enabled"] != true || libs[1]["name"] != "Shows" {
		t.Fatalf("libs = %v", libs)
	}
	code, _ = c.do("POST", "/api/v1/settings/initialize", nil)
	want(t, "initialize", code, 200)

	// setup is closed for everyone from now on
	code, out = e.client().do("POST", "/api/v1/auth/jellyfin/server-info", jf.addr())
	want(t, "server-info after setup", code, 403)
	other := e.client()
	code, out = jf.setup(other, "admin", "adminpw")
	want(t, "hostname after setup", code, 400)
	if errOf(out) != "HOSTNAME_ALREADY_CONFIGURED" {
		t.Fatalf("out = %v", out)
	}
}

func (c *client) doList(method, path string) (int, []map[string]any) {
	req, _ := http.NewRequest(method, c.e.srv.URL+path, nil)
	if c.csrf != "" {
		req.Header.Set("X-CSRF-Token", c.csrf)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		c.e.t.Fatal(err)
	}
	defer resp.Body.Close()
	var out []map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

// firstRun completes setup and returns the owner's client.
func firstRun(t *testing.T, e *env, jf *stubJellyfin) *client {
	c := e.client()
	code, out := jf.setup(c, "admin", "adminpw")
	want(t, "first run: "+fmt.Sprint(out), code, 200)
	c.csrf, _ = out["csrfToken"].(string)
	code, _ = c.doList("GET", "/api/v1/settings/jellyfin/library?sync=true&enable=l2") // Finish Setup needs a library on
	want(t, "enable a library", code, 200)
	code, _ = c.do("POST", "/api/v1/settings/initialize", nil)
	want(t, "initialize", code, 200)
	return c
}

func TestJellyfinSignInAfterSetup(t *testing.T) {
	e := setup(t)
	jf := newStub(t)
	owner := firstRun(t, e, jf)

	login := func(c *client, user, pw string, extra map[string]any) (int, map[string]any) {
		b := map[string]any{"username": user, "password": pw}
		for k, v := range extra {
			b[k] = v
		}
		code, out := c.do("POST", "/api/v1/auth/jellyfin", b)
		if code == 200 {
			c.csrf, _ = out["csrfToken"].(string)
		}
		return code, out
	}

	// an unknown media-server user is created with the default permissions
	bob := e.client()
	code, out := login(bob, "bob", "bobpw1234", nil)
	want(t, "new user", code, 200)
	if int64(out["permissions"].(float64)) != 32 || out["userType"].(float64) != 3 || out["email"] != "bob" {
		t.Fatalf("bob = %v", out)
	}
	// ... and may also use the same password locally (Seerr behaviour)
	want(t, "local sign-in with the same password", e.client().login("bob", "bobpw1234"), 200)
	// the visitor's address is passed on to the media server
	jf.mu.Lock()
	fwd := jf.forwarded[len(jf.forwarded)-1]
	jf.mu.Unlock()
	if fwd == "" {
		t.Error("X-Forwarded-For should carry the visitor's address")
	}

	// signing in again reuses the same user
	code, again := login(e.client(), "bob", "bobpw1234", nil)
	want(t, "again", code, 200)
	if again["id"] != out["id"] {
		t.Fatal("same media-server account must map to the same user")
	}
	// choosing another server is refused
	b := jf.addr()
	b["username"], b["password"] = "bob", "bobpw1234"
	code, out = e.client().do("POST", "/api/v1/auth/jellyfin", b)
	want(t, "hostname", code, 400)

	// new media-server logins can be switched off
	owner.do("POST", "/api/v1/settings/main", map[string]any{"newMediaServerLogin": false})
	code, out = login(e.client(), "carol", "carolpw12", nil)
	want(t, "refused", code, 403)
	if errOf(out) != "ACCESS_DENIED" {
		t.Fatalf("out = %v", out)
	}
	if _, err := e.users.ByEmail(context.Background(), "carol"); err == nil {
		t.Fatal("refused user must not be created")
	}
	// existing users still get in
	code, _ = login(e.client(), "bob", "bobpw1234", nil)
	want(t, "existing", code, 200)
	// media-server sign-in can be turned off
	owner.do("POST", "/api/v1/settings/main", map[string]any{"mediaServerLogin": false})
	code, out = login(e.client(), "bob", "bobpw1234", nil)
	want(t, "disabled", code, 403)
	if errOf(out) != "MEDIA_SERVER_LOGIN_DISABLED" {
		t.Fatalf("out = %v", out)
	}
}

func TestJellyfinRateLimit(t *testing.T) {
	e := setup(t)
	jf := newStub(t)
	firstRun(t, e, jf)
	c := e.client()
	for i := 0; i < 5; i++ {
		code, _ := c.do("POST", "/api/v1/auth/jellyfin", map[string]any{"username": "bob", "password": "bad"})
		want(t, "bad", code, 403)
	}
	jf.mu.Lock()
	before := jf.signIns
	jf.mu.Unlock()
	code, _ := c.do("POST", "/api/v1/auth/jellyfin", map[string]any{"username": "bob", "password": "bobpw1234"})
	want(t, "blocked", code, 429)
	jf.mu.Lock()
	after := jf.signIns
	jf.mu.Unlock()
	if after != before {
		t.Fatal("a blocked attempt must not reach the media server")
	}
}

func TestLogoutRemovesDevice(t *testing.T) {
	e := setup(t)
	jf := newStub(t)
	owner := firstRun(t, e, jf)
	code, _ := owner.do("POST", "/api/v1/auth/logout", nil)
	want(t, "logout", code, 200)
	for i := 0; i < 50; i++ {
		jf.mu.Lock()
		n := len(jf.devices)
		jf.mu.Unlock()
		if n > 0 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	jf.mu.Lock()
	defer jf.mu.Unlock()
	if len(jf.devices) != 1 || jf.devices[0] != "BOT_castrarium" {
		t.Fatalf("devices removed = %v", jf.devices)
	}
}

func TestQuickConnect(t *testing.T) {
	e := setup(t)
	jf := newStub(t)
	c := e.client()
	code, _ := c.do("POST", "/api/v1/auth/jellyfin/quickconnect/initiate", nil)
	want(t, "refused during setup", code, 403)

	firstRun(t, e, jf)
	code, out := c.do("POST", "/api/v1/auth/jellyfin/quickconnect/initiate", nil)
	want(t, "initiate", code, 200)
	secret := out["secret"].(string)
	code, _ = c.do("GET", "/api/v1/auth/jellyfin/quickconnect/check?secret=zzz", nil)
	want(t, "bad secret", code, 400)
	_, chk := c.do("GET", "/api/v1/auth/jellyfin/quickconnect/check?secret="+secret, nil)
	if chk["authenticated"] != false {
		t.Fatal("not yet authorised")
	}
	jf.mu.Lock()
	jf.qcAuth = true
	jf.mu.Unlock()
	_, chk = c.do("GET", "/api/v1/auth/jellyfin/quickconnect/check?secret="+secret, nil)
	if chk["authenticated"] != true {
		t.Fatal("should be authorised")
	}
	code, _ = c.do("POST", "/api/v1/auth/jellyfin/quickconnect/authenticate", map[string]string{"secret": "00000000"})
	want(t, "wrong secret", code, 403)
	code, out = c.do("POST", "/api/v1/auth/jellyfin/quickconnect/authenticate", map[string]string{"secret": secret})
	want(t, "authenticate", code, 200)
	if out["email"] != "carol" {
		t.Fatalf("out = %v", out)
	}
}

func TestSetupCanBeRepeatedAfterAHalfFinishedAttempt(t *testing.T) {
	e := setup(t)
	jf := newStub(t)
	jf.mu.Lock()
	jf.failKeys = true // creating the API key fails once
	jf.mu.Unlock()
	c := e.client()
	code, _ := jf.setup(c, "admin", "adminpw")
	want(t, "first attempt fails", code, 502)
	if n, _ := e.users.Count(context.Background()); n != 1 {
		t.Fatalf("%d users", n)
	}
	code, _ = jf.setup(c, "admin", "adminpw")
	want(t, "retry succeeds", code, 200)
	if n, _ := e.users.Count(context.Background()); n != 1 {
		t.Fatalf("retry must reuse the owner, have %d users", n)
	}
	_, pub := c.do("GET", "/api/v1/settings/public", nil)
	if pub["mediaServerType"].(float64) != 2 {
		t.Fatalf("public = %v", pub)
	}
}

func TestNobodyCanAttachAServerToAnInitialisedLocalSystem(t *testing.T) {
	e := setup(t)
	jf := newStub(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "login", o.login("owner@example.com", "owner-password"), 200)
	o.do("POST", "/api/v1/settings/initialize", nil)
	code, out := jf.setup(e.client(), "admin", "adminpw")
	want(t, "closed", code, 403)
	if errOf(out) != "SETUP_CLOSED" {
		t.Fatalf("out = %v", out)
	}
	if u, _ := e.users.ByID(context.Background(), 1); u.Email != "owner@example.com" || u.JellyfinUserID != "" {
		t.Fatalf("owner must be untouched: %+v", u)
	}
}

func TestJellyfinSettingsAndImport(t *testing.T) {
	e := setup(t)
	jf := newStub(t)
	owner := firstRun(t, e, jf)

	code, s := owner.do("GET", "/api/v1/settings/jellyfin", nil)
	want(t, "settings", code, 200)
	if s["name"] != "Stub Server" || s["apiKeySet"] != true || strings.Contains(fmt.Sprint(s), stubAPIKey) {
		t.Fatalf("settings = %v", s)
	}
	// libraries: sync keeps nothing enabled by default, enable sets exactly the chosen ones
	code, libs := owner.doList("GET", "/api/v1/settings/jellyfin/library?sync=true&enable=l1,l2")
	want(t, "libs", code, 200)
	if len(libs) != 2 || libs[0]["enabled"] != true || libs[1]["enabled"] != true {
		t.Fatalf("libs = %v", libs)
	}
	_, libs = owner.doList("GET", "/api/v1/settings/jellyfin/library?sync=true")
	if libs[0]["enabled"] != true {
		t.Fatal("sync must keep what was enabled")
	}
	_, libs = owner.doList("GET", "/api/v1/settings/jellyfin/library?enable=l1")
	if libs[0]["enabled"] != true || libs[1]["enabled"] != false {
		t.Fatalf("enable = %v", libs)
	}

	// user import
	code, list := owner.doList("GET", "/api/v1/settings/jellyfin/users")
	want(t, "users", code, 200)
	names := ""
	for _, u := range list {
		names += u["username"].(string) + ","
	}
	if strings.Contains(names, "admin") || !strings.Contains(names, "bob") || !strings.Contains(names, "carol") {
		t.Fatalf("already-imported accounts must not be offered: %s", names)
	}
	code, created := owner.doList("POST", "/api/v1/user/import-from-jellyfin")
	_ = created
	want(t, "import needs a body", code, 400)
	b, _ := json.Marshal(map[string]any{"jellyfinUserIds": []string{"u-bob", "u-bob", "nope"}})
	req, _ := http.NewRequest("POST", e.srv.URL+"/api/v1/user/import-from-jellyfin", strings.NewReader(string(b)))
	req.Header.Set("X-CSRF-Token", owner.csrf)
	resp, _ := owner.http.Do(req)
	var imported []map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&imported)
	resp.Body.Close()
	if resp.StatusCode != 201 || len(imported) != 1 || imported[0]["email"] != "bob" {
		t.Fatalf("import = %d %v", resp.StatusCode, imported)
	}
	// an imported user can sign in and is not duplicated
	bob := e.client()
	code, _ = bob.do("POST", "/api/v1/auth/jellyfin", map[string]any{"username": "bob", "password": "bobpw1234"})
	want(t, "imported user signs in", code, 200)
	if n, _ := e.users.Count(context.Background()); n != 2 {
		t.Fatalf("%d users, want 2", n)
	}
	// the imported user cannot reach settings
	code, _ = bob.do("GET", "/api/v1/settings/jellyfin", nil)
	want(t, "plain user", code, 403)

	// the address can only move to the same server
	other := newStub(t)
	body := other.addr()
	code, _ = owner.do("POST", "/api/v1/settings/jellyfin", body)
	want(t, "same server id elsewhere is fine", code, 200)
}

func TestJellyfinLibraryScan(t *testing.T) {
	jf := newStub(t)
	e := setup(t)
	c := firstRun(t, e, jf)
	code, libs := c.doList("POST", "/api/v1/settings/jellyfin/library/sync")
	want(t, "library sync", code, 200)
	if len(libs) != 2 {
		t.Fatalf("libs = %v", libs)
	}
	for _, id := range []string{"l1", "l2"} {
		code, _ = c.do("PUT", "/api/v1/settings/jellyfin/library/"+id, map[string]bool{"enabled": true})
		want(t, "enable "+id, code, 200)
	}
	code, _ = c.do("POST", "/api/v1/settings/jellyfin/sync", map[string]bool{"start": true})
	want(t, "start", code, 200)
	var st map[string]any
	for i := 0; i < 400; i++ {
		_, st = c.do("GET", "/api/v1/settings/jellyfin/sync", nil)
		if st["running"] == false {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	var n int
	e.pool.QueryRow(context.Background(), `SELECT count(*) FROM media_items WHERE source='jellyfin' AND tmdb_id IS NOT NULL`).Scan(&n)
	if n != 64 {
		t.Fatalf("stored %d titles, want 64 (status %v)", n, st)
	}
}

// A port outside 1-65535 is refused by the settings forms on the server too (0 means the default). #306
func TestSettingsRefuseAPortOutOfRange(t *testing.T) {
	e := setup(t)
	jf := newStub(t)
	c := firstRun(t, e, jf)
	for _, port := range []int{-1, 65536, 99999999} {
		body := jf.addr()
		body["port"] = port
		code, out := c.do("POST", "/api/v1/settings/jellyfin", body)
		want(t, fmt.Sprintf("jellyfin port %d", port), code, 400)
		if errOf(out) != "INVALID_PORT" {
			t.Fatalf("port %d: %v", port, out)
		}
		code, out = c.do("POST", "/api/v1/settings/plex", map[string]any{"ip": "192.168.1.10", "port": port})
		want(t, fmt.Sprintf("plex port %d", port), code, 400)
		if errOf(out) != "INVALID_PORT" {
			t.Fatalf("plex port %d: %v", port, out)
		}
	}
}

// Media-server users show their server's picture through /avatarproxy/<id>; without a picture, or for an id nobody
// here has, the answer is 404 and the page keeps the initials.
func TestJellyfinAvatarProxy(t *testing.T) {
	e := setup(t)
	jf := newStub(t)
	firstRun(t, e, jf)

	dave := e.client()
	code, out := dave.do("POST", "/api/v1/auth/jellyfin", map[string]any{"username": "dave", "password": "davepw123"})
	want(t, "dave signs in", code, 200)
	if out["avatar"] != "/avatarproxy/"+avatarUserID {
		t.Fatalf("avatar = %v", out["avatar"])
	}
	bob := e.client()
	code, out = bob.do("POST", "/api/v1/auth/jellyfin", map[string]any{"username": "bob", "password": "bobpw1234"})
	want(t, "bob signs in", code, 200)

	anon := e.client()
	res, err := anon.http.Get(e.srv.URL + "/avatarproxy/" + avatarUserID)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != "image/png" || string(b) != "\x89PNG-dave" || res.Header.Get("ETag") == "" {
		t.Fatalf("avatar: %d %s %q", res.StatusCode, res.Header.Get("Content-Type"), b)
	}
	for _, id := range []string{"u-bob", "ffffffffffffffffffffffffffffffff", "..%2F..%2Fetc"} {
		res, err = anon.http.Get(e.srv.URL + "/avatarproxy/" + id)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != 404 {
			t.Errorf("%s: %d, want 404", id, res.StatusCode)
		}
	}
}

// The sign-in page's Forgot Password link: shown only when an outside address is set; the custom address wins.
func TestJellyfinForgotLink(t *testing.T) {
	e := setup(t)
	jf := newStub(t)
	owner := firstRun(t, e, jf)
	get := func() string {
		_, out := e.client().do("GET", "/api/v1/auth/jellyfin/links", nil)
		s, _ := out["forgotPasswordUrl"].(string)
		return s
	}
	if u := get(); u != "" {
		t.Fatalf("no outside address, no link: %q", u)
	}
	save := func(extra map[string]any) int {
		b := jf.addr()
		for k, v := range extra {
			b[k] = v
		}
		code, _ := owner.do("POST", "/api/v1/settings/jellyfin", b)
		return code
	}
	code := save(map[string]any{"externalUrl": "https://jf.example.com/"})
	want(t, "external url", code, 200)
	if u := get(); u != "https://jf.example.com/web/index.html#!/forgotpassword.html" {
		t.Fatalf("link = %q", u)
	}
	code = save(map[string]any{"externalUrl": "https://jf.example.com/", "forgotPasswordUrl": "https://id.example.com/reset"})
	want(t, "custom url", code, 200)
	if u := get(); u != "https://id.example.com/reset" {
		t.Fatalf("custom link = %q", u)
	}
}
