package server

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"castrarium/internal/auth"
	"castrarium/internal/cardigann"
	"castrarium/internal/indexers"
	"castrarium/internal/secrets"
	"castrarium/internal/store"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

// Indexers: the Torznab and Newznab endpoints Castrarium searches, and the search itself. Everything here needs
// ManageSettings: an indexer's address and key are settings, and a search reaches out to third-party services.

type indexersAPI struct {
	store     *store.Indexers
	db        *pgxpool.Pool
	box       *secrets.Box
	client    *indexers.Client
	defs      *cardigann.Catalog
	flights   map[int64]*flight
	solver    cardigann.Solver
	userAgent string
	mu        sync.Mutex
	runners   map[int64]runnerEntry
	log       *slog.Logger
	sessions  interactiveSessions // browser sessions this app started (indexers_interactive.go)
	rdb       *redis.Client // search cache and per-indexer query limits; nil in tests that do not need them
	releases  *downloadsAPI       // remembers what a search returned, so a grab can name a release (downloads_api.go)
}

func newIndexersAPI(rdb *redis.Client, db *pgxpool.Pool, box *secrets.Box, client *indexers.Client, defs *cardigann.Catalog, sv cardigann.Solver, log *slog.Logger) *indexersAPI {
	ua := "Castrarium/" + Version + " (+https://github.com/Fouchger/Castrarium)"
	if client == nil {
		client = indexers.New(ua, 30*time.Second)
	}
	if defs == nil {
		defs = cardigann.NewCatalog()
	}
	return &indexersAPI{rdb: rdb, db: db, store: store.NewIndexers(db), box: box, client: client, defs: defs, solver: sv, userAgent: ua, log: log}
}

func (a *indexersAPI) routes(mux *http.ServeMux) {
	const p = auth.ManageSettings
	mux.Handle("GET /api/v1/indexers", need(a.list, p))
	mux.Handle("POST /api/v1/indexers", need(a.add, p))
	mux.Handle("GET /api/v1/indexers/search", need(a.search, p))
	mux.Handle("GET /api/v1/indexers/definitions", need(a.definitions, p))
	mux.Handle("GET /api/v1/indexers/categories", need(a.categories, p))
	mux.Handle("PUT /api/v1/indexers/{id}", need(a.update, p))
	mux.Handle("DELETE /api/v1/indexers/{id}", need(a.remove, p))
	mux.Handle("POST /api/v1/indexers/{id}/test", need(a.test, p))
	a.interactiveRoutes(mux)
}

func (a *indexersAPI) dbFail(w http.ResponseWriter, err error, what string) {
	a.log.Warn("database request failed", "what", what, "err", err)
	writeErr(w, http.StatusInternalServerError, "Unable to "+what+".")
}

func (a *indexersAPI) audit(r *http.Request, msg string, attrs ...any) {
	user := int64(0)
	if id := identityOf(r); id != nil {
		user = id.User.ID
	}
	a.log.Info("indexers: "+msg, append([]any{"user", user}, attrs...)...)
}

// ---- views ----

type capsView struct {
	Title      string   `json:"title"`
	Modes      []string `json:"modes"`
	Categories int      `json:"categories"`
}

type indexerView struct {
	ID            int64             `json:"id"`
	Name          string            `json:"name"`
	Protocol      string            `json:"protocol"`
	BaseURL       string            `json:"baseUrl"`
	HasAPIKey     bool              `json:"hasApiKey"`
	DefinitionID  string            `json:"definitionId,omitempty"`
	Settings      map[string]string `json:"settings,omitempty"`
	SecretsSet    []string          `json:"secretsSet,omitempty"` // settings that hold a value the page never sees
	BrowserSession *time.Time        `json:"browserSession,omitempty"` // a browser session is saved (when it was); its cookies are never sent
	Enabled       bool              `json:"enabled"`
	Priority      int               `json:"priority"`
	QueryLimit    int               `json:"queryLimit"` // searches per hour; 0 means no limit
	Status        string            `json:"status"` // off, untested, ok, failing or paused
	Failures      int               `json:"failures"`
	LastError     string            `json:"lastError,omitempty"`
	LastOK        *time.Time        `json:"lastOk,omitempty"`
	DisabledUntil *time.Time        `json:"disabledUntil,omitempty"`
	Caps          *capsView         `json:"caps,omitempty"`
}

