package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"time"

	"castrarium/internal/upgrade"
)

type execRunner struct{}

func (execRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	return exec.CommandContext(ctx, name, args...).CombinedOutput()
}

// runUpgradeHelper is "castrarium upgrade-helper": the container the Upgrade button starts. It does the steps of
// release/upgrade.sh (see internal/upgrade) and leaves the outcome in backups/upgrade-status.json. Everything it
// needs comes from the environment the app gave it; there is no argument that names a version.
func runUpgradeHelper() int {
	env := func(k string) string { return os.Getenv("CASTRARIUM_UPGRADE_" + k) }
	size, _ := strconv.ParseInt(env("DB_SIZE"), 10, 64)
	url := os.Getenv("CASTRARIUM_UPDATE_URL")
	if url == "" {
		url = "https://raw.githubusercontent.com/Fouchger/Castrarium/main/RELEASE"
	}
	wait := 180 * time.Second
	if n, err := strconv.Atoi(env("WAIT")); err == nil && n > 0 {
		wait = time.Duration(n) * time.Second
	}
	e := upgrade.Env{Workspace: "/workspace", HostDir: os.Getenv("CASTRARIUM_HOST_DIR"), Project: os.Getenv("COMPOSE_PROJECT_NAME"), ReleaseURL: url,
		From: env("FROM"), By: env("BY"), Helper: env("HELPER"), DBHost: env("DB_HOST"), DBUser: env("DB_USER"), DBName: env("DB_NAME"), DBPassword: env("DB_PASSWORD"),
		DBSize: size, NoPull: env("NO_PULL") == "1", Wait: wait, Free: upgrade.FreeSpace}
	client := &http.Client{Timeout: 15 * time.Second}
	fetch := func(ctx context.Context, u string) ([]byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", "Castrarium/"+e.From)
		resp, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("status %d", resp.StatusCode)
		}
		return io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	}
	st := upgrade.Execute(context.Background(), e, execRunner{}, fetch)
	fmt.Println(st.State + ": " + st.Message)
	if st.State == "done" {
		return 0
	}
	return 1
}
