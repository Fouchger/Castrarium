package server

import (
	"bufio"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"castrarium/internal/auth"
	"castrarium/internal/store"
)

// IMDb ratings from Castrarium's own table (issue #341). IMDb publishes the rating and the number of votes of every title in a
// public dataset for personal and non-commercial use, https://datasets.imdbws.com/title.ratings.tsv.gz (tab separated: tconst,
// averageRating, numVotes). Castrarium asks for the file at most once a day (conditional request), loads it into imdb_ratings
// and looks a title up by its IMDb id from there: no request per title, no third party at view time. A missing file, a failed
// download or a rating the dataset does not have only means that the rating is not shown. Written for Castrarium; the behaviour
// it replaces (the Radarr metadata proxy, Seerr's imdbRadarrProxy.ts) is no longer used.

const (
	imdbDatasetURL  = "https://datasets.imdbws.com/title.ratings.tsv.gz"
	imdbMinInterval = 24 * time.Hour
	imdbMaxBytes    = 256 << 20 // the compressed file is about 7 MB; this only stops a runaway
	imdbAttribution = "Information courtesy of IMDb (https://www.imdb.com). Used with permission."
)

var imdbIDRe = regexp.MustCompile(`^tt[0-9]{1,10}$`)

type imdbRatings struct {
	db       *pgxpool.Pool
	settings *store.Settings
	hc       *http.Client
	url      string
	envOff   bool // CASTRARIUM_IMDB_RATINGS=off: no download, whatever the setting says
	log      *slog.Logger

	mu      sync.Mutex // one import at a time
	running bool
}

func newIMDbRatings(db *pgxpool.Pool, s *store.Settings, envOff bool, log *slog.Logger) *imdbRatings {
	return &imdbRatings{db: db, settings: s, envOff: envOff, log: log, url: imdbDatasetURL, hc: &http.Client{Timeout: 15 * time.Minute}}
}

func (im *imdbRatings) on(ctx context.Context) bool {
	if im == nil || im.db == nil || im.envOff {
		return false
	}
	if im.settings == nil {
		return true
	}
	c, err := im.settings.IMDb(ctx)
	return err != nil || c.Enabled
}

// lookup gives the rating and the votes of a title by its IMDb id. ok is false when the switch is off or the table has no such title.
func (im *imdbRatings) lookup(ctx context.Context, id string) (rating float64, votes int, ok bool) {
	if !imdbIDRe.MatchString(id) || !im.on(ctx) {
		return 0, 0, false
	}
	if err := im.db.QueryRow(ctx, `SELECT rating::float8, votes FROM imdb_ratings WHERE tconst=$1`, id).Scan(&rating, &votes); err != nil {
		return 0, 0, false
	}
	return rating, votes, true
}

