package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"time"

	"castrarium/internal/auth"
	"castrarium/internal/plex"
	"castrarium/internal/store"

	"github.com/jackc/pgx/v5/pgconn"
)

// Settings > Import Lists and Exclusions (issue #448): one page for movies and series. A list reads titles from a source on a
// schedule (default every 6 hours, as Radarr's Plex list) and requests them for the person who made the list, so the ordinary
// request rules decide: a title that is already requested, available or blocklisted is skipped, and an approved request goes
// into the library. A title is requested once per list. Exclusions (TMDb id or TVDB id) keep a title out of every list.

type importList struct {
	ID       int64          `json:"id"`
	Name     string         `json:"name"`
	Source   string         `json:"source"`
	Media    string         `json:"mediaType"`
	Enabled  bool           `json:"enabled"`
	Config   map[string]any `json:"config"`
	Interval int            `json:"intervalMinutes"`
	LastRun  *time.Time     `json:"lastRun"`
	LastErr  string         `json:"lastError"`
	LastSeen int            `json:"lastFound"`
	Owner    int64          `json:"ownerId"`
}

const maxNewPerRun = 50

func (d *discoverAPI) importListRoutes(mux *http.ServeMux, users *store.Users, open func(string) (string, error), clientID func(context.Context) string, discoverURL string) {
	w := func(f http.HandlerFunc) http.Handler { return need(f, auth.ManageSettings) }
	mux.Handle("GET /api/v1/importlist", w(d.listImportLists))
	mux.Handle("POST /api/v1/importlist", w(d.saveImportList))
	mux.Handle("PUT /api/v1/importlist/{id}", w(d.saveImportList))
	mux.Handle("DELETE /api/v1/importlist/{id}", w(d.deleteImportList))
	mux.Handle("POST /api/v1/importlist/{id}/sync", w(func(rw http.ResponseWriter, r *http.Request) {
		id, ok := pathInt(rw, r, "id")
		if !ok {
			return
		}
		l, err := d.importListByID(r.Context(), id)
		if err != nil {
			writeErr(rw, http.StatusNotFound, "Import list not found.")
			return
		}
		res := d.runImportList(r.Context(), l, users, open, clientID, discoverURL)
		writeJSON(rw, http.StatusOK, res)
	}))
	mux.Handle("PUT /api/v1/importlist/options", w(d.saveImportOptions))
	mux.Handle("GET /api/v1/importlist/exclusion", w(d.listExclusions))
	mux.Handle("POST /api/v1/importlist/exclusion", w(d.addExclusion))
	mux.Handle("DELETE /api/v1/importlist/exclusion/{id}", w(d.deleteExclusion))
}

func (d *discoverAPI) importListByID(ctx context.Context, id int64) (importList, error) {
	rows, err := d.loadImportLists(ctx, id)
	if err != nil || len(rows) == 0 {
		return importList{}, errors.New("not found")
	}
	return rows[0], nil
}

func (d *discoverAPI) loadImportLists(ctx context.Context, only int64) ([]importList, error) {
	rows, err := d.db.Query(ctx, `SELECT id, name, source, media_type, enabled, config, interval_minutes, last_run, last_error, last_found, owner_id
		FROM import_lists WHERE $1=0 OR id=$1 ORDER BY lower(name)`, only)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []importList{}
	for rows.Next() {
		var l importList
		var raw []byte
		if err := rows.Scan(&l.ID, &l.Name, &l.Source, &l.Media, &l.Enabled, &raw, &l.Interval, &l.LastRun, &l.LastErr, &l.LastSeen, &l.Owner); err != nil {
			return nil, err
		}
		l.Config = map[string]any{}
		_ = json.Unmarshal(raw, &l.Config)
		out = append(out, l)
	}
	return out, nil
}

func (d *discoverAPI) listImportLists(w http.ResponseWriter, r *http.Request) {
	lists, err := d.loadImportLists(r.Context(), 0)
	if err != nil {
		d.dbFail(w, err, "read the import lists")
		return
	}
	var level string
	_ = d.db.QueryRow(r.Context(), `SELECT clean_library_level FROM import_list_options WHERE id=1`).Scan(&level)
	writeJSON(w, http.StatusOK, map[string]any{"lists": lists, "sources": listSources, "options": map[string]any{"cleanLibraryLevel": level}})
}

