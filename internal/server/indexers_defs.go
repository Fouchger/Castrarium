package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"castrarium/internal/cardigann"
	"castrarium/internal/indexers"
	"castrarium/internal/solver"
	"castrarium/internal/store"
)

// Indexers that are described by a definition (internal/cardigann): the list of definitions, the settings form each one
// needs, and running one as an indexer. The user's settings (username, password, cookie) are stored sealed as one JSON
// object and are never sent back: a password setting only reports that it is set.

type settingView struct {
	Name    string            `json:"name"`
	Type    string            `json:"type"`
	Label   string            `json:"label"`
	Default string            `json:"default,omitempty"`
	Options map[string]string `json:"options,omitempty"`
}

type definitionView struct {
	ID          string        `json:"id"`
	Name        string        `json:"name"`
	Description string        `json:"description,omitempty"`
	Language    string        `json:"language,omitempty"`
	Type        string        `json:"type,omitempty"`       // public, semi-private or private
	Unverified  bool          `json:"unverified,omitempty"` // not checked against the live site or a sample
	Links       []string      `json:"links"`
	Settings    []settingView `json:"settings"`
}

func viewDefinition(d *cardigann.Definition) definitionView {
	v := definitionView{ID: d.ID, Name: d.Name, Description: d.Description, Language: d.Language, Type: d.Type, Unverified: d.Unverified, Links: []string(d.Links), Settings: []settingView{}}
	for _, s := range d.Settings {
		v.Settings = append(v.Settings, settingView{Name: s.Name, Type: firstNonEmptyStr(s.Type, "text"), Label: firstNonEmptyStr(s.Label, s.Name), Default: s.DefaultValue(), Options: s.Options})
	}
	return v
}

func firstNonEmptyStr(s ...string) string {
	for _, x := range s {
		if x != "" {
			return x
		}
	}
	return ""
}

func (a *indexersAPI) definitions(w http.ResponseWriter, r *http.Request) {
	out := []definitionView{}
	for _, d := range a.defs.List() {
		out = append(out, viewDefinition(d))
	}
	problems := []string{}
	if a.defs != nil {
		problems = append(problems, a.defs.Problems...)
	}
	writeJSON(w, http.StatusOK, map[string]any{"definitions": out, "problems": problems})
}

// secretSetting is a setting whose value is never sent back to the browser.
func secretSetting(s cardigann.Setting) bool {
	return s.Type == "password" || strings.Contains(strings.ToLower(s.Name), "cookie") || strings.Contains(strings.ToLower(s.Name), "apikey")
}

// openSettings returns the stored settings of an indexer.
func (a *indexersAPI) openSettings(x store.Indexer) (map[string]string, error) {
	out := map[string]string{}
	if x.SettingsEnc == "" {
		return out, nil
	}
	if a.box == nil {
		return nil, errors.New("the settings cannot be read: the app has no secret key")
	}
	raw, err := a.box.Open(x.SettingsEnc)
	if err != nil {
		return nil, errors.New("the stored settings cannot be read (the secret key changed?): enter them again")
	}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil, errors.New("the stored settings are damaged: enter them again")
	}
	return out, nil
}

// sealSettings checks the settings against the definition and seals them. Values of secret settings that the request leaves
// out keep the stored value, so an edit form can be saved without typing the password again.
func (a *indexersAPI) sealSettings(def *cardigann.Definition, given map[string]string, kept map[string]string) (string, string) {
	merged := map[string]string{}
	for _, s := range def.Settings {
		if s.Type == "info" {
			continue
		}
		v, has := given[s.Name]
		if !has && kept != nil {
			v, has = kept[s.Name]
		}
		v = strings.TrimSpace(v)
		if len(v) > 4096 {
			return "", "The setting " + s.Name + " is too long."
		}
		if has && v != "" {
			merged[s.Name] = v
		}
	}
	// A saved browser session (keys that start with an underscore) is not a setting of the form; it is kept.
	for k, v := range kept {
		if strings.HasPrefix(k, "_") && v != "" {
			merged[k] = v
		}
	}
	if len(merged) == 0 {
		return "", ""
	}
	if a.box == nil {
		return "", "Settings cannot be stored: the app has no secret key (CASTRARIUM_SECRET_KEY)."
	}
	b, _ := json.Marshal(merged)
	enc, err := a.box.Seal(string(b))
	if err != nil {
		a.log.Warn("sealing indexer settings failed", "err", err)
		return "", "The settings could not be stored."
	}
	return enc, ""
}

