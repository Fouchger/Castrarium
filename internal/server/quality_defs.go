// The qualities and the stock quality profiles. The lists, the order (weight), the groups (WEB 720p and so on)
// and the stock profiles follow Radarr and Sonarr (GPL-3.0; the quality lists of Qualities/Quality.cs and the
// stock profiles of Profiles/Qualities/QualityProfileService.cs in both); the shape of a profile's items follows
// their API. The facts are mirrored, the code is written anew. See THIRD_PARTY_LICENSES/radarr/NOTICE.md and
// THIRD_PARTY_LICENSES/sonarr/NOTICE.md.
package server

import (
	"fmt"
	"sort"
	"strings"
)

// qdef is one quality. Weight orders the qualities (lowest first); qualities of one weight with a Group
// are offered as one group in the stock profiles.
type qdef struct {
	ID     int
	Name   string
	Weight int
	Group  string
}

var movieQualities = []qdef{
	{0, "Unknown", 1, ""}, {24, "WORKPRINT", 2, ""}, {25, "CAM", 3, ""}, {26, "TELESYNC", 4, ""}, {27, "TELECINE", 5, ""},
	{29, "REGIONAL", 6, ""}, {28, "DVDSCR", 7, ""}, {1, "SDTV", 8, ""}, {2, "DVD", 9, ""}, {23, "DVD-R", 10, ""},
	{8, "WEBDL-480p", 11, "WEB 480p"}, {12, "WEBRip-480p", 11, "WEB 480p"}, {20, "Bluray-480p", 12, ""}, {21, "Bluray-576p", 13, ""},
	{4, "HDTV-720p", 14, ""}, {5, "WEBDL-720p", 15, "WEB 720p"}, {14, "WEBRip-720p", 15, "WEB 720p"}, {6, "Bluray-720p", 16, ""},
	{9, "HDTV-1080p", 17, ""}, {3, "WEBDL-1080p", 18, "WEB 1080p"}, {15, "WEBRip-1080p", 18, "WEB 1080p"}, {7, "Bluray-1080p", 19, ""},
	{30, "Remux-1080p", 20, ""}, {16, "HDTV-2160p", 21, ""}, {18, "WEBDL-2160p", 22, "WEB 2160p"}, {17, "WEBRip-2160p", 22, "WEB 2160p"},
	{19, "Bluray-2160p", 23, ""}, {31, "Remux-2160p", 24, ""}, {22, "BR-DISK", 25, ""}, {10, "Raw-HD", 26, ""},
}

var tvQualities = []qdef{
	{0, "Unknown", 1, ""}, {1, "SDTV", 2, ""}, {12, "WEBRip-480p", 3, "WEB 480p"}, {8, "WEBDL-480p", 3, "WEB 480p"}, {2, "DVD", 4, ""},
	{13, "Bluray-480p", 5, ""}, {22, "Bluray-576p", 6, ""}, {4, "HDTV-720p", 7, ""}, {9, "HDTV-1080p", 8, ""}, {10, "Raw-HD", 9, ""},
	{14, "WEBRip-720p", 10, "WEB 720p"}, {5, "WEBDL-720p", 10, "WEB 720p"}, {6, "Bluray-720p", 11, ""},
	{15, "WEBRip-1080p", 12, "WEB 1080p"}, {3, "WEBDL-1080p", 12, "WEB 1080p"}, {7, "Bluray-1080p", 13, ""},
	{20, "Bluray-1080p Remux", 14, ""}, {16, "HDTV-2160p", 15, ""}, {17, "WEBRip-2160p", 16, "WEB 2160p"}, {18, "WEBDL-2160p", 16, "WEB 2160p"},
	{19, "Bluray-2160p", 17, ""}, {21, "Bluray-2160p Remux", 18, ""},
}

func qualitiesOf(kind string) []qdef {
	if kind == "tv" {
		return tvQualities
	}
	return movieQualities
}

// qref is the quality an item names.
type qref struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// qitem is one line of a profile: a quality, or a group of qualities (Items set, ID from 1000).
type qitem struct {
	ID      int     `json:"id,omitempty"`
	Name    string  `json:"name,omitempty"`
	Quality *qref   `json:"quality,omitempty"`
	Items   []qitem `json:"items,omitempty"`
	Allowed bool    `json:"allowed"`
}