var modeOrder = []string{indexers.ModeSearch, indexers.ModeTV, indexers.ModeMovie, indexers.ModeMusic, indexers.ModeBook}

func capsOf(x store.Indexer) (indexers.Caps, bool) {
	if len(x.Caps) == 0 || string(x.Caps) == "null" {
		return indexers.Caps{}, false
	}
	var c indexers.Caps
	if json.Unmarshal(x.Caps, &c) != nil || c.Modes == nil {
		return indexers.Caps{}, false
	}
	return c, true
}

func viewIndexer(x store.Indexer, now time.Time) indexerView {
	v := indexerView{ID: x.ID, Name: x.Name, Protocol: x.Protocol, BaseURL: x.BaseURL, HasAPIKey: x.APIKeyEnc != "", Enabled: x.Enabled,
		Priority: x.Priority, QueryLimit: x.QueryLimit, Failures: x.Failures, LastError: x.LastError, LastOK: x.LastOK}
	switch {
	case !x.Enabled:
		v.Status = "off"
	case x.DisabledUntil != nil && x.DisabledUntil.After(now):
		v.Status, v.DisabledUntil = "paused", x.DisabledUntil
	case x.Failures > 0:
		v.Status = "failing"
	case x.LastOK == nil:
		v.Status = "untested"
	default:
		v.Status = "ok"
	}
	if c, ok := capsOf(x); ok {
		cv := &capsView{Title: c.Title, Categories: len(c.Categories), Modes: []string{}}
		for _, m := range modeOrder {
			if c.Has(m) {
				cv.Modes = append(cv.Modes, m)
			}
		}
		v.Caps = cv
	}
	return v
}

func (a *indexersAPI) list(w http.ResponseWriter, r *http.Request) {
	rows, err := a.store.List(r.Context())
	if err != nil {
		a.dbFail(w, err, "retrieve the indexers")
		return
	}
	now := time.Now()
	out := make([]indexerView, len(rows))
	for i, x := range rows {
		out[i] = a.view(x, now)
	}
	writeJSON(w, http.StatusOK, out)
}

// ---- add, update, delete ----

type indexerBody struct {
	Name     string  `json:"name"`
	Protocol string  `json:"protocol"`
	BaseURL  string  `json:"baseUrl"`
	APIKey   *string `json:"apiKey"` // nil keeps the stored key on an update; "" removes it
	// for protocol "cardigann": the definition and the user's settings for it (a password left out keeps its stored value)
	DefinitionID string            `json:"definitionId"`
	Settings     map[string]string `json:"settings"`
	Enabled      *bool             `json:"enabled"`
	Priority     int               `json:"priority"`
	QueryLimit   *int              `json:"queryLimit"` // nil keeps the stored value
}

// check validates the fields every request has and returns a message for the first that is wrong.
func (b *indexerBody) check() string {
	b.Name, b.BaseURL = strings.TrimSpace(b.Name), strings.TrimSpace(b.BaseURL)
	switch {
	case b.Name == "" || utf8.RuneCountInString(b.Name) > 64:
		return "The name must be 1 to 64 characters."
	case b.Protocol == indexers.Cardigann:
		if b.BaseURL != "" && indexers.ValidateURL(b.BaseURL) != nil {
			return "The address " + indexers.ValidateURL(b.BaseURL).Error() + "."
		}
		if b.DefinitionID == "" {
			return "Choose a definition."
		}
	case !indexers.ValidProtocol(b.Protocol):
		return "The protocol must be torznab, newznab or cardigann."
	case b.Protocol != indexers.Cardigann && indexers.ValidateURL(b.BaseURL) != nil:
		return "The address " + indexers.ValidateURL(b.BaseURL).Error() + "."
	case b.QueryLimit != nil && (*b.QueryLimit < 0 || *b.QueryLimit > 100000):
		return "The query limit must be from 0 (no limit) to 100000 searches per hour."
	case b.Priority != 0 && (b.Priority < 1 || b.Priority > 50):
		return "The priority must be from 1 (preferred) to 50."
	}
	return ""
}

