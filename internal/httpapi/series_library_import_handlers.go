package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/Fouchger/Castrarium/internal/applog"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/Fouchger/Castrarium/internal/plexsync"
	"github.com/Fouchger/Castrarium/internal/tmdb"
)

// episodeFilePattern matches the "SxxEyy" convention most organized TV
// libraries already use in episode filenames, e.g.
// "Breaking.Bad.S05E14.Ozymandias.mkv" -- the same convention Sonarr's own
// Library Import guesses from. Unlike movies' one-folder-per-title layout,
// a series folder holds many files (one per episode, often inside
// "Season NN" subfolders), so this phase matches per-file rather than
// per-folder.
var episodeFilePattern = regexp.MustCompile(`(?i)s(\d{1,2})e(\d{1,3})`)

// seriesImportCandidate is one subfolder of a root folder, best-effort
// matched to a TMDB series -- the row Library Import's frontend shows the
// user to confirm or correct before importing.
type seriesImportCandidate struct {
	FolderName   string `json:"folderName"`
	GuessedTitle string `json:"guessedTitle"`
	TmdbID       int    `json:"tmdbId,omitempty"`
	Title        string `json:"title,omitempty"`
	PosterPath   string `json:"posterPath,omitempty"`
	EpisodeFiles int    `json:"episodeFiles"`
}

// handleScanSeriesLibraryImport implements GET
// /api/v1/libraryimport/series/scan?rootFolderId=: lists rootFolderId's
// immediate subfolders (one per series), best-effort matching each to a
// TMDB series and counting how many SxxEyy-style episode files it finds
// inside (recursively, since episodes are commonly split into "Season NN"
// subfolders) -- never writes anything, the user confirms matches via
// handleRunSeriesLibraryImport below.
func (s *Server) handleScanSeriesLibraryImport(w http.ResponseWriter, r *http.Request) {
	rootFolderID, err := strconv.Atoi(r.URL.Query().Get("rootFolderId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "A valid rootFolderId is required.")
		return
	}
	folders, err := db.ListRootFolders(r.Context(), s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve root folders.")
		return
	}
	var rootPath string
	for _, f := range folders {
		if f.ID == rootFolderID {
			rootPath = f.Path
		}
	}
	if rootPath == "" {
		writeError(w, http.StatusNotFound, "Unknown root folder.")
		return
	}

	entries, err := os.ReadDir(rootPath)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to read that root folder.")
		return
	}

	candidates := make([]seriesImportCandidate, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		c := seriesImportCandidate{FolderName: entry.Name(), GuessedTitle: entry.Name()}
		if m := folderTitlePattern.FindStringSubmatch(entry.Name()); m != nil {
			c.GuessedTitle = m[1]
		}
		c.EpisodeFiles = countEpisodeFiles(filepath.Join(rootPath, entry.Name()))

		result, err := tmdb.Search(c.GuessedTitle, 1)
		if err != nil {
			applog.Warnf("LibraryImport", "TMDB search for %q failed: %v", c.GuessedTitle, err)
		} else {
			for _, res := range result.Results {
				if res.MediaType != "tv" {
					continue
				}
				c.TmdbID = res.ID
				c.Title = res.Name
				c.PosterPath = res.PosterPath
				break
			}
		}
		candidates = append(candidates, c)
	}
	writeJSON(w, http.StatusOK, candidates)
}

// countEpisodeFiles walks folder recursively, counting video files whose
// name matches episodeFilePattern.
func countEpisodeFiles(folder string) int {
	count := 0
	_ = filepath.WalkDir(folder, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if videoExtensions[strings.ToLower(filepath.Ext(d.Name()))] && episodeFilePattern.MatchString(d.Name()) {
			count++
		}
		return nil
	})
	return count
}

type seriesImportItem struct {
	RootFolderID int    `json:"rootFolderId"`
	FolderName   string `json:"folderName"`
	TmdbID       int    `json:"tmdbId"`
}

type seriesImportBody struct {
	Items []seriesImportItem `json:"items"`
}

