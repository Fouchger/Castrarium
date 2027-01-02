package qbittorrent

// Per-tracker categories. A private tracker keeps its own ratio and hit-and-run rules, so what it sent is kept apart from
// public downloads: one category and one folder per kind of media, named after the tracker. They are created only when
// an indexer for that tracker is configured, never ahead of it.
//
// The list is keyed by the id of the Cardigann definition, so a tracker is added here with one line.

// trackerKinds are the kinds of media a tracker's downloads are sorted into; they match the mediaType of a grab.
var trackerKinds = []string{"movies", "tv", "music"}

// trackerPrefix maps a definition id to the prefix its categories carry.
var trackerPrefix = map[string]string{
	"torrentleech": "torrentleech",
}

// TrackerCategories returns the categories of the tracker whose Cardigann definition has this id, and nil when that
// tracker has none. Each category's folder is /data/downloads/<prefix>/<kind>.
func TrackerCategories(definitionID string) []Category {
	p, ok := trackerPrefix[definitionID]
	if !ok {
		return nil
	}
	out := make([]Category, 0, len(trackerKinds))
	for _, k := range trackerKinds {
		out = append(out, Category{Name: p + "_" + k, SavePath: "/data/downloads/" + p + "/" + k})
	}
	return out
}