// seal turns a key into the stored form. It reports a message when the key cannot be stored.
func (a *indexersAPI) seal(key string) (string, string) {
	if key == "" {
		return "", ""
	}
	if a.box == nil {
		return "", "An API key cannot be stored: the app has no secret key (CASTRARIUM_SECRET_KEY)."
	}
	enc, err := a.box.Seal(key)
	if err != nil {
		a.log.Warn("sealing an indexer key failed", "err", err)
		return "", "The API key could not be stored."
	}
	return enc, ""
}

func (a *indexersAPI) add(w http.ResponseWriter, r *http.Request) {
	var b indexerBody
	if !decode(w, r, &b) {
		return
	}
	if msg := b.check(); msg != "" {
		writeErr(w, http.StatusBadRequest, msg)
		return
	}
	x := store.Indexer{Name: b.Name, Protocol: b.Protocol, BaseURL: b.BaseURL, Enabled: b.Enabled == nil || *b.Enabled, Priority: b.Priority}
	if b.Protocol == indexers.Cardigann {
		def, ok := a.defs.Get(b.DefinitionID)
		if !ok {
			writeErr(w, http.StatusBadRequest, "That definition is not installed.")
			return
		}
		enc, msg := a.sealSettings(def, b.Settings, nil)
		if msg != "" {
			writeErr(w, http.StatusServiceUnavailable, msg)
			return
		}
		x.DefinitionID, x.SettingsEnc = def.ID, enc
	}
	if b.QueryLimit != nil {
		x.QueryLimit = *b.QueryLimit
	}
	if x.Priority == 0 {
		x.Priority = 25
	}
	if b.APIKey != nil {
		enc, msg := a.seal(strings.TrimSpace(*b.APIKey))
		if msg != "" {
			writeErr(w, http.StatusServiceUnavailable, msg)
			return
		}
		x.APIKeyEnc = enc
	}
	got, err := a.store.Add(r.Context(), x)
	switch {
	case errors.Is(err, store.ErrIndexerExists):
		writeErr(w, http.StatusConflict, "An indexer with that name exists already.")
	case err != nil:
		a.dbFail(w, err, "add the indexer")
	default:
		a.audit(r, "added", "id", got.ID, "name", got.Name, "protocol", got.Protocol)
		a.trackerCategories(r, got)
		writeJSON(w, http.StatusCreated, a.view(got, time.Now()))
	}
}

func indexerID(r *http.Request, name string) (int64, bool) {
	n, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	return n, err == nil && n > 0
}

