package httpapi

import (
	"net/http"
	"strconv"

	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/tmdb"
	"github.com/go-chi/chi/v5"
)

type discoverResponse struct {
	Page         int   `json:"page"`
	Results      []any `json:"results"`
	TotalPages   int   `json:"totalPages"`
	TotalResults int   `json:"totalResults"`
}

func pageParam(r *http.Request) int {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	return page
}

// attachMediaInfo looks up media rows for a page of TMDB results and merges
// each one's `mediaInfo` in, mirroring Media.getRelatedMedia.
func (s *Server) attachMediaInfo(r *http.Request, mediaType string, page tmdb.PageResult) discoverResponse {
	ids := make([]int, 0, len(page.Results))
	for _, res := range page.Results {
		ids = append(ids, res.ID)
	}
	mt := mediaType // empty mt means mixed results (trending): split by each result's own mediaType below
	related := map[int]any{}
	if mt != "" {
		if m, err := db.GetRelatedMedia(r.Context(), s.DB, mt, ids); err == nil {
			for id, media := range m {
				related[id] = media
			}
		}
	} else {
		movieIDs, tvIDs := []int{}, []int{}
		for _, res := range page.Results {
			if res.MediaType == "tv" {
				tvIDs = append(tvIDs, res.ID)
			} else if res.MediaType == "movie" {
				movieIDs = append(movieIDs, res.ID)
			}
		}
		if mm, err := db.GetRelatedMedia(r.Context(), s.DB, "movie", movieIDs); err == nil {
			for id, media := range mm {
				related[id] = media
			}
		}
		if tm, err := db.GetRelatedMedia(r.Context(), s.DB, "tv", tvIDs); err == nil {
			for id, media := range tm {
				related[id] = media
			}
		}
	}

	results := make([]any, 0, len(page.Results))
	for _, res := range page.Results {
		item := map[string]any{
			"id": res.ID, "mediaType": res.MediaType, "title": res.Title, "name": res.Name,
			"originalTitle": res.OriginalTitle, "originalName": res.OriginalName,
			"releaseDate": res.ReleaseDate, "firstAirDate": res.FirstAirDate,
			"posterPath": res.PosterPath, "backdropPath": res.BackdropPath,
			"overview": res.Overview, "voteAverage": res.VoteAverage, "voteCount": res.VoteCount,
			"popularity": res.Popularity, "genreIds": res.GenreIDs, "originalLanguage": res.OriginalLanguage,
			"originCountry": res.OriginCountry, "adult": res.Adult, "video": res.Video,
		}
		if mi, ok := related[res.ID]; ok {
			item["mediaInfo"] = mi
		}
		results = append(results, item)
	}

	return discoverResponse{Page: page.Page, Results: results, TotalPages: page.TotalPages, TotalResults: page.TotalResults}
}

func (s *Server) handleDiscoverMovies(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, err := tmdb.GetDiscoverMovies(tmdb.DiscoverOptions{
		Page: pageParam(r), Genre: q.Get("genre"), Studio: q.Get("studio"),
		DateGte: q.Get("primaryReleaseDateGte"), Keywords: q.Get("keywords"),
		WatchRegion: q.Get("watchRegion"), WatchProvide: q.Get("watchProviders"),
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve movies.")
		return
	}
	writeJSON(w, http.StatusOK, s.attachMediaInfo(r, "movie", page))
}

func (s *Server) handleDiscoverTv(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, err := tmdb.GetDiscoverTv(tmdb.DiscoverOptions{
		Page: pageParam(r), Genre: q.Get("genre"), Network: q.Get("network"),
		DateGte: q.Get("firstAirDateGte"), Keywords: q.Get("keywords"),
		WatchRegion: q.Get("watchRegion"), WatchProvide: q.Get("watchProviders"),
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve TV shows.")
		return
	}
	writeJSON(w, http.StatusOK, s.attachMediaInfo(r, "tv", page))
}

func (s *Server) handleDiscoverTrending(w http.ResponseWriter, r *http.Request) {
	page, err := tmdb.GetTrending(pageParam(r))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve trending titles.")
		return
	}
	writeJSON(w, http.StatusOK, s.attachMediaInfo(r, "", page))
}

// handleMovieDetails implements a trimmed GET /api/v1/movie/{id}: enough
// for the Request modal and (later) a movie detail page.
func (s *Server) handleMovieDetails(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid movie ID.")
		return
	}
	details, err := tmdb.GetMovieDetails(id)
	if err != nil {
		writeError(w, http.StatusNotFound, "Movie not found.")
		return
	}
	resp := map[string]any{
		"id": details.ID, "title": details.Title, "overview": details.Overview,
		"posterPath": details.PosterPath, "backdropPath": details.BackdropPath,
		"releaseDate": details.ReleaseDate, "runtime": details.Runtime, "voteAverage": details.VoteAverage,
		"mediaType": "movie",
	}
	if m, err := db.GetMediaByTmdb(r.Context(), s.DB, "movie", id); err == nil {
		resp["mediaInfo"] = m
	}
	writeJSON(w, http.StatusOK, resp)
}

// handleTvDetails implements a trimmed GET /api/v1/tv/{id}.
func (s *Server) handleTvDetails(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid TV show ID.")
		return
	}
	details, err := tmdb.GetTvDetails(id)
	if err != nil {
		writeError(w, http.StatusNotFound, "TV show not found.")
		return
	}
	resp := map[string]any{
		"id": details.ID, "name": details.Name, "overview": details.Overview,
		"posterPath": details.PosterPath, "backdropPath": details.BackdropPath,
		"firstAirDate": details.FirstAirDate, "voteAverage": details.VoteAverage, "seasons": details.Seasons,
		"mediaType": "tv",
	}
	if m, err := db.GetMediaByTmdb(r.Context(), s.DB, "tv", id); err == nil {
		resp["mediaInfo"] = m
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleGenreSlider(mediaType string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		items, err := tmdb.GetGenreSlider(mediaType)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Unable to retrieve genre slider.")
			return
		}
		writeJSON(w, http.StatusOK, items)
	}
}
