package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/downloaders"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/Fouchger/Castrarium/internal/qbittorrent"
	"github.com/go-chi/chi/v5"
)

// radarrDownloadCategory and radarrCompleteCategory match the categories
// already pre-configured in internal/qbittorrent/categories.go
// (DefaultCategories), so a grabbed release lands in the right save path
// without any extra category setup.
const (
	radarrDownloadCategory = "radarr-download"
	radarrCompleteCategory = "radarr-complete"
)

// qbittorrentClient logs into qbittorrent's WebUI using this app's own
// stored settings, ready for AddTorrent/ListTorrents/SetTorrentCategory.
func qbittorrentClient(ctx context.Context) (*qbittorrent.Client, error) {
	settings, err := downloaders.GetQbittorrentSettings()
	if err != nil {
		return nil, err
	}
	client := qbittorrent.NewClient(qbittorrentBaseURL(settings.WebUIPort))
	if err := client.Login(ctx, settings.Username, settings.Password); err != nil {
		return nil, err
	}
	return client, nil
}

type grabBody struct {
	DownloadURL string `json:"downloadUrl"`
	Title       string `json:"title"`
	IndexerName string `json:"indexerName"`
}

// handleGrabMovieRelease implements POST /api/v1/movies/{id}/grab: sends a
// release (one Wanted > Missing search result) to qbittorrent, the Go
// equivalent of Radarr's own Grab action, and records the event in History.
// qbittorrent's own add API doesn't echo back the new torrent's hash, so
// this does a short best-effort lookup by name afterward to tag the history
// row with it — the download-completion job (see
// internal/httpapi/download_monitor.go) needs that hash to know when this
// specific release finishes. A grab still counts as successful even if that
// lookup comes up empty; the title just won't auto-import later.
func (s *Server) handleGrabMovieRelease(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid id.")
		return
	}
	var body grabBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.DownloadURL == "" || body.Title == "" {
		writeError(w, http.StatusBadRequest, "downloadUrl and title are required.")
		return
	}
	if _, err := db.GetMovieLibraryEntry(r.Context(), s.DB, id); err != nil {
		writeError(w, http.StatusNotFound, "Movie not found in the library.")
		return
	}

	client, err := qbittorrentClient(r.Context())
	if err != nil {
		writeError(w, http.StatusBadGateway, "Unable to reach qbittorrent: "+err.Error())
		return
	}
	if err := client.AddTorrent(r.Context(), body.DownloadURL, radarrDownloadCategory); err != nil {
		writeError(w, http.StatusBadGateway, "Unable to send this release to qbittorrent: "+err.Error())
		return
	}

	hash := findTorrentHashByName(r.Context(), client, body.Title)
	quality := models.ParseQuality(body.Title)
	if err := db.AddDownloadHistory(r.Context(), s.DB, id, models.DownloadEventGrabbed, body.Title, quality, hash, body.IndexerName); err != nil {
		writeError(w, http.StatusInternalServerError, "Grabbed, but failed to record history.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// findTorrentHashByName gives qbittorrent a moment to register a
// just-added torrent, then looks it up by exact name match. Returns "" if
// it can't be found — the caller treats that as non-fatal.
func findTorrentHashByName(ctx context.Context, client *qbittorrent.Client, title string) string {
	time.Sleep(1 * time.Second)
	torrents, err := client.ListTorrents(ctx, radarrDownloadCategory)
	if err != nil {
		return ""
	}
	for _, t := range torrents {
		if t.Name == title {
			return t.Hash
		}
	}
	return ""
}

// handleListQueue implements GET /api/v1/queue: reads live in-progress
// radarr-download/radarr-complete torrents straight from qbittorrent,
// mirroring Radarr's own Activity > Queue (it has no DB-tracked queue of
// its own — qbittorrent is the source of truth).
func (s *Server) handleListQueue(w http.ResponseWriter, r *http.Request) {
	client, err := qbittorrentClient(r.Context())
	if err != nil {
		writeJSON(w, http.StatusOK, []qbittorrent.Torrent{})
		return
	}
	downloading, err := client.ListTorrents(r.Context(), radarrDownloadCategory)
	if err != nil {
		writeError(w, http.StatusBadGateway, "Unable to read the download queue.")
		return
	}
	if downloading == nil {
		downloading = []qbittorrent.Torrent{}
	}
	writeJSON(w, http.StatusOK, downloading)
}

// handleListDownloadHistory implements GET /api/v1/history.
func (s *Server) handleListDownloadHistory(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("take"))
	entries, err := db.ListDownloadHistory(r.Context(), s.DB, limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve history.")
		return
	}
	if entries == nil {
		entries = []models.DownloadHistoryEntry{}
	}
	writeJSON(w, http.StatusOK, entries)
}
