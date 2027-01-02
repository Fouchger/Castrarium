package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"castrarium/internal/tmdb"
)

// Settings > General > Blocklisted Tags (Seerr's blocklistedTagsProcessor): every movie and series that TMDB files under one of
// the chosen keywords is put on the blocklist, at most "limit" pages of each listing per tag. Titles blocklisted by hand are
// never changed. The job runs when the tags or the limit are saved, and once a day.

const blocklistTagDelay = 250 * time.Millisecond // between TMDB calls

var (
	tagJobMu     sync.Mutex
	tagJobCancel context.CancelFunc
)

var (
	tagMovieSorts = []string{"popularity.desc", "vote_count.desc", "primary_release_date.desc", "vote_average.desc"}
	tagTVSorts    = []string{"popularity.desc", "vote_count.desc", "first_air_date.desc", "vote_average.desc"}
)

// startTagBlocklist (re)starts the job in the background; a run still going is stopped first.
func (d *discoverAPI) startTagBlocklist() {
	if d.db == nil || d.tm == nil || d.settings == nil {
		return
	}
	tagJobMu.Lock()
	if tagJobCancel != nil {
		tagJobCancel()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Hour)
	tagJobCancel = cancel
	tagJobMu.Unlock()
	go func() {
		defer cancel()
		d.runTagBlocklist(ctx)
	}()
}

// cleanTagList keeps only ids, each once, in order.
func cleanTagList(s string) []string {
	var out []string
	seen := map[string]bool{}
	for _, p := range strings.Split(s, ",") {
		p = strings.TrimSpace(p)
		if n, err := strconv.ParseInt(p, 10, 64); err == nil && n > 0 && !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	return out
}

func (d *discoverAPI) runTagBlocklist(ctx context.Context) {
	m, err := d.settings.Main(ctx)
	if err != nil {
		return
	}
	tags := cleanTagList(m.BlocklistedTags)
	// start from nothing: the entries this job made earlier go, then it makes them again for the tags that are left
	if _, err := d.db.Exec(ctx, `DELETE FROM media_blocklist WHERE tags IS NOT NULL`); err != nil {
		d.log.Warn("blocklisted tags: clearing failed", "err", err)
		return
	}
	var bad []string
	for _, tag := range tags {
		if ctx.Err() != nil {
			return
		}
		if _, err := d.tm.Get(ctx, "/keyword/"+tag, url.Values{}); err != nil {
			if errors.Is(err, tmdb.ErrNotFound) {
				bad = append(bad, tag)
			} else {
				d.log.Warn("blocklisted tags: keyword lookup failed", "tag", tag, "err", err)
			}
			continue
		}
		d.tagKind(ctx, "movie", tag, "/discover/movie", tagMovieSorts, m.BlocklistedTagsLimit)
		d.tagKind(ctx, "tv", tag, "/discover/tv", tagTVSorts, m.BlocklistedTagsLimit)
	}
	if len(bad) > 0 && ctx.Err() == nil { // a keyword TMDB no longer knows is dropped from the setting
		if cur, err := d.settings.Main(ctx); err == nil {
			var keep []string
			for _, t := range cleanTagList(cur.BlocklistedTags) {
				drop := false
				for _, b := range bad {
					if b == t {
						drop = true
					}
				}
				if !drop {
					keep = append(keep, t)
				}
			}
			cur.BlocklistedTags = strings.Join(keep, ",")
			_ = d.settings.SaveMain(ctx, cur)
		}
	}
}

func (d *discoverAPI) tagKind(ctx context.Context, kind, tag, path string, sorts []string, limit int) {
	if limit < 1 {
		limit = 50
	}
	for _, sort := range sorts {
		for page := 1; page <= limit; page++ {
			if ctx.Err() != nil {
				return
			}
			q := url.Values{"with_keywords": {tag}, "sort_by": {sort}, "page": {strconv.Itoa(page)}, "include_adult": {"false"}, "language": {"en"}}
			b, err := d.tm.Get(ctx, path, q)
			if err != nil {
				d.log.Warn("blocklisted tags: discover failed", "tag", tag, "err", err)
				break
			}
			var res struct {
				TotalPages int `json:"total_pages"`
				Results    []struct {
					ID    int64  `json:"id"`
					Title string `json:"title"`
					Name  string `json:"name"`
				} `json:"results"`
			}
			if json.Unmarshal(b, &res) != nil {
				break
			}
			for _, r := range res.Results {
				title := r.Title
				if title == "" {
					title = r.Name
				}
				// a new entry carries the tag; an entry this job made for another tag gets this tag too; a manual entry is left alone
				if _, err := d.db.Exec(ctx, `INSERT INTO media_blocklist(tmdb_id, media_type, title, tags) VALUES($1,$2,$3,$4)
					ON CONFLICT (media_type, tmdb_id) DO UPDATE SET tags = media_blocklist.tags || $5
					WHERE media_blocklist.tags IS NOT NULL AND position($4 in media_blocklist.tags) = 0`, r.ID, kind, title, ","+tag+",", tag+","); err != nil {
					d.log.Warn("blocklisted tags: saving failed", "err", err)
					return
				}
			}
			if page >= res.TotalPages {
				break
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(blocklistTagDelay):
			}
		}
	}
}

// tagBlocklistDaily runs the job once a day while tags are set.
func (d *discoverAPI) tagBlocklistDaily() {
	t := time.NewTicker(24 * time.Hour)
	for range t.C {
		if d.settings == nil {
			continue
		}
		if m, err := d.settings.Main(context.Background()); err == nil && len(cleanTagList(m.BlocklistedTags)) > 0 {
			d.startTagBlocklist()
		}
	}
}
