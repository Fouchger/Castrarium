package httpapi

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/Fouchger/Castrarium/internal/auth"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/go-chi/chi/v5"
)

type createRequestBody struct {
	MediaType string `json:"mediaType"`
	MediaID   int    `json:"mediaId"` // tmdbId, mirroring Seerr's RequestBody
	Seasons   []int  `json:"seasons"`
}

// handleCreateRequest implements POST /api/v1/request, mirroring Seerr's
// requestRoutes.post('/', ...): any user with REQUEST (or the movie/tv
// specific variant) can file a request, which starts out PENDING.
func (s *Server) handleCreateRequest(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "Please sign in.")
		return
	}

	var body createRequestBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.MediaID == 0 ||
		(body.MediaType != "movie" && body.MediaType != "tv") {
		writeError(w, http.StatusBadRequest, "You must provide a valid media type and ID.")
		return
	}

	required := models.PermissionRequestMovie
	if body.MediaType == "tv" {
		required = models.PermissionRequestTv
	}
	if !user.HasPermission(models.PermissionRequest) && !user.HasPermission(required) {
		writeError(w, http.StatusForbidden, "You do not have permission to make this request.")
		return
	}

	req, err := db.CreateRequest(r.Context(), s.DB, body.MediaType, body.MediaID, body.Seasons, user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Something went wrong while creating the request.")
		return
	}
	writeJSON(w, http.StatusCreated, req)
}

// handleRequestCount implements GET /api/v1/request/count, used by the
// sidebar's pending-requests badge.
func (s *Server) handleRequestCount(w http.ResponseWriter, r *http.Request) {
	_, pending, err := db.ListRequests(r.Context(), s.DB, "pending", 0, 1)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve request count.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"pending": pending})
}

type requestResultsResponse struct {
	PageInfo struct {
		Pages   int `json:"pages"`
		Page    int `json:"page"`
		Results int `json:"results"`
	} `json:"pageInfo"`
	Results       []models.MediaRequest `json:"results"`
	ServiceErrors any                   `json:"serviceErrors,omitempty"`
}

// handleListRequests implements GET /api/v1/request, mirroring Seerr's
// requestRoutes.get('/', ...).
func (s *Server) handleListRequests(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	take, _ := strconv.Atoi(q.Get("take"))
	if take < 1 {
		take = 10
	}
	skip, _ := strconv.Atoi(q.Get("skip"))

	requests, total, err := db.ListRequests(r.Context(), s.DB, q.Get("filter"), skip, take)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve requests.")
		return
	}
	if requests == nil {
		requests = []models.MediaRequest{}
	}

	var resp requestResultsResponse
	resp.Results = requests
	resp.PageInfo.Results = total
	resp.PageInfo.Page = skip/take + 1
	if take > 0 {
		resp.PageInfo.Pages = (total + take - 1) / take
	}
	writeJSON(w, http.StatusOK, resp)
}

type mediaResultsResponse struct {
	PageInfo struct {
		Pages   int `json:"pages"`
		Page    int `json:"page"`
		Results int `json:"results"`
	} `json:"pageInfo"`
	Results []models.Media `json:"results"`
}

// handleListMedia implements GET /api/v1/media, mirroring Seerr's
// mediaRoutes.get('/'), used by the Discover page's Recently Added slider.
func (s *Server) handleListMedia(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	take, _ := strconv.Atoi(q.Get("take"))
	if take < 1 {
		take = 20
	}
	skip, _ := strconv.Atoi(q.Get("skip"))

	media, total, err := db.ListMedia(r.Context(), s.DB, q.Get("filter"), q.Get("sort"), skip, take)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve media.")
		return
	}
	if media == nil {
		media = []models.Media{}
	}

	var resp mediaResultsResponse
	resp.Results = media
	resp.PageInfo.Results = total
	resp.PageInfo.Page = skip/take + 1
	if take > 0 {
		resp.PageInfo.Pages = (total + take - 1) / take
	}
	writeJSON(w, http.StatusOK, resp)
}

// handleUpdateRequestStatus implements POST /api/v1/request/{id}/{approve,decline},
// mirroring Seerr's requestRoutes.post('/:requestId/approve'|'/decline').
func (s *Server) handleUpdateRequestStatus(status int) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, ok := auth.UserFromContext(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "Please sign in.")
			return
		}
		if !user.HasPermission(models.PermissionManageRequests) {
			writeError(w, http.StatusForbidden, "You do not have permission to manage requests.")
			return
		}

		id, err := strconv.Atoi(chi.URLParam(r, "requestId"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "Invalid request ID.")
			return
		}

		req, err := db.UpdateRequestStatus(r.Context(), s.DB, id, status, user.ID)
		if err != nil {
			if err == db.ErrNotFound {
				writeError(w, http.StatusNotFound, "Request not found.")
				return
			}
			writeError(w, http.StatusInternalServerError, "Unable to update request.")
			return
		}
		writeJSON(w, http.StatusOK, req)
	}
}
