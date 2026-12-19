// Command castrarium is the single entrypoint for both the HTTP API and the
// background worker. The role it plays is chosen at startup with -role, so
// the same image can be scaled out as several worker containers alongside
// one (or more) API containers.
package main

import (
	"context"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/Fouchger/Castrarium/internal/api"
	"github.com/Fouchger/Castrarium/internal/config"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/queue"
	"github.com/Fouchger/Castrarium/internal/worker"
)

func main() {
	role := flag.String("role", "all", "which role to run: api, worker, or all")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load()
	if err != nil {
		slog.Error("loading config", "error", err)
		os.Exit(1)
	}

	pool, err := db.New(ctx, cfg.DatabaseURL)
	if err != nil {
		slog.Error("connecting to database", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	rdb := redis.NewClient(&redis.Options{Addr: cfg.RedisAddr})
	defer rdb.Close()

	switch *role {
	case "api":
		runAPI(ctx, cfg, pool, rdb)
	case "worker":
		runWorker(cfg, pool)
	case "all":
		errCh := make(chan error, 1)
		go func() { errCh <- runWorkerErr(cfg, pool) }()
		go runAPI(ctx, cfg, pool, rdb)
		if err := <-errCh; err != nil {
			slog.Error("worker stopped", "error", err)
			os.Exit(1)
		}
	default:
		slog.Error("unknown role", "role", *role)
		os.Exit(1)
	}
}

func runAPI(ctx context.Context, cfg config.Config, pool *pgxpool.Pool, rdb *redis.Client) {
	handler := api.New(pool, rdb)
	srv := &http.Server{Addr: cfg.HTTPAddr, Handler: handler}

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()

	slog.Info("api listening", "addr", cfg.HTTPAddr)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		slog.Error("api server failed", "error", err)
		os.Exit(1)
	}
}

func runWorker(cfg config.Config, pool *pgxpool.Pool) {
	if err := runWorkerErr(cfg, pool); err != nil {
		slog.Error("worker failed", "error", err)
		os.Exit(1)
	}
}

func runWorkerErr(cfg config.Config, pool *pgxpool.Pool) error {
	srv := queue.NewServer(cfg.RedisAddr, cfg.WorkerConcurrency)
	mux := worker.Mux(worker.Deps{DB: pool})
	slog.Info("worker started", "concurrency", cfg.WorkerConcurrency)
	return srv.Run(mux)
}
