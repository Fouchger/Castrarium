// Command server is Castrarium's entrypoint: it connects to Postgres, runs
// migrations, and serves the API plus a reverse proxy to the Next.js
// frontend, all on a single port.
package main

import (
	"context"
	"net/http"
	"net/url"
	"os"

	"github.com/Fouchger/Castrarium/internal/applog"
	"github.com/Fouchger/Castrarium/internal/config"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/dockerctl"
	"github.com/Fouchger/Castrarium/internal/downloaders"
	"github.com/Fouchger/Castrarium/internal/httpapi"
	"github.com/Fouchger/Castrarium/internal/nextjs"
)

func main() {
	cfg := config.Load()
	ctx := context.Background()

	if err := applog.Init(httpapi.LogFilePath()); err != nil {
		// Not fatal: Settings > Logs just won't have history to show, but
		// the app itself still runs and still logs to stdout.
		applog.Warnf("Server", "applog: %v", err)
	}

	pool, err := db.Connect(ctx, cfg.PostgresDSN())
	if err != nil {
		applog.Fatalf("Database", "connection failed: %v", err)
	}
	defer pool.Close()

	if err := db.Migrate(ctx, pool); err != nil {
		applog.Fatalf("Database", "migration failed: %v", err)
	}

	if err := db.BootstrapDiscoverSliders(ctx, pool); err != nil {
		applog.Fatalf("Database", "discover slider bootstrap failed: %v", err)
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
			applog.Warnf("Docker Hub", "auto-login failed: %v", err)
		} else {
			applog.Infof("Docker Hub", "auto-login succeeded for %s", creds.Username)
		}
	}()

	const nextPort = "3000"
	nextURL := cfg.NextDevURL
	if nextURL == "" {
		// In the production image, the Next.js standalone build sits next to
		// this binary at /app/web; spawn it as a child process on nextPort.
		if cmd, err := nextjs.Start("/app/web", nextPort); err != nil {
			applog.Fatalf("Next.js", "failed to start frontend: %v", err)
		} else if cmd != nil {
			defer cmd.Process.Kill()
		}
		nextURL = "http://127.0.0.1:" + nextPort
	}
	parsedNextURL, err := url.Parse(nextURL)
	if err != nil {
		applog.Fatalf("Server", "invalid frontend URL %q: %v", nextURL, err)
	}

	handler := httpapi.New(pool, os.Getenv("API_KEY"), cfg.OMDbAPIKey, parsedNextURL)

	applog.Infof("Server", "Castrarium listening on :%s (frontend at %s)", cfg.Port, parsedNextURL)
	if err := http.ListenAndServe(":"+cfg.Port, handler); err != nil {
		applog.Fatalf("Server", "server stopped: %v", err)
	}
}
