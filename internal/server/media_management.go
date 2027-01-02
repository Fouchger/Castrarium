package server

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"castrarium/internal/auth"
)

// Settings > Media Management (issue #445): what Sonarr and Radarr keep under Media Management besides the naming (which is
// Settings > Naming) and the root folders (Settings > Folders). The defaults are Fouchger's production settings. Series and
// Movies have their own copy because the two apps differ (episode title required and season pack upgrades are series only).

type mediaMgmt struct {
	CreateEmptyFolders   bool   `json:"createEmptyFolders"`
	DeleteEmptyFolders   bool   `json:"deleteEmptyFolders"`
	EpisodeTitleRequired string `json:"episodeTitleRequired"` // always, bulkSeasonReleases, never (series)
	SkipFreeSpaceCheck   bool   `json:"skipFreeSpaceCheck"`
	MinimumFreeSpaceMB   int    `json:"minimumFreeSpaceMb"`
	UseHardlinks         bool   `json:"useHardlinks"`
	ImportExtraFiles     bool   `json:"importExtraFiles"`
	ExtraFileExtensions  string `json:"extraFileExtensions"`
	RejectedExtensions   string `json:"rejectedExtensions"`
	SeasonPackUpgrades   string `json:"seasonPackUpgrades"` // all, none (series)
	UnmonitorDeleted     bool   `json:"unmonitorDeleted"`
	PropersAndRepacks    string `json:"propersAndRepacks"` // preferAndUpgrade, doNotUpgrade, doNotPrefer
	AnalyseVideo         bool   `json:"analyseVideo"`
	RescanAfterRefresh   string `json:"rescanAfterRefresh"` // always, afterManual, never
	ChangeFileDate       string `json:"changeFileDate"`     // none, localAirDate, utcAirDate (series); none, inCinemas, physicalRelease (movies)
	RecycleBin           string `json:"recycleBin"`
	RecycleCleanupDays   int    `json:"recycleCleanupDays"`
	SetPermissions       bool   `json:"setPermissions"`
	ChmodFolder          string `json:"chmodFolder"`
	ChownGroup           string `json:"chownGroup"`
}

func defaultMediaMgmt() mediaMgmt {
	return mediaMgmt{
		EpisodeTitleRequired: "always", MinimumFreeSpaceMB: 100, UseHardlinks: false, ExtraFileExtensions: "srt",
		SeasonPackUpgrades: "all", PropersAndRepacks: "preferAndUpgrade", AnalyseVideo: true, RescanAfterRefresh: "always",
		ChangeFileDate: "none", RecycleCleanupDays: 7, ChmodFolder: "755",
	}
}

var (
	octal755    = regexp.MustCompile(`^[0-7]{3,4}$`)
	extList     = regexp.MustCompile(`^[A-Za-z0-9]+(,[A-Za-z0-9]+)*$`)
	groupName   = regexp.MustCompile(`^[A-Za-z0-9_.-]*$`)
	oneOfSeries = map[string][]string{
		"episodeTitleRequired": {"always", "bulkSeasonReleases", "never"},
		"seasonPackUpgrades":   {"all", "none"},
		"propersAndRepacks":    {"preferAndUpgrade", "doNotUpgrade", "doNotPrefer"},
		"rescanAfterRefresh":   {"always", "afterManual", "never"},
		"changeFileDate":       {"none", "localAirDate", "utcAirDate"},
	}
)

func oneOf(v string, ok ...string) bool {
	for _, o := range ok {
		if v == o {
			return true
		}
	}
	return false
}

