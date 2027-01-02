package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"castrarium/internal/auth"

	"github.com/jackc/pgx/v5"
)

// The watchlist (Seerr's /watchlist and /discover/watchlist) and the blocklist (/blocklist).

type titleBody struct {
	TMDBID    int64  `json:"tmdbId"`
	MediaType string `json:"mediaType"`
	Title     string `json:"title"`
}

func readTitleBody(w http.ResponseWriter, r *http.Request) (titleBody, bool) {
	var in titleBody
	if !decode(w, r, &in) {
		return in, false
	}
	in.Title = strings.TrimSpace(in.Title)
	if in.TMDBID <= 0 || !validKind(in.MediaType) || len(in.Title) > 300 {
		writeErr(w, http.StatusBadRequest, "Invalid title.")
		return in, false
	}
	return in, true
}

func (d *discoverAPI) addWatchlist(w http.ResponseWriter, r *http.Request) {
	who := identityOf(r).User
	in, ok := readTitleBody(w, r)
	if !ok {
		return
	}
	var id int64
	err := d.db.QueryRow(r.Context(), `INSERT INTO user_watchlist_items(user_id, tmdb_id, media_type, title) VALUES($1,$2,$3,$4)
		ON CONFLICT (user_id, media_type, tmdb_id) DO NOTHING RETURNING id`, who.ID, in.TMDBID, in.MediaType, in.Title).Scan(&id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeErr(w, http.StatusConflict, "This item is already on the watchlist.")
			return
		}
		d.dbFail(w, err, "add to the watchlist")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": id, "tmdbId": in.TMDBID, "mediaType": in.MediaType, "title": in.Title})
}

