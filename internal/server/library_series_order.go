// Parts of this file follow Sonarr (GPL-3.0), https://github.com/Sonarr/Sonarr: src/NzbDrone.Core/Tv/SeasonType.cs (alternate episode orders). See THIRD_PARTY_LICENSES/sonarr/NOTICE.md.

// The episode orders of a series: TMDB's episode groups (DVD, absolute, production and so on), as Sonarr offers
// the orders of a series that has them. The choice is stored in library_series.episode_order as "aired" or
// "group:<TMDB group id>"; the seasons and episodes of the series are then numbered the way the group does.

package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var reOrderID = regexp.MustCompile(`^(aired|group:[0-9a-f]{8,40})$`)

// groupTypes are the types TMDB gives an episode group.
var groupTypes = map[int]string{1: "Original Air Date", 2: "Absolute", 3: "DVD", 4: "Digital", 5: "Story Arc", 6: "Production", 7: "TV"}

type orderInfo struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Type     string `json:"type,omitempty"`
	Seasons  int    `json:"seasons,omitempty"`
	Episodes int    `json:"episodes,omitempty"`
}

// episodeOrders lists the orders of a series: the aired order and TMDB's episode groups.
func (d *discoverAPI) episodeOrders(ctx context.Context, tmdbID int64) ([]orderInfo, error) {
	out := []orderInfo{{ID: "aired", Name: "Aired Order"}}
	b, err := d.fetch(ctx, "/tv/"+strconv.FormatInt(tmdbID, 10)+"/episode_groups", url.Values{}, tmdbStaticTTL)
	if err != nil {
		return out, err
	}
	var r struct {
		Results []struct {
			ID           string `json:"id"`
			Name         string `json:"name"`
			Type         int    `json:"type"`
			EpisodeCount int    `json:"episode_count"`
			GroupCount   int    `json:"group_count"`
		} `json:"results"`
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return out, err
	}
	sort.SliceStable(r.Results, func(i, j int) bool { return r.Results[i].Type < r.Results[j].Type })
	for _, g := range r.Results {
		t := groupTypes[g.Type]
		name := g.Name
		if t != "" && !strings.Contains(strings.ToLower(name), strings.ToLower(t)) {
			name += " (" + t + ")"
		}
		out = append(out, orderInfo{ID: "group:" + g.ID, Name: name, Type: t, Seasons: g.GroupCount, Episodes: g.EpisodeCount})
	}
	return out, nil
}

// groupSeasons reads an episode group and numbers it like Sonarr numbers an alternate order: each group is a season
// (its own order number, 0 for specials) and its episodes are numbered from 1 in the group's order.
func (d *discoverAPI) groupSeasons(ctx context.Context, groupID, lang string, get func(string, url.Values) ([]byte, error)) ([]seasonMeta, error) {
	b, err := get("/tv/episode_group/"+groupID, url.Values{"language": {lang}})
	if err != nil {
		return nil, err
	}
	var g struct {
		Groups []struct {
			Name     string `json:"name"`
			Order    int    `json:"order"`
			Episodes []struct {
				Name     string  `json:"name"`
				Overview string  `json:"overview"`
				AirDate  string  `json:"air_date"`
				Runtime  *int    `json:"runtime"`
				Order    int     `json:"order"`
				Type     *string `json:"episode_type"`
			} `json:"episodes"`
		} `json:"groups"`
	}
	if err := json.Unmarshal(b, &g); err != nil {
		return nil, err
	}
	taken := map[int]bool{}
	var out []seasonMeta
	for _, grp := range g.Groups {
		num := grp.Order
		if strings.EqualFold(strings.TrimSpace(grp.Name), "specials") {
			num = 0
		}
		if taken[num] || num < 0 {
			continue // two groups with one number: the first wins
		}
		eps := grp.Episodes
		sort.SliceStable(eps, func(i, j int) bool { return eps[i].Order < eps[j].Order })
		sm := seasonMeta{Number: num}
		for i, e := range eps {
			em := episodeMeta{Number: i + 1, Title: e.Name, Overview: e.Overview, Air: parseDay(e.AirDate)}
			if e.Runtime != nil {
				em.Runtime = *e.Runtime
			}
			if e.Type != nil {
				switch *e.Type {
				case "finale":
					em.Finale = "season"
				case "mid_season":
					em.Finale = "midseason"
				}
			}
			sm.Episodes = append(sm.Episodes, em)
		}
		out = append(out, sm)
		taken[num] = true
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Number < out[j].Number })
	return out, nil
}

// markSeriesFinale makes the last episode of the last season of an ended series its series finale.
func markSeriesFinale(m *seriesMeta) {
	if m.Status != "ended" {
		return
	}
	last := -1
	for i := range m.Seasons {
		if m.Seasons[i].Number > 0 && len(m.Seasons[i].Episodes) > 0 && (last < 0 || m.Seasons[i].Number > m.Seasons[last].Number) {
			last = i
		}
	}
	if last >= 0 {
		eps := m.Seasons[last].Episodes
		eps[len(eps)-1].Finale = "series"
	}
}

// orders is GET /library/series/{id}/episode-orders. When TMDB cannot be reached only the aired order is listed.
func (ls *librarySeries) orders(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(w, r, "id")
	if !ok {
		return
	}
	var tmdb int64
	if err := ls.d.db.QueryRow(r.Context(), `SELECT tmdb_id FROM library_series WHERE id=$1`, id).Scan(&tmdb); err != nil {
		writeErr(w, http.StatusNotFound, "Series not found.")
		return
	}
	list, err := ls.d.episodeOrders(r.Context(), tmdb)
	if err != nil {
		ls.d.log.Warn("library: could not read the episode groups", "series", id, "err", err)
	}
	writeJSON(w, http.StatusOK, map[string]any{"orders": list, "unavailable": err != nil})
}