// importTSV reads the dataset (gzip unpacked by the caller when gz is false) and replaces the table with it in one transaction, so
// a cut-off or damaged file leaves the old data alone. It returns the number of rows.
func (im *imdbRatings) importTSV(ctx context.Context, r io.Reader, gz bool) (int64, error) {
	if gz {
		zr, err := gzip.NewReader(r)
		if err != nil {
			return 0, fmt.Errorf("the file is not gzip: %w", err)
		}
		defer zr.Close()
		r = zr
	}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	if !sc.Scan() || strings.TrimSpace(sc.Text()) != "tconst\taverageRating\tnumVotes" {
		return 0, errors.New("the file does not start with the tconst, averageRating and numVotes header")
	}
	tx, err := im.db.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `CREATE TEMP TABLE imdb_ratings_new (LIKE imdb_ratings) ON COMMIT DROP`); err != nil {
		return 0, err
	}
	var n int64
	var rowErr error
	src := pgx.CopyFromFunc(func() ([]any, error) {
		for sc.Scan() {
			f := strings.Split(strings.TrimRight(sc.Text(), "\r"), "\t")
			if len(f) != 3 || !imdbIDRe.MatchString(f[0]) {
				continue // a line that is not a rating is skipped
			}
			rt, e1 := strconv.ParseFloat(f[1], 64)
			v, e2 := strconv.Atoi(f[2])
			if e1 != nil || e2 != nil || rt < 0 || rt > 10 || v < 0 {
				continue
			}
			n++
			return []any{f[0], rt, v}, nil
		}
		rowErr = sc.Err()
		return nil, nil
	})
	if _, err := tx.CopyFrom(ctx, pgx.Identifier{"imdb_ratings_new"}, []string{"tconst", "rating", "votes"}, src); err != nil {
		return 0, err
	}
	if rowErr != nil {
		return 0, rowErr
	}
	if n == 0 {
		return 0, errors.New("the file has no ratings")
	}
	if _, err := tx.Exec(ctx, `TRUNCATE imdb_ratings`); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO imdb_ratings SELECT DISTINCT ON (tconst) tconst, rating, votes FROM imdb_ratings_new`); err != nil {
		return 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return n, nil
}

type imdbState struct {
	ETag, LastModified, LastError string
	CheckedAt, ImportedAt         *time.Time
	Rows                          int64
}

func (im *imdbRatings) state(ctx context.Context) imdbState {
	var s imdbState
	_ = im.db.QueryRow(ctx, `SELECT etag, last_modified, last_error, checked_at, imported_at, row_count FROM imdb_ratings_state WHERE id=1`).
		Scan(&s.ETag, &s.LastModified, &s.LastError, &s.CheckedAt, &s.ImportedAt, &s.Rows)
	return s
}

func (im *imdbRatings) saveState(ctx context.Context, s imdbState) {
	_, err := im.db.Exec(ctx, `INSERT INTO imdb_ratings_state(id, etag, last_modified, checked_at, imported_at, row_count, last_error) VALUES(1,$1,$2,$3,$4,$5,$6)
		ON CONFLICT (id) DO UPDATE SET etag=EXCLUDED.etag, last_modified=EXCLUDED.last_modified, checked_at=EXCLUDED.checked_at,
		imported_at=EXCLUDED.imported_at, row_count=EXCLUDED.row_count, last_error=EXCLUDED.last_error`,
		s.ETag, s.LastModified, s.CheckedAt, s.ImportedAt, s.Rows, s.LastError)
	if err != nil {
		im.log.Warn("imdb ratings: could not save the state", "err", err)
	}
}

// refresh asks for the file (a conditional request) and imports it when it changed. force skips the once-a-day limit.
func (im *imdbRatings) refresh(ctx context.Context, force bool) error {
	im.mu.Lock()
	if im.running {
		im.mu.Unlock()
		return errors.New("an import is already running")
	}
	im.running = true
	im.mu.Unlock()
	defer func() { im.mu.Lock(); im.running = false; im.mu.Unlock() }()

	st := im.state(ctx)
	if !force && st.CheckedAt != nil && time.Since(*st.CheckedAt) < imdbMinInterval {
		return nil
	}
	now := time.Now()
	fail := func(err error) error {
		st.CheckedAt, st.LastError = &now, err.Error()
		im.saveState(ctx, st)
		im.log.Warn("imdb ratings: no update", "err", err)
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, im.url, nil)
	if err != nil {
		return fail(err)
	}
	req.Header.Set("User-Agent", "Castrarium")
	if st.Rows > 0 && st.ETag != "" {
		req.Header.Set("If-None-Match", st.ETag)
	}
	if st.Rows > 0 && st.LastModified != "" {
		req.Header.Set("If-Modified-Since", st.LastModified)
	}
	resp, err := im.hc.Do(req)
	if err != nil {
		return fail(err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusNotModified:
		st.CheckedAt, st.LastError = &now, ""
		im.saveState(ctx, st)
		return nil
	case http.StatusOK:
	default:
		return fail(fmt.Errorf("the dataset server answered %d", resp.StatusCode))
	}
	n, err := im.importTSV(ctx, io.LimitReader(resp.Body, imdbMaxBytes), true)
	if err != nil {
		return fail(err)
	}
	done := time.Now()
	st = imdbState{ETag: resp.Header.Get("ETag"), LastModified: resp.Header.Get("Last-Modified"), CheckedAt: &done, ImportedAt: &done, Rows: n}
	im.saveState(ctx, st)
	im.log.Info("imdb ratings imported", "rows", n)
	return nil
}

// run checks hourly whether a day has passed since the last check, and once shortly after the start.
func (im *imdbRatings) run(ctx context.Context) {
	t := time.NewTimer(30 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if im.on(ctx) {
				_ = im.refresh(ctx, false)
			}
			t.Reset(time.Hour)
		}
	}
}

// ---- Settings ----

func (im *imdbRatings) routes(mux *http.ServeMux) {
	mux.Handle("GET /api/v1/system/imdb-ratings", need(im.get, auth.ManageSettings))
	mux.Handle("PUT /api/v1/system/imdb-ratings", need(im.put, auth.ManageSettings))
}

func (im *imdbRatings) get(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c, err := im.settings.IMDb(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Unable to read the setting.")
		return
	}
	st := im.state(ctx)
	writeJSON(w, http.StatusOK, map[string]any{"enabled": im.on(ctx), "setting": c.Enabled, "forcedOff": im.envOff, "rows": st.Rows,
		"importedAt": st.ImportedAt, "checkedAt": st.CheckedAt, "error": st.LastError, "attribution": imdbAttribution})
}

func (im *imdbRatings) put(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Enabled *bool `json:"enabled"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.Enabled == nil {
		writeErr(w, http.StatusBadRequest, "Say whether IMDb ratings are on.")
		return
	}
	if err := im.settings.SaveIMDb(r.Context(), store.IMDbSettings{Enabled: *in.Enabled}); err != nil {
		writeErr(w, http.StatusInternalServerError, "Unable to save the setting.")
		return
	}
	if *in.Enabled && !im.envOff {
		go func() { // turning it on fetches the data now instead of tomorrow
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
			defer cancel()
			_ = im.refresh(ctx, false)
		}()
	}
	im.get(w, r)
}
