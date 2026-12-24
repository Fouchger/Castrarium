package models

import "time"

// Download history event types, mirroring Radarr's own History event kinds
// (trimmed to the ones this app actually produces).
const (
	DownloadEventGrabbed  = "grabbed"
	DownloadEventImported = "imported"
	DownloadEventFailed   = "failed"
)

// DownloadHistoryEntry is one row of Castrarium's own Radarr-equivalent
// History (see internal/db/download_history.go).
type DownloadHistoryEntry struct {
	ID          int       `json:"id"`
	MovieID     int       `json:"movieId,omitempty"`
	MovieTitle  string    `json:"movieTitle,omitempty"`
	EventType   string    `json:"eventType"`
	SourceTitle string    `json:"sourceTitle"`
	Quality     string    `json:"quality"`
	TorrentHash string    `json:"torrentHash,omitempty"`
	IndexerName string    `json:"indexerName,omitempty"`
	CreatedAt   time.Time `json:"createdAt"`
}
