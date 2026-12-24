package httpapi

import (
	"net/http"

	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/tmdb"
)

// dateOnly trims TMDB's full ISO datetime release dates (e.g.
// "1999-03-30T00:00:00.000Z") down to just the date, which is all the
// Calendar page's day grid needs to key events by.
func dateOnly(isoDate string) string {
	if len(isoDate) < 10 {
		return isoDate
	}
	return isoDate[:10]
}

// CalendarEvent is one dated row on the Movies dashboard's Calendar page —
// a monitored library movie's theatrical, digital, or physical release
// date, mirroring Radarr's own Calendar (which shows the same three event
// kinds per movie, pulled from the movie's metadata provider).
type CalendarEvent struct {
	MovieID int    `json:"movieId"`
	Title   string `json:"title"`
	Type    string `json:"type"` // 'theatrical' | 'digital' | 'physical'
	Date    string `json:"date"`
	HasFile bool   `json:"hasFile"`
}

// handleGetCalendar implements GET /api/v1/calendar: every monitored
// library movie's known release dates. Each movie's dates come from TMDB
// (already cached by internal/tmdb), not stored locally, so the calendar
// always reflects TMDB's latest data without a separate refresh step.
func (s *Server) handleGetCalendar(w http.ResponseWriter, r *http.Request) {
	movies, err := db.ListMovieLibrary(r.Context(), s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve the movie library.")
		return
	}

	events := []CalendarEvent{}
	for _, m := range movies {
		if !m.Monitored {
			continue
		}
		details, err := tmdb.GetMovieDetails(m.TmdbID)
		if err != nil {
			continue
		}
		if details.TheatricalDate != "" {
			events = append(events, CalendarEvent{MovieID: m.ID, Title: m.Title, Type: "theatrical", Date: dateOnly(details.TheatricalDate), HasFile: m.HasFile})
		}
		if details.DigitalDate != "" {
			events = append(events, CalendarEvent{MovieID: m.ID, Title: m.Title, Type: "digital", Date: dateOnly(details.DigitalDate), HasFile: m.HasFile})
		}
		if details.PhysicalDate != "" {
			events = append(events, CalendarEvent{MovieID: m.ID, Title: m.Title, Type: "physical", Date: dateOnly(details.PhysicalDate), HasFile: m.HasFile})
		}
	}
	writeJSON(w, http.StatusOK, events)
}
