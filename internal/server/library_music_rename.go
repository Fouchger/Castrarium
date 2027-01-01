// Parts of this file are a translation of Lidarr (GPL-3.0), https://github.com/Lidarr/Lidarr:
// src/NzbDrone.Core/MediaFiles/RenameTrackFileService.cs (preview the new names, then rename) and
// TrackFileMovingService.cs (keep the files inside the artist folder, never overwrite).
// See THIRD_PARTY_LICENSES/lidarr/NOTICE.md.

package server

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path"
	"path/filepath"

	"castrarium/internal/organize"
)

// The rename of an artist's track files, in two steps like Lidarr's "Preview Rename": GET shows old and new
// names, POST renames the ones the person ticked. Files stay in the artist's folder (an album folder, and a disc
// folder for an album of several discs); nothing is overwritten and a scan never renames anything. The artist
// folder itself is not renamed here.

type musicRenameItem struct {
	FileID int64  `json:"fileId"`
	Album  string `json:"album"`
	From   string `json:"from"`
	To     string `json:"to"`
	Status string `json:"status"` // rename, exists, conflict, missing, unknown
}

func (lm *libraryMusic) renamePlan(ctx context.Context, id int64) (base string, items []musicRenameItem, code int, msg string) {
	d := lm.d
	var dbPath *string
	var artist string
	if err := d.db.QueryRow(ctx, `SELECT path, name FROM library_artists WHERE id=$1`, id).Scan(&dbPath, &artist); err != nil {
		return "", nil, http.StatusNotFound, "Artist not found."
	}
	if dbPath == nil {
		return "", nil, http.StatusConflict, "This artist has no folder yet."
	}
	roots, err := d.musicRoots(ctx)
	if err != nil {
		return "", nil, http.StatusInternalServerError, "Unable to read the root folders."
	}
	base, _, err = safeDirIn(roots, *dbPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", nil, http.StatusConflict, "The artist folder is not there."
		}
		return "", nil, http.StatusConflict, "The artist folder is not inside a root folder."
	}
	naming := d.naming(ctx, "music")
	rows, err := d.db.Query(ctx, `SELECT f.id, f.relative_path, f.disc, f.number, a.title, COALESCE(EXTRACT(year FROM a.release_date)::int, 0),
		COALESCE(t.title, ''), (SELECT count(DISTINCT x.disc) > 1 FROM library_track_files x WHERE x.album_id=f.album_id)
		FROM library_track_files f JOIN library_albums a ON a.id=f.album_id LEFT JOIN library_tracks t ON t.id=f.track_id
		WHERE f.artist_id=$1 ORDER BY f.relative_path`, id)
	if err != nil {
		return "", nil, http.StatusInternalServerError, "Unable to read the files."
	}
	defer rows.Close()
	targets := map[string]int{}
	for rows.Next() {
		var fid int64
		var rel, album, title string
		var disc, number, year int
		var multi bool
		if err := rows.Scan(&fid, &rel, &disc, &number, &album, &year, &title, &multi); err != nil {
			return "", nil, http.StatusInternalServerError, "Unable to read the files."
		}
		it := musicRenameItem{FileID: fid, Album: album, From: rel}
		to := naming.TrackPath(organize.Track{Artist: artist, Album: album, Title: title, Year: year, Disc: disc, Number: number, MultiDisc: multi}, path.Ext(rel))
		switch {
		case to == "":
			it.Status = "unknown" // the track's title is not known yet
		case to == rel:
			continue
		default:
			it.To, it.Status = to, "rename"
			if _, err := os.Lstat(filepath.Join(base, filepath.FromSlash(rel))); err != nil {
				it.Status = "missing"
			} else if _, err := os.Lstat(filepath.Join(base, filepath.FromSlash(to))); err == nil {
				it.Status = "exists"
			}
			targets[to]++
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return "", nil, http.StatusInternalServerError, "Unable to read the files."
	}
	for i := range items {
		if items[i].Status == "rename" && targets[items[i].To] > 1 {
			items[i].Status = "conflict"
		}
	}
	if items == nil {
		items = []musicRenameItem{}
	}
	return base, items, 0, ""
}

// renamePreview is GET /library/artists/{id}/rename.
func (lm *libraryMusic) renamePreview(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(w, r, "id")
	if !ok {
		return
	}
	_, items, code, msg := lm.renamePlan(r.Context(), id)
	if code != 0 {
		writeErr(w, code, msg)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// renameApply is POST /library/artists/{id}/rename {fileIds}. The plan is worked out again here.
func (lm *libraryMusic) renameApply(w http.ResponseWriter, r *http.Request) {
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
	base, items, code, msg := lm.renamePlan(ctx, id)
	if code != 0 {
		writeErr(w, code, msg)
		return
	}
	want := map[int64]bool{}
	for _, f := range in.FileIDs {
		want[f] = true
	}
	type result struct {
		FileID int64  `json:"fileId"`
		Status string `json:"status"`
	}
	results := []result{}
	renamed := 0
	for _, it := range items {
		if !want[it.FileID] {
			continue
		}
		delete(want, it.FileID)
		if it.Status != "rename" {
			results = append(results, result{it.FileID, it.Status})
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
			results = append(results, result{it.FileID, st})
			continue
		}
		if _, err := lm.d.db.Exec(ctx, `UPDATE library_track_files SET relative_path=$3 WHERE id=$1 AND artist_id=$2`, it.FileID, id, it.To); err != nil {
			lm.d.log.Warn("library: a renamed file could not be updated in the database", "artist", id, "file", it.FileID, "err", err)
		}
		organize.PruneEmpty(base, it.From)
		renamed++
		results = append(results, result{it.FileID, "renamed"})
	}
	for f := range want {
		results = append(results, result{f, "unchanged"})
	}
	writeJSON(w, http.StatusOK, map[string]any{"renamed": renamed, "results": results})
}
