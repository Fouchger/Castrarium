package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"castrarium/internal/auth"
	"castrarium/internal/indexers"
	"castrarium/internal/solver"
	"castrarium/internal/store"
)

// Solve in browser (issue #212): an admin solves a challenge or logs in by hand in a real browser that Locksmith runs,
// watching a live picture of it in the app. On Done the cookies and the user agent of that browser are sealed with the
// indexer's settings (keys _cookies, _useragent, _solvedat: never sent back to the page) and the indexer's runner uses
// them from then on, so a clearance earned by a person works for every login method.
//
// The start address is the indexer's own, never taken from the request. Only sessions this app started are proxied,
// and only for the indexer and user that started them.

// interactiveSolver is what the sidecar client offers beyond Solve. The solver may be nil or another implementation.
type interactiveSolver interface {
	StartInteractive(ctx context.Context, url string) (*solver.Session, error)
	Frame(ctx context.Context, id string) ([]byte, error)
	Input(ctx context.Context, id string, events []map[string]any) error
	Finish(ctx context.Context, id string) (*solver.Jar, error)
	Cancel(ctx context.Context, id string) error
}

const (
	keyCookies   = "_cookies"
	keyUserAgent = "_useragent"
	keySolvedAt  = "_solvedat"

	interactiveMaxAge = 15 * time.Minute // the sidecar's own hard cap is 10 minutes; this only tidies the table
)

var reSessionID = regexp.MustCompile(`^[0-9a-f]{32}$`)

type ownedSession struct {
	indexer int64
	user    int64
	at      time.Time
}

type interactiveSessions struct {
	mu sync.Mutex
	m  map[string]ownedSession
}

func (s *interactiveSessions) add(id string, o ownedSession) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.m == nil {
		s.m = map[string]ownedSession{}
	}
	for k, v := range s.m {
		if time.Since(v.at) > interactiveMaxAge {
			delete(s.m, k)
		}
	}
	s.m[id] = o
}

func (s *interactiveSessions) owned(id string, indexer, user int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	o, ok := s.m[id]
	return ok && o.indexer == indexer && o.user == user
}

func (s *interactiveSessions) drop(id string) {
	s.mu.Lock()
	delete(s.m, id)
	s.mu.Unlock()
}

func (a *indexersAPI) interactiveRoutes(mux *http.ServeMux) {
	const p = "/api/v1/indexers/{id}/interactive"
	mux.Handle("POST "+p, need(a.iStart, auth.ManageSettings))
	mux.Handle("GET "+p+"/{sid}/frame", need(a.iFrame, auth.ManageSettings))
	mux.Handle("POST "+p+"/{sid}/input", need(a.iInput, auth.ManageSettings))
	mux.Handle("POST "+p+"/{sid}/finish", need(a.iFinish, auth.ManageSettings))
	mux.Handle("DELETE "+p+"/{sid}", need(a.iCancel, auth.ManageSettings))
}

func userID(r *http.Request) int64 {
	if id := identityOf(r); id != nil {
		return id.User.ID
	}
	return 0
}

// iSession checks the request against the sessions this app started and returns the solver and the session id.
func (a *indexersAPI) iSession(w http.ResponseWriter, r *http.Request) (interactiveSolver, int64, string, bool) {
	sv, ok := a.solver.(interactiveSolver)
	if !ok || a.solver == nil {
		writeErr(w, http.StatusServiceUnavailable, "Solving in a browser needs the solver (Locksmith). Start it with the solver profile and set CASTRARIUM_SOLVER_URL.")
		return nil, 0, "", false
	}
	id, ok := indexerID(r, "id")
	sid := r.PathValue("sid")
	if !ok || (sid != "" && (!reSessionID.MatchString(sid) || !a.sessions.owned(sid, id, userID(r)))) {
		writeErr(w, http.StatusNotFound, "That browser session is over.")
		return nil, 0, "", false
	}
	return sv, id, sid, true
}

// interactiveURL is where the browser starts: the indexer's address, or the first address of its definition.
func (a *indexersAPI) interactiveURL(x store.Indexer) string {
	if x.BaseURL != "" {
		return x.BaseURL
	}
	if def, ok := a.defs.Get(x.DefinitionID); ok && len(def.Links) > 0 {
		return def.Links[0]
	}
	return ""
}

