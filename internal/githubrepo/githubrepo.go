// Package githubrepo checks GitHub for Castrarium's own latest commit, for
// Settings > Docker's update-available check. install.sh's default image
// tag tracks main's tip (see docker-compose.release.yml), not a per-release
// tag, so "is there an update" means "has main moved past the commit this
// binary was built from" (see internal/version), not a release comparison.
package githubrepo

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"
)

const (
	owner  = "Fouchger"
	repo   = "Castrarium"
	branch = "main"

	// cacheTTL keeps this well under GitHub's unauthenticated rate limit
	// (60 requests/hour per IP) regardless of how often clients poll
	// /api/v1/status.
	cacheTTL = 10 * time.Minute
)

var (
	mu       sync.Mutex
	cached   string
	cachedAt time.Time
)

// LatestCommitSHA returns main's current HEAD commit SHA on GitHub.
func LatestCommitSHA(ctx context.Context) (string, error) {
	mu.Lock()
	if cached != "" && time.Since(cachedAt) < cacheTTL {
		defer mu.Unlock()
		return cached, nil
	}
	mu.Unlock()

	url := fmt.Sprintf("https://api.github.com/repos/%s/%s/commits/%s", owner, repo, branch)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("github api returned status %d", resp.StatusCode)
	}

	var body struct {
		SHA string `json:"sha"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return "", err
	}

	mu.Lock()
	cached, cachedAt = body.SHA, time.Now()
	mu.Unlock()

	return body.SHA, nil
}
