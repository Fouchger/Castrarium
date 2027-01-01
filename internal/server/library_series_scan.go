// Parts of this file are a translation of Sonarr (GPL-3.0), https://github.com/Sonarr/Sonarr:
// src/NzbDrone.Core/Parser/Parser.cs (the season and episode numbers in a file name),
// src/NzbDrone.Core/Tv/MonitoringOptions and EpisodeMonitoredService.cs (what each "Monitor" choice selects).
// See THIRD_PARTY_LICENSES/sonarr/NOTICE.md.

package server

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// ---- root folders of the tv kind ----

// rootsOf lists the registered root folders of one media type, oldest first.
func (d *discoverAPI) rootsOf(ctx context.Context, mediaType string) ([]rootRow, error) {
	rows, err := d.db.Query(ctx, `SELECT id, path, label FROM root_folders WHERE media_type=$1 ORDER BY id`, mediaType)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []rootRow
	for rows.Next() {
		var r rootRow
		if err := rows.Scan(&r.ID, &r.Path, &r.Label); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (d *discoverAPI) tvRoots(ctx context.Context) ([]rootRow, error) { return d.rootsOf(ctx, "tv") }

// ---- TMDB metadata ----

type episodeMeta struct {
	Number   int
	Title    string
	Overview string
	Air      *time.Time
	Runtime  int
	Finale   string
}

type seasonMeta struct {
	Number   int
	Episodes []episodeMeta
}

type seriesMeta struct {
	TmdbID      int64
	TvdbID      *int64
	ImdbID      string
	Title       string
	Year        int
	Overview    string
	Runtime     int
	Status      string
	Network     string
	Cert        string
	Genres      []string
	AltTitles   []string
	Language    string
	Country     string
	Rating      float64
	FirstAired  *time.Time
	LastAired   *time.Time
	Poster      string
	Backdrop    string
	Seasons     []seasonMeta
	HaveSeasons bool // false when only the series' own page was read (a lookup), true when the episodes were read too
}

type tmdbSeries struct {
	ID               int64                   `json:"id"`
	Name             string                  `json:"name"`
	Overview         string                  `json:"overview"`
	Status           string                  `json:"status"`
	FirstAirDate     string                  `json:"first_air_date"`
	LastAirDate      string                  `json:"last_air_date"`
	EpisodeRunTime   []int                   `json:"episode_run_time"`
	OriginalLanguage string                  `json:"original_language"`
	OriginCountry    []string                `json:"origin_country"`
	VoteAverage      float64                 `json:"vote_average"`
	PosterPath       *string                 `json:"poster_path"`
	BackdropPath     *string                 `json:"backdrop_path"`
	Genres           []struct{ Name string } `json:"genres"`
	Networks         []struct{ Name string } `json:"networks"`
	Seasons          []struct {
		SeasonNumber int `json:"season_number"`
	} `json:"seasons"`
	NextEpisode *struct {
		AirDate string `json:"air_date"`
	} `json:"next_episode_to_air"`
	ExternalIDs struct {
		ImdbID string `json:"imdb_id"`
		TvdbID *int64 `json:"tvdb_id"`
	} `json:"external_ids"`
	ContentRatings struct {
		Results []struct {
			ISO    string `json:"iso_3166_1"`
			Rating string `json:"rating"`
		} `json:"results"`
	} `json:"content_ratings"`
	AlternativeTitles struct {
		Results []struct {
			Title string `json:"title"`
		} `json:"results"`
	} `json:"alternative_titles"`
}

func metaFromTMDBSeries(b []byte) (seriesMeta, error) {
	var t tmdbSeries
	if err := json.Unmarshal(b, &t); err != nil {
		return seriesMeta{}, err
	}
	if t.ID <= 0 || t.Name == "" {
		return seriesMeta{}, errors.New("tmdb: not a series")
	}
	m := seriesMeta{TmdbID: t.ID, TvdbID: t.ExternalIDs.TvdbID, ImdbID: t.ExternalIDs.ImdbID, Title: t.Name, Overview: t.Overview,
		Language: t.OriginalLanguage, Rating: t.VoteAverage, FirstAired: parseDay(t.FirstAirDate), LastAired: parseDay(t.LastAirDate), Genres: []string{}}
	if len(t.EpisodeRunTime) > 0 {
		m.Runtime = t.EpisodeRunTime[0]
	}
	if m.FirstAired != nil {
		m.Year = m.FirstAired.Year()
	}
	if t.PosterPath != nil {
		m.Poster = *t.PosterPath
	}
	if t.BackdropPath != nil {
		m.Backdrop = *t.BackdropPath
	}
	for _, g := range t.Genres {
		m.Genres = append(m.Genres, g.Name)
	}
	m.AltTitles = altTitles(t.Name, t.AlternativeTitles.Results)
	if len(t.Networks) > 0 {
		m.Network = t.Networks[0].Name
	}
	if len(t.OriginCountry) > 0 {
		m.Country = t.OriginCountry[0]
	}
	var anyCert string
	for _, r := range t.ContentRatings.Results {
		if r.Rating == "" {
			continue
		}
		if r.ISO == "US" && m.Cert == "" {
			m.Cert = r.Rating
		}
		if anyCert == "" {
			anyCert = r.Rating
		}
	}
	if m.Cert == "" {
		m.Cert = anyCert
	}
	switch t.Status {
	case "Ended", "Canceled":
		m.Status = "ended"
	case "Planned", "In Production", "Pilot":
		m.Status = "upcoming"
		if m.FirstAired != nil && !m.FirstAired.After(time.Now()) {
			m.Status = "continuing"
		}
	default:
		m.Status = "continuing"
	}
	for _, s := range t.Seasons {
		m.Seasons = append(m.Seasons, seasonMeta{Number: s.SeasonNumber})
	}
	return m, nil
}

type tmdbSeason struct {
	Episodes []struct {
		EpisodeNumber int     `json:"episode_number"`
		Name          string  `json:"name"`
		Overview      string  `json:"overview"`
		AirDate       string  `json:"air_date"`
		Runtime       *int    `json:"runtime"`
		EpisodeType   *string `json:"episode_type"`
	} `json:"episodes"`
}

// seriesDetails reads a series from TMDB. withEpisodes also reads every season's episodes. fresh skips the cache.
func (d *discoverAPI) seriesDetails(ctx context.Context, tmdbID int64, lang string, withEpisodes, fresh bool) (seriesMeta, error) {
	return d.seriesDetailsOrdered(ctx, tmdbID, lang, withEpisodes, fresh, "aired")
}

// seriesDetailsOrdered is seriesDetails with the episode order of the series: "aired", or "group:<id>" for one of
// TMDB's episode groups, whose groups become the seasons and whose episodes are numbered in the group's order.
func (d *discoverAPI) seriesDetailsOrdered(ctx context.Context, tmdbID int64, lang string, withEpisodes, fresh bool, order string) (seriesMeta, error) {
	if lang == "" {
		lang = "en"
	}
	get := func(path string, q url.Values) ([]byte, error) {
		if fresh {
			return d.tm.Get(ctx, path, q)
		}
		return d.fetch(ctx, path, q, tmdbStaticTTL)
	}
	id := strconv.FormatInt(tmdbID, 10)
	b, err := get("/tv/"+id, url.Values{"language": {lang}, "append_to_response": {"external_ids,content_ratings,alternative_titles"}})
	if err != nil {
		return seriesMeta{}, err
	}
	m, err := metaFromTMDBSeries(b)
	if err != nil || !withEpisodes {
		return m, err
	}
	m.HaveSeasons = true
	if gid, ok := strings.CutPrefix(order, "group:"); ok {
		seasons, err := d.groupSeasons(ctx, gid, lang, get)
		if err != nil {
			return seriesMeta{}, err
		}
		m.Seasons = seasons
		markSeriesFinale(&m)
		return m, nil
	}
	for i := range m.Seasons {
		sb, err := get("/tv/"+id+"/season/"+strconv.Itoa(m.Seasons[i].Number), url.Values{"language": {lang}})
		if err != nil {
			return seriesMeta{}, err
		}
		var s tmdbSeason
		if err := json.Unmarshal(sb, &s); err != nil {
			return seriesMeta{}, err
		}
		for _, e := range s.Episodes {
			em := episodeMeta{Number: e.EpisodeNumber, Title: e.Name, Overview: e.Overview, Air: parseDay(e.AirDate)}
			if e.Runtime != nil {
				em.Runtime = *e.Runtime
			}
			if e.EpisodeType != nil {
				switch *e.EpisodeType {
				case "finale":
					em.Finale = "season"
				case "mid_season":
					em.Finale = "midseason"
				}
			}
			m.Seasons[i].Episodes = append(m.Seasons[i].Episodes, em)
		}
	}
	// the last episode of an ended series is the series finale
	markSeriesFinale(&m)
	return m, nil
}

// insertSeries adds a series to the library. created is false when its TMDB id is already there. The seasons and
// episodes are stored by storeEpisodes.
func (d *discoverAPI) insertSeries(ctx context.Context, m seriesMeta, source string, rootID *int64, path *string, monitored bool, lang string) (id int64, created bool, err error) {
	if lang == "" {
		lang = "en"
	}
	err = d.db.QueryRow(ctx, `INSERT INTO library_series(tmdb_id, tvdb_id, imdb_id, title, sort_title, year, overview, runtime, status, network, certification,
		genres, original_language, original_country, rating, first_aired, last_aired, poster_path, backdrop_path, monitored, language, root_folder_id, path, source, metadata_at, alt_titles, profile_id)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24, CASE WHEN $25 THEN now() END, $26,
		(SELECT id FROM quality_profiles WHERE media_type='tv' AND is_default))
		ON CONFLICT (tmdb_id) DO NOTHING RETURNING id`,
		m.TmdbID, m.TvdbID, m.ImdbID, m.Title, sortTitle(m.Title), m.Year, m.Overview, m.Runtime, nonEmpty(m.Status, "continuing"), m.Network, m.Cert,
		nzStrings(m.Genres), m.Language, m.Country, m.Rating, m.FirstAired, m.LastAired, m.Poster, m.Backdrop, monitored, lang, rootID, path, source,
		m.Year > 0 || m.Overview != "" || m.Poster != "", nzStrings(m.AltTitles)).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	if isPathTaken(err) {
		return 0, false, errPathTaken
	}
	return id, err == nil, err
}

func nonEmpty(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

// updateSeriesMeta writes fresh TMDB metadata over a library series.
func (d *discoverAPI) updateSeriesMeta(ctx context.Context, id int64, m seriesMeta) error {
	_, err := d.db.Exec(ctx, `UPDATE library_series SET tvdb_id=$2, imdb_id=$3, title=$4, sort_title=$5, year=$6, overview=$7, runtime=$8, status=$9,
		network=$10, certification=$11, genres=$12, original_language=$13, original_country=$14, rating=$15, first_aired=$16, last_aired=$17,
		poster_path=$18, backdrop_path=$19, alt_titles=$20, metadata_at=now() WHERE id=$1`,
		id, m.TvdbID, m.ImdbID, m.Title, sortTitle(m.Title), m.Year, m.Overview, m.Runtime, nonEmpty(m.Status, "continuing"), m.Network, m.Cert,
		nzStrings(m.Genres), m.Language, m.Country, m.Rating, m.FirstAired, m.LastAired, m.Poster, m.Backdrop, nzStrings(m.AltTitles))
	return err
}

// storeEpisodes makes the seasons and episodes of a series match TMDB's. New seasons and episodes are monitored
// when the series is and (for seasons) its "monitor new seasons" says so; the monitoring of ones that are already
// there is left alone. Specials (season 0) start unmonitored.
func (d *discoverAPI) storeEpisodes(ctx context.Context, id int64, m seriesMeta) error {
	if !m.HaveSeasons {
		return nil
	}
	var monitored bool
	var newSeasons string
	if err := d.db.QueryRow(ctx, `SELECT monitored, monitor_new_seasons FROM library_series WHERE id=$1`, id).Scan(&monitored, &newSeasons); err != nil {
		return err
	}
	tx, err := d.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	nums := []int32{}
	for _, s := range m.Seasons {
		nums = append(nums, int32(s.Number))
		mon := monitored && s.Number > 0 && newSeasons == "all"
		if _, err := tx.Exec(ctx, `INSERT INTO library_seasons(series_id, season_number, monitored) VALUES($1,$2,$3) ON CONFLICT DO NOTHING`, id, s.Number, mon); err != nil {
			return err
		}
		eps := []int32{}
		for _, e := range s.Episodes {
			eps = append(eps, int32(e.Number))
			if _, err := tx.Exec(ctx, `INSERT INTO library_episodes(series_id, season_number, episode_number, title, overview, air_date, runtime, finale, monitored)
				VALUES($1,$2,$3,$4,$5,$6,$7,$8,
				  COALESCE((SELECT monitored FROM library_seasons WHERE series_id=$1 AND season_number=$2), false))
				ON CONFLICT (series_id, season_number, episode_number) DO UPDATE SET title=EXCLUDED.title, overview=EXCLUDED.overview,
				  air_date=EXCLUDED.air_date, runtime=EXCLUDED.runtime, finale=EXCLUDED.finale`,
				id, s.Number, e.Number, e.Title, e.Overview, e.Air, e.Runtime, e.Finale); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `DELETE FROM library_episodes WHERE series_id=$1 AND season_number=$2 AND NOT (episode_number = ANY($3))`, id, s.Number, eps); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `DELETE FROM library_episodes WHERE series_id=$1 AND NOT (season_number = ANY($2))`, id, nums); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM library_seasons WHERE series_id=$1 AND NOT (season_number = ANY($2))`, id, nums); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// ---- monitoring (Sonarr's "Monitor" choices) ----

var monitorModes = map[string]bool{"all": true, "future": true, "missing": true, "existing": true, "recent": true, "pilot": true,
	"firstSeason": true, "lastSeason": true, "monitorSpecials": true, "unmonitorSpecials": true, "none": true}

// applyMonitoring sets which episodes of a series are monitored, the way Sonarr's Monitor choices do, then makes
// each season's and the series' own flag follow its episodes. "none" unmonitors the series.
func (d *discoverAPI) applyMonitoring(ctx context.Context, id int64, mode string) error {
	if !monitorModes[mode] {
		return errors.New("unknown monitoring option")
	}
	has := `EXISTS(SELECT 1 FROM library_episode_files f WHERE f.series_id=e.series_id AND f.season_number=e.season_number AND e.episode_number = ANY(f.episode_numbers))`
	var cond string
	switch mode {
	case "all":
		cond = `e.season_number > 0`
	case "future":
		cond = `e.season_number > 0 AND (e.air_date IS NULL OR e.air_date >= current_date)`
	case "missing":
		cond = `e.season_number > 0 AND NOT ` + has
	case "existing":
		cond = has
	case "recent":
		cond = `e.season_number > 0 AND (e.air_date IS NULL OR e.air_date >= current_date - 90)`
	case "pilot":
		cond = `e.season_number > 0 AND e.id = (SELECT p.id FROM library_episodes p WHERE p.series_id=e.series_id AND p.season_number > 0 ORDER BY p.season_number, p.episode_number LIMIT 1)`
	case "firstSeason":
		cond = `e.season_number = (SELECT min(p.season_number) FROM library_episodes p WHERE p.series_id=e.series_id AND p.season_number > 0)`
	case "lastSeason":
		cond = `e.season_number = (SELECT max(p.season_number) FROM library_episodes p WHERE p.series_id=e.series_id)`
	case "none":
		cond = `false`
	}
	tx, err := d.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	switch mode {
	case "monitorSpecials", "unmonitorSpecials":
		if _, err := tx.Exec(ctx, `UPDATE library_episodes SET monitored=$2 WHERE series_id=$1 AND season_number=0`, id, mode == "monitorSpecials"); err != nil {
			return err
		}
	default:
		if _, err := tx.Exec(ctx, `UPDATE library_episodes e SET monitored = (`+cond+`) WHERE e.series_id=$1`, id); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE library_seasons s SET monitored = EXISTS(SELECT 1 FROM library_episodes e WHERE e.series_id=s.series_id AND e.season_number=s.season_number AND e.monitored) WHERE s.series_id=$1`, id); err != nil {
		return err
	}
	if mode == "none" {
		if _, err := tx.Exec(ctx, `UPDATE library_series SET monitored=false WHERE id=$1`, id); err != nil {
			return err
		}
	} else if mode != "monitorSpecials" && mode != "unmonitorSpecials" {
		if _, err := tx.Exec(ctx, `UPDATE library_series SET monitored=true WHERE id=$1`, id); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// ---- season and episode numbers in file names ----

var (
	reSxxExx     = regexp.MustCompile(`(?i)\bs(\d{1,2})[ ._-]*((?:e\d{1,3}(?:[ ._-]*(?:-|&|and|\+)?[ ._-]*)?)+)`)
	reEpisodeNum = regexp.MustCompile(`(?i)e(\d{1,3})`)
	reRangeEnd   = regexp.MustCompile(`^(\d{1,3})(?:\D|$)`)
	reNxNN       = regexp.MustCompile(`(?i)\b(\d{1,2})x(\d{1,3})\b`)
	reSeasonDir  = regexp.MustCompile(`(?i)^(?:season|series|s)[ ._-]*(\d{1,2})$`)
	reEpOnly     = regexp.MustCompile(`(?i)(?:^|[ ._\[-])e(?:p|pisode)?[ ._-]?(\d{1,3})(?:$|[ ._\]-])`)
)

// parseEpisodes finds the season and the episode numbers a file name holds: S01E02, S01E02E03, S01E02-E04, 1x02.
// dirSeason is the season a "Season 1" or "Specials" folder gives, or -1.
func parseEpisodes(name string, dirSeason int) (season int, eps []int, ok bool) {
	name = strings.TrimSuffix(name, filepath.Ext(name))
	if ix := reSxxExx.FindStringSubmatchIndex(name); ix != nil {
		m := []string{name[ix[0]:ix[1]], name[ix[2]:ix[3]], name[ix[4]:ix[5]]}
		season, _ = strconv.Atoi(m[1])
		var nums []int
		for _, e := range reEpisodeNum.FindAllStringSubmatch(m[2], -1) {
			n, _ := strconv.Atoi(e[1])
			nums = append(nums, n)
		}
		// "S01E02-03": a range whose end has no E of its own
		if tail := reRangeEnd.FindStringSubmatch(name[ix[1]:]); tail != nil && len(nums) == 1 && strings.HasSuffix(strings.TrimRight(m[2], " ._"), "-") {
			end, _ := strconv.Atoi(tail[1])
			nums = append(nums, end)
		}
		if len(nums) == 2 && strings.Contains(m[2], "-") && nums[1] > nums[0] && nums[1]-nums[0] < 30 {
			for n := nums[0]; n <= nums[1]; n++ {
				eps = append(eps, n)
			}
		} else {
			eps = nums
		}
		return season, eps, len(eps) > 0
	}
	if m := reNxNN.FindStringSubmatch(name); m != nil {
		season, _ = strconv.Atoi(m[1])
		n, _ := strconv.Atoi(m[2])
		return season, []int{n}, true
	}
	if dirSeason >= 0 {
		if m := reEpOnly.FindStringSubmatch(name); m != nil {
			n, _ := strconv.Atoi(m[1])
			return dirSeason, []int{n}, true
		}
	}
	return 0, nil, false
}

func seasonOfDir(name string) int {
	if strings.EqualFold(name, "specials") {
		return 0
	}
	if m := reSeasonDir.FindStringSubmatch(name); m != nil {
		n, _ := strconv.Atoi(m[1])
		return n
	}
	return -1
}

type foundEpisodeFile struct {
	Rel      string
	Season   int
	Episodes []int
	Size     int64
	Q        fileQuality
}

// findEpisodeFiles walks dir (a real path inside a root folder) for the series' episode files, leaving out extras,
// trailers and samples. Links are not followed and not listed. Files whose name holds no episode number are skipped.
func findEpisodeFiles(dir string) ([]foundEpisodeFile, error) { return findEpisodeFilesWith(dir, nil) }

// findEpisodeFilesWith is findEpisodeFiles with a second chance for a file the S01E02 rules cannot read: fallback
// (daily or anime numbering, see numberingFor) may name its season and episodes. It may be nil.
func findEpisodeFilesWith(dir string, fallback func(name string) (int, []int, bool)) ([]foundEpisodeFile, error) {
	var out []foundEpisodeFile
	err := filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			if p == dir {
				return err
			}
			return nil
		}
		if e.Type()&fs.ModeSymlink != 0 || e.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil || !isMovieFile(rel) {
			return nil
		}
		dirSeason := -1
		if parent := filepath.Base(filepath.Dir(p)); filepath.Dir(p) != dir {
			dirSeason = seasonOfDir(parent)
		}
		season, eps, ok := parseEpisodes(e.Name(), dirSeason)
		if !ok && fallback != nil {
			season, eps, ok = fallback(strings.TrimSuffix(e.Name(), filepath.Ext(e.Name())))
		}
		if !ok {
			return nil
		}
		info, err := e.Info()
		if err != nil || !info.Mode().IsRegular() {
			return nil
		}
		out = append(out, foundEpisodeFile{Rel: filepath.ToSlash(rel), Season: season, Episodes: eps, Size: info.Size(), Q: parseQuality(e.Name())})
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].Rel < out[j].Rel })
	return out, err
}