// missingSetting names the first required setting that has no value (checkboxes and info lines are never required).
func missingSetting(def *cardigann.Definition, vals map[string]string) string {
	for _, s := range def.Settings {
		if s.Type == "info" || s.Type == "checkbox" || s.Type == "select" {
			continue
		}
		if strings.TrimSpace(vals[s.Name]) == "" && s.DefaultValue() == "" {
			return firstNonEmptyStr(s.Label, s.Name)
		}
	}
	return ""
}

// viewSettings fills the settings part of the view of a definition-based indexer.
func (a *indexersAPI) view(x store.Indexer, now time.Time) indexerView {
	v := viewIndexer(x, now)
	if x.Protocol != indexers.Cardigann {
		return v
	}
	v.DefinitionID = x.DefinitionID
	v.Settings, v.SecretsSet = map[string]string{}, []string{}
	def, ok := a.defs.Get(x.DefinitionID)
	if !ok {
		v.LastError = firstNonEmptyStr(v.LastError, "The definition "+x.DefinitionID+" is not installed.")
		return v
	}
	vals, err := a.openSettings(x)
	if err != nil {
		return v
	}
	for _, s := range def.Settings {
		val, has := vals[s.Name]
		switch {
		case !has:
		case secretSetting(s):
			v.SecretsSet = append(v.SecretsSet, s.Name)
		default:
			v.Settings[s.Name] = val
		}
	}
	v.BrowserSession = browserSession(vals)
	sort.Strings(v.SecretsSet)
	return v
}

// runnerFor returns the running session for an indexer: logged-in state is kept between searches, and rebuilt when the
// definition, the address or the settings change.
func (a *indexersAPI) runnerFor(x store.Indexer) (*cardigann.Runner, *trackedSolver, error) {
	def, ok := a.defs.Get(x.DefinitionID)
	if !ok {
		return nil, nil, errors.New("the definition " + x.DefinitionID + " is not installed")
	}
	sum := sha256.Sum256([]byte(x.DefinitionID + "|" + x.BaseURL + "|" + x.SettingsEnc))
	sig := hex.EncodeToString(sum[:8])
	a.mu.Lock()
	defer a.mu.Unlock()
	if e, ok := a.runners[x.ID]; ok && e.sig == sig {
		return e.runner, e.ts, nil
	}
	vals, err := a.openSettings(x)
	if err != nil {
		return nil, nil, err
	}
	if x.BaseURL != "" {
		vals["url"] = x.BaseURL
	}
	r := cardigann.New(def, vals)
	r.UserAgent = a.userAgent
	if ck := vals[keyCookies]; ck != "" {
		// What a person earned in Locksmith's browser: the cookies go into the jar, and the browser's user agent is used
		// because the clearance cookie is tied to it.
		if ua := vals[keyUserAgent]; ua != "" {
			r.UserAgent = ua
		}
		if err := r.SeedCookies(firstNonEmptyStr(x.BaseURL, a.interactiveURL(x)), ck); err != nil {
			a.log.Warn("indexers: the saved browser session could not be used", "indexer", x.ID, "err", err)
		}
	}
	var ts *trackedSolver
	if a.solver != nil {
		ts = &trackedSolver{inner: a.solver}
		r.Solver = ts
	}
	if a.runners == nil {
		a.runners = map[int64]runnerEntry{}
	}
	a.runners[x.ID] = runnerEntry{sig: sig, runner: r, ts: ts}
	return r, ts, nil
}

type runnerEntry struct {
	ts     *trackedSolver
	sig    string
	runner *cardigann.Runner
}

func (a *indexersAPI) forget(id int64) {
	a.mu.Lock()
	delete(a.runners, id)
	a.mu.Unlock()
}

