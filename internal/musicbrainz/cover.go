// Cover art comes from the Cover Art Archive (https://coverartarchive.org), MusicBrainz's sister project: free, no
// key. The server fetches a cover once and keeps it, so a visitor's browser never contacts it.
package musicbrainz

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"castrarium/internal/httpx"
)

// DefaultCoverBase is the public Cover Art Archive.
const DefaultCoverBase = "https://coverartarchive.org"

// CoverSizes are the thumbnail sizes the archive offers that the UI uses.
var CoverSizes = map[int]bool{250: true, 500: true}

const maxCoverBytes = 4 << 20

func (c *Client) coverClient() *http.Client {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.coverHC == nil {
		hc := httpx.New(20 * time.Second)
		base, _ := url.Parse(c.coverBase())
		hc.CheckRedirect = func(req *http.Request, via []*http.Request) error {
			// The archive redirects to a file on archive.org: follow that, and nothing else.
			h := req.URL.Hostname()
			if len(via) > 3 || (base != nil && h != base.Hostname() && !(req.URL.Scheme == "https" && (h == "archive.org" || strings.HasSuffix(h, ".archive.org")))) {
				return errors.New("musicbrainz: cover redirect not allowed")
			}
			return nil
		}
		c.coverHC = hc
	}
	return c.coverHC
}

func (c *Client) coverBase() string {
	if c.CoverBase != "" {
		return strings.TrimRight(c.CoverBase, "/")
	}
	return DefaultCoverBase
}

// Cover downloads the front cover of a release group at the given size and returns the image and its content type.
// ErrNotFound means the archive has no cover for it.
func (c *Client) Cover(ctx context.Context, mbid string, size int) ([]byte, string, error) {
	if !IsMBID(mbid) || !CoverSizes[size] {
		return nil, "", ErrNotFound
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("%s/release-group/%s/front-%d", c.coverBase(), mbid, size), nil)
	if err != nil {
		return nil, "", errors.New("musicbrainz: bad cover request")
	}
	req.Header.Set("User-Agent", c.ua)
	resp, err := c.coverClient().Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return nil, "", fmt.Errorf("cover request: %w", err)
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return nil, "", ErrNotFound
	case resp.StatusCode != http.StatusOK:
		return nil, "", fmt.Errorf("cover art archive: unexpected status %d", resp.StatusCode)
	}
	ct := resp.Header.Get("Content-Type")
	if ct != "image/jpeg" && ct != "image/png" && ct != "image/webp" && ct != "image/gif" {
		return nil, "", errors.New("cover art archive: not an image")
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxCoverBytes+1))
	if err != nil {
		return nil, "", err
	}
	if len(b) > maxCoverBytes {
		return nil, "", errors.New("cover art archive: image too large")
	}
	return b, ct, nil
}