// removeWatchlist is DELETE /watchlist/{tmdbId}?mediaType=. Seerr insists on mediaType; here a missing one
// removes the title of either kind.
func (d *discoverAPI) removeWatchlist(w http.ResponseWriter, r *http.Request) {
	who := identityOf(r).User
	tmdbID, ok := pathInt(w, r, "tmdbId")
	if !ok {
		return
	}
	mt := r.URL.Query().Get("mediaType")
	if mt != "" && !validKind(mt) {
		writeErr(w, http.StatusBadRequest, "Invalid mediaType query parameter.")
		return
	}
	tag, err := d.db.Exec(r.Context(), `DELETE FROM user_watchlist_items WHERE user_id=$1 AND tmdb_id=$2 AND ($3 = '' OR media_type=$3)`, who.ID, tmdbID, mt)
	if err != nil {
		d.dbFail(w, err, "remove from the watchlist")
		return
	}
	if tag.RowsAffected() == 0 {
		writeErr(w, http.StatusNotFound, "Watchlist item not found.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// watchlist is GET /discover/watchlist: the caller's own items as Seerr result cards, 20 to a page.
func (d *discoverAPI) watchlist(w http.ResponseWriter, r *http.Request) {
	d.writeWatchlist(w, r, identityOf(r).User.ID)
}

// userWatchlist is GET /user/{id}/watchlist, the watchlist page of a person: their own, or anyone's for those who
// manage users or may view watchlists (Seerr's rule).
func (d *discoverAPI) userWatchlist(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(w, r, "id")
	if !ok {
		return
	}
	who := identityOf(r).User
	if id != who.ID && !auth.HasAny(who.Permissions, auth.ManageUsers, auth.WatchlistView) {
		writeErr(w, http.StatusForbidden, "You do not have permission to view this user's watchlist.")
		return
	}
	var one int
	if err := d.db.QueryRow(r.Context(), `SELECT 1 FROM users WHERE id=$1`, id).Scan(&one); err != nil {
		writeErr(w, http.StatusNotFound, "User not found.")
		return
	}
	d.writeWatchlist(w, r, id)
}

func (d *discoverAPI) writeWatchlist(w http.ResponseWriter, r *http.Request, userID int64) {
	ctx := r.Context()
	pf := d.prefs(ctx)
	const per = 20
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 || page > 500 {
		page = 1
	}
	var total int
	if err := d.db.QueryRow(ctx, `SELECT count(*) FROM user_watchlist_items WHERE user_id=$1`, userID).Scan(&total); err != nil {
		d.dbFail(w, err, "retrieve the watchlist")
		return
	}
	rows, err := d.db.Query(ctx, `SELECT tmdb_id, media_type, title FROM user_watchlist_items WHERE user_id=$1 ORDER BY id DESC LIMIT $2 OFFSET $3`, userID, per, (page-1)*per)
	if err != nil {
		d.dbFail(w, err, "retrieve the watchlist")
		return
	}
	type ref struct {
		id    int64
		mt    string
		title string
	}
	var refs []ref
	for rows.Next() {
		var x ref
		if rows.Scan(&x.id, &x.mt, &x.title) == nil {
			refs = append(refs, x)
		}
	}
	rows.Close()
	items := make([]map[string]any, len(refs))
	var wg sync.WaitGroup
	sem := make(chan struct{}, 6)
	for i, x := range refs {
		wg.Add(1)
		go func(i int, x ref) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			if b, err := d.fetch(ctx, "/"+x.mt+"/"+strconv.FormatInt(x.id, 10), pf.withLanguage(url.Values{}), tmdbStaticTTL); err == nil {
				var it rawItem
				if json.Unmarshal(b, &it) == nil {
					items[i] = it.out(x.mt)
					return
				}
			}
			// TMDB is unreachable: a bare card keeps the item on the page.
			o := map[string]any{"id": x.id, "mediaType": x.mt, "popularity": 0.0, "adult": false, "voteCount": 0, "voteAverage": 0.0, "overview": "", "genreIds": []int{}}
			if x.mt == "tv" {
				o["name"] = x.title
			} else {
				o["title"] = x.title
			}
			items[i] = o
		}(i, x)
	}
	wg.Wait()
	d.mark(ctx, items)
	pages := (total + per - 1) / per
	if pages < 1 {
		pages = 1
	}
	writeJSON(w, http.StatusOK, map[string]any{"page": page, "totalPages": pages, "totalResults": total, "results": items})
}

// ---- blocklist ----

func (d *discoverAPI) listBlocklist(w http.ResponseWriter, r *http.Request) {
	who := identityOf(r).User
	if !auth.HasAny(who.Permissions, auth.ManageBlocklist, auth.ViewBlocklist) {
		writeErr(w, http.StatusForbidden, "you do not have permission to do this")
		return
	}
	q := r.URL.Query()
	take, skip := paging(q, 25)
	where, args := "true", []any{}
	if s := strings.TrimSpace(q.Get("search")); s != "" {
		esc := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
		where, args = `b.title ILIKE $1`, []any{"%" + esc + "%"}
	}
	var total int64
	if err := d.db.QueryRow(r.Context(), `SELECT count(*) FROM media_blocklist b WHERE `+where, args...).Scan(&total); err != nil {
		d.dbFail(w, err, "retrieve blocklisted items")
		return
	}
	args = append(args, take, skip)
	n := strconv.Itoa(len(args))
	rows, err := d.db.Query(r.Context(), `SELECT b.id, b.tmdb_id, b.media_type, b.title, b.created_at, COALESCE(b.user_id,0), COALESCE(`+dispExpr("u")+`,''), COALESCE(u.avatar,'')
		FROM media_blocklist b LEFT JOIN users u ON u.id = b.user_id WHERE `+where+` ORDER BY b.created_at DESC, b.id DESC LIMIT $`+strconv.Itoa(len(args)-1)+` OFFSET $`+n, args...)
	if err != nil {
		d.dbFail(w, err, "retrieve blocklisted items")
		return
	}
	defer rows.Close()
	out := []any{}
	for rows.Next() {
		var id, tmdbID, uid int64
		var mt, title, name, avatar string
		var created time.Time
		if rows.Scan(&id, &tmdbID, &mt, &title, &created, &uid, &name, &avatar) != nil {
			continue
		}
		out = append(out, map[string]any{"id": id, "tmdbId": tmdbID, "mediaType": mt, "title": title, "createdAt": created,
			"user": userJSON(userRef{ID: uid, Name: name, Avatar: avatar}, false)})
	}
	writeJSON(w, http.StatusOK, map[string]any{"pageInfo": pageInfo(take, skip, total), "results": out})
}

func (d *discoverAPI) addBlocklist(w http.ResponseWriter, r *http.Request) {
	who := identityOf(r).User
	in, ok := readTitleBody(w, r)
	if !ok {
		return
	}
	tag, err := d.db.Exec(r.Context(), `INSERT INTO media_blocklist(tmdb_id, media_type, title, user_id) VALUES($1,$2,$3,$4)
		ON CONFLICT (media_type, tmdb_id) DO NOTHING`, in.TMDBID, in.MediaType, in.Title, who.ID)
	if err != nil {
		d.dbFail(w, err, "blocklist the title")
		return
	}
	if tag.RowsAffected() == 0 {
		writeErr(w, http.StatusPreconditionFailed, "Item already blocklisted.")
		return
	}
	w.WriteHeader(http.StatusCreated)
}

func (d *discoverAPI) removeBlocklist(w http.ResponseWriter, r *http.Request) {
	tmdbID, ok := pathInt(w, r, "tmdbId")
	if !ok {
		return
	}
	mt := r.URL.Query().Get("mediaType")
	if !validKind(mt) {
		writeErr(w, http.StatusBadRequest, "Invalid or missing mediaType query parameter.")
		return
	}
	tag, err := d.db.Exec(r.Context(), `DELETE FROM media_blocklist WHERE tmdb_id=$1 AND media_type=$2`, tmdbID, mt)
	if err != nil {
		d.dbFail(w, err, "remove from the blocklist")
		return
	}
	if tag.RowsAffected() == 0 {
		writeErr(w, http.StatusNotFound, "Blocklist item not found.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
