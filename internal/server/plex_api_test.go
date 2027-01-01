package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"castrarium/internal/store"
)

type stubPlex struct {
	tv, pms, other *httptest.Server
	mu             sync.Mutex
	approved       string // token the PIN resolves to ("" = still pending)
	pinCalls       int
}

const (
	tokOwner    = "tokOwner12345"
	tokFriend   = "tokFriend12345"
	tokStranger = "tokStranger12345"
)

func newStubPlex(t *testing.T) *stubPlex {
	s := &stubPlex{}
	pmsHandler := func(machine string) http.Handler {
		mux := http.NewServeMux()
		js := func(w http.ResponseWriter, v any) {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(v)
		}
		mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("X-Plex-Token") != tokOwner {
				http.Error(w, "no", http.StatusUnauthorized)
				return
			}
			js(w, map[string]any{"MediaContainer": map[string]any{"friendlyName": "My Plex", "machineIdentifier": machine}})
		})
		mux.HandleFunc("GET /library/sections/{id}/all", func(w http.ResponseWriter, r *http.Request) {
			start, _ := strconv.Atoi(r.URL.Query().Get("X-Plex-Container-Start"))
			size, _ := strconv.Atoi(r.URL.Query().Get("X-Plex-Container-Size"))
			total := 120
			if r.PathValue("id") == "2" {
				total = 7
			}
			items := []map[string]any{}
			for i := start; i < start+size && i < total; i++ {
				items = append(items, map[string]any{"ratingKey": fmt.Sprintf("%s-%d", r.PathValue("id"), i), "title": fmt.Sprintf("Title %d", i), "year": 2000 + i%20, "addedAt": 1700000000,
					"guid": "plex://movie/abc", "Guid": []map[string]string{{"id": fmt.Sprintf("tmdb://%d", 1000+i)}, {"id": "imdb://tt0000001"}}})
			}
			js(w, map[string]any{"MediaContainer": map[string]any{"totalSize": total, "size": len(items), "Metadata": items}})
		})
		mux.HandleFunc("GET /library/sections", func(w http.ResponseWriter, r *http.Request) {
			js(w, map[string]any{"MediaContainer": map[string]any{"Directory": []map[string]string{
				{"key": "1", "title": "Movies", "type": "movie"}, {"key": "2", "title": "TV", "type": "show"}, {"key": "3", "title": "Music", "type": "artist"},
			}}})
		})
		return mux
	}
	s.pms = httptest.NewServer(pmsHandler("m1"))
	s.other = httptest.NewServer(pmsHandler("m-not-mine"))
	t.Cleanup(func() { s.pms.Close(); s.other.Close() })

	accounts := map[string]string{
		tokOwner:    `{"user":{"id":100,"email":"Owner@Example.com","username":"ownerp","thumb":"https://plex.tv/o.png"}}`,
		tokFriend:   `{"user":{"id":200,"email":"friend@example.com","username":"friendp","thumb":"http://evil/x.png"}}`,
		tokStranger: `{"user":{"id":300,"email":"stranger@example.com","username":"strangerp","thumb":""}}`,
	}
	host, port, _ := net.SplitHostPort(strings.TrimPrefix(s.pms.URL, "http://"))
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v2/pins", func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.pinCalls++
		s.mu.Unlock()
		_, _ = w.Write([]byte(`{"id":42,"code":"ABCD1234"}`))
	})
	mux.HandleFunc("GET /api/v2/pins/{id}", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("id") != "42" || r.URL.Query().Get("code") != "ABCD1234" {
			http.NotFound(w, r)
			return
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		_, _ = w.Write([]byte(fmt.Sprintf(`{"id":42,"authToken":%q}`, s.approved)))
	})
	mux.HandleFunc("GET /users/account.json", func(w http.ResponseWriter, r *http.Request) {
		a, ok := accounts[r.Header.Get("X-Plex-Token")]
		if !ok {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(a))
	})
	mux.HandleFunc("GET /api/users", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Plex-Token") != tokOwner {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`<MediaContainer><User id="200" title="friendp" username="friendp" email="friend@example.com" thumb="https://plex.tv/f.png"><Server machineIdentifier="m1"/></User>` +
			`<User id="300" title="strangerp" email="stranger@example.com"><Server machineIdentifier="someone-elses"/></User></MediaContainer>`))
	})
	mux.HandleFunc("GET /api/resources", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Plex-Token") != tokOwner {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(fmt.Sprintf(`<MediaContainer>`+
			`<Device name="My Plex" product="Plex Media Server" productVersion="1.40" provides="server" owned="1" clientIdentifier="m1">`+
			`<Connection protocol="http" address="%s" port="%s" uri="http://%s:%s" local="1"/></Device>`+
			`<Device name="Friend's" provides="server" owned="0" clientIdentifier="m9"><Connection protocol="http" address="1.2.3.4" port="32400" uri="http://1.2.3.4:32400"/></Device>`+
			`<Device name="A player" provides="player" owned="1" clientIdentifier="p1"/></MediaContainer>`, host, port, host, port)))
	})
	s.tv = httptest.NewServer(mux)
	t.Cleanup(s.tv.Close)
	return s
}

