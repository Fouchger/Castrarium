package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"time"

	"castrarium/internal/auth"
	"castrarium/internal/plex"
	"castrarium/internal/store"
)

// Auto-Request (Seerr's Plex Watchlist Sync): every few minutes, for each person who signed in with Plex, may Auto-Request and has
// switched on watchlist sync for movies and/or series, the newest 20 titles on their Plex watchlist are requested for them.
// A title is requested once per person: one they already auto-requested is not asked for again (even if the request was declined
// or removed), and titles that are blocklisted, already available, already requested or over the person's limit are skipped
// quietly, because the ordinary request rules decide that.

const watchlistEvery = 3 * time.Minute

type autoReqKey struct{}

func isAutoRequest(ctx context.Context) bool { v, _ := ctx.Value(autoReqKey{}).(bool); return v }

func (d *discoverAPI) watchlistLoop(users *store.Users, open func(string) (string, error), clientID func(context.Context) string, discoverURL string) {
	t := time.NewTicker(watchlistEvery)
	for range t.C {
		d.syncWatchlists(context.Background(), users, open, clientID, discoverURL)
	}
}

func (d *discoverAPI) syncWatchlists(ctx context.Context, users *store.Users, open func(string) (string, error), clientID func(context.Context) string, discoverURL string) {
	rows, err := d.db.Query(ctx, `SELECT u.id FROM users u JOIN user_settings s ON s.user_id = u.id
		WHERE COALESCE(u.plex_token,'') <> '' AND (s.watchlist_sync_movies OR s.watchlist_sync_tv)`)
	if err != nil {
		d.log.Warn("watchlist sync: listing people failed", "err", err)
		return
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	if len(ids) == 0 {
		return
	}
	pc := plex.NewDiscover(clientID(ctx), discoverURL)
	for _, id := range ids {
		if ctx.Err() != nil {
			return
		}
		u, err := users.ByID(ctx, id)
		if err != nil {
			continue
		}
		tok, err := open(u.PlexToken)
		if err != nil || tok == "" {
			continue
		}
		d.syncOne(ctx, pc, users, u, tok)
	}
}

func (d *discoverAPI) syncOne(ctx context.Context, pc *plex.TV, users *store.Users, u store.User, tok string) {
	us, err := users.Settings(ctx, u.ID)
	if err != nil {
		return
	}
	canMovie := auth.HasAny(u.Permissions, auth.AutoRequest, auth.AutoRequestMovie) && us.WatchlistSyncMovies
	canTV := auth.HasAny(u.Permissions, auth.AutoRequest, auth.AutoRequestTV) && us.WatchlistSyncTV
	if !canMovie && !canTV {
		return
	}
	items, err := pc.Watchlist(ctx, tok, 20)
	if err != nil {
		d.log.Warn("watchlist sync: reading the Plex watchlist failed", "user", u.ID, "err", err)
		return
	}
	for _, it := range items {
		if (it.Kind == "movie" && !canMovie) || (it.Kind == "tv" && !canTV) {
			continue
		}
		var had bool
		if d.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM media_requests WHERE requested_by=$1 AND media_type=$2 AND tmdb_id=$3 AND is_auto)`,
			u.ID, it.Kind, it.TMDB).Scan(&had) != nil || had {
			continue
		}
		body := map[string]any{"mediaType": it.Kind, "mediaId": it.TMDB, "tvdbId": it.TVDB}
		if it.Kind == "tv" {
			body["seasons"] = "all"
		}
		b, _ := json.Marshal(body)
		r := httptest.NewRequest(http.MethodPost, "/api/v1/request", bytes.NewReader(b)).WithContext(
			context.WithValue(context.WithValue(ctx, ctxKey{}, &identity{User: u}), autoReqKey{}, true))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		d.createRequest(w, r)
		switch {
		case w.Code == http.StatusCreated:
			d.log.Info("watchlist sync: requested a title from the Plex watchlist", "user", u.ID, "title", it.Title)
		case w.Code >= 500:
			d.log.Warn("watchlist sync: the request failed", "user", u.ID, "title", it.Title, "status", w.Code)
		}
	}
}

// openPlexToken decrypts a stored Plex token.
func (a *authAPI) openPlexToken(enc string) (string, error) {
	if a.box == nil || enc == "" {
		return "", nil
	}
	return a.box.Open(enc)
}

func (a *authAPI) plexClientID(ctx context.Context) string {
	id, _ := a.settings.ClientID(ctx, func() string { t, _ := auth.RandomToken(18); return t })
	return id
}