func (a *indexersAPI) update(w http.ResponseWriter, r *http.Request) {
	id, ok := indexerID(r, "id")
	if !ok {
		writeErr(w, http.StatusNotFound, "No such indexer.")
		return
	}
	var b indexerBody
	if !decode(w, r, &b) {
		return
	}
	if msg := b.check(); msg != "" {
		writeErr(w, http.StatusBadRequest, msg)
		return
	}
	cur, err := a.store.Get(r.Context(), id)
	if errors.Is(err, store.ErrIndexerNotFound) {
		writeErr(w, http.StatusNotFound, "No such indexer.")
		return
	} else if err != nil {
		a.dbFail(w, err, "retrieve the indexer")
		return
	}
	x := store.Indexer{ID: id, Name: b.Name, Protocol: b.Protocol, BaseURL: b.BaseURL, APIKeyEnc: cur.APIKeyEnc, Enabled: cur.Enabled, Priority: cur.Priority, QueryLimit: cur.QueryLimit, DefinitionID: cur.DefinitionID, SettingsEnc: cur.SettingsEnc}
	if b.Protocol == indexers.Cardigann {
		def, ok := a.defs.Get(b.DefinitionID)
		if !ok {
			writeErr(w, http.StatusBadRequest, "That definition is not installed.")
			return
		}
		var kept map[string]string
		if cur.DefinitionID == def.ID {
			kept, _ = a.openSettings(cur)
		}
		enc, msg := a.sealSettings(def, b.Settings, kept)
		if msg != "" {
			writeErr(w, http.StatusServiceUnavailable, msg)
			return
		}
		x.DefinitionID, x.SettingsEnc = def.ID, enc
	}
	if b.Enabled != nil {
		x.Enabled = *b.Enabled
	}
	if b.QueryLimit != nil {
		x.QueryLimit = *b.QueryLimit
	}
	if b.Priority != 0 {
		x.Priority = b.Priority
	}
	if b.APIKey != nil {
		enc, msg := a.seal(strings.TrimSpace(*b.APIKey))
		if msg != "" {
			writeErr(w, http.StatusServiceUnavailable, msg)
			return
		}
		x.APIKeyEnc = enc
	}
	got, err := a.store.Update(r.Context(), x)
	switch {
	case errors.Is(err, store.ErrIndexerExists):
		writeErr(w, http.StatusConflict, "An indexer with that name exists already.")
	case errors.Is(err, store.ErrIndexerNotFound):
		writeErr(w, http.StatusNotFound, "No such indexer.")
	case err != nil:
		a.dbFail(w, err, "update the indexer")
	default:
		a.audit(r, "updated", "id", id, "name", got.Name)
		a.trackerCategories(r, got)
		writeJSON(w, http.StatusOK, a.view(got, time.Now()))
	}
}

func (a *indexersAPI) remove(w http.ResponseWriter, r *http.Request) {
	id, ok := indexerID(r, "id")
	if !ok {
		writeErr(w, http.StatusNotFound, "No such indexer.")
		return
	}
	switch err := a.store.Delete(r.Context(), id); {
	case errors.Is(err, store.ErrIndexerNotFound):
		writeErr(w, http.StatusNotFound, "No such indexer.")
	case err != nil:
		a.dbFail(w, err, "delete the indexer")
	default:
		a.forget(id)
		a.audit(r, "deleted", "id", id)
		w.WriteHeader(http.StatusNoContent)
	}
}

// ---- test ----

// endpoint opens the stored key and returns where to reach the indexer.
func (a *indexersAPI) endpoint(x store.Indexer) (indexers.Endpoint, error) {
	e := indexers.Endpoint{BaseURL: x.BaseURL, Protocol: x.Protocol}
	if x.APIKeyEnc != "" {
		if a.box == nil {
			return e, errors.New("the API key cannot be read: the app has no secret key")
		}
		key, err := a.box.Open(x.APIKeyEnc)
		if err != nil {
			return e, errors.New("the stored API key cannot be read (the secret key changed?): enter it again")
		}
		e.APIKey = key
	}
	return e, nil
}

// record writes the health of one request. A request the client gave up on is not the indexer's fault.
func (a *indexersAPI) record(ctx context.Context, id int64, err error, parent context.Context) {
	if err != nil && (err.Error() == errSolving.Error() || strings.HasPrefix(err.Error(), solverDownMessage)) {
		return // a browser check still being passed, or a solver that is down, says nothing about the indexer's health
	}
	if parent.Err() != nil {
		return
	}
	// the request's own context may be done now; the health note must still be written
	wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	var werr error
	if err == nil {
		werr = a.store.RecordOK(wctx, id)
	} else {
		werr = a.store.RecordFailure(wctx, id, err.Error())
	}
	if werr != nil {
		a.log.Warn("recording indexer health failed", "id", id, "err", werr)
	}
}

