package server

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"time"
)

// downloadStatus is Seerr's mediaInfo.downloadStatus: what is being downloaded for a title right now, read from the
// downloads table (#505). A request card shows Processing, a progress percentage and episode chips from it (#431).

type downloadItem struct {
	ID        int64
	Title     string
	State     string
	Progress  float64
	Size      int64
	ETA       int // seconds left, -1 unknown
	Season    int // tv: 0 when the release name names no season
	Episode   int // tv: 0 for a season pack or when it names no episode
	hasSeason bool
}

var reSeasonEp = regexp.MustCompile(`(?i)\bS(\d{1,2})(?:[ ._-]?E(\d{1,3}))?`)

// episodeOfRelease reads the season and episode from a release name ("Show.S02E05.720p" is 2 and 5; "Show.S02" is 2 and 0).
func episodeOfRelease(title string) (season, episode int, ok bool) {
	m := reSeasonEp.FindStringSubmatch(title)
	if m == nil {
		return 0, 0, false
	}
	season, _ = strconv.Atoi(m[1])
	if m[2] != "" {
		episode, _ = strconv.Atoi(m[2])
	}
	return season, episode, true
}

// loadDownloads adds the running downloads to each title's state. Downloads that are finished and imported, failed or
// removed are not "downloading" any more and are left out.
func (d *discoverAPI) loadDownloads(ctx context.Context, ids []int64, get func(titleKey) *titleState) error {
	rows, err := d.db.Query(ctx, `SELECT id, media_type, tmdb_id, title, state, progress, size, eta FROM downloads
		WHERE tmdb_id = ANY($1) AND state IN ('queued', 'downloading', 'stalled', 'paused', 'completed', 'importing') ORDER BY id`, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var it downloadItem
		var mt string
		var tmdb int64
		var p float32
		if err := rows.Scan(&it.ID, &mt, &tmdb, &it.Title, &it.State, &p, &it.Size, &it.ETA); err != nil {
			return err
		}
		it.Progress = float64(p)
		if mt == "tv" {
			it.Season, it.Episode, it.hasSeason = episodeOfRelease(it.Title)
		}
		if s := get(titleKey{mt, tmdb}); s != nil {
			s.downloads = append(s.downloads, it)
		}
	}
	return rows.Err()
}

// downloadJSON is the downloadStatus list of a title (empty when nothing is downloading).
func (s *titleState) downloadJSON() []any {
	out := []any{}
	if s == nil {
		return out
	}
	for _, it := range s.downloads {
		kind := "movie"
		if it.hasSeason {
			kind = "tv"
		}
		m := map[string]any{"externalId": it.ID, "mediaType": kind, "title": it.Title, "status": it.State, "size": it.Size,
			"sizeLeft": int64(float64(it.Size) * (1 - it.Progress)), "progress": it.Progress, "estimatedCompletionTime": nil, "timeLeft": ""}
		if it.ETA >= 0 {
			m["timeLeft"] = fmt.Sprintf("%d:%02d:%02d", it.ETA/3600, it.ETA%3600/60, it.ETA%60)
			m["estimatedCompletionTime"] = time.Now().Add(time.Duration(it.ETA) * time.Second)
		}
		if it.hasSeason {
			ep := map[string]any{"seasonNumber": it.Season}
			if it.Episode > 0 {
				ep["episodeNumber"] = it.Episode
			}
			m["episode"] = ep
		}
		out = append(out, m)
	}
	return out
}

