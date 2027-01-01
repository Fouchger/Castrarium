// Parts of this file are a translation of Sonarr (GPL-3.0), https://github.com/Sonarr/Sonarr:
// src/NzbDrone.Core/MediaFiles/RenameEpisodeFileService.cs (preview the new names, then rename) and
// EpisodeFileMovingService.cs (keep the files inside the series folder, never overwrite).
// See THIRD_PARTY_LICENSES/sonarr/NOTICE.md.

package server

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"

	"castrarium/internal/organize"
)

// The rename of a series' episode files, in two steps like Sonarr's "Preview Rename": GET shows old and new names,
// POST renames the ones the person ticked. Files stay inside the series folder (the season folder follows the
// series' "Season Folder" setting); nothing is overwritten, and nothing is renamed by a scan or a refresh.

type renameItem struct {
	FileID   int64  `json:"fileId"`
	Season   int    `json:"seasonNumber"`
	Episodes []int  `json:"episodeNumbers"`
	From     string `json:"from"`
	To       string `json:"to"`
	Status   string `json:"status"` // rename, exists, conflict, missing
	// Extras are the subtitle files beside the video; they are renamed with it (and shown in the preview).
	Extras []organize.Extra `json:"extras,omitempty"`
}

func (ls *librarySeries) renamePlan(ctx context.Context, id int64) (base string, items []renameItem, code int, msg string) {
	d := ls.d
	var pathp *string
	var title, seriesType string
	var year int
	var seasonFolder bool
	if err := d.db.QueryRow(ctx, `SELECT path, title, year, series_type, season_folder FROM library_series WHERE id=$1`, id).Scan(&pathp, &title, &year, &seriesType, &seasonFolder); err != nil {
		return "", nil, http.StatusNotFound, "Series not found."
	}
	if pathp == nil {
		return "", nil, http.StatusConflict, "This series has no folder yet."
	}
	roots, err := d.tvRoots(ctx)
	if err != nil {
		return "", nil, http.StatusInternalServerError, "Unable to read the root folders."
	}
	base, _, err = safeDirIn(roots, *pathp)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", nil, http.StatusConflict, "The series folder is not there."
		}
		return "", nil, http.StatusConflict, "The series folder is not inside a root folder."
	}
	// episode titles and air dates
	type key struct{ s, e int }
	titles, airs := map[key]string{}, map[key]string{}
	er, err := d.db.Query(ctx, `SELECT season_number, episode_number, title, COALESCE(to_char(air_date, 'YYYY-MM-DD'), '') FROM library_episodes WHERE series_id=$1`, id)
	if err != nil {
		return "", nil, http.StatusInternalServerError, "Unable to read the episodes."
	}
	for er.Next() {
		var s, e int
		var t, a string
		if er.Scan(&s, &e, &t, &a) == nil {
			titles[key{s, e}], airs[key{s, e}] = t, a
		}
	}
	er.Close()
	fr, err := d.db.Query(ctx, `SELECT id, season_number, episode_numbers, relative_path, quality FROM library_episode_files WHERE series_id=$1 ORDER BY relative_path`, id)
	if err != nil {
		return "", nil, http.StatusInternalServerError, "Unable to read the files."
	}
	defer fr.Close()
	series := organize.Series{Title: title, Year: year}
	naming := d.naming(ctx, "series")
	targets := map[string]int{}
	var allRels []string // every video file of the series, so a subtitle file goes to the right video
	for fr.Next() {
		var fid int64
		var season int
		var nums []int32
		var rel, quality string
		if err := fr.Scan(&fid, &season, &nums, &rel, &quality); err != nil {
			return "", nil, http.StatusInternalServerError, "Unable to read the files."
		}
		ep := organize.Episode{Season: season, Anime: seriesType == "anime"}
		for _, n := range nums {
			ep.Numbers = append(ep.Numbers, int(n))
		}
		sort.Ints(ep.Numbers)
		for _, n := range ep.Numbers {
			ep.Titles = append(ep.Titles, titles[key{season, n}])
		}
		if len(ep.Numbers) > 0 {
			ep.AirDate = airs[key{season, ep.Numbers[0]}]
		}
		to := naming.EpisodeFile(series, ep, quality, path.Ext(rel), seasonFolder, seriesType == "daily")
		allRels = append(allRels, rel)
		if to == "" || to == rel {
			continue
		}
		it := renameItem{FileID: fid, Season: season, Episodes: ep.Numbers, From: rel, To: to, Status: "rename"}
		if _, err := os.Lstat(filepath.Join(base, filepath.FromSlash(rel))); err != nil {
			it.Status = "missing"
		} else if _, err := os.Lstat(filepath.Join(base, filepath.FromSlash(to))); err == nil {
			it.Status = "exists"
		}
		items = append(items, it)
		targets[to]++
	}
	if err := fr.Err(); err != nil {
		return "", nil, http.StatusInternalServerError, "Unable to read the files."
	}
	for i := range items {
		if items[i].Status == "rename" && targets[items[i].To] > 1 {
			items[i].Status = "conflict"
		}
	}
	if items == nil {
		items = []renameItem{}
	}
	for i := range items {
		items[i].Extras = organize.FindExtras(base, items[i].From, items[i].To, allRels)
	}
	return base, items, 0, ""
}

