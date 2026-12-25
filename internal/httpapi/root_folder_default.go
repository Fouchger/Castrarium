package httpapi

import (
	"context"
	"errors"
	"path"
	"strings"

	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/jackc/pgx/v5/pgxpool"
)

// defaultRootFolder picks where an approved request's title goes. There is
// no per-type root folder setting, so it is inferred (see pickRootFolder).
func defaultRootFolder(ctx context.Context, pool *pgxpool.Pool, mediaType string) (string, error) {
	folders, err := db.ListRootFolders(ctx, pool)
	if err != nil {
		return "", err
	}
	if len(folders) == 0 {
		return "", errors.New("no root folders are registered")
	}
	movies, series, err := db.RootFolderUsage(ctx, pool)
	if err != nil {
		return "", err
	}
	paths := make([]string, len(folders))
	for i, f := range folders {
		paths[i] = f.Path
	}
	if mediaType == "tv" {
		return pickRootFolder(paths, series, movies, []string{"tv", "series", "show"}), nil
	}
	return pickRootFolder(paths, movies, series, []string{"movie", "film"}), nil
}

// pickRootFolder prefers, in order: the folder most used by this library, one
// whose own name says it is for this type, one the other library does not
// use, and finally the first.
func pickRootFolder(paths []string, same, other map[string]int, hints []string) string {
	best := ""
	for _, p := range paths {
		if same[p] > same[best] {
			best = p
		}
	}
	if best != "" {
		return best
	}
	for _, p := range paths {
		name := strings.ToLower(path.Base(p))
		for _, hint := range hints {
			if strings.Contains(name, hint) {
				return p
			}
		}
	}
	for _, p := range paths {
		if other[p] == 0 {
			return p
		}
	}
	return paths[0]
}
