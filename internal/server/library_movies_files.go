package server

import (
	"net/http"
	"os"
	"path/filepath"
)

// filesDelete is POST /api/v1/library/movies/{id}/files/delete: Manage Files' Delete. The files named by id (of this
// movie) are removed from its folder and from the library; nothing outside the movie's folder is touched, and a file that
// is already gone only loses its row.
func (lm *libraryMovies) filesDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(w, r, "id")
	if !ok || !lm.exists(w, r, id) {
		return
	}
	var in struct {
		FileIDs []int64 `json:"fileIds"`
	}
	if !decode(w, r, &in) {
		return
	}
	if len(in.FileIDs) == 0 || len(in.FileIDs) > 500 {
		writeErr(w, http.StatusBadRequest, "Choose the files to delete.")
		return
	}
	ctx := r.Context()
	var path *string
	if err := lm.d.db.QueryRow(ctx, `SELECT path FROM library_movies WHERE id=$1`, id).Scan(&path); err != nil {
		lm.d.dbFail(w, err, "delete the files")
		return
	}
	real := ""
	if path != nil {
		var err error
		if real, _, err = lm.d.safeDir(ctx, *path); err != nil && !os.IsNotExist(err) {
			writeErr(w, http.StatusBadRequest, "The movie's folder is not inside a movie root folder, so its files were not removed.")
			return
		}
	}
	rows, err := lm.d.db.Query(ctx, `SELECT id, relative_path FROM library_movie_files WHERE movie_id=$1 AND id = ANY($2)`, id, in.FileIDs)
	if err != nil {
		lm.d.dbFail(w, err, "delete the files")
		return
	}
	type file struct {
		id  int64
		rel string
	}
	var files []file
	for rows.Next() {
		var f file
		if rows.Scan(&f.id, &f.rel) == nil {
			files = append(files, f)
		}
	}
	rows.Close()
	if len(files) == 0 {
		writeErr(w, http.StatusNotFound, "Those files are not part of this movie.")
		return
	}
	removed, failed := 0, 0
	mm := lm.d.mediaMgmt(ctx, "movie")
	for _, f := range files {
		if real != "" {
			full := filepath.Join(real, filepath.FromSlash(f.rel))
			if hasDotDot(f.rel) || !within(real, full) {
				failed++
				continue
			}
			if err := removeOrRecycle(mm, full); err != nil && !os.IsNotExist(err) {
				lm.d.log.Warn("library: could not remove a movie file", "movie", id, "err", err)
				failed++
				continue
			}
			if mm.DeleteEmptyFolders {
				removeEmptyDirs(filepath.Dir(full), real)
			}
		}
		if _, err := lm.d.db.Exec(ctx, `DELETE FROM library_movie_files WHERE id=$1`, f.id); err != nil {
			lm.d.dbFail(w, err, "delete the files")
			return
		}
		removed++
	}
	writeJSON(w, http.StatusOK, map[string]any{"removed": removed, "failed": failed})
}
