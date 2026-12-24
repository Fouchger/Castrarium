package models

import "time"

// MovieLibraryEntry is one title in Castrarium's own Radarr-equivalent
// library — a movie the user has told Castrarium to manage, independent of
// Seerr-style request tracking (see Media/MediaRequest). QualityProfile and
// RootFolder are free-text for this phase; a later phase replaces them with
// real Quality Profile and Root Folder entities (see issue #195).
type MovieLibraryEntry struct {
	ID             int       `json:"id"`
	TmdbID         int       `json:"tmdbId"`
	Title          string    `json:"title"`
	Year           int       `json:"year,omitempty"`
	PosterPath     string    `json:"posterPath,omitempty"`
	Monitored      bool      `json:"monitored"`
	QualityProfile string    `json:"qualityProfile"`
	RootFolder     string    `json:"rootFolder"`
	HasFile        bool      `json:"hasFile"`
	FileQuality    string    `json:"fileQuality,omitempty"`
	AddedAt        time.Time `json:"addedAt"`
}
