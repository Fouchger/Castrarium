// Command server is Castrarium's entrypoint: it connects to Postgres, runs
// migrations, and serves the API plus a reverse proxy to the Next.js
// frontend, all on a single port.
package main

import (
	"context"
	"log"
	"net/http"
	"net/url"
	"os"
	"time"

	"github.com/Fouchger/Castrarium/internal/config"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/dockerctl"
	"github.com/Fouchger/Castrarium/internal/downloaders"
	"github.com/Fouchger/Castrarium/internal/httpapi"
	"github.com/Fouchger/Castrarium/internal/jobs"
	"github.com/Fouchger/Castrarium/internal/nextjs"
	"github.com/Fouchger/Castrarium/internal/plexsync"
	"github.com/Fouchger/Castrarium/internal/settingsapi"
)

// plexScanJobID is the Jobs table's one registered scheduled job for now
// (see internal/jobs) — a periodic re-run of the same library scan the
// Plex settings page can already trigger manually.
const plexScanJobID = "plex-library-scan"

// plexScanInterval is fixed for now; Settings > Jobs & Cache doesn't yet
// offer changing it (see internal/jobs.Job — no persisted schedule
// override exists), only triggering an immediate Run Now.
const plexScanInterval = 6 * time.Hour

func main() {
	cfg := config.Load()
	ctx := context.Background()

	pool, err := db.Connect(ctx, cfg.PostgresDSN())
	if err != nil {
		log.Fatalf("database connection failed: %v", err)
	}
	defer pool.Close()

	if err := db.Migrate(ctx, pool); err != nil {
		log.Fatalf("migration failed: %v", err)
	}

	if err := db.BootstrapDiscoverSliders(ctx, pool); err != nil {
		log.Fatalf("discover slider bootstrap failed: %v", err)
	}

	// Re-authenticate with Docker Hub on every startup: the docker CLI's own
	// credential store lives in this container's filesystem, which isn't
	// persisted across an image rebuild, so a saved login (see
	// internal/downloaders.DockerHubSettings) would otherwise silently stop
	// applying to image pulls after the next redeploy.
	go func() {
		creds, err := downloaders.GetDockerHubSettings()
		if err != nil || creds.Username == "" || creds.Password == "" {
			return
		}
		if err := dockerctl.Login(ctx, creds.Username, creds.Password); err != nil {
			log.Printf("docker hub auto-login failed: %v", err)
		} else {
			log.Printf("docker hub auto-login succeeded for %s", creds.Username)
		}
	}()

	jobs.Register(plexScanJobID, "Plex Library Scan", plexScanInterval, func(ctx context.Context) {
		owner, err := db.GetUserByID(ctx, pool, 1)
		if err != nil || owner.PlexToken == "" {
			return
		}
		settings, err := settingsapi.Get(ctx, pool)
		if err != nil || len(settings.Plex.Libraries) == 0 {
			return
		}
		if err := plexsync.Start(pool, owner.PlexToken, settings.Plex); err != nil {
			return
		}
		for plexsync.Get().Running {
			time.Sleep(2 * time.Second)
		}
	})
	jobs.StartAll(ctx)

	const nextPort = "3000"
	nextURL := cfg.NextDevURL
	if nextURL == "" {
		// In the production image, the Next.js standalone build sits next to
		// this binary at /app/web; spawn it as a child process on nextPort.
		if cmd, err := nextjs.Start("/app/web", nextPort); err != nil {
			log.Fatalf("failed to start Next.js frontend: %v", err)
		} else if cmd != nil {
			defer cmd.Process.Kill()
		}
		nextURL = "http://127.0.0.1:" + nextPort
	}
	parsedNextURL, err := url.Parse(nextURL)
	if err != nil {
		log.Fatalf("invalid frontend URL %q: %v", nextURL, err)
	}

	handler := httpapi.New(pool, os.Getenv("API_KEY"), cfg.OMDbAPIKey, parsedNextURL)

	log.Printf("Castrarium listening on :%s (frontend at %s)", cfg.Port, parsedNextURL)
	if err := http.ListenAndServe(":"+cfg.Port, handler); err != nil {
		log.Fatalf("server stopped: %v", err)
	}
}
