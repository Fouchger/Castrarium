// Package config loads runtime configuration from environment variables.
package config

import (
	"fmt"
	"os"
)

type Config struct {
	Addr        string
	DatabaseURL string
	RedisURL    string
	SolverURL   string // CASTRARIUM_SOLVER_URL: Locksmith, the Cloudflare solver sidecar (see internal/solver), part of the stack; empty means none
	LogLevel    string
	WebDir      string // optional: serve the UI from disk instead of the embedded copy
	TMDBAPIKey  string // TMDB API key; falls back to tmdb.TemporaryDefaultKey
	TrustProxy  bool   // believe X-Forwarded-For; only behind a proxy you control
	SecretKey   string // CASTRARIUM_SECRET_KEY: base64 of 32 bytes; otherwise a key file in ConfigDir is used
	ConfigDir   string // where the generated key file lives (the /config volume)
}

func Load() (Config, error) {
	c := Config{
		Addr:        get("CASTRARIUM_ADDR", ":6969"),
		DatabaseURL: os.Getenv("CASTRARIUM_DATABASE_URL"),
		RedisURL:    os.Getenv("CASTRARIUM_REDIS_URL"),
		SolverURL:   get("CASTRARIUM_SOLVER_URL", ""),
		LogLevel:    get("CASTRARIUM_LOG_LEVEL", "info"),
		WebDir:      os.Getenv("CASTRARIUM_WEB_DIR"),
		TMDBAPIKey:  os.Getenv("CASTRARIUM_TMDB_API_KEY"),
		TrustProxy:  os.Getenv("CASTRARIUM_TRUST_PROXY") == "true",
		SecretKey:   os.Getenv("CASTRARIUM_SECRET_KEY"),
		ConfigDir:   get("CASTRARIUM_CONFIG_DIR", "/config"),
	}
	if c.DatabaseURL == "" {
		return c, fmt.Errorf("CASTRARIUM_DATABASE_URL is required")
	}
	if c.RedisURL == "" {
		return c, fmt.Errorf("CASTRARIUM_REDIS_URL is required")
	}
	return c, nil
}

func get(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