// definitionCaps describes a definition the way a Torznab indexer describes itself.
func definitionCaps(def *cardigann.Definition) indexers.Caps {
	title, cats, tv, movie, music, book := def.TorznabCaps()
	c := indexers.Caps{Title: title, Modes: map[string]indexers.Mode{indexers.ModeSearch: {Available: true, Params: []string{"q"}}}}
	if tv {
		c.Modes[indexers.ModeTV] = indexers.Mode{Available: true, Params: []string{"q", "season", "ep"}}
	}
	if movie {
		c.Modes[indexers.ModeMovie] = indexers.Mode{Available: true, Params: []string{"q"}}
	}
	if music {
		c.Modes[indexers.ModeMusic] = indexers.Mode{Available: true, Params: []string{"q"}}
	}
	if book {
		c.Modes[indexers.ModeBook] = indexers.Mode{Available: true, Params: []string{"q"}}
	}
	seen := map[int]bool{}
	for _, k := range cats {
		if !seen[k.Standard.ID] {
			seen[k.Standard.ID] = true
			c.Categories = append(c.Categories, indexers.Category{ID: k.Standard.ID, Name: k.Standard.Name, Parent: k.Standard.Parent})
		}
	}
	return c
}

// testDefinition runs the definition end to end (address, login, a search) and returns what it offers.
// errChallengeHint is what the page says when a site asks for a browser check and no solver is configured.
var errChallengeHint = errors.New("the site asks for a browser check (Cloudflare). Set CASTRARIUM_SOLVER_URL to a Locksmith solver to pass it")

// challengeErr is what a page shows for a site that stayed behind its browser check. With no solver that is a setting
// to make; with one, Locksmith ran and the site still blocked it, which the page must say (not "solver unavailable").
func (a *indexersAPI) challengeErr(err error) error {
	if a.solver == nil {
		return errChallengeHint
	}
	var b *solver.BlockedError
	if errors.As(err, &b) {
		return errors.New(b.Error())
	}
	return errors.New("blocked by a challenge: the page Locksmith returned is still the site's browser check")
}

// solverDownMessage starts the page text for a solver that could not be reached; it is not a failure of the indexer.
const solverDownMessage = "The solver (Locksmith) did not answer"

// solverDown says that Locksmith could not be reached, with the reason, without the internal wording.
func solverDown(err error) error {
	reason := err.Error()
	if i := strings.Index(reason, solver.ErrUnavailable.Error()+": "); i >= 0 {
		reason = reason[i+len(solver.ErrUnavailable.Error())+2:]
	}
	return errors.New(solverDownMessage + ": " + reason + ". It may still be starting; try again in a minute.")
}

// unreachable reports whether err says the solver could not be reached (and is not a blocked site).
func unreachable(err error) bool {
	var u *solver.UnreachableError
	return errors.As(err, &u)
}

func (a *indexersAPI) testDefinition(ctx context.Context, x store.Indexer) (indexers.Caps, error) {
	r, ts, err := a.runnerFor(x)
	if err != nil {
		return indexers.Caps{}, err
	}
	if _, err := a.runDetached(ctx, x.ID, ts, func(c context.Context) ([]indexers.Result, error) { return nil, r.Test(c) }); err != nil {
		if errors.Is(err, errSolving) {
			return indexers.Caps{}, err
		}
		a.forget(x.ID) // start the next attempt with a fresh session
		if errors.Is(err, cardigann.ErrChallenge) {
			err = a.challengeErr(err)
		} else if unreachable(err) {
			err = solverDown(err)
		}
		return indexers.Caps{}, err
	}
	return definitionCaps(r.Def), nil
}