func (d *discoverAPI) saveImportList(w http.ResponseWriter, r *http.Request) {
	var id int64
	if r.PathValue("id") != "" {
		var ok bool
		if id, ok = pathInt(w, r, "id"); !ok {
			return
		}
	}
	in := importList{Enabled: true, Interval: 360, Config: map[string]any{}}
	if !decode(w, r, &in) {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	src := sourceByID(in.Source)
	switch {
	case in.Name == "" || len(in.Name) > 100:
		writeErr(w, http.StatusBadRequest, "A list needs a name (up to 100 characters).")
		return
	case src == nil:
		writeErr(w, http.StatusBadRequest, "Choose a source.")
		return
	case in.Media != "movie" && in.Media != "tv":
		writeErr(w, http.StatusBadRequest, "A list targets Movies or Series.")
		return
	case in.Interval < 5 || in.Interval > 43200:
		writeErr(w, http.StatusBadRequest, "The refresh interval is between 5 minutes and 30 days.")
		return
	}
	okMedia := false
	for _, m := range src.Media {
		okMedia = okMedia || m == in.Media
	}
	if !okMedia {
		writeErr(w, http.StatusBadRequest, src.Name+" cannot be used for "+map[string]string{"movie": "movies", "tv": "series"}[in.Media]+".")
		return
	}
	clean := map[string]any{}
	for _, f := range src.Fields {
		v := cfgString(in.Config, f.Key)
		if v == "" {
			writeErr(w, http.StatusBadRequest, f.Label+" is needed.")
			return
		}
		if f.Kind == "number" {
			if n, err := strconv.ParseInt(v, 10, 64); err != nil || n <= 0 {
				writeErr(w, http.StatusBadRequest, f.Label+" is a number.")
				return
			}
		}
		if f.Key == "url" {
			if !strings.HasPrefix(v, "http://") && !strings.HasPrefix(v, "https://") {
				writeErr(w, http.StatusBadRequest, "The URL must start with http:// or https://.")
				return
			}
		}
		clean[f.Key] = v
	}
	if src.ID == "tmdbPopular" && !presetFor(in.Media, cfgString(clean, "preset")) {
		writeErr(w, http.StatusBadRequest, "That preset is not for "+map[string]string{"movie": "movies", "tv": "series"}[in.Media]+".")
		return
	}
	raw, _ := json.Marshal(clean)
	var err error
	if id == 0 {
		owner := identityOf(r).User.ID
		err = d.db.QueryRow(r.Context(), `INSERT INTO import_lists(name, source, media_type, enabled, config, interval_minutes, owner_id) VALUES($1,$2,$3,$4,$5,$6,$7) RETURNING id`,
			in.Name, in.Source, in.Media, in.Enabled, raw, in.Interval, owner).Scan(&id)
	} else {
		var tag pgconn.CommandTag
		tag, err = d.db.Exec(r.Context(), `UPDATE import_lists SET name=$2, source=$3, media_type=$4, enabled=$5, config=$6, interval_minutes=$7 WHERE id=$1`,
			id, in.Name, in.Source, in.Media, in.Enabled, raw, in.Interval)
		if err == nil && tag.RowsAffected() == 0 {
			writeErr(w, http.StatusNotFound, "Import list not found.")
			return
		}
	}
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" {
		writeErr(w, http.StatusConflict, "A list with that name already exists.")
		return
	}
	if err != nil {
		d.dbFail(w, err, "save the import list")
		return
	}
	l, _ := d.importListByID(r.Context(), id)
	writeJSON(w, http.StatusOK, l)
}

