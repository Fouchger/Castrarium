package models

import "time"

// MediaStatus mirrors upstream's MediaStatus enum.
const (
	MediaStatusUnknown            = 1
	MediaStatusPending            = 2
	MediaStatusProcessing         = 3
	MediaStatusPartiallyAvailable = 4
	MediaStatusAvailable          = 5
	MediaStatusBlocklisted        = 6
	MediaStatusDeleted            = 7
)

// MediaRequestStatus mirrors upstream's MediaRequestStatus enum.
const (
	RequestStatusPending   = 1
	RequestStatusApproved  = 2
	RequestStatusDeclined  = 3
	RequestStatusFailed    = 4
	RequestStatusCompleted = 5
)

type Media struct {
	ID        int       `json:"id"`
	MediaType string    `json:"mediaType"`
	TmdbID    int       `json:"tmdbId"`
	Status    int       `json:"status"`
	Status4k  int       `json:"status4k"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`

	// Populated by the API layer, not scanned directly from the media table.
	Requests         []MediaRequest `json:"requests"`
	Seasons          []MediaSeason  `json:"seasons,omitempty"`
	DownloadStatus   []any          `json:"downloadStatus"`
	DownloadStatus4k []any          `json:"downloadStatus4k"`
	HasActiveRequest bool           `json:"hasActiveRequest"`
	Watchlists       []any          `json:"watchlists"`
}

// MediaSeason tracks a single TV season's availability independently of
// the show's overall Media.Status/Status4k.
type MediaSeason struct {
	ID           int `json:"id"`
	MediaID      int `json:"-"`
	SeasonNumber int `json:"seasonNumber"`
	Status       int `json:"status"`
	Status4k     int `json:"status4k"`
}

type MediaRequest struct {
	ID            int         `json:"id"`
	MediaID       int         `json:"-"`
	Media         *Media      `json:"media,omitempty"`
	MediaType     string      `json:"type"`
	Status        int         `json:"status"`
	Is4k          bool        `json:"is4k"`
	Seasons       []int       `json:"seasons,omitempty"`
	RequestedByID int         `json:"-"`
	RequestedBy   PublicUser  `json:"requestedBy"`
	ModifiedByID  *int        `json:"-"`
	ModifiedBy    *PublicUser `json:"modifiedBy,omitempty"`
	CreatedAt     time.Time   `json:"createdAt"`
	UpdatedAt     time.Time   `json:"updatedAt"`
}

// WatchlistItem is a row of a local (non-Plex) user's watchlist, the Go
// equivalent of upstream's Watchlist entity, trimmed to the fields
// discover/watchlist and the watchlist CRUD endpoints need.
type WatchlistItem struct {
	ID        int    `json:"id"`
	TmdbID    int    `json:"tmdbId"`
	MediaType string `json:"mediaType"`
	Title     string `json:"title"`
}