// itemID is what a cutoff names: the quality's id, or the group's.
func (i qitem) itemID() int {
	if i.Quality != nil {
		return i.Quality.ID
	}
	return i.ID
}

// stockItems builds the items of a stock profile: every quality of the kind in weight order, qualities of
// one weight and group name as a group, the listed ones allowed. It returns the items and the item id of the
// cutoff quality (the group's id when that quality is in a group).
func stockItems(kind string, allowed []int, cutoff int) ([]qitem, int) {
	ok := map[int]bool{}
	for _, id := range allowed {
		ok[id] = true
	}
	byWeight := map[int][]qdef{}
	var weights []int
	for _, q := range qualitiesOf(kind) {
		if _, seen := byWeight[q.Weight]; !seen {
			weights = append(weights, q.Weight)
		}
		byWeight[q.Weight] = append(byWeight[q.Weight], q)
	}
	sort.Ints(weights)
	var items []qitem
	groupID := 1000
	cut := cutoff
	for _, w := range weights {
		g := byWeight[w]
		if len(g) == 1 {
			items = append(items, qitem{Quality: &qref{g[0].ID, g[0].Name}, Allowed: ok[g[0].ID]})
			continue
		}
		on := false
		for _, q := range g {
			on = on || ok[q.ID]
		}
		it := qitem{ID: groupID, Name: g[0].Group, Allowed: on}
		for _, q := range g {
			it.Items = append(it.Items, qitem{Quality: &qref{q.ID, q.Name}, Allowed: on})
			if q.ID == cutoff {
				cut = groupID
			}
		}
		items = append(items, it)
		groupID++
	}
	return items, cut
}

// stockProfile is one of the profiles a new install starts with.
type stockProfile struct {
	Name    string
	Cutoff  int
	Upgrade bool
	Allowed []int
}

func qids(kind string, names ...string) []int {
	var out []int
	for _, n := range names {
		for _, q := range qualitiesOf(kind) {
			if q.Name == n {
				out = append(out, q.ID)
			}
		}
	}
	return out
}

// stockProfiles are the profiles of a fresh install, as in Radarr and Sonarr. "HD - 720p/1080p" has upgrades on
// and Bluray-1080p as its cutoff, as in the settings of Castrarium's owner; the others keep upgrades off.
func stockProfiles(kind string) []stockProfile {
	q := func(n ...string) []int { return qids(kind, n...) }
	if kind == "tv" {
		return []stockProfile{
			{"Any", q("SDTV")[0], false, q("SDTV", "WEBRip-480p", "WEBDL-480p", "DVD", "Bluray-480p", "Bluray-576p", "HDTV-720p", "HDTV-1080p", "WEBRip-720p", "WEBDL-720p", "WEBRip-1080p", "WEBDL-1080p", "Bluray-720p", "Bluray-1080p")},
			{"SD", q("SDTV")[0], false, q("SDTV", "WEBRip-480p", "WEBDL-480p", "DVD", "Bluray-480p", "Bluray-576p")},
			{"HD-720p", q("HDTV-720p")[0], false, q("HDTV-720p", "WEBRip-720p", "WEBDL-720p", "Bluray-720p")},
			{"HD-1080p", q("HDTV-1080p")[0], false, q("HDTV-1080p", "WEBRip-1080p", "WEBDL-1080p", "Bluray-1080p")},
			{"Ultra-HD", q("HDTV-2160p")[0], false, q("HDTV-2160p", "WEBRip-2160p", "WEBDL-2160p", "Bluray-2160p")},
			{"HD - 720p/1080p", q("Bluray-1080p")[0], true, q("HDTV-720p", "HDTV-1080p", "WEBRip-720p", "WEBDL-720p", "WEBRip-1080p", "WEBDL-1080p", "Bluray-720p", "Bluray-1080p")},
		}
	}
	return []stockProfile{
		{"Any", q("Bluray-480p")[0], false, q("WORKPRINT", "CAM", "TELESYNC", "TELECINE", "DVDSCR", "REGIONAL", "SDTV", "DVD", "DVD-R", "HDTV-720p", "HDTV-1080p", "HDTV-2160p", "WEBDL-480p", "WEBRip-480p", "WEBDL-720p", "WEBRip-720p", "WEBDL-1080p", "WEBRip-1080p", "WEBDL-2160p", "WEBRip-2160p", "Bluray-480p", "Bluray-576p", "Bluray-720p", "Bluray-1080p", "Bluray-2160p", "Remux-1080p", "Remux-2160p", "BR-DISK")},
		{"SD", q("Bluray-480p")[0], false, q("WORKPRINT", "CAM", "TELESYNC", "TELECINE", "DVDSCR", "REGIONAL", "SDTV", "DVD", "WEBDL-480p", "WEBRip-480p", "Bluray-480p", "Bluray-576p")},
		{"HD-720p", q("Bluray-720p")[0], false, q("Bluray-720p", "HDTV-720p", "WEBDL-720p", "WEBRip-720p")},
		{"HD-1080p", q("Bluray-1080p")[0], false, q("Bluray-1080p", "HDTV-1080p", "WEBDL-1080p", "WEBRip-1080p", "Remux-1080p")},
		{"Ultra-HD", q("Remux-2160p")[0], false, q("Remux-2160p", "HDTV-2160p", "WEBDL-2160p", "WEBRip-2160p", "Bluray-2160p")},
		{"HD - 720p/1080p", q("Bluray-1080p")[0], true, q("Bluray-720p", "HDTV-720p", "HDTV-1080p", "WEBDL-720p", "WEBRip-720p", "WEBDL-1080p", "WEBRip-1080p", "Bluray-1080p", "Remux-1080p")},
	}
}

