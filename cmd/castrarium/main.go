package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"castrarium/internal/cache"
	"castrarium/internal/cardigann"
	"castrarium/internal/config"
	"castrarium/internal/db"
	"castrarium/internal/modules"
	"castrarium/internal/secrets"
	"castrarium/internal/server"
	"castrarium/internal/solver"
	"castrarium/internal/tmdb"
	"castrarium/web"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(healthcheck())
	}
	if len(os.Args) > 1 && os.Args[1] == "user" {
		os.Exit(runUser(os.Args[2:], os.Stdin, os.Stdout))
	}
	if len(os.Args) > 1 && os.Args[1] == "upgrade-helper" {
		os.Exit(runUpgradeHelper())
	}
	boot := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(boot); err != nil {
		boot.Error("fatal", "err", err)
		os.Exit(1)
	}
}

// healthcheck is used by the container HEALTHCHECK (the image has no curl).
func healthcheck() int {
	addr := os.Getenv("CASTRARIUM_ADDR")
	if addr == "" {
		addr = ":6969"
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return 1
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	c := &http.Client{Timeout: 3 * time.Second}
	resp, err := c.Get("http://" + net.JoinHostPort(host, port) + "/livez")
	if err != nil {
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}

func newLogger(level string) *slog.Logger {
	var lv slog.Level
	if err := lv.UnmarshalText([]byte(strings.ToUpper(level))); err != nil {
		lv = slog.LevelInfo
	}
	return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: lv}))
}

func run(boot *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	log := newLogger(cfg.LogLevel)
	slog.SetDefault(log)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("postgres: %w", err)
	}
	defer pool.Close()
	if err := db.Migrate(ctx, pool); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	rdb, err := cache.Open(ctx, cfg.RedisURL)
	if err != nil {
		return fmt.Errorf("redis: %w", err)
	}
	defer rdb.Close()

	tmdbKey := cfg.TMDBAPIKey
	if tmdbKey == "" {
		tmdbKey = tmdb.TemporaryDefaultKey
		log.Warn("using the temporary shared TMDB key; set CASTRARIUM_TMDB_API_KEY to your own")
	}
	box, err := secrets.Load(cfg.SecretKey, filepath.Join(cfg.ConfigDir, "secret.key"))
	if err != nil {
		return fmt.Errorf("secrets: %w", err)
	}
	defs := cardigann.Builtin()
	defs.LoadDir(filepath.Join(cfg.ConfigDir, "definitions")) // the user's own definitions
	blobs := cache.NewCounted(cache.NewBlobs(rdb), []cache.Group{
		{ID: "tmdb", Name: "TMDB API", Prefix: "tmdb:"},
		{ID: "ratings", Name: "Ratings", Prefix: "ratings:"},
		{ID: "images", Name: "Poster and backdrop images", Prefix: "img:tmdb:"},
		{ID: "flags", Name: "Flag images", Prefix: "img:flag:"},
	})
	deps := modules.Deps{DB: pool, Redis: rdb, Blobs: blobs, TMDB: tmdb.New(tmdbKey, "")}
	mods := modules.Build(deps)
	var wg sync.WaitGroup
	for _, m := range mods {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := m.Start(ctx); err != nil && !errors.Is(err, context.Canceled) {
				log.Error("module stopped", "module", m.Name(), "err", err)
			}
		}()
	}

	var ui fs.FS = web.Static()
	if cfg.WebDir != "" {
		ui = os.DirFS(cfg.WebDir) // serve the UI from disk: edit files, no rebuild
		log.Info("serving UI from disk", "dir", cfg.WebDir)
	}

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           server.New(deps, mods, ui, log, server.Options{TrustProxy: cfg.TrustProxy, Secrets: box, Definitions: defs, Solver: solver.Configured(cfg.SolverURL), ConfigDir: cfg.ConfigDir, CoverDir: filepath.Join(cfg.ConfigDir, "covers"), ImageCacheDir: filepath.Join(cfg.ConfigDir, "cache", "images"), UpdateURL: os.Getenv("CASTRARIUM_UPDATE_URL"), UpdateCheckOff: updateCheckOff(os.Getenv("CASTRARIUM_UPDATE_CHECK")), SeedProfiles: true, Caches: blobs}).Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 20,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelWarn),
	}

	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.ListenAndServe() }()
	log.Info("listening", "addr", cfg.Addr, "modules", len(mods))

	select {
	case err := <-serveErr:
		stop()
		wg.Wait()
		return err
	case <-ctx.Done():
	}

	log.Info("shutting down")
	sctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := srv.Shutdown(sctx); err != nil {
		log.Error("shutdown", "err", err)
		_ = srv.Close()
	}
	wg.Wait()
	if err := <-serveErr; err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	log.Info("stopped")
	return nil
}

// updateCheckOff reads CASTRARIUM_UPDATE_CHECK: false, 0, no or off turn the "upgrade available" notice off.
func updateCheckOff(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "false", "0", "no", "off":
		return true
	}
	return false
}