// renamePreview is GET /library/series/{id}/rename: the files whose name would change.
func (ls *librarySeries) renamePreview(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(w, r, "id")
	if !ok {
		return
	}
	_, items, code, msg := ls.renamePlan(r.Context(), id)
	if code != 0 {
		writeErr(w, code, msg)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// renameApply is POST /library/series/{id}/rename {fileIds}: renames the ticked files of a fresh plan. The names
// are worked out again here, so a file that changed since the preview is skipped, not renamed to a stale name.
func (ls *librarySeries) renameApply(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(w, r, "id")
	if !ok {
		return
	}
	var in struct {
		FileIDs []int64 `json:"fileIds"`
	}
	if !decode(w, r, &in) {
		return
	}
	if len(in.FileIDs) == 0 || len(in.FileIDs) > 5000 {
		writeErr(w, http.StatusBadRequest, "fileIds must name between 1 and 5000 files.")
		return
	}
	ctx := r.Context()
	base, items, code, msg := ls.renamePlan(ctx, id)
	if code != 0 {
		writeErr(w, code, msg)
		return
	}
	want := map[int64]bool{}
	for _, f := range in.FileIDs {
		want[f] = true
	}
	type result struct {
		FileID int64    `json:"fileId"`
		Status string   `json:"status"` // renamed, or why not
		Extras []string `json:"extrasNotRenamed,omitempty"` // subtitle files that kept their old name
	}
	results := []result{}
	renamed, extrasRenamed, extrasKept := 0, 0, 0
	for _, it := range items {
		if !want[it.FileID] {
			continue
		}
		delete(want, it.FileID)
		if it.Status != "rename" {
			results = append(results, result{it.FileID, it.Status, nil})
			continue
		}
		if err := organize.Move(base, it.From, it.To); err != nil {
			st := "failed"
			switch {
			case errors.Is(err, organize.ErrExists):
				st = "exists"
			case errors.Is(err, organize.ErrSourceGone):
				st = "missing"
			}
			results = append(results, result{it.FileID, st, nil})
			continue
		}
		if _, err := ls.d.db.Exec(ctx, `UPDATE library_episode_files SET relative_path=$3 WHERE id=$1 AND series_id=$2`, it.FileID, id, it.To); err != nil {
			// the file is renamed on disk; the next refresh finds it under the new name
			ls.d.log.Warn("library: a renamed file could not be updated in the database", "series", id, "file", it.FileID, "err", err)
		}
		organize.PruneEmpty(base, it.From)
		renamed++
		n, kept := organize.MoveExtras(base, it.Extras)
		for _, x := range it.Extras {
			organize.PruneEmpty(base, x.From)
		}
		extrasRenamed, extrasKept = extrasRenamed+n, extrasKept+len(kept)
		results = append(results, result{it.FileID, "renamed", kept})
	}
	for f := range want { // ticked, but no longer a file that needs renaming
		results = append(results, result{f, "unchanged", nil})
	}
	writeJSON(w, http.StatusOK, map[string]any{"renamed": renamed, "extrasRenamed": extrasRenamed, "extrasNotRenamed": extrasKept, "results": results})
}

// deleteFiles is POST /library/series/{id}/files/delete {fileIds}: Manage Episodes' Delete. It removes the episode
// files the person ticked from disk (only regular files inside the series folder, never through a link) and from
// the library. The episodes stay as they were (monitored or not); the next scan does not bring the files back
// because they are gone. Nothing outside this series' folder is touched.
func (ls *librarySeries) deleteFiles(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(w, r, "id")
	if !ok {
		return
	}
	var in struct {
		FileIDs []int64 `json:"fileIds"`
	}
	if !decode(w, r, &in) {
		return
	}
	if len(in.FileIDs) == 0 || len(in.FileIDs) > 5000 {
		writeErr(w, http.StatusBadRequest, "fileIds must name between 1 and 5000 files.")
		return
	}
	ctx := r.Context()
	d := ls.d
	var pathp *string
	if err := d.db.QueryRow(ctx, `SELECT path FROM library_series WHERE id=$1`, id).Scan(&pathp); err != nil {
		writeErr(w, http.StatusNotFound, "Series not found.")
		return
	}
	if pathp == nil {
		writeErr(w, http.StatusConflict, "This series has no folder yet.")
		return
	}
	roots, err := d.tvRoots(ctx)
	if err != nil {
		d.dbFail(w, err, "read the root folders")
		return
	}
	base, _, err := safeDirIn(roots, *pathp)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			writeErr(w, http.StatusConflict, "The series folder is not there.")
			return
		}
		writeErr(w, http.StatusConflict, "The series folder is not inside a root folder.")
		return
	}
	type result struct {
		FileID int64  `json:"fileId"`
		Status string `json:"status"` // deleted, or why not
	}
	results := []result{}
	deleted := 0
	for _, fid := range in.FileIDs {
		var rel string
		if err := d.db.QueryRow(ctx, `SELECT relative_path FROM library_episode_files WHERE id=$1 AND series_id=$2`, fid, id).Scan(&rel); err != nil {
			results = append(results, result{fid, "unknown"})
			continue
		}
		switch err := organize.Remove(base, rel); {
		case err == nil, errors.Is(err, organize.ErrSourceGone):
			// a file that is already gone only needs its row removed
		default:
			d.log.Warn("library: a series file was not deleted", "series", id, "file", fid, "err", err)
			results = append(results, result{fid, "failed"})
			continue
		}
		if _, err := d.db.Exec(ctx, `DELETE FROM library_episode_files WHERE id=$1 AND series_id=$2`, fid, id); err != nil {
			d.log.Warn("library: a deleted file could not be removed from the database", "series", id, "file", fid, "err", err)
			results = append(results, result{fid, "failed"})
			continue
		}
		organize.PruneEmpty(base, rel)
		deleted++
		results = append(results, result{fid, "deleted"})
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": deleted, "results": results})
}
