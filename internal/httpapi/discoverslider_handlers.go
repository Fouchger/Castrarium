package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/go-chi/chi/v5"
)

// handleListDiscoverSliders implements GET /api/v1/settings/discover: any
// logged-in user can read the slider list, since the Discover page itself
// (not just the admin editor) uses it to decide what to render.
func (s *Server) handleListDiscoverSliders(w http.ResponseWriter, r *http.Request) {
	sliders, err := db.ListDiscoverSliders(r.Context(), s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve discover sliders.")
		return
	}
	if sliders == nil {
		sliders = []models.DiscoverSlider{}
	}
	writeJSON(w, http.StatusOK, sliders)
}

// handleSaveDiscoverSliders implements POST /api/v1/settings/discover.
func (s *Server) handleSaveDiscoverSliders(w http.ResponseWriter, r *http.Request) {
	var sliders []models.DiscoverSlider
	if err := json.NewDecoder(r.Body).Decode(&sliders); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request body.")
		return
	}
	if err := db.SaveDiscoverSliders(r.Context(), s.DB, sliders); err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to save discover sliders.")
		return
	}
	writeJSON(w, http.StatusOK, sliders)
}

type addDiscoverSliderBody struct {
	Type  int     `json:"type"`
	Title *string `json:"title"`
	Data  *string `json:"data"`
}

// handleAddDiscoverSlider implements POST /api/v1/settings/discover/add.
func (s *Server) handleAddDiscoverSlider(w http.ResponseWriter, r *http.Request) {
	var body addDiscoverSliderBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request body.")
		return
	}
	slider, err := db.AddDiscoverSlider(r.Context(), s.DB, body.Type, body.Title, body.Data)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to create discover slider.")
		return
	}
	writeJSON(w, http.StatusOK, slider)
}

// handleResetDiscoverSliders implements GET /api/v1/settings/discover/reset.
func (s *Server) handleResetDiscoverSliders(w http.ResponseWriter, r *http.Request) {
	if err := db.ResetDiscoverSliders(r.Context(), s.DB); err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to reset discover sliders.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleUpdateDiscoverSlider implements PUT /api/v1/settings/discover/{sliderId}.
func (s *Server) handleUpdateDiscoverSlider(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "sliderId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid slider ID.")
		return
	}
	var body addDiscoverSliderBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request body.")
		return
	}
	slider, err := db.UpdateDiscoverSlider(r.Context(), s.DB, id, body.Type, body.Title, body.Data)
	if err != nil {
		if errors.Is(err, db.ErrSliderNotEditable) {
			writeError(w, http.StatusNotFound, "Slider not found or cannot be updated.")
			return
		}
		writeError(w, http.StatusInternalServerError, "Unable to update discover slider.")
		return
	}
	writeJSON(w, http.StatusOK, slider)
}

// handleDeleteDiscoverSlider implements DELETE /api/v1/settings/discover/{sliderId}.
func (s *Server) handleDeleteDiscoverSlider(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "sliderId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid slider ID.")
		return
	}
	if err := db.DeleteDiscoverSlider(r.Context(), s.DB, id); err != nil {
		if errors.Is(err, db.ErrSliderNotEditable) {
			writeError(w, http.StatusNotFound, "Slider not found or cannot be deleted.")
			return
		}
		writeError(w, http.StatusInternalServerError, "Unable to delete discover slider.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
