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

// folderTitlePattern matches the "Title (Year)" convention most organized
// movie libraries already use for their folder names, e.g. "The Matrix
// (1999)" — the same convention Radarr's own Library Import guesses from.
var folderTitlePattern = regexp.MustCompile(`^(.+?)\s*\((\d{4})\)\s*$`)

var videoExtensions = map[string]bool{
	".mkv": true, ".mp4": true, ".avi": true, ".m4v": true, ".mov": true, ".ts": true, ".wmv": true,
}

// libraryImportCandidate is one subfolder of a root folder, best-effort
// matched to a TMDB title — the row Library Import's frontend shows the
// user to confirm or correct before importing.
type libraryImportCandidate struct {
	FolderName   string `json:"folderName"`
	GuessedTitle string `json:"guessedTitle"`
	GuessedYear  int    `json:"guessedYear"`
	TmdbID       int    `json:"tmdbId,omitempty"`
	Title        string `json:"title,omitempty"`
	PosterPath   string `json:"posterPath,omitempty"`
	Quality      string `json:"quality"`
}

// handleScanLibraryImport implements GET
// /api/v1/libraryimport/scan?rootFolderId=: lists rootFolderId's immediate
// subfolders, best-effort matching each to a TMDB title and guessing its
// quality from the video file(s) inside — never writes anything, the user
// confirms matches via handleRunLibraryImport below.
func (s *Server) handleScanLibraryImport(w http.ResponseWriter, r *http.Request) {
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

	candidates := make([]libraryImportCandidate, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		c := libraryImportCandidate{FolderName: entry.Name(), GuessedTitle: entry.Name()}
		if m := folderTitlePattern.FindStringSubmatch(entry.Name()); m != nil {
			c.GuessedTitle = m[1]
			if year, err := strconv.Atoi(m[2]); err == nil {
				c.GuessedYear = year
			}
		}
		c.Quality = guessFolderQuality(filepath.Join(rootPath, entry.Name()))

		result, err := tmdb.Search(c.GuessedTitle, 1)
		if err != nil {
			applog.Warnf("LibraryImport", "TMDB search for %q failed: %v", c.GuessedTitle, err)
		} else {
			for _, res := range result.Results {
				if res.MediaType != "movie" {
					continue
				}
				c.TmdbID = res.ID
				c.Title = res.Title
				c.PosterPath = res.PosterPath
				break
			}
		}
		candidates = append(candidates, c)
	}
	writeJSON(w, http.StatusOK, candidates)
}

// guessFolderQuality looks one level into folder for a video file and
// parses a quality label from its name — best-effort, same as
// models.ParseQuality is used elsewhere for a grabbed release's title.
func guessFolderQuality(folder string) string {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return models.QualityUnknown
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if videoExtensions[strings.ToLower(filepath.Ext(entry.Name()))] {
			return models.ParseQuality(entry.Name())
		}
	}
	return models.QualityUnknown
}

type libraryImportItem struct {
	RootFolderID int    `json:"rootFolderId"`
	FolderName   string `json:"folderName"`
	TmdbID       int    `json:"tmdbId"`
	Quality      string `json:"quality"`
}

type libraryImportBody struct {
	Items []libraryImportItem `json:"items"`
}

type libraryImportResult struct {
	FolderName string `json:"folderName"`
	Imported   bool   `json:"imported"`
	Error      string `json:"error,omitempty"`
}

// handleRunLibraryImport implements POST /api/v1/libraryimport: bulk-adds
// the user-confirmed matches to the library with hasFile true, since
// Library Import is for titles that are already fully downloaded on disk.
// Never moves or renames anything — the file stays exactly where it is,
// same as the rest of this phase's grab/import pipeline.
func (s *Server) handleRunLibraryImport(w http.ResponseWriter, r *http.Request) {
	var body libraryImportBody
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

	results := make([]libraryImportResult, 0, len(body.Items))
	for _, item := range body.Items {
		rootPath, ok := pathByID[item.RootFolderID]
		if !ok {
			results = append(results, libraryImportResult{FolderName: item.FolderName, Error: "Unknown root folder."})
			continue
		}
		details, err := tmdb.GetMovieDetails(item.TmdbID)
		if err != nil {
			results = append(results, libraryImportResult{FolderName: item.FolderName, Error: "TMDB lookup failed."})
			continue
		}
		year := 0
		if len(details.ReleaseDate) >= 4 {
			if y, err := strconv.Atoi(details.ReleaseDate[:4]); err == nil {
				year = y
			}
		}
		entry, err := db.AddMovieToLibrary(r.Context(), s.DB, item.TmdbID, details.Title, year, details.PosterPath, defaultProfileID, rootPath)
		if err != nil && !errors.Is(err, db.ErrAlreadyInLibrary) {
			results = append(results, libraryImportResult{FolderName: item.FolderName, Error: "Unable to add to the library."})
			continue
		}
		if errors.Is(err, db.ErrAlreadyInLibrary) {
			if entry, err = db.GetMovieLibraryEntryByTmdbID(r.Context(), s.DB, item.TmdbID); err != nil {
				results = append(results, libraryImportResult{FolderName: item.FolderName, Error: "Unable to look up the existing library entry."})
				continue
			}
		}
		quality := item.Quality
		if quality == "" {
			quality = models.QualityUnknown
		}
		if err := db.MarkMovieImported(r.Context(), s.DB, entry.ID, quality); err != nil {
			applog.Warnf("LibraryImport", "MarkMovieImported for tmdbId %d failed: %v", item.TmdbID, err)
			results = append(results, libraryImportResult{FolderName: item.FolderName, Error: "Unable to mark it as imported."})
			continue
		}
		plexsync.CompleteAndNotify(r.Context(), s.DB, "movie", item.TmdbID, false)
		results = append(results, libraryImportResult{FolderName: item.FolderName, Imported: true})
	}
	writeJSON(w, http.StatusOK, results)
}
