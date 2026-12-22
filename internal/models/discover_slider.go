package models

import "time"

// DiscoverSliderType mirrors upstream's DiscoverSliderType enum
// (server/constants/discover.ts): numeric slider identifiers, the built-in
// ones first, then the admin-created custom-data ones.
const (
	DiscoverSliderRecentlyAdded = iota + 1
	DiscoverSliderRecentRequests
	DiscoverSliderPlexWatchlist
	DiscoverSliderTrending
	DiscoverSliderPopularMovies
	DiscoverSliderMovieGenres
	DiscoverSliderUpcomingMovies
	DiscoverSliderStudios
	DiscoverSliderPopularTv
	DiscoverSliderTvGenres
	DiscoverSliderUpcomingTv
	DiscoverSliderNetworks
	DiscoverSliderTmdbMovieKeyword
	DiscoverSliderTmdbMovieGenre
	DiscoverSliderTmdbTvKeyword
	DiscoverSliderTmdbTvGenre
	DiscoverSliderTmdbSearch
	DiscoverSliderTmdbStudio
	DiscoverSliderTmdbNetwork
	DiscoverSliderTmdbMovieStreamingServices
	DiscoverSliderTmdbTvStreamingServices
)

// DiscoverSlider is the Go equivalent of upstream's DiscoverSlider entity.
type DiscoverSlider struct {
	ID        int       `json:"id"`
	Type      int       `json:"type"`
	Order     int       `json:"order"`
	IsBuiltIn bool      `json:"isBuiltIn"`
	Enabled   bool      `json:"enabled"`
	Title     *string   `json:"title,omitempty"`
	Data      *string   `json:"data,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// DefaultDiscoverSliders mirrors upstream's defaultSliders: the built-in
// sliders bootstrapped into an empty discover_slider table, in their
// default order.
var DefaultDiscoverSliders = []int{
	DiscoverSliderRecentlyAdded,
	DiscoverSliderRecentRequests,
	DiscoverSliderPlexWatchlist,
	DiscoverSliderTrending,
	DiscoverSliderPopularMovies,
	DiscoverSliderMovieGenres,
	DiscoverSliderUpcomingMovies,
	DiscoverSliderStudios,
	DiscoverSliderPopularTv,
	DiscoverSliderTvGenres,
	DiscoverSliderUpcomingTv,
	DiscoverSliderNetworks,
}
