// Package server builds the HTTP API and serves the UI.
package server

import (
	"context"
	"encoding/json"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"castrarium/internal/dockerctl"
	"castrarium/internal/modules"
	"castrarium/internal/musicbrainz"
	"castrarium/internal/store"
)

type Server struct {
	music   *libraryMusic
	deps    modules.Deps
	mux     *http.ServeMux
	handler http.Handler
}

// New wires routes and middleware. ui is the filesystem the web UI is served from.
func New(deps modules.Deps, mods []modules.Module, ui fs.FS, log *slog.Logger, opts Options) *Server {
	s := &Server{deps: deps, mux: http.NewServeMux()}
	s.mux.HandleFunc("GET /livez", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	s.mux.HandleFunc("GET /readyz", s.ready)
	s.mux.HandleFunc("GET /healthz", s.ready) // alias, used by the UI's System page
	api := newAuthAPI(deps.DB, deps.Redis, opts, log)
	imgDisk := newImageDisk(opts.ImageCacheDir, 1<<30)
	api.imgDisk = imgDisk
	if deps.DB != nil {
		if m, err := store.NewSettings(deps.DB).Main(context.Background()); err == nil {
			imgDisk.on.Store(m.CacheImages)
		}
	}
	api.loadNetwork(context.Background())
	api.routes(s.mux)
	da := &discoverAPI{db: deps.DB, tm: deps.TMDB, blobs: deps.Blobs, log: log, settings: store.NewSettings(deps.DB), coverDir: opts.CoverDir}
	api.onTags = da.startTagBlocklist
	api.scanner.SetDone(func() { da.syncRequests(context.Background()) })
	api.scanner.SetResolver(da.resolveScanTMDB)
	if deps.DB != nil {
		go da.tagBlocklistDaily()
		go da.watchlistLoop(api.users, api.openPlexToken, api.plexClientID, opts.PlexDiscoverURL)
		go da.importListLoop(api.users, api.openPlexToken, api.plexClientID, opts.PlexDiscoverURL)
	}
	if opts.MusicBrainz != nil {
		da.mb = opts.MusicBrainz
	} else {
		// CASTRARIUM_MUSICBRAINZ_URL points the app at a MusicBrainz mirror or a caching proxy (e.g. http://host:5000/ws/2).
		base := strings.TrimRight(strings.TrimSpace(os.Getenv("CASTRARIUM_MUSICBRAINZ_URL")), "/")
		if base != "" && !strings.HasPrefix(base, "http://") && !strings.HasPrefix(base, "https://") {
			log.Warn("CASTRARIUM_MUSICBRAINZ_URL ignored: it must start with http:// or https://")
			base = ""
		}
		da.mb = musicbrainz.New(base, Version)
	}
	if opts.CoverDir != "" {
		// Once at start-up: drop covers of the older layout (keyed by MusicBrainz id) and of albums that are gone.
		cctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		da.cleanCovers(cctx)
		cancel()
	}
	da.routes(s.mux)
	if deps.DB != nil && opts.SeedProfiles {
		sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		da.seedStockProfiles(sctx)
		cancel()
	}
	newLibraryMovies(da).routes(s.mux)
	newLibrarySeries(da).routes(s.mux)
	s.music = newLibraryMusic(da)
	s.music.routes(s.mux)
	newNamingAPI(da).routes(s.mux)
	da.importListRoutes(s.mux, api.users, api.openPlexToken, api.plexClientID, opts.PlexDiscoverURL)
	ctl := opts.Docker
	if ctl == nil {
		ctl = dockerctl.New(dockerctl.FromEnv(), nil)
	}
	ua := newUpdateAPI(store.NewSettings(deps.DB), log, opts)
	ua.routes(s.mux)
	newAboutAPI(deps.DB, opts, ua.current).routes(s.mux)
	newUpgradeAPI(deps.DB, ua, ctl, log, opts).routes(s.mux)
	if deps.DB != nil {
		rootFolderInUse = func(ctx context.Context, path string) (bool, error) {
			if used, err := da.movieLibraryUsesRootPath(ctx, path); used || err != nil {
				return used, err
			}
			if used, err := da.seriesLibraryUsesRootPath(ctx, path); used || err != nil {
				return used, err
			}
			return da.musicLibraryUsesRootPath(ctx, path)
		}
	}
	if deps.DB != nil && deps.TMDB != nil {
		// approved requests that are not in the movie library yet (made while this server was down)
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			da.ensureRequestedMovies(ctx)
			da.ensureRequestedSeries(ctx)
		}()
	}
	newFoldersAPI(deps.DB, ctl, log).routes(s.mux)
	newDownloadersAPI(store.NewSettings(deps.DB), opts.Secrets, ctl, log).routes(s.mux)
	ix := newIndexersAPI(deps.Redis, deps.DB, opts.Secrets, opts.Indexers, opts.Definitions, opts.Solver, log)
	dl := newDownloadsAPI(deps.DB, store.NewSettings(deps.DB), opts.Secrets, ix.client, log)
	ix.releases = dl
	ix.routes(s.mux)
	dl.routes(s.mux)
	newActivityAPI(dl).routes(s.mux)
	if deps.DB != nil {
		go dl.run(context.Background())
		go newDownloadImporter(dl, da).run(context.Background())
	}
	s.mux.HandleFunc("GET /api/v1/backdrops", backdropsHandler(deps.TMDB, deps.Blobs, log))
	s.mux.HandleFunc("GET /imageproxy/tmdb/t/p/{size}/{file}", imageProxyHandlerWith(tmdbImageBase, deps.Blobs, nil, log, imgDisk))
	s.mux.HandleFunc("GET /imageproxy/flags/{size}/{file}", flagProxyHandler(deps.Blobs, nil, log))
	s.mux.HandleFunc("GET /api/v1/modules", func(w http.ResponseWriter, _ *http.Request) {
		names := make([]string, 0, len(mods))
		for _, m := range mods {
			names = append(names, m.Name())
		}
		writeJSON(w, http.StatusOK, map[string]any{"modules": names})
	})
	for _, m := range mods {
		m.Routes(s.mux, "/api/v1/"+m.Name())
	}
	s.mux.Handle("GET /", staticHandler(ui))
	s.handler = chain(api.identify(s.mux), log)
	return s
}

func (s *Server) Handler() http.Handler { return s.handler }

// ready reports dependency status; 503 when Postgres or Redis is unreachable.
func (s *Server) ready(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	status, code := map[string]string{"postgres": "ok", "redis": "ok"}, http.StatusOK
	if err := s.deps.DB.Ping(ctx); err != nil {
		status["postgres"], code = "unavailable", http.StatusServiceUnavailable
	}
	if err := s.deps.Redis.Ping(ctx).Err(); err != nil {
		status["redis"], code = "unavailable", http.StatusServiceUnavailable
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, code, status)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
