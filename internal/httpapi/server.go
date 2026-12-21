// Package httpapi wires up the Go HTTP API and proxies everything else to
// the Next.js frontend, so the whole app is served on one port.
package httpapi

import (
	"net/http"
	"net/http/httputil"
	"net/url"

	"github.com/Fouchger/Castrarium/internal/auth"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Server struct {
	DB        *pgxpool.Pool
	APIKey    string
	NextProxy *httputil.ReverseProxy
}

func New(pool *pgxpool.Pool, apiKey string, nextURL *url.URL) http.Handler {
	s := &Server{
		DB:        pool,
		APIKey:    apiKey,
		NextProxy: httputil.NewSingleHostReverseProxy(nextURL),
	}

	r := chi.NewRouter()
	r.Use(auth.WithUser(pool, apiKey))

	r.Route("/api/v1", func(r chi.Router) {
		r.Get("/settings/public", s.handlePublicSettings)
		r.Get("/backdrops", s.handleBackdrops)

		r.Route("/auth", func(r chi.Router) {
			r.Post("/local", s.handleLocalLogin)
			r.Post("/plex", s.handlePlexLogin)
			r.Post("/logout", s.handleLogout)
			r.With(auth.RequirePermission(0)).Get("/me", s.handleMe)
		})
	})

	// Everything that isn't /api/v1/* is a frontend route: hand it to Next.
	r.NotFound(s.proxyToNext)

	return r
}

func (s *Server) proxyToNext(w http.ResponseWriter, r *http.Request) {
	s.NextProxy.ServeHTTP(w, r)
}
