package db

import (
	"context"
	"errors"

	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrAlreadyInLibrary is returned by AddMovieToLibrary for a tmdbId already
// in the library.
var ErrAlreadyInLibrary = errors.New("movie already in library")

// AddMovieToLibrary adds a title to Castrarium's own movie library
// (see internal/models.MovieLibraryEntry), monitored by default. Returns
// ErrAlreadyInLibrary if tmdbID is already there.
func AddMovieToLibrary(ctx context.Context, pool *pgxpool.Pool, tmdbID int, title string, year int, posterPath, qualityProfile, rootFolder string) (models.MovieLibraryEntry, error) {
	var exists int
	err := pool.QueryRow(ctx, `SELECT id FROM movie_library WHERE tmdb_id = $1`, tmdbID).Scan(&exists)
	if err == nil {
		return models.MovieLibraryEntry{}, ErrAlreadyInLibrary
	} else if err != pgx.ErrNoRows {
		return models.MovieLibraryEntry{}, err
	}

	row := pool.QueryRow(ctx, `
		INSERT INTO movie_library (tmdb_id, title, year, poster_path, quality_profile, root_folder)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, tmdb_id, title, year, poster_path, monitored, quality_profile, root_folder, has_file, file_quality, added_at
	`, tmdbID, title, nullableInt(year), posterPath, qualityProfile, rootFolder)
	return scanMovieLibraryEntry(row)
}

// ListMovieLibrary returns the whole library, alphabetically by title —
// matching the A-Z-indexed grid the dashboard renders.
func ListMovieLibrary(ctx context.Context, pool *pgxpool.Pool) ([]models.MovieLibraryEntry, error) {
	rows, err := pool.Query(ctx, `
		SELECT id, tmdb_id, title, year, poster_path, monitored, quality_profile, root_folder, has_file, file_quality, added_at
		FROM movie_library
		ORDER BY title ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.MovieLibraryEntry
	for rows.Next() {
		entry, err := scanMovieLibraryEntry(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, entry)
	}
	return out, rows.Err()
}

// SetMovieMonitored toggles a library entry's monitored flag.
func SetMovieMonitored(ctx context.Context, pool *pgxpool.Pool, id int, monitored bool) error {
	_, err := pool.Exec(ctx, `UPDATE movie_library SET monitored = $1 WHERE id = $2`, monitored, id)
	return err
}

// RemoveMovieFromLibrary deletes a library entry (does not touch any file on
// disk — this phase has no file management, see issue #195).
func RemoveMovieFromLibrary(ctx context.Context, pool *pgxpool.Pool, id int) error {
	_, err := pool.Exec(ctx, `DELETE FROM movie_library WHERE id = $1`, id)
	return err
}

func scanMovieLibraryEntry(row pgx.Row) (models.MovieLibraryEntry, error) {
	var e models.MovieLibraryEntry
	var year *int
	var posterPath, fileQuality *string
	if err := row.Scan(&e.ID, &e.TmdbID, &e.Title, &year, &posterPath, &e.Monitored, &e.QualityProfile, &e.RootFolder, &e.HasFile, &fileQuality, &e.AddedAt); err != nil {
		return models.MovieLibraryEntry{}, err
	}
	if year != nil {
		e.Year = *year
	}
	if posterPath != nil {
		e.PosterPath = *posterPath
	}
	if fileQuality != nil {
		e.FileQuality = *fileQuality
	}
	return e, nil
}

func nullableInt(v int) any {
	if v == 0 {
		return nil
	}
	return v
}