// anyItems is what a profile gets that was made before profiles had rules (names only), and a new one made
// with a name alone: the stock "Any" selection.
func anyItems(kind string) ([]qitem, int) {
	p := stockProfiles(kind)[0]
	return stockItems(kind, p.Allowed, p.Cutoff)
}

// validateItems checks a profile's items and cutoff the way Radarr and Sonarr do: every quality of the kind
// exactly once, groups with a name (unique) and at least two qualities, at least one allowed item, and a
// cutoff that is an allowed item. It also makes a group's members follow the group's flag. Returns a message
// for the person, or "".
func validateItems(kind string, items []qitem, cutoff int) string {
	valid := map[int]string{}
	for _, q := range qualitiesOf(kind) {
		valid[q.ID] = q.Name
	}
	seen := map[int]bool{}
	names := map[string]bool{}
	ids := map[int]bool{}
	anyAllowed, cutoffOK := false, false
	for n := range items {
		it := &items[n]
		if it.Quality != nil {
			if _, ok := valid[it.Quality.ID]; !ok {
				return fmt.Sprintf("Unknown quality %d.", it.Quality.ID)
			}
			if seen[it.Quality.ID] {
				return "A quality can be in the profile only once."
			}
			seen[it.Quality.ID] = true
			it.Quality.Name = valid[it.Quality.ID]
			it.Items, it.ID, it.Name = nil, 0, ""
		} else {
			name := strings.TrimSpace(it.Name)
			if name == "" {
				return "A group needs a name."
			}
			if names[strings.ToLower(name)] {
				return "Group names must be different."
			}
			names[strings.ToLower(name)] = true
			if it.ID < 1000 || ids[it.ID] {
				return "A group needs its own id from 1000."
			}
			ids[it.ID] = true
			if len(it.Items) < 2 {
				return "A group needs at least two qualities."
			}
			it.Name = name
			for m := range it.Items {
				sub := &it.Items[m]
				if sub.Quality == nil {
					return "A group holds qualities, not other groups."
				}
				if _, ok := valid[sub.Quality.ID]; !ok {
					return fmt.Sprintf("Unknown quality %d.", sub.Quality.ID)
				}
				if seen[sub.Quality.ID] {
					return "A quality can be in the profile only once."
				}
				seen[sub.Quality.ID] = true
				sub.Quality.Name = valid[sub.Quality.ID]
				sub.Items, sub.ID, sub.Name, sub.Allowed = nil, 0, "", it.Allowed
			}
		}
		if it.Allowed {
			anyAllowed = true
			if it.itemID() == cutoff {
				cutoffOK = true
			}
		}
	}
	if len(seen) != len(valid) {
		return "Every quality must be in the profile."
	}
	if !anyAllowed {
		return "Must have at least one allowed quality."
	}
	if !cutoffOK {
		return "Cutoff must be an allowed quality."
	}
	return ""
}
