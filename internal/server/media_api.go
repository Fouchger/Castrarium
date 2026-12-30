package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
)

// Seerr's Manage panel on a title: Clear Data and Mark as Available.

func mediaTarget(w http.ResponseWriter, r *http.Request) (int64, string, bool) {
	id, ok := pathInt(w, r, "tmdbId")
	if !ok {
		return 0, "", false
	}
	mt := r.URL.Query().Get("mediaType")
	if !validKind(mt) {
		writeErr(w, http.StatusBadRequest, "Invalid or missing mediaType query parameter.")
		return 0, "", false
	}
	return id, mt, true
}

// clearMedia is DELETE /media/{tmdbId}: requests, issues, library rows and any override go. A title still
// on the media server comes back with the next scan.
func (d *discoverAPI) clearMedia(w http.ResponseWriter, r *http.Request) {
	id, mt, ok := mediaTarget(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	tx, err := d.db.Begin(ctx)
	if err != nil {
		d.dbFail(w, err, "clear the data")
		return
	}
	defer tx.Rollback(ctx)
	for _, q := range []string{
		`DELETE FROM media_requests WHERE media_type=$1 AND tmdb_id=$2`,
		`DELETE FROM issues WHERE media_type=$1 AND tmdb_id=$2`, // comments go with them
		`DELETE FROM media_items WHERE media_type=$1 AND tmdb_id=$2`,
		`DELETE FROM media_overrides WHERE media_type=$1 AND tmdb_id=$2`,
	} {
		if _, err := tx.Exec(ctx, q, mt, id); err != nil {
			d.dbFail(w, err, "clear the data")
			return
		}
	}
	if err := tx.Commit(ctx); err != nil {
		d.dbFail(w, err, "clear the data")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// markAvailable is POST /media/{tmdbId}/available with an optional {seasons:[n]}. For tv without seasons,
// every season TMDB lists (specials excluded) is marked.
func (d *discoverAPI) markAvailable(w http.ResponseWriter, r *http.Request) {
	id, mt, ok := mediaTarget(w, r)
	if !ok {
		return
	}
	who := identityOf(r).User
	var in struct {
		Seasons []int `json:"seasons"`
	}
	if body, _ := io.ReadAll(io.LimitReader(r.Body, maxJSONBody)); len(body) > 0 {
		if json.Unmarshal(body, &in) != nil {
			writeErr(w, http.StatusBadRequest, "invalid request body")
			return
		}
	}
	ctx := r.Context()
	b, err := d.fetch(ctx, "/"+mt+"/"+strconv.FormatInt(id, 10), url.Values{"language": {"en"}}, tmdbStaticTTL)
	if err != nil {
		d.fail(w, err, "the title")
		return
	}
	seasons := []int32{}
	if mt == "tv" {
		var tv struct {
			Seasons []struct {
				N int `json:"season_number"`
			} `json:"seasons"`
		}
		_ = json.Unmarshal(b, &tv)
		valid := map[int]bool{}
		for _, s := range tv.Seasons {
			if s.N > 0 {
				valid[s.N] = true
			}
		}
		list := in.Seasons
		if len(list) == 0 {
			for n := range valid {
				list = append(list, n)
			}
		}
		seen := map[int]bool{}
		for _, n := range list {
			if !valid[n] {
				writeErr(w, http.StatusBadRequest, "Invalid seasons.")
				return
			}
			if !seen[n] {
				seen[n] = true
				seasons = append(seasons, int32(n))
			}
		}
	}
	tx, err := d.db.Begin(ctx)
	if err != nil {
		d.dbFail(w, err, "mark as available")
		return
	}
	defer tx.Rollback(ctx)
	// Marking more seasons later adds to what is already marked.
	if _, err := tx.Exec(ctx, `INSERT INTO media_overrides(media_type, tmdb_id, seasons, created_by) VALUES($1,$2,$3,$4)
		ON CONFLICT (media_type, tmdb_id) DO UPDATE SET seasons = ARRAY(SELECT DISTINCT unnest(media_overrides.seasons || EXCLUDED.seasons) ORDER BY 1)`,
		mt, id, seasons, who.ID); err != nil {
		d.dbFail(w, err, "mark as available")
		return
	}
	var all []int32
	if err := tx.QueryRow(ctx, `SELECT seasons FROM media_overrides WHERE media_type=$1 AND tmdb_id=$2`, mt, id).Scan(&all); err != nil {
		d.dbFail(w, err, "mark as available")
		return
	}
	// Open requests the override now covers are done.
	if _, err := tx.Exec(ctx, `UPDATE media_requests SET status=5, modified_by=$3, updated_at=now()
		WHERE media_type=$1 AND tmdb_id=$2 AND status IN (1,2) AND ($1 = 'movie' OR seasons <@ $4)`, mt, id, who.ID, all); err != nil {
		d.dbFail(w, err, "mark as available")
		return
	}
	if err := tx.Commit(ctx); err != nil {
		d.dbFail(w, err, "mark as available")
		return
	}
	sort.Slice(all, func(i, j int) bool { return all[i] < all[j] })
	ss := []any{}
	for _, n := range all {
		ss = append(ss, map[string]any{"seasonNumber": n, "status": mediaAvailable})
	}
	items := []map[string]any{{"id": id, "mediaType": mt}}
	d.mark(ctx, items)
	writeJSON(w, http.StatusOK, map[string]any{"tmdbId": id, "mediaType": mt, "status": mediaAvailable, "seasons": ss, "mediaInfo": items[0]["mediaInfo"]})
}
