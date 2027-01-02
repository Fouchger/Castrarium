package qbittorrent

// Per-tracker categories. A private tracker keeps its own ratio and hit-and-run rules, so what it sent is kept apart from
// public downloads. They follow the layout of Castrarium V1 (categories.go, V1_20261228): for each of Radarr, Sonarr and
// Lidarr a "-download" category, where the torrent is fetched and seeds, and a "-complete" one, where the finished files
// are put for import; the tracker's downloads share one download folder and are split by kind only once complete.
// They are created only when an indexer for that tracker is configured, never ahead of it.
//
// The list is keyed by the id of the Cardigann definition, so a tracker is added here with one entry.

// trackerPrefix maps a definition id to the prefix its categories carry.
var trackerPrefix = map[string]string{
	"torrentleech": "torrentleech",
}

// trackerApps are the kinds a tracker's downloads are sorted into, with the folder of the finished files of each.
var trackerApps = []struct{ app, complete string }{
	{"radarr", "complete-movie"},
	{"sonarr", "complete-tv"},
	{"lidarr", "complete-music"},
}

// TrackerCategories returns the categories of the tracker whose Cardigann definition has this id, and nil when that
// tracker has none. Downloads go to /data/downloads/<prefix>/download, finished files to /data/downloads/<prefix>/complete-<kind>.
func TrackerCategories(definitionID string) []Category {
	p, ok := trackerPrefix[definitionID]
	if !ok {
		return nil
	}
	var out []Category
	for _, a := range trackerApps {
		out = append(out,
			Category{Name: p + "_" + a.app + "-download", SavePath: "/data/downloads/" + p + "/download"},
			Category{Name: p + "_" + a.app + "-complete", SavePath: "/data/downloads/" + p + "/" + a.complete})
	}
	return out
}