func (a *indexersAPI) iStart(w http.ResponseWriter, r *http.Request) {
	sv, id, _, ok := a.iSession(w, r)
	if !ok {
		return
	}
	x, err := a.store.Get(r.Context(), id)
	switch {
	case errors.Is(err, store.ErrIndexerNotFound):
		writeErr(w, http.StatusNotFound, "No such indexer.")
		return
	case err != nil:
		a.dbFail(w, err, "retrieve the indexer")
		return
	}
	if x.Protocol != indexers.Cardigann {
		writeErr(w, http.StatusBadRequest, "Solving in a browser is for indexers that come from a definition.")
		return
	}
	target := a.interactiveURL(x)
	if !strings.HasPrefix(target, "http://") && !strings.HasPrefix(target, "https://") {
		writeErr(w, http.StatusBadRequest, "The indexer has no address to open.")
		return
	}
	s, err := sv.StartInteractive(r.Context(), target)
	switch {
	case errors.Is(err, solver.ErrBusy):
		writeErr(w, http.StatusConflict, "Three browser sessions are open already. Finish or cancel one first.")
		return
	case err != nil:
		a.log.Warn("indexers: could not start a browser session", "indexer", id, "err", err)
		writeErr(w, http.StatusBadGateway, "The browser could not be started: "+strings.TrimPrefix(err.Error(), solver.ErrUnavailable.Error()+": "))
		return
	}
	a.sessions.add(s.ID, ownedSession{indexer: id, user: userID(r), at: time.Now()})
	a.audit(r, "browser session started", "id", id)
	writeJSON(w, http.StatusOK, map[string]any{"session": s.ID, "width": s.Width, "height": s.Height, "maxSeconds": s.MaxSeconds, "idleSeconds": s.IdleSeconds, "url": target})
}

func (a *indexersAPI) iFrame(w http.ResponseWriter, r *http.Request) {
	sv, _, sid, ok := a.iSession(w, r)
	if !ok {
		return
	}
	b, err := sv.Frame(r.Context(), sid)
	if err != nil {
		a.iFail(w, sid, err)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(b)
}

func (a *indexersAPI) iInput(w http.ResponseWriter, r *http.Request) {
	sv, _, sid, ok := a.iSession(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	var in struct {
		Events []map[string]any `json:"events"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || len(in.Events) == 0 || len(in.Events) > 50 {
		writeErr(w, http.StatusBadRequest, "Send between 1 and 50 events.")
		return
	}
	if err := sv.Input(r.Context(), sid, in.Events); err != nil {
		a.iFail(w, sid, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *indexersAPI) iFail(w http.ResponseWriter, sid string, err error) {
	if errors.Is(err, solver.ErrSessionOver) {
		a.sessions.drop(sid)
		writeErr(w, http.StatusNotFound, "That browser session is over (it timed out, or it was finished).")
		return
	}
	a.log.Warn("indexers: browser session call failed", "err", err)
	writeErr(w, http.StatusBadGateway, "The browser did not answer.")
}

func (a *indexersAPI) iFinish(w http.ResponseWriter, r *http.Request) {
	sv, id, sid, ok := a.iSession(w, r)
	if !ok {
		return
	}
	jar, err := sv.Finish(r.Context(), sid)
	if err != nil {
		a.iFail(w, sid, err)
		return
	}
	a.sessions.drop(sid)
	if strings.TrimSpace(jar.CookieHeader) == "" {
		writeJSON(w, http.StatusOK, map[string]any{"saved": false, "cookies": 0, "message": "The browser had no cookies to keep."})
		return
	}
	x, err := a.store.Get(r.Context(), id)
	if err != nil {
		a.dbFail(w, err, "retrieve the indexer")
		return
	}
	vals, err := a.openSettings(x)
	if err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	vals[keyCookies], vals[keyUserAgent], vals[keySolvedAt] = jar.CookieHeader, jar.UserAgent, time.Now().UTC().Format(time.RFC3339)
	if a.box == nil {
		writeErr(w, http.StatusServiceUnavailable, "Settings cannot be stored: the app has no secret key (CASTRARIUM_SECRET_KEY).")
		return
	}
	raw, _ := json.Marshal(vals)
	enc, err := a.box.Seal(string(raw))
	if err != nil {
		a.log.Warn("sealing the browser session failed", "err", err)
		writeErr(w, http.StatusInternalServerError, "The browser session could not be stored.")
		return
	}
	x.SettingsEnc = enc
	if _, err := a.store.Update(r.Context(), x); err != nil {
		a.dbFail(w, err, "store the browser session")
		return
	}
	a.forget(id)
	a.audit(r, "browser session saved", "id", id, "cookies", len(jar.Cookies))
	writeJSON(w, http.StatusOK, map[string]any{"saved": true, "cookies": len(jar.Cookies)})
}

func (a *indexersAPI) iCancel(w http.ResponseWriter, r *http.Request) {
	sv, _, sid, ok := a.iSession(w, r)
	if !ok {
		return
	}
	a.sessions.drop(sid)
	if err := sv.Cancel(r.Context(), sid); err != nil {
		a.log.Warn("indexers: could not cancel a browser session", "err", err)
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// browserSession reports whether an indexer holds a saved browser session, and since when.
func browserSession(vals map[string]string) *time.Time {
	if strings.TrimSpace(vals[keyCookies]) == "" {
		return nil
	}
	t, err := time.Parse(time.RFC3339, vals[keySolvedAt])
	if err != nil {
		t = time.Time{}
	}
	return &t
}
