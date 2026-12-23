package httpapi

import (
	"net/http"
	"strconv"

	"github.com/Fouchger/Castrarium/internal/tmdb"
	"github.com/go-chi/chi/v5"
)

// handleBackdrops implements GET /api/v1/backdrops, used by the login page's
// background slideshow.
func (s *Server) handleBackdrops(w http.ResponseWriter, r *http.Request) {
	backdrops, err := tmdb.GetTrendingBackdrops()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve backdrops.")
		return
	}
	writeJSON(w, http.StatusOK, backdrops)
}

// handleRegions implements GET /api/v1/regions, used by RegionSelector.
func (s *Server) handleRegions(w http.ResponseWriter, r *http.Request) {
	regions, err := tmdb.GetRegions()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve regions.")
		return
	}
	writeJSON(w, http.StatusOK, regions)
}

// handleLanguages implements GET /api/v1/languages, used by LanguageSelector.
func (s *Server) handleLanguages(w http.ResponseWriter, r *http.Request) {
	languages, err := tmdb.GetLanguages()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve languages.")
		return
	}
	writeJSON(w, http.StatusOK, languages)
}

// handleStudioByID implements GET /api/v1/studio/{id}, used by CompanySelector
// to resolve a default value's label.
func (s *Server) handleStudioByID(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid studio ID.")
		return
	}
	studio, err := tmdb.GetCompanyDetails(id)
	if err != nil {
		writeError(w, http.StatusNotFound, "Studio not found.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": studio.ID, "name": studio.Name, "logoPath": studio.LogoPath})
}

// handleKeywordByID implements GET /api/v1/keyword/{keywordId}, used by
// KeywordSelector to resolve a default value's label.
func (s *Server) handleKeywordByID(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "keywordId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid keyword ID.")
		return
	}
	keyword, err := tmdb.GetKeywordDetails(id)
	if err != nil {
		writeError(w, http.StatusNotFound, "Keyword not found.")
		return
	}
	writeJSON(w, http.StatusOK, keyword)
}

// handleSearchKeyword implements GET /api/v1/search/keyword, used by
// KeywordSelector's autocomplete.
func (s *Server) handleSearchKeyword(w http.ResponseWriter, r *http.Request) {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	results, err := tmdb.SearchKeyword(r.URL.Query().Get("query"), page)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve keyword search results.")
		return
	}
	writeJSON(w, http.StatusOK, results)
}

// handleSearchCompany implements GET /api/v1/search/company, used by
// CompanySelector's autocomplete.
func (s *Server) handleSearchCompany(w http.ResponseWriter, r *http.Request) {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	results, err := tmdb.SearchCompany(r.URL.Query().Get("query"), page)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve company search results.")
		return
	}
	writeJSON(w, http.StatusOK, results)
}

// handleWatchProviderRegions implements GET /api/v1/watchproviders/regions,
// used by WatchProviderSelector's region picker.
func (s *Server) handleWatchProviderRegions(w http.ResponseWriter, r *http.Request) {
	regions, err := tmdb.GetWatchProviderRegions()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve watch provider regions.")
		return
	}
	writeJSON(w, http.StatusOK, regions)
}

// handleMovieWatchProviders implements GET /api/v1/watchproviders/movies.
func (s *Server) handleMovieWatchProviders(w http.ResponseWriter, r *http.Request) {
	providers, err := tmdb.GetMovieWatchProviders(r.URL.Query().Get("watchRegion"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve movie watch providers.")
		return
	}
	writeJSON(w, http.StatusOK, providers)
}

// handleTvWatchProviders implements GET /api/v1/watchproviders/tv.
func (s *Server) handleTvWatchProviders(w http.ResponseWriter, r *http.Request) {
	providers, err := tmdb.GetTvWatchProviders(r.URL.Query().Get("watchRegion"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve TV watch providers.")
		return
	}
	writeJSON(w, http.StatusOK, providers)
}