// normalise trims the lists and checks every field; it returns what is wrong, or "".
func (m *mediaMgmt) normalise(media string) string {
	clean := func(s string) string {
		var out []string
		for _, p := range strings.Split(s, ",") {
			if p = strings.ToLower(strings.TrimLeft(strings.TrimSpace(p), ".")); p != "" {
				out = append(out, p)
			}
		}
		return strings.Join(out, ",")
	}
	m.ExtraFileExtensions, m.RejectedExtensions = clean(m.ExtraFileExtensions), clean(m.RejectedExtensions)
	m.RecycleBin, m.ChownGroup, m.ChmodFolder = strings.TrimSpace(m.RecycleBin), strings.TrimSpace(m.ChownGroup), strings.TrimSpace(m.ChmodFolder)
	switch {
	case m.MinimumFreeSpaceMB < 0 || m.MinimumFreeSpaceMB > 10_000_000:
		return "Minimum Free Space must be between 0 and 10,000,000 MB."
	case m.RecycleCleanupDays < 0 || m.RecycleCleanupDays > 3650:
		return "Recycling Bin cleanup must be between 0 and 3650 days (0 keeps everything)."
	case m.ExtraFileExtensions != "" && !extList.MatchString(m.ExtraFileExtensions):
		return "Import Extra Files: give file extensions separated by commas, such as srt,nfo."
	case m.RejectedExtensions != "" && !extList.MatchString(m.RejectedExtensions):
		return "Additional Rejected Extensions: give file extensions separated by commas."
	case !octal755.MatchString(m.ChmodFolder):
		return "chmod Folder must be an octal mode such as 755."
	case !groupName.MatchString(m.ChownGroup):
		return "chown Group is a group name or number."
	case m.RecycleBin != "" && !filepath.IsAbs(m.RecycleBin):
		return "The Recycling Bin must be a full path."
	case m.ImportExtraFiles && m.ExtraFileExtensions == "":
		return "Import Extra Files needs at least one extension."
	}
	if v, _ := strconv.ParseUint(m.ChmodFolder, 8, 32); v > 0o777 {
		return "chmod Folder must be an octal mode such as 755."
	}
	fields := map[string]string{"episodeTitleRequired": m.EpisodeTitleRequired, "seasonPackUpgrades": m.SeasonPackUpgrades,
		"propersAndRepacks": m.PropersAndRepacks, "rescanAfterRefresh": m.RescanAfterRefresh, "changeFileDate": m.ChangeFileDate}
	for f, v := range fields {
		ok := oneOfSeries[f]
		if f == "changeFileDate" && media == "movie" {
			ok = []string{"none", "inCinemas", "physicalRelease"}
		}
		if !oneOf(v, ok...) {
			return "Unknown choice for " + f + "."
		}
	}
	return ""
}

// fileMode is the mode of a file for a folder mode, as umask does it: no execute bits.
func (m mediaMgmt) fileMode() os.FileMode {
	v, _ := strconv.ParseUint(m.ChmodFolder, 8, 32)
	return os.FileMode(v) &^ 0o111
}

// mediaMgmt loads the settings of "series" or "movie": what was saved over the defaults.
func (d *discoverAPI) mediaMgmt(ctx context.Context, media string) mediaMgmt {
	m := defaultMediaMgmt()
	var raw []byte
	if err := d.db.QueryRow(ctx, `SELECT config FROM media_management WHERE media_type=$1`, media).Scan(&raw); err == nil {
		_ = json.Unmarshal(raw, &m) // a field a saved row lacks keeps its default
	}
	return m
}

func (d *discoverAPI) mediaMgmtRoutes(mux *http.ServeMux) {
	mux.Handle("GET /api/v1/settings/media-management", need(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"settings": map[string]mediaMgmt{"series": d.mediaMgmt(r.Context(), "series"), "movie": d.mediaMgmt(r.Context(), "movie")},
			"defaults": defaultMediaMgmt(),
		})
	}, auth.ManageSettings))
	mux.Handle("PUT /api/v1/settings/media-management/{media}", need(func(w http.ResponseWriter, r *http.Request) {
		media := r.PathValue("media")
		if media != "series" && media != "movie" {
			writeErr(w, http.StatusNotFound, "Unknown media type.")
			return
		}
		m := defaultMediaMgmt()
		if !decode(w, r, &m) {
			return
		}
		if msg := m.normalise(media); msg != "" {
			writeErr(w, http.StatusBadRequest, msg)
			return
		}
		raw, _ := json.Marshal(m)
		if _, err := d.db.Exec(r.Context(), `INSERT INTO media_management(media_type, config) VALUES($1,$2)
			ON CONFLICT (media_type) DO UPDATE SET config=EXCLUDED.config, updated_at=now()`, media, raw); err != nil {
			d.dbFail(w, err, "save the media management settings")
			return
		}
		writeJSON(w, http.StatusOK, m)
	}, auth.ManageSettings))
}