func (a *indexersAPI) test(w http.ResponseWriter, r *http.Request) {
	id, ok := indexerID(r, "id")
	if !ok {
		writeErr(w, http.StatusNotFound, "No such indexer.")
		return
	}
	x, err := a.store.Get(r.Context(), id)
	if errors.Is(err, store.ErrIndexerNotFound) {
		writeErr(w, http.StatusNotFound, "No such indexer.")
		return
	} else if err != nil {
		a.dbFail(w, err, "retrieve the indexer")
		return
	}
	var e indexers.Endpoint
	var caps indexers.Caps
	if x.Protocol == indexers.Cardigann {
		tctx, cancel := context.WithTimeout(r.Context(), testBudget)
		defer cancel()
		caps, err = a.testDefinition(tctx, x)
	} else if e, err = a.endpoint(x); err == nil {
		caps, err = a.client.Caps(r.Context(), e)
	}
	a.record(r.Context(), id, err, r.Context())
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": sentence(err.Error())})
		return
	}
	raw, _ := json.Marshal(caps)
	if err := a.store.SaveCaps(r.Context(), id, raw); err != nil {
		a.dbFail(w, err, "save what the indexer offers")
		return
	}
	got, _ := a.store.Get(r.Context(), id)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "indexer": a.view(got, time.Now())})
}

// sentence makes an error message start with a capital and end with a full stop, as the other messages here do.
func sentence(s string) string {
	if s == "" {
		return s
	}
	s = strings.ToUpper(s[:1]) + s[1:]
	if !strings.HasSuffix(s, ".") {
		s += "."
	}
	return s
}

// ---- search ----

const maxSearchResults = 500

func intParam(r *http.Request, name string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get(name)))
	if n < 0 {
		return 0
	}
	return n
}

var searchModes = map[string]string{"": indexers.ModeSearch, "search": indexers.ModeSearch, "tv": indexers.ModeTV, "movie": indexers.ModeMovie, "music": indexers.ModeMusic, "book": indexers.ModeBook}

func (a *indexersAPI) query(r *http.Request) (indexers.Query, string) {
	qs := r.URL.Query()
	mode, ok := searchModes[qs.Get("type")]
	if !ok {
		return indexers.Query{}, "type must be search, tv, movie, music or book."
	}
	q := indexers.Query{Mode: mode, Text: strings.TrimSpace(qs.Get("q")), IMDbID: strings.TrimSpace(qs.Get("imdbId")),
		TMDbID: intParam(r, "tmdbId"), TVDbID: intParam(r, "tvdbId"), Season: intParam(r, "season"), Episode: intParam(r, "ep"),
		Year: intParam(r, "year"), Artist: strings.TrimSpace(qs.Get("artist")), Album: strings.TrimSpace(qs.Get("album")), Limit: intParam(r, "limit")}
	if q.Limit > 200 {
		q.Limit = 200
	}
	if utf8.RuneCountInString(q.Text) > 200 {
		return q, "The search text is too long."
	}
	for _, c := range strings.Split(qs.Get("cat"), ",") {
		if c = strings.TrimSpace(c); c == "" {
			continue
		}
		n, err := strconv.Atoi(c)
		if err != nil || n <= 0 {
			return q, "cat must be a list of category numbers."
		}
		q.Categories = append(q.Categories, n)
	}
	return q, ""
}

