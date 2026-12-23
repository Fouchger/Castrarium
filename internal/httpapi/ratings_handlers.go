package httpapi

import (
	"net/http"
	"strconv"

	"github.com/Fouchger/Castrarium/internal/ratings"
	"github.com/Fouchger/Castrarium/internal/tmdb"
	"github.com/go-chi/chi/v5"
)

// ratingsCombined mirrors upstream's RatingResponse ({ rt, imdb }), served at
// GET /api/v1/movie|tv/{id}/ratingscombined.
type ratingsCombined struct {
	RT   *rtRatingJSON   `json:"rt,omitempty"`
	IMDb *imdbRatingJSON `json:"imdb,omitempty"`
}

type rtRatingJSON struct {
	Title          string `json:"title"`
	URL            string `json:"url"`
	CriticsRating  string `json:"criticsRating"`
	CriticsScore   int    `json:"criticsScore"`
	AudienceRating string `json:"audienceRating,omitempty"`
	AudienceScore  int    `json:"audienceScore,omitempty"`
	Year           int    `json:"year"`
}

type imdbRatingJSON struct {
	Title             string  `json:"title"`
	URL               string  `json:"url"`
	CriticsScore      float64 `json:"criticsScore"`
	CriticsScoreCount int     `json:"criticsScoreCount"`
}

func yearFromDate(date string) int {
	if len(date) < 4 {
		return 0
	}
	y, err := strconv.Atoi(date[:4])
	if err != nil {
		return 0
	}
	return y
}

func (s *Server) fetchCombinedRatings(mediaType, title, imdbID string, year int) ratingsCombined {
	var out ratingsCombined
	rtCh := make(chan *ratings.RTRating, 1)
	imdbCh := make(chan *ratings.IMDbRating, 1)

	go func() {
		var r *ratings.RTRating
		var err error
		if mediaType == "tv" {
			r, err = ratings.GetTVRatings(title, year)
		} else {
			r, err = ratings.GetMovieRatings(title, year)
		}
		if err != nil {
			r = nil
		}
		rtCh <- r
	}()
	go func() {
		r, err := ratings.GetIMDbRating(s.OMDbAPIKey, imdbID)
		if err != nil {
			r = nil
		}
		imdbCh <- r
	}()

	if rt := <-rtCh; rt != nil {
		out.RT = &rtRatingJSON{
			Title: rt.Title, URL: rt.URL, CriticsRating: rt.CriticsRating, CriticsScore: rt.CriticsScore,
			AudienceRating: rt.AudienceRating, AudienceScore: rt.AudienceScore, Year: rt.Year,
		}
	}
	if imdb := <-imdbCh; imdb != nil {
		out.IMDb = &imdbRatingJSON{
			Title: title, URL: imdb.URL, CriticsScore: imdb.Score, CriticsScoreCount: imdb.VoteCount,
		}
	}
	return out
}

func (s *Server) handleMovieRatingsCombined(w http.ResponseWriter, r *http.Request) {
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
	writeJSON(w, http.StatusOK, s.fetchCombinedRatings("movie", details.Title, details.ImdbID, yearFromDate(details.ReleaseDate)))
}

func (s *Server) handleTvRatingsCombined(w http.ResponseWriter, r *http.Request) {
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
	writeJSON(w, http.StatusOK, s.fetchCombinedRatings("tv", details.Name, details.ImdbID, yearFromDate(details.FirstAirDate)))
}
