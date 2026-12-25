// Package config loads runtime configuration from the environment.
package config

import (
	"fmt"
	"os"
)

type Config struct {
	Port       string
	DBHost     string
	DBPort     string
	DBUser     string
	DBPass     string
	DBName     string
	DBSSLMode  string
	NextDevURL string // when set, proxy to an already-running `next dev` instead of spawning Next
	OMDbAPIKey string // optional: enables the IMDb rating badge via omdbapi.com
	RedisAddr  string // internal/jobqueue's asynq client/server, host:port
}

func Load() Config {
	return Config{
		Port:       getEnv("PORT", "5055"),
		DBHost:     getEnv("DB_HOST", "localhost"),
		DBPort:     getEnv("DB_PORT", "5432"),
		DBUser:     getEnv("DB_USER", "castrarium"),
		DBPass:     getEnv("DB_PASS", "castrarium"),
		DBName:     getEnv("DB_NAME", "castrarium"),
		DBSSLMode:  getEnv("DB_SSL_MODE", "disable"),
		NextDevURL: os.Getenv("NEXT_DEV_URL"),
		OMDbAPIKey: os.Getenv("OMDB_API_KEY"),
		RedisAddr:  getEnv("REDIS_ADDR", "localhost:6379"),
	}
}

func (c Config) PostgresDSN() string {
	return fmt.Sprintf(
		"host=%s port=%s user=%s password=%s dbname=%s sslmode=%s",
		c.DBHost, c.DBPort, c.DBUser, c.DBPass, c.DBName, c.DBSSLMode,
	)
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
