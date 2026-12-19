// Package config loads Castrarium's runtime configuration from environment variables.
package config

import (
	"fmt"
	"os"
	"strconv"
)

// Config holds everything the API and worker processes need to connect to
// their dependencies. All fields are sourced from environment variables so
// the same binary runs identically in Docker, Compose, or bare metal.
type Config struct {
	Env               string
	HTTPAddr          string
	DatabaseURL       string
	RedisAddr         string
	WorkerConcurrency int
}

// Load reads Config from the environment, applying sane local-dev defaults
// for anything not set.
func Load() (Config, error) {
	cfg := Config{
		Env:         getEnv("CASTRARIUM_ENV", "development"),
		HTTPAddr:    getEnv("HTTP_ADDR", ":8080"),
		DatabaseURL: getEnv("DATABASE_URL", "postgres://castrarium:castrarium@localhost:5432/castrarium?sslmode=disable"),
		RedisAddr:   getEnv("REDIS_ADDR", "localhost:6379"),
	}

	concurrency, err := strconv.Atoi(getEnv("WORKER_CONCURRENCY", "10"))
	if err != nil {
		return Config{}, fmt.Errorf("parsing WORKER_CONCURRENCY: %w", err)
	}
	cfg.WorkerConcurrency = concurrency

	return cfg, nil
}

func getEnv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}
