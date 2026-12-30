// Package modules defines the plug-in contract every Castrarium feature
// (indexers, movies, tv, music, requests, subtitles, automation, solver)
// implements, so the core can wire them uniformly.
package modules

import (
	"context"
	"net/http"

	"castrarium/internal/cache"
	"castrarium/internal/tmdb"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

// Deps are the shared services handed to every module.
type Deps struct {
	DB    *pgxpool.Pool
	Redis *redis.Client
	Blobs cache.Blobs
	TMDB  *tmdb.Client
}

type Module interface {
	Name() string
	// Routes registers the module's HTTP handlers under /api/v1/<name>/.
	Routes(mux *http.ServeMux, prefix string)
	// Start runs background work until ctx is cancelled.
	Start(ctx context.Context) error
}

type Factory func(Deps) Module

var registry []Factory

func Register(f Factory) { registry = append(registry, f) }

func Build(d Deps) []Module {
	out := make([]Module, 0, len(registry))
	for _, f := range registry {
		out = append(out, f(d))
	}
	return out
}
