// Package githubrepo checks GitHub for Castrarium's own latest commit, for
// Settings > Docker's update-available check, and lists its releases, for
// Settings > About. install.sh's default image tag tracks main's tip (see
// docker-compose.release.yml), not a per-release tag, so "is there an
// update" means "has main moved past the commit this binary was built
// from" (see internal/version), not a release comparison.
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
	// /api/v1/status or /api/v1/settings/about.
	cacheTTL = 10 * time.Minute
)

var (
	mu          sync.Mutex
	cached      string
	cachedAt    time.Time
	cachedRel   []Release
	cachedRelAt time.Time
)

// Release is one GitHub release, for Settings > About.
type Release struct {
	TagName     string    `json:"tagName"`
	Name        string    `json:"name"`
	URL         string    `json:"url"`
	PublishedAt time.Time `json:"publishedAt"`
	Prerelease  bool      `json:"prerelease"`
}

func newRequest(ctx context.Context, url string) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	return req, nil
}

// LatestCommitSHA returns main's current HEAD commit SHA on GitHub.
func LatestCommitSHA(ctx context.Context) (string, error) {
	mu.Lock()
	if cached != "" && time.Since(cachedAt) < cacheTTL {
		defer mu.Unlock()
		return cached, nil
	}
	mu.Unlock()

	url := fmt.Sprintf("https://api.github.com/repos/%s/%s/commits/%s", owner, repo, branch)
	req, err := newRequest(ctx, url)
	if err != nil {
		return "", err
	}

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

// Releases returns this repo's GitHub releases, newest first (as GitHub's
// own API already orders them), for Settings > About.
func Releases(ctx context.Context) ([]Release, error) {
	mu.Lock()
	if cachedRel != nil && time.Since(cachedRelAt) < cacheTTL {
		defer mu.Unlock()
		return cachedRel, nil
	}
	mu.Unlock()

	url := fmt.Sprintf("https://api.github.com/repos/%s/%s/releases?per_page=20", owner, repo)
	req, err := newRequest(ctx, url)
	if err != nil {
		return nil, err
	}

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("github api returned status %d", resp.StatusCode)
	}

	var body []struct {
		TagName     string    `json:"tag_name"`
		Name        string    `json:"name"`
		HTMLURL     string    `json:"html_url"`
		PublishedAt time.Time `json:"published_at"`
		Prerelease  bool      `json:"prerelease"`
		Draft       bool      `json:"draft"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, err
	}

	releases := make([]Release, 0, len(body))
	for _, r := range body {
		if r.Draft {
			continue
		}
		name := r.Name
		if name == "" {
			name = r.TagName
		}
		releases = append(releases, Release{
			TagName:     r.TagName,
			Name:        name,
			URL:         r.HTMLURL,
			PublishedAt: r.PublishedAt,
			Prerelease:  r.Prerelease,
		})
	}

	mu.Lock()
	cachedRel, cachedRelAt = releases, time.Now()
	mu.Unlock()

	return releases, nil
}