// definitionSource prepares a definition-based indexer for a search.
func (a *indexersAPI) definitionSource(x store.Indexer) (indexers.Source, error) {
	r, ts, err := a.runnerFor(x)
	if err != nil {
		return indexers.Source{}, err
	}
	return indexers.Source{ID: x.ID, Name: x.Name, Priority: x.Priority, Caps: definitionCaps(r.Def),
		Search: func(ctx context.Context, q indexers.Query) ([]indexers.Result, error) {
			res, err := a.runDetached(ctx, x.ID, ts, func(c context.Context) ([]indexers.Result, error) { return r.Search(c, q) })
			if err != nil {
				if errors.Is(err, errSolving) {
					return nil, err
				}
				if errors.Is(err, cardigann.ErrChallenge) {
					return nil, a.challengeErr(err)
				}
				if unreachable(err) {
					return nil, solverDown(err) // the solver is down: nothing wrong with this indexer, so keep its session
				}
				a.forget(x.ID)
			}
			return res, err
		}}, nil
}

var _ sync.Locker = (*sync.Mutex)(nil)

// ---- browser checks that take longer than a search ----

// errSolving is what a search or a test says while a site's browser check is being passed in the background. It is
// not a failure of the indexer: it is not counted against it, and the next search reuses the cookies the solve earned.
var errSolving = errors.New("Solving this site's browser check. Try again in a minute.")

// solveBudget is how long a background request may run: a solve can take up to about 90 s.
const solveBudget = 150 * time.Second

// trackedSolver notes whether the runner is inside a solve, so a slow answer can be told from a slow site.
type trackedSolver struct {
	inner   cardigann.Solver
	solving atomic.Int32
}

func (t *trackedSolver) Solve(ctx context.Context, req cardigann.SolveRequest) (*cardigann.SolveResult, error) {
	t.solving.Add(1)
	defer t.solving.Add(-1)
	return t.inner.Solve(ctx, req)
}

// flight is one request of an indexer that is still running.
type flight struct {
	done chan struct{}
	res  []indexers.Result
	err  error
}

// runDetached runs do for an indexer and waits for it only as long as ctx lasts. If ctx ends while the runner is inside a
// solve, the request keeps running on its own (up to solveBudget) so the cookies it earns are there for the next try,
// and the caller gets errSolving at once. While such a request runs, later ones answer errSolving without waiting, so
// a search across all indexers stays as fast as its other members. If ctx ends for any other reason the request is
// cancelled as before.
func (a *indexersAPI) runDetached(ctx context.Context, id int64, ts *trackedSolver, do func(context.Context) ([]indexers.Result, error)) ([]indexers.Result, error) {
	solving := func() bool { return ts != nil && ts.solving.Load() > 0 }
	a.mu.Lock()
	if a.flights == nil {
		a.flights = map[int64]*flight{}
	}
	if f, ok := a.flights[id]; ok {
		a.mu.Unlock()
		if solving() {
			return nil, errSolving
		}
		select { // an ordinary request of this indexer is still running: wait for it, within our time
		case <-f.done:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		a.mu.Lock()
	}
	f := &flight{done: make(chan struct{})}
	a.flights[id] = f
	a.mu.Unlock()

	rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), solveBudget)
	go func() {
		defer cancel()
		f.res, f.err = do(rctx)
		a.mu.Lock()
		if a.flights[id] == f {
			delete(a.flights, id)
		}
		a.mu.Unlock()
		close(f.done)
	}()
	select {
	case <-f.done:
		return f.res, f.err
	case <-ctx.Done():
		if solving() {
			return nil, errSolving
		}
		cancel()
		<-f.done
		return nil, ctx.Err()
	}
}

// downloadViaDefinition gets the torrent or magnet of a release from a definition-based indexer, through the session its
// searches use (a private tracker's login, a detail page with the real link on it). It is what the grab calls.
func (a *indexersAPI) downloadViaDefinition(ctx context.Context, id int64, link string) (*cardigann.Download, error) {
	x, err := a.store.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	r, _, err := a.runnerFor(x)
	if err != nil {
		return nil, err
	}
	d, err := r.Download(ctx, link)
	if err != nil {
		if errors.Is(err, cardigann.ErrChallenge) {
			return nil, a.challengeErr(err)
		}
		if unreachable(err) {
			return nil, solverDown(err)
		}
		a.forget(id) // start the next attempt with a fresh session
		return nil, err
	}
	return d, nil
}
