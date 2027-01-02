package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"castrarium/internal/auth"
	"castrarium/internal/db"
	"castrarium/internal/modules"
	"castrarium/internal/secrets"
	"castrarium/internal/store"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

// These tests need a real PostgreSQL and Redis. They are skipped unless
// CASTRARIUM_TEST_DATABASE_URL (any database on a server the user can CREATE DATABASE on) and
// CASTRARIUM_TEST_REDIS_URL (its database is flushed!) are set.

type fakeMailer struct {
	mu    sync.Mutex
	links []string
}

func (f *fakeMailer) Configured() bool { return true }
func (f *fakeMailer) SendPasswordReset(_ context.Context, _ string, link string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.links = append(f.links, link)
	return nil
}
func (f *fakeMailer) last() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.links) == 0 {
		return ""
	}
	return f.links[len(f.links)-1]
}

type env struct {
	t        *testing.T
	srv      *httptest.Server
	pool     *pgxpool.Pool
	users    *store.Users
	mailer   *fakeMailer
	coverDir string        // set by setupMusicLibrary
	tmdbURL  string        // set by setupTitles
	music    *libraryMusic // set by setupMusicLibrary
}

func setup(t *testing.T) *env { return setupWith(t, nil) }

func setupWith(t *testing.T, tweak func(*Options)) *env {
	dbURL, redisURL := os.Getenv("CASTRARIUM_TEST_DATABASE_URL"), os.Getenv("CASTRARIUM_TEST_REDIS_URL")
	if dbURL == "" || redisURL == "" {
		t.Skip("set CASTRARIUM_TEST_DATABASE_URL and CASTRARIUM_TEST_REDIS_URL to run the database tests")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("castrarium_test_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	cfg := admin.Config().ConnConfig.Copy()
	cfg.Database = name
	pc, _ := pgxpool.ParseConfig("")
	pc.ConnConfig = cfg
	pool, err := pgxpool.NewWithConfig(ctx, pc)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Close()
		_, _ = admin.Exec(ctx, "DROP DATABASE "+name+" WITH (FORCE)")
		admin.Close()
	})
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	ro, err := redis.ParseURL(redisURL)
	if err != nil {
		t.Fatal(err)
	}
	rdb := redis.NewClient(ro)
	rdb.FlushDB(ctx)
	t.Cleanup(func() { rdb.FlushDB(ctx); rdb.Close() })

	m := &fakeMailer{}
	opts := Options{Mailer: m, Secrets: secrets.NewRandom()}
	if tweak != nil {
		tweak(&opts)
	}
	s := New(modules.Deps{DB: pool, Redis: rdb}, nil, fstest.MapFS{"index.html": {Data: []byte("x")}}, quiet, opts)
	srv := httptest.NewServer(s.Handler())
	t.Cleanup(srv.Close)
	return &env{t: t, srv: srv, pool: pool, users: store.NewUsers(pool), mailer: m}
}

type client struct {
	e    *env
	http *http.Client
	csrf string
}

func (e *env) client() *client {
	jar, _ := cookiejar.New(nil)
	return &client{e: e, http: &http.Client{Jar: jar}}
}