// seriesFolderName is the folder Castrarium would give a series in a root folder: "Title (Year)".
func seriesFolderName(title string, year int) string { return folderName(title, year) }

// scanSeries reads the series' folder and makes library_episode_files match it. A series without a path looks for
// "<root>/Title (Year)" and uses it when it is there; nothing is ever created on disk.
func (d *discoverAPI) scanSeries(ctx context.Context, id int64) error {
	var path *string
	var rootID *int64
	var title, seriesType string
	var year int
	if err := d.db.QueryRow(ctx, `SELECT path, root_folder_id, title, year, series_type FROM library_series WHERE id=$1`, id).Scan(&path, &rootID, &title, &year, &seriesType); err != nil {
		return err
	}
	numbering, err := d.numberingFor(ctx, id, seriesType)
	if err != nil {
		return err
	}
	roots, err := d.tvRoots(ctx)
	if err != nil {
		return err
	}
	if path == nil && rootID != nil {
		for _, r := range roots {
			if r.ID != *rootID {
				continue
			}
			cand := filepath.Join(r.Path, seriesFolderName(title, year))
			if real, _, err := safeDirIn(roots, cand); err == nil && real != "" {
				var used bool
				if err := d.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM library_series WHERE path=$1 AND id<>$2)`, cand, id).Scan(&used); err == nil && !used {
					if _, err := d.db.Exec(ctx, `UPDATE library_series SET path=$2 WHERE id=$1`, id, cand); err == nil {
						path = &cand
					}
				}
			}
		}
	}
	var files []foundEpisodeFile
	if path != nil {
		real, _, err := safeDirIn(roots, *path)
		switch {
		case err == nil:
			if files, err = findEpisodeFilesWith(real, numbering); err != nil {
				return err
			}
		case errors.Is(err, os.ErrNotExist) || errors.Is(err, fs.ErrNotExist):
			// the folder is gone: the series has no files
		default:
			return err
		}
	}
	tx, err := d.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	rels := []string{}
	for _, f := range files {
		rels = append(rels, f.Rel)
		eps := make([]int32, len(f.Episodes))
		for i, n := range f.Episodes {
			eps[i] = int32(n)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO library_episode_files(series_id, season_number, episode_numbers, relative_path, size, quality, resolution, source_tag, video_codec, audio_codec, languages, release_group)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
			ON CONFLICT (series_id, relative_path) DO UPDATE SET season_number=EXCLUDED.season_number, episode_numbers=EXCLUDED.episode_numbers, size=EXCLUDED.size,
			  -- a renamed file keeps what its old name said: a tag the new name lacks does not erase it
			  quality=CASE WHEN EXCLUDED.quality='Unknown' THEN library_episode_files.quality ELSE EXCLUDED.quality END,
			  resolution=COALESCE(NULLIF(EXCLUDED.resolution,''), library_episode_files.resolution),
			  source_tag=COALESCE(NULLIF(EXCLUDED.source_tag,''), library_episode_files.source_tag),
			  video_codec=COALESCE(NULLIF(EXCLUDED.video_codec,''), library_episode_files.video_codec),
			  audio_codec=COALESCE(NULLIF(EXCLUDED.audio_codec,''), library_episode_files.audio_codec),
			  languages=CASE WHEN cardinality(EXCLUDED.languages)=0 THEN library_episode_files.languages ELSE EXCLUDED.languages END,
			  release_group=COALESCE(NULLIF(EXCLUDED.release_group,''), library_episode_files.release_group)`,
			id, f.Season, eps, f.Rel, f.Size, f.Q.Quality, f.Q.Resolution, f.Q.Source, f.Q.VideoCodec, f.Q.AudioCodec, nzStrings(f.Q.Languages), f.Q.Group); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `DELETE FROM library_episode_files WHERE series_id=$1 AND NOT (relative_path = ANY($2))`, id, rels); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE library_series SET last_scan_at=now() WHERE id=$1`, id); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// altTitles keeps TMDB's other names of a series once each, without the main title.
func altTitles(main string, in []struct {
	Title string `json:"title"`
}) []string {
	seen := map[string]bool{strings.ToLower(main): true}
	out := []string{}
	for _, a := range in {
		k := strings.ToLower(strings.TrimSpace(a.Title))
		if k == "" || seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, strings.TrimSpace(a.Title))
	}
	return out
}
