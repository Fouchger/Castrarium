// Parts of this file are a translation of Radarr (GPL-3.0), https://github.com/Radarr/Radarr:
// src/NzbDrone.Core/MediaFiles/RenameMovieFileService.cs (preview the new names, then rename) and
// MovieFileMovingService.cs (keep the files inside the movie folder, never overwrite).
// See THIRD_PARTY_LICENSES/radarr/NOTICE.md.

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

// The rename of a movie's files, in two steps like Radarr's "Preview Rename": GET shows old and new names, POST
// renames the ones the person ticked. The files stay in the movie's folder; the folder itself is renamed to
// "Title (Year)" only when the person asks for it. Nothing is overwritten, and a scan never renames anything.

type movieRenamePlan struct {
	RootReal  string // the real path of the root folder
	Base      string // the real path of the movie folder
	FolderRel string // the movie folder relative to the root, slash-separated
	Items     []renameItem
	Folder    *renameFolder
}

type renameFolder struct {
	From   string `json:"from"`
	To     string `json:"to"`
	Status string `json:"status"` // rename, exists, missing
}

func (lm *libraryMovies) renamePlan(ctx context.Context, id int64) (p movieRenamePlan, pathp string, code int, msg string) {
	d := lm.d
	var dbPath *string
	var title, imdb string
	var year int
	var tmdb int64
	if err := d.db.QueryRow(ctx, `SELECT path, title, year, imdb_id, tmdb_id FROM library_movies WHERE id=$1`, id).Scan(&dbPath, &title, &year, &imdb, &tmdb); err != nil {
		return p, "", http.StatusNotFound, "Movie not found."
	}
	if dbPath == nil {
		return p, "", http.StatusConflict, "This movie has no folder yet."
	}
	roots, err := d.movieRoots(ctx)
	if err != nil {
		return p, "", http.StatusInternalServerError, "Unable to read the root folders."
	}
	base, root, err := safeDirIn(roots, *dbPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return p, "", http.StatusConflict, "The movie folder is not there."
		}
		return p, "", http.StatusConflict, "The movie folder is not inside a root folder."
	}
	realRoot, err := filepath.EvalSymlinks(filepath.Clean(root.Path))
	if err != nil {
		return p, "", http.StatusConflict, "The root folder is not there."
	}
	rel, err := filepath.Rel(realRoot, base)
	if err != nil || rel == "." {
		return p, "", http.StatusConflict, "The movie folder is the root folder itself."
	}
	p.RootReal, p.Base, p.FolderRel = realRoot, base, filepath.ToSlash(rel)

	m := organize.Movie{Title: title, Year: year, ImdbID: imdb, TmdbID: tmdb}
	naming := d.naming(ctx, "movie")
	fr, err := d.db.Query(ctx, `SELECT id, relative_path, quality FROM library_movie_files WHERE movie_id=$1 ORDER BY relative_path`, id)
	if err != nil {
		return p, "", http.StatusInternalServerError, "Unable to read the files."
	}
	defer fr.Close()
	targets := map[string]int{}
	var allRels []string // every video file of the movie, so a subtitle file goes to the right video
	for fr.Next() {
		var fid int64
		var relp, quality string
		if err := fr.Scan(&fid, &relp, &quality); err != nil {
			return p, "", http.StatusInternalServerError, "Unable to read the files."
		}
		allRels = append(allRels, relp)
		to := naming.MovieFile(m, quality, path.Ext(relp))
		if to == "" || to == relp {
			continue
		}
		it := renameItem{FileID: fid, From: relp, To: to, Status: "rename"}
		if _, err := os.Lstat(filepath.Join(base, filepath.FromSlash(relp))); err != nil {
			it.Status = "missing"
		} else if _, err := os.Lstat(filepath.Join(base, filepath.FromSlash(to))); err == nil {
			it.Status = "exists"
		}
		p.Items = append(p.Items, it)
		targets[to]++
	}
	if err := fr.Err(); err != nil {
		return p, "", http.StatusInternalServerError, "Unable to read the files."
	}
	for i := range p.Items {
		if p.Items[i].Status == "rename" && targets[p.Items[i].To] > 1 {
			p.Items[i].Status = "conflict"
		}
	}
	if p.Items == nil {
		p.Items = []renameItem{}
	}
	for i := range p.Items {
		p.Items[i].Extras = organize.FindExtras(base, p.Items[i].From, p.Items[i].To, allRels)
	}
	// the folder
	if want := naming.MovieFolderName(m); want != "" && want != path.Base(p.FolderRel) {
		f := &renameFolder{From: path.Base(p.FolderRel), To: want, Status: "rename"}
		if _, err := os.Lstat(filepath.Join(realRoot, filepath.FromSlash(path.Join(path.Dir(p.FolderRel), want)))); err == nil {
			f.Status = "exists"
		}
		p.Folder = f
	}
	return p, *dbPath, 0, ""
}