func (c *client) do(method, path string, body any, hdr ...string) (int, map[string]any) {
	var rd *bytes.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	} else {
		rd = bytes.NewReader(nil)
	}
	req, _ := http.NewRequest(method, c.e.srv.URL+path, rd)
	req.Header.Set("Content-Type", "application/json")
	if c.csrf != "" {
		req.Header.Set("X-CSRF-Token", c.csrf)
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	resp, err := c.http.Do(req)
	if err != nil {
		c.e.t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func (c *client) login(email, pw string) int {
	code, out := c.do("POST", "/api/v1/auth/local", map[string]string{"email": email, "password": pw})
	if code == 200 {
		c.csrf, _ = out["csrfToken"].(string)
	}
	return code
}

func (e *env) owner(email, pw string) store.User {
	h, _ := auth.HashPassword(pw)
	u, err := e.users.CreateOwner(context.Background(), store.User{Email: email, PasswordHash: h, UserType: store.UserTypeLocal, Permissions: int64(auth.Admin)})
	if err != nil {
		e.t.Fatal(err)
	}
	return u
}

func want(t *testing.T, what string, got, exp int) {
	t.Helper()
	if got != exp {
		t.Fatalf("%s: got %d, want %d", what, got, exp)
	}
}

func TestSignInSessionAndCSRF(t *testing.T) {
	e := setup(t)
	e.owner("owner@example.com", "owner-password")
	c := e.client()

	code, pub := c.do("GET", "/api/v1/settings/public", nil)
	want(t, "public", code, 200)
	if pub["initialized"] != false || pub["localLogin"] != true {
		t.Fatalf("public = %v", pub)
	}
	want(t, "me without session", func() int { c, _ := c.do("GET", "/api/v1/auth/me", nil); return c }(), 401)
	want(t, "wrong password", c.login("owner@example.com", "nope-nope"), 403)
	want(t, "unknown user", c.login("nobody@example.com", "nope-nope"), 403)
	want(t, "login", c.login("OWNER@example.com", "owner-password"), 200) // email is case-insensitive

	code, me := c.do("GET", "/api/v1/auth/me", nil)
	want(t, "me", code, 200)
	if me["email"] != "owner@example.com" || me["password"] != nil || me["passwordHash"] != nil {
		t.Fatalf("me leaks or is wrong: %v", me)
	}
	// state-changing request without the CSRF token is refused, with it is accepted
	tok := c.csrf
	c.csrf = ""
	code, _ = c.do("POST", "/api/v1/settings/initialize", nil)
	want(t, "no csrf", code, 403)
	c.csrf = tok
	// a media server with one library on, so that setup may finish (#311)
	st := store.NewSettings(e.pool)
	m, _ := st.Main(context.Background())
	m.MediaServerType = store.MediaServerJellyfin
	if err := st.SaveMain(context.Background(), m); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveJellyfin(context.Background(), store.Jellyfin{Host: "jf.local", Port: 8096, Libraries: []store.JellyfinLibrary{{ID: "l1", Name: "Movies", Enabled: true}}}); err != nil {
		t.Fatal(err)
	}
	code, _ = c.do("POST", "/api/v1/settings/initialize", nil)
	want(t, "with csrf", code, 200)
	_, pub = c.do("GET", "/api/v1/settings/public", nil)
	if pub["initialized"] != true {
		t.Fatal("initialize did not stick")
	}

	want(t, "logout", func() int { c, _ := c.do("POST", "/api/v1/auth/logout", nil); return c }(), 200)
	want(t, "me after logout", func() int { c, _ := c.do("GET", "/api/v1/auth/me", nil); return c }(), 401)
}

func TestRateLimit(t *testing.T) {
	e := setup(t)
	e.owner("owner@example.com", "owner-password")
	c := e.client()
	for i := 0; i < 5; i++ {
		want(t, "failure", c.login("owner@example.com", "wrong-password"), 403)
	}
	want(t, "blocked", c.login("owner@example.com", "wrong-password"), 429)
	want(t, "blocked even with the right password", c.login("owner@example.com", "owner-password"), 429)
}

func TestSessionsAreNewPerLoginAndEndedByPasswordChange(t *testing.T) {
	e := setup(t)
	e.owner("owner@example.com", "owner-password")
	a, b := e.client(), e.client()
	want(t, "login a", a.login("owner@example.com", "owner-password"), 200)
	want(t, "login b", b.login("owner@example.com", "owner-password"), 200)
	if a.csrf == b.csrf {
		t.Fatal("each sign-in must get its own session")
	}
	code, _ := a.do("POST", "/api/v1/user/1/settings/password", map[string]string{"currentPassword": "bad-bad-bad", "newPassword": "new-password-1"})
	want(t, "wrong current password", code, 403)
	code, _ = a.do("POST", "/api/v1/user/1/settings/password", map[string]string{"currentPassword": "owner-password", "newPassword": "short"})
	want(t, "policy", code, 400)
	code, _ = a.do("POST", "/api/v1/user/1/settings/password", map[string]string{"currentPassword": "owner-password", "newPassword": "new-password-1"})
	want(t, "change", code, 200)
	code, _ = a.do("GET", "/api/v1/auth/me", nil)
	want(t, "this session stays", code, 200)
	code, _ = b.do("GET", "/api/v1/auth/me", nil)
	want(t, "other session ended", code, 401)
	want(t, "old password", e.client().login("owner@example.com", "owner-password"), 403)
	want(t, "new password", e.client().login("owner@example.com", "new-password-1"), 200)
}

func TestUserRules(t *testing.T) {
	e := setup(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "owner login", o.login("owner@example.com", "owner-password"), 200)

	mk := func(email string, perms int64) float64 {
		code, out := o.do("POST", "/api/v1/user", map[string]string{"email": email, "password": "password-123"})
		want(t, "create "+email, code, 201)
		id := out["id"].(float64)
		if perms != 0 {
			code, _ = o.do("PUT", fmt.Sprintf("/api/v1/user/%d", int(id)), map[string]any{"permissions": perms})
			want(t, "set perms", code, 200)
		}
		return id
	}
	code, _ := o.do("POST", "/api/v1/user", map[string]string{"email": "owner@example.com", "password": "password-123"})
	want(t, "duplicate email", code, 409)
	code, _ = o.do("POST", "/api/v1/user", map[string]string{"email": "bad", "password": "password-123"})
	want(t, "bad email", code, 400)

	plain := mk("plain@example.com", 0)
	mgr := mk("mgr@example.com", int64(auth.ManageUsers|auth.Request))
	adm2 := mk("admin2@example.com", int64(auth.Admin))

	// a plain user cannot list users or read others
	p := e.client()
	want(t, "plain login", p.login("plain@example.com", "password-123"), 200)
	code, _ = p.do("GET", "/api/v1/user", nil)
	want(t, "plain list", code, 403)
	code, other := p.do("GET", fmt.Sprintf("/api/v1/user/%d", int(mgr)), nil)
	want(t, "plain reads other (profile pages are open to every signed-in user)", code, 200)
	if other["email"] != "" {
		t.Fatalf("plain user must not see another user's email, got %v", other["email"])
	}
	code, _ = p.do("GET", fmt.Sprintf("/api/v1/user/%d", int(plain)), nil)
	want(t, "plain reads self", code, 200)
	code, _ = p.do("PUT", fmt.Sprintf("/api/v1/user/%d", int(plain)), map[string]any{"permissions": int64(auth.Admin)})
	want(t, "plain self-escalation", code, 403)

	// a manager can manage plain users but not the owner, admins, or grant admin
	m := e.client()
	want(t, "mgr login", m.login("mgr@example.com", "password-123"), 200)
	code, list := m.do("GET", "/api/v1/user", nil)
	want(t, "mgr list", code, 200)
	if int(list["pageInfo"].(map[string]any)["results"].(float64)) != 4 {
		t.Fatalf("list = %v", list)
	}
	code, _ = m.do("PUT", fmt.Sprintf("/api/v1/user/%d", int(plain)), map[string]any{"permissions": int64(auth.Request | auth.Vote)})
	want(t, "mgr edits plain", code, 200)
	code, _ = m.do("PUT", fmt.Sprintf("/api/v1/user/%d", int(plain)), map[string]any{"permissions": int64(auth.Admin)})
	want(t, "mgr grants admin", code, 403)
	code, _ = m.do("PUT", "/api/v1/user/1", map[string]any{"permissions": int64(auth.Request)})
	want(t, "mgr edits owner", code, 403)
	code, _ = m.do("PUT", fmt.Sprintf("/api/v1/user/%d", int(adm2)), map[string]any{"permissions": int64(auth.Request)})
	want(t, "mgr edits admin", code, 403)
	code, _ = m.do("DELETE", fmt.Sprintf("/api/v1/user/%d", int(adm2)), nil)
	want(t, "mgr deletes admin", code, 403)

	// nobody deletes the owner or themselves; the owner may delete others
	code, _ = o.do("DELETE", "/api/v1/user/1", nil)
	want(t, "delete owner", code, 403)
	code, _ = o.do("PUT", "/api/v1/user/1", map[string]any{"permissions": int64(auth.Request)})
	want(t, "owner permissions fixed", code, 403)
	code, _ = o.do("DELETE", fmt.Sprintf("/api/v1/user/%d", int(plain)), nil)
	want(t, "owner deletes plain", code, 200)
	code, _ = p.do("GET", "/api/v1/auth/me", nil)
	want(t, "deleted user's session is gone", code, 401)

	// bulk update skips the owner and protected admins
	code, _ = m.do("PUT", "/api/v1/user", map[string]any{"ids": []int{1, int(adm2)}, "permissions": int64(auth.Request)})
	want(t, "bulk", code, 200)
	u1, _ := e.users.ByID(context.Background(), 1)
	a2, _ := e.users.ByID(context.Background(), int64(adm2))
	if u1.Permissions != int64(auth.Admin) || a2.Permissions != int64(auth.Admin) {
		t.Fatal("bulk edit changed protected users")
	}
}

func TestAPIKey(t *testing.T) {
	e := setup(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "login", o.login("owner@example.com", "owner-password"), 200)
	code, out := o.do("POST", "/api/v1/settings/main/regenerate", nil)
	want(t, "regenerate", code, 200)
	key := out["apiKey"].(string)
	_, m := o.do("GET", "/api/v1/settings/main", nil)
	if m["apiKeySet"] != true || m["apiKeyHash"] != nil || strings.Contains(fmt.Sprint(m), key) {
		t.Fatalf("settings must not reveal the key: %v", m)
	}

	anon := e.client() // no cookie: the key alone, and no CSRF token is needed
	code, me := anon.do("GET", "/api/v1/auth/me", nil, "X-API-Key", key)
	want(t, "key", code, 200)
	if me["id"].(float64) != 1 {
		t.Fatal("key acts as the owner by default")
	}
	code, _ = anon.do("GET", "/api/v1/auth/me", nil, "X-API-Key", "wrong")
	want(t, "wrong key", code, 401)
	code, _ = anon.do("GET", "/api/v1/auth/me", nil, "X-API-Key", key, "X-API-User", "999")
	want(t, "unknown X-API-User", code, 401)
	code, _ = anon.do("POST", "/api/v1/settings/initialize", nil, "X-API-Key", key)
	want(t, "key may POST without csrf (refused for the setup state, not for the missing token)", code, 400)
}

func TestPasswordReset(t *testing.T) {
	e := setup(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "login", o.login("owner@example.com", "owner-password"), 200)
	o.do("POST", "/api/v1/settings/main", map[string]string{"applicationUrl": "https://castrarium.example.com/"})

	anon := e.client()
	code, a := anon.do("POST", "/api/v1/auth/reset-password", map[string]string{"email": "nobody@example.com"})
	want(t, "unknown email answers ok", code, 200)
	code, b := anon.do("POST", "/api/v1/auth/reset-password", map[string]string{"email": "owner@example.com"})
	want(t, "known email answers ok", code, 200)
	if fmt.Sprint(a) != fmt.Sprint(b) {
		t.Fatal("responses must be identical")
	}
	var link string
	for i := 0; i < 50 && link == ""; i++ {
		time.Sleep(50 * time.Millisecond)
		link = e.mailer.last()
	}
	if !strings.HasPrefix(link, "https://castrarium.example.com/resetpassword/") {
		t.Fatalf("link = %q", link)
	}
	token := link[strings.LastIndex(link, "/")+1:]

	code, _ = anon.do("POST", "/api/v1/auth/reset-password/"+token, map[string]string{"password": "short"})
	want(t, "short password does not burn the token", code, 400)
	code, _ = anon.do("POST", "/api/v1/auth/reset-password/"+token, map[string]string{"password": "brand-new-pass"})
	want(t, "reset", code, 200)
	code, _ = anon.do("POST", "/api/v1/auth/reset-password/"+token, map[string]string{"password": "another-pass-1"})
	want(t, "token is single use", code, 404)
	code, _ = anon.do("POST", "/api/v1/auth/reset-password/not-a-token", map[string]string{"password": "another-pass-1"})
	want(t, "unknown token", code, 404)
	code, _ = o.do("GET", "/api/v1/auth/me", nil)
	want(t, "reset ends sessions", code, 401)
	want(t, "new password works", e.client().login("owner@example.com", "brand-new-pass"), 200)
	want(t, "old password dead", e.client().login("owner@example.com", "owner-password"), 403)
}

func TestExpiredResetToken(t *testing.T) {
	e := setup(t)
	u := e.owner("owner@example.com", "owner-password")
	if err := e.users.CreateReset(context.Background(), u.ID, auth.HashToken("old-token"), time.Now().Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	code, _ := e.client().do("POST", "/api/v1/auth/reset-password/old-token", map[string]string{"password": "brand-new-pass"})
	want(t, "expired", code, 404)
}

func TestOnlyOneOwner(t *testing.T) {
	e := setup(t)
	var wg sync.WaitGroup
	var mu sync.Mutex
	ok := 0
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, err := e.users.CreateOwner(context.Background(), store.User{Email: fmt.Sprintf("o%d@example.com", i), UserType: store.UserTypeLocal, Permissions: int64(auth.Admin)})
			if err == nil {
				mu.Lock()
				ok++
				mu.Unlock()
			}
		}(i)
	}
	wg.Wait()
	if ok != 1 {
		t.Fatalf("%d owners created, want exactly 1", ok)
	}
	n, _ := e.users.Count(context.Background())
	if n != 1 {
		t.Fatalf("%d users", n)
	}
}

func TestSettingsValidation(t *testing.T) {
	e := setup(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "login", o.login("owner@example.com", "owner-password"), 200)
	code, _ := o.do("POST", "/api/v1/settings/main", map[string]any{"localLogin": false, "mediaServerLogin": false})
	want(t, "cannot disable every method", code, 400)
	code, _ = o.do("POST", "/api/v1/settings/main", map[string]any{"applicationUrl": "javascript:alert(1)"})
	want(t, "bad url", code, 400)
	code, out := o.do("POST", "/api/v1/settings/main", map[string]any{"defaultPermissions": int64(auth.Admin | auth.Request)})
	want(t, "default perms", code, 200)
	if int64(out["defaultPermissions"].(float64)) != int64(auth.Request) {
		t.Fatalf("admin bit must be stripped from defaults: %v", out)
	}
	code, _ = o.do("POST", "/api/v1/settings/main", map[string]any{"localLogin": false})
	want(t, "local sign-in stays on until a media server exists", code, 400)
}

// Finish Setup is refused until a media server is saved and one of its libraries is enabled, whatever the page did: the
// API cannot end setup early (#311).
func TestInitializeNeedsAServerAndALibrary(t *testing.T) {
	e := setup(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "login", o.login("owner@example.com", "owner-password"), 200)

	// nothing configured
	code, out := o.do("POST", "/api/v1/settings/initialize", nil)
	want(t, "no server", code, 400)
	if errOf(out) != "SETUP_INCOMPLETE" {
		t.Fatalf("out = %v", out)
	}
	_, pub := o.do("GET", "/api/v1/settings/public", nil)
	if pub["initialized"] == true {
		t.Fatalf("setup must still be open: %v", pub)
	}

	// a server is saved but no library is on
	st := store.NewSettings(e.pool)
	ctx := context.Background()
	m, err := st.Main(ctx)
	if err != nil {
		t.Fatal(err)
	}
	m.MediaServerType = store.MediaServerJellyfin
	if err := st.SaveMain(ctx, m); err != nil {
		t.Fatal(err)
	}
	libs := []store.JellyfinLibrary{{ID: "l1", Name: "Movies", Enabled: false}}
	if err := st.SaveJellyfin(ctx, store.Jellyfin{Host: "jf.local", Port: 8096, Libraries: libs}); err != nil {
		t.Fatal(err)
	}
	code, out = o.do("POST", "/api/v1/settings/initialize", nil)
	want(t, "no library enabled", code, 400)
	if errOf(out) != "SETUP_INCOMPLETE" {
		t.Fatalf("out = %v", out)
	}

	// a library is on: now it may finish
	libs[0].Enabled = true
	if err := st.SaveJellyfin(ctx, store.Jellyfin{Host: "jf.local", Port: 8096, Libraries: libs}); err != nil {
		t.Fatal(err)
	}
	code, _ = o.do("POST", "/api/v1/settings/initialize", nil)
	want(t, "library enabled", code, 200)
	_, pub = o.do("GET", "/api/v1/settings/public", nil)
	if pub["initialized"] != true {
		t.Fatalf("public = %v", pub)
	}
}