func (s *stubPlex) approve(token string) { s.mu.Lock(); s.approved = token; s.mu.Unlock() }

func (s *stubPlex) env(t *testing.T) *env {
	return setupWith(t, func(o *Options) { o.PlexTVURL = s.tv.URL })
}

func (s *stubPlex) pmsBody(srv *httptest.Server) map[string]any {
	host, port, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))
	p, _ := strconv.Atoi(port)
	return map[string]any{"ip": host, "port": p, "useSsl": false}
}

// signIn runs the PIN flow for a token and returns the final response.
func (s *stubPlex) signIn(c *client, token string) (int, map[string]any) {
	s.approve("")
	code, pin := c.do("POST", "/api/v1/auth/plex/pin", nil)
	if code != 200 {
		return code, pin
	}
	h := pin["handle"].(string)
	s.approve(token)
	code, out := c.do("POST", "/api/v1/auth/plex/pin/"+h+"/check", nil)
	if code == 200 {
		c.csrf, _ = out["csrfToken"].(string)
	}
	return code, out
}

func TestPlexFirstRunSetup(t *testing.T) {
	s := newStubPlex(t)
	e := s.env(t)
	c := e.client()

	code, pin := c.do("POST", "/api/v1/auth/plex/pin", nil)
	want(t, "pin", code, 200)
	if !strings.HasPrefix(pin["authUrl"].(string), "https://app.plex.tv/auth/#!?clientID=") || !strings.Contains(pin["authUrl"].(string), "code=ABCD1234") {
		t.Fatalf("authUrl = %v", pin["authUrl"])
	}
	h := pin["handle"].(string)
	code, out := c.do("POST", "/api/v1/auth/plex/pin/"+h+"/check", nil)
	want(t, "pending", code, 200)
	if out["authenticated"] != false {
		t.Fatalf("out = %v", out)
	}
	code, _ = c.do("POST", "/api/v1/auth/plex/pin/"+strings.Repeat("x", 30)+"/check", nil)
	want(t, "unknown handle", code, 404)

	s.approve(tokOwner)
	code, out = c.do("POST", "/api/v1/auth/plex/pin/"+h+"/check", nil)
	want(t, "approved", code, 200)
	c.csrf, _ = out["csrfToken"].(string)
	if out["id"].(float64) != 1 || int64(out["permissions"].(float64)) != 2 || out["userType"].(float64) != 1 || out["email"] != "owner@example.com" {
		t.Fatalf("owner = %v", out)
	}
	if strings.Contains(fmt.Sprint(out), tokOwner) {
		t.Fatal("token leaked")
	}
	var enc string
	e.pool.QueryRow(context.Background(), `SELECT plex_token FROM users WHERE id=1`).Scan(&enc)
	if !strings.HasPrefix(enc, "v1:") || strings.Contains(enc, tokOwner) {
		t.Fatalf("token not encrypted: %q", enc)
	}
	code, _ = c.do("POST", "/api/v1/auth/plex/pin/"+h+"/check", nil)
	want(t, "a PIN is used once", code, 404)
	_, pub := c.do("GET", "/api/v1/settings/public", nil)
	if pub["mediaServerType"].(float64) != 1 {
		t.Fatalf("public = %v", pub)
	}

	// choose the server: only a server the account owns is accepted
	code, _ = c.do("POST", "/api/v1/settings/plex", s.pmsBody(s.other))
	want(t, "not owned", code, 403)
	req, _ := http.NewRequest("GET", e.srv.URL+"/api/v1/settings/plex/devices/servers", nil)
	resp, _ := c.http.Do(req)
	var servers []map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&servers)
	resp.Body.Close()
	if len(servers) != 1 || servers[0]["name"] != "My Plex" {
		t.Fatalf("servers = %v", servers)
	}
	conn := servers[0]["connection"].([]any)[0].(map[string]any)
	if conn["status"].(float64) != 200 {
		t.Fatalf("connection should test OK: %v", conn)
	}
	code, out = c.do("POST", "/api/v1/settings/plex", s.pmsBody(s.pms))
	want(t, "choose server", code, 200)
	if out["machineId"] != "m1" || out["name"] != "My Plex" {
		t.Fatalf("settings = %v", out)
	}
	code, libs := c.doList("GET", "/api/v1/settings/plex/library?sync=true&enable=2")
	want(t, "libraries", code, 200)
	if len(libs) != 2 || libs[0]["enabled"] != false || libs[1]["enabled"] != true {
		t.Fatalf("libs = %v", libs)
	}
	code, _ = c.do("POST", "/api/v1/settings/initialize", nil)
	want(t, "initialize", code, 200)

	// setup is now closed for everybody
	code, out = s.signIn(e.client(), tokStranger)
	want(t, "stranger after setup", code, 403)
	if errOf(out) != "ACCESS_DENIED" {
		t.Fatalf("out = %v", out)
	}
}