type seriesImportResult struct {
	FolderName      string `json:"folderName"`
	Imported        bool   `json:"imported"`
	EpisodesMatched int    `json:"episodesMatched"`
	Error           string `json:"error,omitempty"`
}

// handleRunSeriesLibraryImport implements POST /api/v1/libraryimport/series:
// bulk-adds the user-confirmed matches to the series library (if not
// already there), syncs their season/episode rows from TMDB, then walks
// each folder again matching SxxEyy filenames to episodes and marking
// them as having a file. Never moves or renames anything, same as
// handleRunLibraryImport for movies.
func (s *Server) handleRunSeriesLibraryImport(w http.ResponseWriter, r *http.Request) {
	var body seriesImportBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request body.")
		return
	}

	folders, err := db.ListRootFolders(r.Context(), s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve root folders.")
		return
	}
	pathByID := make(map[int]string, len(folders))
	for _, f := range folders {
		pathByID[f.ID] = f.Path
	}

	defaultProfileID, err := db.DefaultQualityProfileID(r.Context(), s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "No default quality profile is configured.")
		return
	}

	results := make([]seriesImportResult, 0, len(body.Items))
	for _, item := range body.Items {
		rootPath, ok := pathByID[item.RootFolderID]
		if !ok {
			results = append(results, seriesImportResult{FolderName: item.FolderName, Error: "Unknown root folder."})
			continue
		}
		details, err := tmdb.GetTvDetails(item.TmdbID)
		if err != nil {
			results = append(results, seriesImportResult{FolderName: item.FolderName, Error: "TMDB lookup failed."})
			continue
		}
		year := 0
		if len(details.FirstAirDate) >= 4 {
			if y, err := strconv.Atoi(details.FirstAirDate[:4]); err == nil {
				year = y
			}
		}

		entry, err := db.AddSeriesToLibrary(r.Context(), s.DB, item.TmdbID, details.Name, year, details.PosterPath, defaultProfileID, rootPath)
		if err != nil {
			if !errors.Is(err, db.ErrSeriesAlreadyInLibrary) {
				results = append(results, seriesImportResult{FolderName: item.FolderName, Error: "Unable to add to the library."})
				continue
			}
			entry, err = db.GetSeriesLibraryEntryByTmdbID(r.Context(), s.DB, item.TmdbID)
			if err != nil {
				results = append(results, seriesImportResult{FolderName: item.FolderName, Error: "Unable to look up the existing library entry."})
				continue
			}
		}

		syncSeriesEpisodes(r.Context(), s.DB, entry.ID, item.TmdbID, details)

		matched := 0
		folderPath := filepath.Join(rootPath, item.FolderName)
		_ = filepath.WalkDir(folderPath, func(path string, d os.DirEntry, walkErr error) error {
			if walkErr != nil || d.IsDir() {
				return nil
			}
			if !videoExtensions[strings.ToLower(filepath.Ext(d.Name()))] {
				return nil
			}
			m := episodeFilePattern.FindStringSubmatch(d.Name())
			if m == nil {
				return nil
			}
			seasonNumber, _ := strconv.Atoi(m[1])
			episodeNumber, _ := strconv.Atoi(m[2])
			ep, findErr := db.FindEpisode(r.Context(), s.DB, entry.ID, seasonNumber, episodeNumber)
			if findErr != nil {
				applog.Warnf("LibraryImport", "no matching episode S%02dE%02d for series %d (file %q)", seasonNumber, episodeNumber, entry.ID, d.Name())
				return nil
			}
			quality := models.ParseQuality(d.Name())
			if err := db.MarkEpisodeImported(r.Context(), s.DB, ep.ID, quality); err != nil {
				applog.Warnf("LibraryImport", "MarkEpisodeImported for episode %d failed: %v", ep.ID, err)
				return nil
			}
			matched++
			return nil
		})

		plexsync.CompleteAndNotify(r.Context(), s.DB, "tv", item.TmdbID, false)
		results = append(results, seriesImportResult{FolderName: item.FolderName, Imported: true, EpisodesMatched: matched})
	}
	writeJSON(w, http.StatusOK, results)
}