// renamePreview is GET /library/movies/{id}/rename.
func (lm *libraryMovies) renamePreview(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(w, r, "id")
	if !ok {
		return
	}
	p, _, code, msg := lm.renamePlan(r.Context(), id)
	if code != 0 {
		writeErr(w, code, msg)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": p.Items, "folder": p.Folder})
}

// renameApply is POST /library/movies/{id}/rename {fileIds, renameFolder}. The plan is worked out again here.
func (lm *libraryMovies) renameApply(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(w, r, "id")
	if !ok {
		return
	}
	var in struct {
		FileIDs      []int64 `json:"fileIds"`
		RenameFolder bool    `json:"renameFolder"`
	}
	if !decode(w, r, &in) {
		return
	}
	if len(in.FileIDs) > 500 || (len(in.FileIDs) == 0 && !in.RenameFolder) {
		writeErr(w, http.StatusBadRequest, "Choose the files or the folder to rename.")
		return
	}
	ctx := r.Context()
	p, oldPath, code, msg := lm.renamePlan(ctx, id)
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
		Status string   `json:"status"`
		Extras []string `json:"extrasNotRenamed,omitempty"` // subtitle files that kept their old name
	}
	results := []result{}
	renamed, extrasRenamed, extrasKept := 0, 0, 0
	for _, it := range p.Items {
		if !want[it.FileID] {
			continue
		}
		delete(want, it.FileID)
		if it.Status != "rename" {
			results = append(results, result{it.FileID, it.Status, nil})
			continue
		}
		if err := organize.Move(p.Base, it.From, it.To); err != nil {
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
		if _, err := lm.d.db.Exec(ctx, `UPDATE library_movie_files SET relative_path=$3 WHERE id=$1 AND movie_id=$2`, it.FileID, id, it.To); err != nil {
			lm.d.log.Warn("library: a renamed file could not be updated in the database", "movie", id, "file", it.FileID, "err", err)
		}
		organize.PruneEmpty(p.Base, it.From)
		renamed++
		n, kept := organize.MoveExtras(p.Base, it.Extras)
		for _, x := range it.Extras {
			organize.PruneEmpty(p.Base, x.From)
		}
		extrasRenamed, extrasKept = extrasRenamed+n, extrasKept+len(kept)
		results = append(results, result{it.FileID, "renamed", kept})
	}
	for f := range want {
		results = append(results, result{f, "unchanged", nil})
	}
	folder := ""
	if in.RenameFolder && p.Folder != nil {
		folder = p.Folder.Status
		if p.Folder.Status == "rename" {
			to := path.Join(path.Dir(p.FolderRel), p.Folder.To)
			if err := organize.MoveDir(p.RootReal, p.FolderRel, to); err != nil {
				folder = "failed"
			} else {
				folder = "renamed"
				newPath := filepath.Join(filepath.Dir(oldPath), p.Folder.To)
				if _, err := lm.d.db.Exec(ctx, `UPDATE library_movies SET path=$2 WHERE id=$1`, id, newPath); err != nil {
					lm.d.log.Warn("library: a renamed movie folder could not be updated in the database", "movie", id, "err", err)
				}
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"renamed": renamed, "extrasRenamed": extrasRenamed, "extrasNotRenamed": extrasKept, "folder": folder, "results": results})
}