func TestPlexAccessRules(t *testing.T) {
	s := newStubPlex(t)
	e := s.env(t)
	owner := e.client()
	s.signIn(owner, tokOwner)
	owner.do("POST", "/api/v1/settings/plex", s.pmsBody(s.pms))
	owner.do("POST", "/api/v1/settings/initialize", nil)

	code, out := s.signIn(e.client(), tokOwner)
	want(t, "owner again", code, 200)
	if out["id"].(float64) != 1 {
		t.Fatal("same account must map to the same user")
	}
	code, out = s.signIn(e.client(), tokStranger)
	want(t, "no access", code, 403)
	if errOf(out) != "ACCESS_DENIED" {
		t.Fatalf("out = %v", out)
	}
	code, out = s.signIn(e.client(), "tokBadBad12345")
	want(t, "bad token", code, 403)
	if errOf(out) != "INVALID_TOKEN" {
		t.Fatalf("out = %v", out)
	}
	code, _ = e.client().do("POST", "/api/v1/auth/plex", map[string]string{"authToken": "x y"})
	want(t, "malformed token", code, 400)

	// a friend with access is created with the default permissions; the https-only avatar rule holds
	code, out = s.signIn(e.client(), tokFriend)
	want(t, "friend", code, 200)
	if int64(out["permissions"].(float64)) != 32 || out["avatar"] != "" {
		t.Fatalf("friend = %v", out)
	}
	code, again := s.signIn(e.client(), tokFriend)
	want(t, "friend again", code, 200)
	if again["id"] != out["id"] {
		t.Fatal("no duplicate users")
	}

	// the same email under a different Plex id is not merged
	if _, err := e.users.Create(context.Background(), store.User{Email: "stranger@example.com", UserType: store.UserTypePlex, PlexID: 999}); err != nil {
		t.Fatal(err)
	}
	code, _ = s.signIn(e.client(), tokStranger)
	want(t, "email reuse", code, 403)

	// new media-server logins can be switched off; known users still get in
	owner.do("POST", "/api/v1/settings/main", map[string]any{"newMediaServerLogin": false})
	if _, err := e.users.ByPlexID(context.Background(), 200); err != nil {
		t.Fatal(err)
	}
	code, _ = s.signIn(e.client(), tokFriend)
	want(t, "known user still signs in", code, 200)
	owner.do("POST", "/api/v1/settings/main", map[string]any{"mediaServerLogin": false})
	code, out = s.signIn(e.client(), tokFriend)
	want(t, "disabled", code, 403)
	if errOf(out) != "MEDIA_SERVER_LOGIN_DISABLED" {
		t.Fatalf("out = %v", out)
	}
}