func (d *discoverAPI) deleteImportList(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(w, r, "id")
	if !ok {
		return
	}
	tag, err := d.db.Exec(r.Context(), `DELETE FROM import_lists WHERE id=$1`, id)
	if err != nil {
		d.dbFail(w, err, "delete the import list")
		return
	}
	if tag.RowsAffected() == 0 {
		writeErr(w, http.StatusNotFound, "Import list not found.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id})
}

func (d *discoverAPI) saveImportOptions(w http.ResponseWriter, r *http.Request) {
	var in struct {
		CleanLibraryLevel string `json:"cleanLibraryLevel"`
	}
	if !decode(w, r, &in) {
		return
	}
	switch in.CleanLibraryLevel {
	case "disabled", "logOnly", "keepAndUnmonitor", "removeAndKeepFiles", "removeAndDeleteFiles":
	default:
		writeErr(w, http.StatusBadRequest, "Unknown Clean Library Level.")
		return
	}
	if _, err := d.db.Exec(r.Context(), `UPDATE import_list_options SET clean_library_level=$1 WHERE id=1`, in.CleanLibraryLevel); err != nil {
		d.dbFail(w, err, "save the options")
		return
	}
	writeJSON(w, http.StatusOK, in)
}

// ---- exclusions ----

func (d *discoverAPI) listExclusions(w http.ResponseWriter, r *http.Request) {
	rows, err := d.db.Query(r.Context(), `SELECT id, media_type, tmdb_id, tvdb_id, title, year FROM import_list_exclusions
		WHERE $1='' OR media_type=$1 ORDER BY lower(title), id`, r.URL.Query().Get("mediaType"))
	if err != nil {
		d.dbFail(w, err, "read the exclusions")
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, tmdb, tvdb int64
		var mt, title string
		var year int
		if rows.Scan(&id, &mt, &tmdb, &tvdb, &title, &year) == nil {
			out = append(out, map[string]any{"id": id, "mediaType": mt, "tmdbId": tmdb, "tvdbId": tvdb, "title": title, "year": year})
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (d *discoverAPI) addExclusion(w http.ResponseWriter, r *http.Request) {
	var in struct {
		MediaType string `json:"mediaType"`
		TMDB      int64  `json:"tmdbId"`
		TVDB      int64  `json:"tvdbId"`
		Title     string `json:"title"`
		Year      int    `json:"year"`
	}
	if !decode(w, r, &in) {
		return
	}
	in.Title = strings.TrimSpace(in.Title)
	if (in.MediaType != "movie" && in.MediaType != "tv") || (in.TMDB <= 0 && in.TVDB <= 0) || in.TMDB < 0 || in.TVDB < 0 || len(in.Title) > 200 || in.Year < 0 || in.Year > 3000 {
		writeErr(w, http.StatusBadRequest, "An exclusion needs Movies or Series and a TMDb id or a TVDB id.")
		return
	}
	var id int64
	err := d.db.QueryRow(r.Context(), `INSERT INTO import_list_exclusions(media_type, tmdb_id, tvdb_id, title, year) VALUES($1,$2,$3,$4,$5) RETURNING id`,
		in.MediaType, in.TMDB, in.TVDB, in.Title, in.Year).Scan(&id)
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" {
		writeErr(w, http.StatusConflict, "That title is already excluded.")
		return
	}
	if err != nil {
		d.dbFail(w, err, "save the exclusion")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": id})
}

func (d *discoverAPI) deleteExclusion(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(w, r, "id")
	if !ok {
		return
	}
	tag, err := d.db.Exec(r.Context(), `DELETE FROM import_list_exclusions WHERE id=$1`, id)
	if err != nil {
		d.dbFail(w, err, "remove the exclusion")
		return
	}
	if tag.RowsAffected() == 0 {
		writeErr(w, http.StatusNotFound, "Exclusion not found.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id})
}

func (d *discoverAPI) excluded(ctx context.Context, media string, tmdb, tvdb int64) bool {
	var n bool
	_ = d.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM import_list_exclusions WHERE media_type=$1 AND ((tmdb_id>0 AND tmdb_id=$2) OR (tvdb_id>0 AND tvdb_id=$3)))`, media, tmdb, tvdb).Scan(&n)
	return n
}

// ---- running a list ----

type importRun struct {
	Found     int    `json:"found"`
	Requested int    `json:"requested"`
	Excluded  int    `json:"excluded"`
	Skipped   int    `json:"skipped"`
	Error     string `json:"error,omitempty"`
}

// resolveTMDB gives a title its TMDb id: as it is, or looked up by its IMDb id.
func (d *discoverAPI) resolveTMDB(ctx context.Context, t listTitle, media string) int64 {
	if t.TMDB > 0 {
		return t.TMDB
	}
	if t.IMDB == "" || d.tm == nil {
		return 0
	}
	b, err := d.tm.Get(ctx, "/find/"+t.IMDB, map[string][]string{"external_source": {"imdb_id"}})
	if err != nil {
		return 0
	}
	var body struct {
		Movies []struct{ ID int64 `json:"id"` } `json:"movie_results"`
		TV     []struct{ ID int64 `json:"id"` } `json:"tv_results"`
	}
	if json.Unmarshal(b, &body) != nil {
		return 0
	}
	if media == "movie" && len(body.Movies) > 0 {
		return body.Movies[0].ID
	}
	if media == "tv" && len(body.TV) > 0 {
		return body.TV[0].ID
	}
	return 0
}

// runImportList reads a list and requests its new titles for the owner. The result is kept on the list.
func (d *discoverAPI) runImportList(ctx context.Context, l importList, users *store.Users, open func(string) (string, error), clientID func(context.Context) string, discoverURL string) importRun {
	var res importRun
	finish := func() importRun {
		_, _ = d.db.Exec(ctx, `UPDATE import_lists SET last_run=now(), last_error=$2, last_found=$3 WHERE id=$1`, l.ID, res.Error, res.Found)
		return res
	}
	owner, err := users.ByID(ctx, l.Owner)
	if err != nil {
		res.Error = "the person who made the list no longer exists"
		return finish()
	}
	var tok string
	var pc *plex.TV
	if l.Source == "plexWatchlist" && open != nil {
		tok, _ = open(owner.PlexToken)
		pc = plex.NewDiscover(clientID(ctx), discoverURL)
	}
	titles, err := d.fetchList(ctx, l, tok, pc)
	if err != nil {
		res.Error = err.Error()
		return finish()
	}
	res.Found = len(titles)
	for _, t := range titles {
		if ctx.Err() != nil || res.Requested >= maxNewPerRun {
			break
		}
		id := d.resolveTMDB(ctx, t, l.Media)
		if id <= 0 {
			res.Skipped++
			continue
		}
		var seen bool
		if d.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM import_list_seen WHERE list_id=$1 AND tmdb_id=$2)`, l.ID, id).Scan(&seen) != nil || seen {
			continue
		}
		if d.excluded(ctx, l.Media, id, t.TVDB) {
			res.Excluded++
			continue
		}
		body := map[string]any{"mediaType": l.Media, "mediaId": id, "tvdbId": t.TVDB}
		if l.Media == "tv" {
			body["seasons"] = "all"
		}
		b, _ := json.Marshal(body)
		rq := httptest.NewRequest(http.MethodPost, "/api/v1/request", bytes.NewReader(b)).WithContext(
			context.WithValue(context.WithValue(ctx, ctxKey{}, &identity{User: owner}), autoReqKey{}, true))
		rq.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		d.createRequest(rec, rq)
		if rec.Code >= 500 {
			res.Error = "a request failed; it will be tried again"
			continue
		}
		// a request that was made, or refused by the ordinary rules (already requested, available, blocklisted, over the limit),
		// is not tried again by this list
		_, _ = d.db.Exec(ctx, `INSERT INTO import_list_seen(list_id, tmdb_id) VALUES($1,$2) ON CONFLICT DO NOTHING`, l.ID, id)
		if rec.Code == http.StatusCreated {
			res.Requested++
		} else {
			res.Skipped++
		}
	}
	return finish()
}

const importListTick = time.Minute

// importListLoop runs the lists that are due, each on its own interval.
func (d *discoverAPI) importListLoop(users *store.Users, open func(string) (string, error), clientID func(context.Context) string, discoverURL string) {
	t := time.NewTicker(importListTick)
	for range t.C {
		ctx := context.Background()
		lists, err := d.loadImportLists(ctx, 0)
		if err != nil {
			continue
		}
		for _, l := range lists {
			if !l.Enabled || (l.LastRun != nil && time.Since(*l.LastRun) < time.Duration(l.Interval)*time.Minute) {
				continue
			}
			d.runImportList(ctx, l, users, open, clientID, discoverURL)
		}
	}
}
