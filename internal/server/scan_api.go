package server

import (
	"context"
	"net/http"

	"castrarium/internal/auth"
	"castrarium/internal/jellyfin"
	"castrarium/internal/plex"
	"castrarium/internal/scan"
	"castrarium/internal/store"
)

// Library scan and Seerr-style library endpoints for Plex and Jellyfin/Emby.

func (a *authAPI) scanAPIRoutes(mux *http.ServeMux) {
	for _, p := range []string{"plex", "jellyfin"} {
		isPlex := p == "plex"
		mux.Handle("GET /api/v1/settings/"+p+"/sync", need(a.scanStatus, auth.ManageSettings))
		mux.Handle("POST /api/v1/settings/"+p+"/sync", need(func(w http.ResponseWriter, r *http.Request) { a.scanControl(w, r, isPlex) }, auth.ManageSettings))
		mux.Handle("PUT /api/v1/settings/"+p+"/library/{id}", need(func(w http.ResponseWriter, r *http.Request) { a.libraryEnable(w, r, isPlex) }, auth.ManageSettings))
		mux.Handle("POST /api/v1/settings/"+p+"/library/sync", need(func(w http.ResponseWriter, r *http.Request) { a.librarySync(w, r, isPlex) }, auth.ManageSettings))
	}
}

func (a *authAPI) scanStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, a.scanner.Status())
}

type plexSource struct{ pms *plex.PMS }

func (s plexSource) Items(ctx context.Context, lib scan.Library, start, size int) ([]scan.Item, int, error) {
	ts, total, err := s.pms.Items(ctx, lib.ID, start, size)
	out := make([]scan.Item, 0, len(ts))
	for _, t := range ts {
		out = append(out, scan.Item{ExternalID: t.ID, Title: t.Name, Year: t.Year, TMDB: t.TMDB, TVDB: t.TVDB, IMDB: t.IMDB, AddedAt: t.AddedAt})
	}
	if lib.Type == "show" && err == nil {
		fillSeasons(ctx, out, func(ctx context.Context, id string) ([]scan.Season, error) {
			ss, err := s.pms.Seasons(ctx, id)
			r := make([]scan.Season, len(ss))
			for i, x := range ss {
				r[i] = scan.Season{Number: x.Number, Episodes: x.Episodes}
			}
			return r, err
		})
	}
	return out, total, err
}

type jellyfinSource struct{ c *jellyfin.Client }

func (s jellyfinSource) Items(ctx context.Context, lib scan.Library, start, size int) ([]scan.Item, int, error) {
	ts, total, err := s.c.Items(ctx, lib.ID, lib.Type, start, size)
	out := make([]scan.Item, 0, len(ts))
	for _, t := range ts {
		out = append(out, scan.Item{ExternalID: t.ID, Title: t.Name, Year: t.Year, TMDB: t.TMDB, TVDB: t.TVDB, IMDB: t.IMDB, AddedAt: t.AddedAt})
	}
	if lib.Type == "show" && err == nil {
		fillSeasons(ctx, out, func(ctx context.Context, id string) ([]scan.Season, error) {
			ss, err := s.c.Seasons(ctx, id)
			r := make([]scan.Season, len(ss))
			for i, x := range ss {
				r[i] = scan.Season{Number: x.Number, Episodes: x.Episodes}
			}
			return r, err
		})
	}
	return out, total, err
}

func toScanLibs(in []store.JellyfinLibrary) []scan.Library {
	out := make([]scan.Library, 0, len(in))
	for _, l := range in {
		out = append(out, scan.Library{ID: l.ID, Name: l.Name, Type: l.Type, Enabled: l.Enabled})
	}
	return out
}

// scanControl starts or cancels a scan: {"start": true} or {"cancel": true}, as in Seerr.
func (a *authAPI) scanControl(w http.ResponseWriter, r *http.Request, isPlex bool) {
	var body struct {
		Start  bool `json:"start"`
		Cancel bool `json:"cancel"`
	}
	if !decode(w, r, &body) {
		return
	}
	switch {
	case body.Cancel:
		a.scanner.Cancel()
	case body.Start:
		if isPlex {
			pms, cfg, _, ok := a.plexClient(w, r)
			if !ok {
				return
			}
			a.scanner.Run("plex", plexSource{pms}, toScanLibs(cfg.Libraries))
		} else {
			c, jf, ok := a.apiClient(w, r)
			if !ok {
				return
			}
			a.scanner.Run("jellyfin", jellyfinSource{c}, toScanLibs(jf.Libraries))
		}
	}
	writeJSON(w, http.StatusOK, a.scanner.Status())
}

// libraryEnable turns one library on or off: PUT .../library/{id} {"enabled": bool}.
func (a *authAPI) libraryEnable(w http.ResponseWriter, r *http.Request, isPlex bool) {
	var body struct {
		Enabled bool `json:"enabled"`
	}
	if !decode(w, r, &body) {
		return
	}
	ctx, id := r.Context(), r.PathValue("id")
	var libs []store.JellyfinLibrary
	var save func() error
	if isPlex {
		cfg, err := a.settings.Plex(ctx)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "unable to read settings")
			return
		}
		libs, save = cfg.Libraries, func() error { cfg.Libraries = libs; return a.settings.SavePlex(ctx, cfg) }
	} else {
		jf, err := a.settings.Jellyfin(ctx)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "unable to read settings")
			return
		}
		libs, save = jf.Libraries, func() error { jf.Libraries = libs; return a.settings.SaveJellyfin(ctx, jf) }
	}
	for i := range libs {
		if libs[i].ID != id {
			continue
		}
		libs[i].Enabled = body.Enabled
		if err := save(); err != nil {
			writeErr(w, http.StatusInternalServerError, "unable to save")
			return
		}
		writeJSON(w, http.StatusOK, libs[i])
		return
	}
	writeErr(w, http.StatusNotFound, "Library does not exist.")
}

// librarySync re-reads the library list from the media server, keeping the enabled choices.
func (a *authAPI) librarySync(w http.ResponseWriter, r *http.Request, isPlex bool) {
	// the existing handlers already do exactly this for ?sync=true
	q := r.URL.Query()
	q.Set("sync", "true")
	r.URL.RawQuery = q.Encode()
	if isPlex {
		a.plexLibraries(w, r)
	} else {
		a.jellyfinLibraries(w, r)
	}
}