func TestPlexImportUsers(t *testing.T) {
	s := newStubPlex(t)
	e := s.env(t)
	owner := e.client()
	s.signIn(owner, tokOwner)
	owner.do("POST", "/api/v1/settings/plex", s.pmsBody(s.pms))
	owner.do("POST", "/api/v1/settings/initialize", nil)
	owner.do("POST", "/api/v1/settings/main", map[string]any{"newMediaServerLogin": false})

	code, list := owner.doList("GET", "/api/v1/settings/plex/users")
	want(t, "list", code, 200)
	// As in Seerr the dialog offers every Plex friend who is not here yet, with or without access to this server; the
	// access is checked when someone is created.
	if len(list) != 2 || list[0]["username"] != "friendp" || list[1]["username"] != "strangerp" {
		t.Fatalf("every friend who is not here yet is offered: %v", list)
	}
	code, _ = s.signIn(e.client(), tokFriend)
	want(t, "not yet imported", code, 403)

	b, _ := json.Marshal(map[string]any{"plexIds": []int{200, 300, 555}})
	req, _ := http.NewRequest("POST", e.srv.URL+"/api/v1/user/import-from-plex", strings.NewReader(string(b)))
	req.Header.Set("X-CSRF-Token", owner.csrf)
	resp, _ := owner.http.Do(req)
	var answer struct {
		CreatedUsers   []map[string]any `json:"createdUsers"`
		RefreshedUsers int              `json:"refreshedUsers"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&answer)
	resp.Body.Close()
	imported := answer.CreatedUsers
	if resp.StatusCode != 201 || len(imported) != 1 || imported[0]["email"] != "friend@example.com" || answer.RefreshedUsers != 0 {
		t.Fatalf("import = %d %v (users without access must be skipped)", resp.StatusCode, answer)
	}
	code, _ = s.signIn(e.client(), tokFriend)
	want(t, "imported user signs in", code, 200)
	if n, _ := e.users.Count(context.Background()); n != 2 {
		t.Fatalf("%d users, want 2", n)
	}

	// Sync, as in Seerr: an empty list imports nobody and refreshes the Plex users that exist; the answer says how many
	// were created and how many were refreshed.
	// a local account with the email of a friend who has no access to this server is refreshed too (Seerr refreshes every
	// friend) and becomes a Plex account; it is not created, only refreshed
	if _, err := e.users.Create(context.Background(), store.User{Email: "stranger@example.com", UserType: store.UserTypeLocal, Permissions: 32}); err != nil {
		t.Fatal(err)
	}
	bs, _ := json.Marshal(map[string]any{"plexIds": []int{}})
	req2, _ := http.NewRequest("POST", e.srv.URL+"/api/v1/user/import-from-plex", strings.NewReader(string(bs)))
	req2.Header.Set("X-CSRF-Token", owner.csrf)
	resp2, _ := owner.http.Do(req2)
	var synced struct {
		CreatedUsers   []map[string]any `json:"createdUsers"`
		RefreshedUsers int              `json:"refreshedUsers"`
	}
	_ = json.NewDecoder(resp2.Body).Decode(&synced)
	resp2.Body.Close()
	if resp2.StatusCode != 201 || len(synced.CreatedUsers) != 0 || synced.RefreshedUsers != 2 {
		t.Fatalf("sync = %d %+v, want nobody created and both friends refreshed", resp2.StatusCode, synced)
	}
	if st, err := e.users.ByPlexID(context.Background(), 300); err != nil || st.UserType != store.UserTypePlex {
		t.Fatalf("the local account of a friend must become a Plex account: %+v %v", st, err)
	}
}

func TestPlexRefusedOnLocalSystemAndBeforeSetup(t *testing.T) {
	s := newStubPlex(t)
	e := s.env(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "login", o.login("owner@example.com", "owner-password"), 200)
	// the API now refuses to finish setup without a server (#311), so a setup that ended without one is set up directly
	if err := store.NewSettings(e.pool).SetInitialized(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	code, out := s.signIn(e.client(), tokOwner)
	want(t, "initialised without a media server", code, 403)
	if errOf(out) != "SETUP_CLOSED" {
		t.Fatalf("out = %v", out)
	}
}

func TestPlexHalfFinishedSetupIsNotHijacked(t *testing.T) {
	s := newStubPlex(t)
	e := s.env(t)
	// an earlier attempt left user 1 behind, linked to the real owner's Plex account
	e.users.CreateOwner(context.Background(), store.User{Email: "owner@example.com", UserType: store.UserTypePlex, Permissions: 2, PlexID: 100})
	code, out := s.signIn(e.client(), tokFriend)
	want(t, "another account", code, 403)
	if errOf(out) != "SETUP_CLOSED" {
		t.Fatalf("out = %v", out)
	}
	code, _ = s.signIn(e.client(), tokOwner)
	want(t, "the same account may finish", code, 200)
}

func TestPlexLibraryScan(t *testing.T) {
	s := newStubPlex(t)
	e := s.env(t)
	owner := e.client()
	s.signIn(owner, tokOwner)
	owner.do("POST", "/api/v1/settings/plex", s.pmsBody(s.pms))
	code, libs := owner.doList("POST", "/api/v1/settings/plex/library/sync")
	want(t, "library sync", code, 200)
	if len(libs) != 2 || libs[0]["enabled"] != false {
		t.Fatalf("libs = %v", libs)
	}
	code, lib := owner.do("PUT", "/api/v1/settings/plex/library/1", map[string]bool{"enabled": true})
	want(t, "enable library 1", code, 200)
	if lib["enabled"] != true {
		t.Fatalf("lib = %v", lib)
	}
	code, _ = owner.do("PUT", "/api/v1/settings/plex/library/2", map[string]bool{"enabled": true})
	want(t, "enable library 2", code, 200)
	code, _ = owner.do("PUT", "/api/v1/settings/plex/library/99", map[string]bool{"enabled": true})
	want(t, "unknown library", code, 404)

	code, st := owner.do("GET", "/api/v1/settings/plex/sync", nil)
	want(t, "idle status", code, 200)
	if st["running"] != false {
		t.Fatalf("status = %v", st)
	}
	code, _ = owner.do("POST", "/api/v1/settings/plex/sync", map[string]bool{"start": true})
	want(t, "start scan", code, 200)
	deadline := time.Now().Add(20 * time.Second)
	for {
		_, st = owner.do("GET", "/api/v1/settings/plex/sync", nil)
		if st["running"] == false {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("scan did not finish: %v", st)
		}
		time.Sleep(50 * time.Millisecond)
	}
	var n, withTMDB int
	e.pool.QueryRow(context.Background(), `SELECT count(*), count(tmdb_id) FROM media_items WHERE source='plex'`).Scan(&n, &withTMDB)
	if n != 127 || withTMDB != 127 {
		t.Fatalf("stored %d titles (%d with a TMDB id), want 127", n, withTMDB)
	}
	var kind string
	e.pool.QueryRow(context.Background(), `SELECT media_type FROM media_items WHERE library_id='2' LIMIT 1`).Scan(&kind)
	if kind != "tv" {
		t.Fatalf("a show library must store tv titles, got %q", kind)
	}
	// scanning again updates in place
	owner.do("POST", "/api/v1/settings/plex/sync", map[string]bool{"start": true})
	for i := 0; i < 400; i++ {
		_, st = owner.do("GET", "/api/v1/settings/plex/sync", nil)
		if st["running"] == false {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	e.pool.QueryRow(context.Background(), `SELECT count(*) FROM media_items`).Scan(&n)
	if n != 127 {
		t.Fatalf("a second scan must not duplicate titles: %d", n)
	}
	// only signed-in administrators may use it
	code, _ = e.client().do("POST", "/api/v1/settings/plex/sync", map[string]bool{"start": true})
	if code != 401 && code != 403 {
		t.Fatalf("anonymous scan start: %d", code)
	}
}
