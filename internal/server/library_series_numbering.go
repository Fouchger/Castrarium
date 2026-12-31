package server

import (
	"context"
	"regexp"
	"sort"
	"strconv"
	"time"
)

// Daily and anime series are not numbered S01E02 in their file names: a daily show names its files by air date
// ("Show.2024.03.15.mkv") and an anime by the absolute episode number ("[Group] Show - 012 [1080p].mkv").
// scanSeries uses these only for a series whose type says so and only for files the S01E02 rules did not read.

var (
	reAirDate     = regexp.MustCompile(`(?:^|[^\d])((?:19|20)\d{2})[ ._-](0[1-9]|1[0-2])[ ._-](0[1-9]|[12]\d|3[01])(?:[^\d]|$)`)
	reAbsolute    = regexp.MustCompile(`(?i)[ ._]-[ ._]?(\d{2,4})(?:v\d)?(?:[ ._-]+(\d{2,4})(?:v\d)?)?(?:[ ._\[\(]|$)`)
	reAbsoluteEp  = regexp.MustCompile(`(?i)(?:^|[ ._\[])(?:ep?|episode)[ ._-]?(\d{2,4})(?:v\d)?(?:[ ._\]\)]|$)`)
	maxAbsoluteGp = 30 // longest range of absolute numbers one file may hold
)

// parseAirDate finds a "2024.03.15" style date in a file name, as "2024-03-15".
func parseAirDate(name string) (string, bool) {
	m := reAirDate.FindStringSubmatch(name)
	if m == nil {
		return "", false
	}
	d := m[1] + "-" + m[2] + "-" + m[3]
	if _, err := time.Parse("2006-01-02", d); err != nil {
		return "", false
	}
	return d, true
}

// parseAbsolute finds the absolute episode number (or a range "012-013") a file name holds.
func parseAbsolute(name string) []int {
	m := reAbsolute.FindStringSubmatch(name)
	if m == nil {
		m = reAbsoluteEp.FindStringSubmatch(name)
	}
	if m == nil {
		return nil
	}
	a, _ := strconv.Atoi(m[1])
	out := []int{a}
	if len(m) > 2 && m[2] != "" {
		if b, _ := strconv.Atoi(m[2]); b > a && b-a < maxAbsoluteGp {
			out = out[:0]
			for n := a; n <= b; n++ {
				out = append(out, n)
			}
		}
	}
	return out
}

// numberingFor returns the fallback numbering of a series of the given type, built from its episodes: daily
// shows are matched by air date, anime by absolute number (the aired order of the regular seasons, counted from 1).
// It is nil for a standard series.
func (d *discoverAPI) numberingFor(ctx context.Context, seriesID int64, seriesType string) (func(name string) (int, []int, bool), error) {
	if seriesType != "daily" && seriesType != "anime" {
		return nil, nil
	}
	rows, err := d.db.Query(ctx, `SELECT season_number, episode_number, air_date FROM library_episodes WHERE series_id=$1 AND season_number > 0 ORDER BY season_number, episode_number`, seriesID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type ep struct{ season, num int }
	var eps []ep
	byDate := map[string]ep{}
	for rows.Next() {
		var s, n int
		var air *time.Time
		if err := rows.Scan(&s, &n, &air); err != nil {
			return nil, err
		}
		eps = append(eps, ep{s, n})
		if air != nil {
			byDate[air.Format("2006-01-02")] = ep{s, n}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if seriesType == "daily" {
		return func(name string) (int, []int, bool) {
			date, ok := parseAirDate(name)
			if !ok {
				return 0, nil, false
			}
			e, ok := byDate[date]
			if !ok {
				return 0, nil, false
			}
			return e.season, []int{e.num}, true
		}, nil
	}
	return func(name string) (int, []int, bool) {
		abs := parseAbsolute(name)
		if len(abs) == 0 {
			return 0, nil, false
		}
		var season int
		var out []int
		for _, a := range abs {
			if a < 1 || a > len(eps) {
				return 0, nil, false
			}
			e := eps[a-1]
			if out != nil && e.season != season {
				break // a range does not cross seasons
			}
			season = e.season
			out = append(out, e.num)
		}
		sort.Ints(out)
		return season, out, len(out) > 0
	}, nil
}
