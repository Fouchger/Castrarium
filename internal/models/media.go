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
	DownloadStatus   []any          `json:"downloadStatus"`
	DownloadStatus4k []any          `json:"downloadStatus4k"`
	HasActiveRequest bool           `json:"hasActiveRequest"`
	Watchlists       []any          `json:"watchlists"`
}

type MediaRequest struct {
	ID            int        `json:"id"`
	MediaID       int        `json:"-"`
	Media         *Media     `json:"media,omitempty"`
	MediaType     string     `json:"type"`
	Status        int        `json:"status"`
	Is4k          bool       `json:"is4k"`
	Seasons       []int      `json:"seasons,omitempty"`
	RequestedByID int        `json:"-"`
	RequestedBy   PublicUser `json:"requestedBy"`
	ModifiedByID  *int       `json:"-"`
	CreatedAt     time.Time  `json:"createdAt"`
	UpdatedAt     time.Time  `json:"updatedAt"`
}
