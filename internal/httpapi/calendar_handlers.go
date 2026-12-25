package httpapi

import (
	"fmt"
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

// CalendarEvent is one dated row on the Calendar page — either a monitored
// library movie's theatrical/digital/physical release date (mirroring
// Radarr's own Calendar) or a monitored series episode's air date
// (mirroring Sonarr's), shown on the one shared month grid since
// Castrarium merges both apps' libraries into a single UI.
type CalendarEvent struct {
	MovieID   int    `json:"movieId,omitempty"`
	EpisodeID int    `json:"episodeId,omitempty"`
	Title     string `json:"title"`
	Type      string `json:"type"` // 'theatrical' | 'digital' | 'physical' | 'episode'
	Date      string `json:"date"`
	HasFile   bool   `json:"hasFile"`
}

// handleGetCalendar implements GET /api/v1/calendar: every monitored
// library movie's known release dates, plus every monitored series'
// episode air dates. Movie dates come from TMDB (already cached by
// internal/tmdb) on every request, so they always reflect TMDB's latest
// data without a separate refresh step; episode dates instead come from
// the locally synced episode table (see db.ListEpisodesForCalendar) since
// episodes already need to exist there for Wanted/Missing (issue #251) --
// re-querying TMDB per season on every calendar view would be wasteful.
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

	episodes, err := db.ListEpisodesForCalendar(r.Context(), s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve series episodes.")
		return
	}
	for _, e := range episodes {
		title := fmt.Sprintf("%s - S%02dE%02d", e.SeriesTitle, e.SeasonNumber, e.EpisodeNumber)
		if e.Title != "" {
			title = fmt.Sprintf("%s - %s", title, e.Title)
		}
		events = append(events, CalendarEvent{EpisodeID: e.ID, Title: title, Type: "episode", Date: e.AirDate, HasFile: e.HasFile})
	}

	writeJSON(w, http.StatusOK, events)
}