// source prepares one indexer for a search: its key opened and its caps known (asked for once if never tested).
func (a *indexersAPI) source(ctx context.Context, x store.Indexer) (indexers.Source, error) {
	if x.Protocol == indexers.Cardigann {
		return a.definitionSource(x)
	}
	e, err := a.endpoint(x)
	if err != nil {
		return indexers.Source{}, err
	}
	src := indexers.Source{ID: x.ID, Name: x.Name, Priority: x.Priority, Endpoint: e}
	if c, ok := capsOf(x); ok {
		src.Caps = c
		return src, nil
	}
	c, err := a.client.Caps(ctx, e)
	if err != nil {
		return src, err
	}
	if raw, merr := json.Marshal(c); merr == nil {
		_ = a.store.SaveCaps(context.WithoutCancel(ctx), x.ID, raw)
	}
	src.Caps = c
	return src, nil
}

func (a *indexersAPI) search(w http.ResponseWriter, r *http.Request) {
	q, msg := a.query(r)
	if msg != "" {
		writeErr(w, http.StatusBadRequest, msg)
		return
	}
	rows, err := a.store.List(r.Context())
	if err != nil {
		a.dbFail(w, err, "retrieve the indexers")
		return
	}
	only := int64(0)
	if s := r.URL.Query().Get("indexer"); s != "" {
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil || n <= 0 {
			writeErr(w, http.StatusBadRequest, "indexer must be an indexer number.")
			return
		}
		only = n
	}

	now := time.Now()
	var chosen []store.Indexer
	var outs []indexers.Outcome // outcomes of indexers that are not asked, in list order after the asked ones
	for _, x := range rows {
		if only != 0 && x.ID != only {
			continue
		}
		switch {
		case !x.Enabled:
			continue // switched off: not part of a search, and not worth a line in the answer
		case x.DisabledUntil != nil && x.DisabledUntil.After(now) && only == 0:
			outs = append(outs, indexers.Outcome{ID: x.ID, Name: x.Name, Skipped: true, Error: "Paused after failures until " + x.DisabledUntil.Local().Format("15:04") + ". Use Test to try it again."})
		default:
			chosen = append(chosen, x)
		}
	}

	// A search asked a moment ago is answered from the cache (refresh=1 asks again).
	ids := make([]int64, 0, len(chosen))
	for _, x := range chosen {
		ids = append(ids, x.ID)
	}
	ckey := searchKey(r.URL.Query(), ids)
	if r.URL.Query().Get("refresh") != "1" {
		if c, ok := a.cacheGet(r.Context(), ckey); ok {
			c.Body["cached"], c.Body["cachedAt"] = true, c.At
			writeJSON(w, http.StatusOK, c.Body)
			return
		}
	}
	// An indexer that has used up its searches for this hour is left out, with a line saying so.
	within := chosen[:0:0]
	for _, x := range chosen {
		if a.underLimit(r.Context(), x, now) {
			within = append(within, x)
		} else {
			outs = append(outs, indexers.Outcome{ID: x.ID, Name: x.Name, Skipped: true, Error: "Query limit reached: " + strconv.Itoa(x.QueryLimit) + " searches per hour. It is asked again in the next hour."})
		}
	}
	chosen = within

	// Caps of indexers never tested are asked for first, together.
	sources := make([]indexers.Source, 0, len(chosen))
	failed := make([]*indexers.Outcome, len(chosen))
	srcs := make([]indexers.Source, len(chosen))
	var wg sync.WaitGroup
	for i, x := range chosen {
		wg.Add(1)
		go func(i int, x store.Indexer) {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(r.Context(), searchBudget)
			defer cancel()
			s, err := a.source(ctx, x)
			if err != nil {
				failed[i] = &indexers.Outcome{ID: x.ID, Name: x.Name, Error: sentence(err.Error())}
				a.record(ctx, x.ID, err, r.Context())
				return
			}
			srcs[i] = s
		}(i, x)
	}
	wg.Wait()
	var results []indexers.Result
	var searched []indexers.Outcome
	for i := range chosen {
		if failed[i] != nil {
			outs = append(outs, *failed[i])
		} else {
			sources = append(sources, srcs[i])
		}
	}
	if len(sources) > 0 {
		var got []indexers.Outcome
		results, got = a.client.SearchAll(r.Context(), sources, q, searchBudget)
		searched = got
		for _, o := range got {
			if o.Skipped {
				continue // the query does not suit this indexer; that says nothing about its health
			}
			var err error
			if o.Error != "" {
				err = errors.New(o.Error)
			}
			a.record(r.Context(), o.ID, err, r.Context())
		}
	}
	if len(results) > maxSearchResults {
		results = results[:maxSearchResults]
	}
	if results == nil {
		results = []indexers.Result{}
	}
	a.releases.rememberReleases(r.Context(), results)
	all := append(searched, outs...)
	if all == nil {
		all = []indexers.Outcome{}
	}
	body := map[string]any{"results": results, "indexers": all, "cached": false}
	bad := false
	for _, o := range all {
		if o.Error != "" && !o.Skipped {
			bad = true
		}
	}
	if !bad { // an answer with a failure in it is not kept: the next click should try again
		a.cachePut(r.Context(), ckey, map[string]any{"results": results, "indexers": all})
	}
	writeJSON(w, http.StatusOK, body)
}

// searchBudget and testBudget are how long a search and a Test wait for an indexer. A browser check that is still being
// passed after that carries on in the background (see runDetached).
var (
	searchBudget = 30 * time.Second
	testBudget   = 60 * time.Second
)

// trackerCategories gives a configured tracker its qBittorrent categories (see ensureTrackerCategories). Only an enabled
// Cardigann indexer counts as configured.
func (a *indexersAPI) trackerCategories(r *http.Request, x store.Indexer) {
	if x.Protocol != indexers.Cardigann || !x.Enabled || x.DefinitionID == "" {
		return
	}
	ensureTrackerCategories(r.Context(), store.NewSettings(a.db), a.box, nil, a.log, x.DefinitionID)
}

// searchRun asks every enabled indexer that is not paused and is under its query limit, for the automatic search: the
// same steps as the search handler, without its cache and without an HTTP answer. The results are remembered so that a
// grab can name them.
func (a *indexersAPI) searchRun(ctx context.Context, q indexers.Query) ([]indexers.Result, []indexers.Outcome, error) {
	rows, err := a.store.List(ctx)
	if err != nil {
		return nil, nil, err
	}
	now := time.Now()
	var chosen []store.Indexer
	for _, x := range rows {
		if !x.Enabled || (x.DisabledUntil != nil && x.DisabledUntil.After(now)) || !a.underLimit(ctx, x, now) {
			continue
		}
		chosen = append(chosen, x)
	}
	srcs := make([]indexers.Source, len(chosen))
	okSrc := make([]bool, len(chosen))
	var wg sync.WaitGroup
	for i, x := range chosen {
		wg.Add(1)
		go func(i int, x store.Indexer) {
			defer wg.Done()
			c, cancel := context.WithTimeout(ctx, searchBudget)
			defer cancel()
			s, err := a.source(c, x)
			if err != nil {
				a.record(c, x.ID, err, ctx)
				return
			}
			srcs[i], okSrc[i] = s, true
		}(i, x)
	}
	wg.Wait()
	var sources []indexers.Source
	for i := range chosen {
		if okSrc[i] {
			sources = append(sources, srcs[i])
		}
	}
	if len(sources) == 0 {
		return nil, nil, nil
	}
	results, outs := a.client.SearchAll(ctx, sources, q, searchBudget)
	for _, o := range outs {
		if o.Skipped {
			continue
		}
		var err error
		if o.Error != "" {
			err = errors.New(o.Error)
		}
		a.record(ctx, o.ID, err, ctx)
	}
	if len(results) > maxSearchResults {
		results = results[:maxSearchResults]
	}
	a.releases.rememberReleases(ctx, results)
	return results, outs, nil
}
