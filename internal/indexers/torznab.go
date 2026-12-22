// Package indexers implements a generic Torznab/Newznab client: the
// standard protocol upstream Prowlarr itself uses for the large majority of
// indexers (anything that isn't a bespoke HTML-scraping "Cardigann"
// definition). Supporting it generically, rather than one client per
// tracker, is how this module can work with any Torznab-compatible indexer
// — including an upstream Prowlarr or Jackett instance used as an
// aggregator — without needing a per-site implementation.
package indexers

import (
	"context"
	"encoding/xml"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Target describes enough of an indexer row to query it; kept separate from
// db.Indexer so this package has no dependency on the db package.
type Target struct {
	BaseURL    string
	APIPath    string
	APIKey     string
	Categories []int
}

type capsResponse struct {
	XMLName xml.Name `xml:"caps"`
	Server  struct {
		Title string `xml:"title,attr"`
	} `xml:"server"`
}

type rssResponse struct {
	XMLName xml.Name `xml:"rss"`
	Channel struct {
		Items []rssItem `xml:"item"`
	} `xml:"channel"`
}

type rssItem struct {
	Title   string `xml:"title"`
	Link    string `xml:"link"`
	GUID    string `xml:"guid"`
	PubDate string `xml:"pubDate"`
	Size    int64  `xml:"size"`
	Attrs   []struct {
		Name  string `xml:"name,attr"`
		Value string `xml:"value,attr"`
	} `xml:"attr"`
}

// Release is one search result, trimmed to what the Search/History UI shows.
type Release struct {
	Title       string    `json:"title"`
	DownloadURL string    `json:"downloadUrl"`
	Size        int64     `json:"size"`
	PublishDate time.Time `json:"publishDate"`
}

func (t Target) endpoint() (*url.URL, error) {
	u, err := url.Parse(strings.TrimRight(t.BaseURL, "/") + "/" + strings.TrimLeft(t.APIPath, "/"))
	if err != nil {
		return nil, fmt.Errorf("invalid indexer URL: %w", err)
	}
	return u, nil
}

var httpClient = &http.Client{Timeout: 20 * time.Second}

// TestCaps calls the indexer's `t=caps` endpoint to confirm it's reachable
// and speaks Torznab/Newznab, mirroring Prowlarr's "Test" button.
func TestCaps(ctx context.Context, t Target) error {
	u, err := t.endpoint()
	if err != nil {
		return err
	}
	q := u.Query()
	q.Set("t", "caps")
	if t.APIKey != "" {
		q.Set("apikey", t.APIKey)
	}
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return err
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("indexer unreachable: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("indexer returned HTTP %d", resp.StatusCode)
	}
	var caps capsResponse
	if err := xml.NewDecoder(resp.Body).Decode(&caps); err != nil {
		return fmt.Errorf("unexpected response from indexer: %w", err)
	}
	return nil
}

// Search issues a `t=search` query against the indexer and returns its
// parsed results, mirroring Prowlarr's manual Search page.
func Search(ctx context.Context, t Target, query string, categories []int) ([]Release, error) {
	u, err := t.endpoint()
	if err != nil {
		return nil, err
	}
	q := u.Query()
	q.Set("t", "search")
	if query != "" {
		q.Set("q", query)
	}
	if t.APIKey != "" {
		q.Set("apikey", t.APIKey)
	}
	cats := categories
	if len(cats) == 0 {
		cats = t.Categories
	}
	if len(cats) > 0 {
		strs := make([]string, len(cats))
		for i, c := range cats {
			strs[i] = strconv.Itoa(c)
		}
		q.Set("cat", strings.Join(strs, ","))
	}
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("indexer unreachable: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("indexer returned HTTP %d", resp.StatusCode)
	}

	var rss rssResponse
	if err := xml.NewDecoder(resp.Body).Decode(&rss); err != nil {
		return nil, fmt.Errorf("unexpected response from indexer: %w", err)
	}

	releases := make([]Release, 0, len(rss.Channel.Items))
	for _, item := range rss.Channel.Items {
		r := Release{
			Title: item.Title,
			Size:  item.Size,
		}
		for _, a := range item.Attrs {
			if strings.EqualFold(a.Name, "size") {
				if n, err := strconv.ParseInt(a.Value, 10, 64); err == nil {
					r.Size = n
				}
			}
		}
		if item.Link != "" {
			r.DownloadURL = item.Link
		} else {
			r.DownloadURL = item.GUID
		}
		if t, err := time.Parse(time.RFC1123Z, item.PubDate); err == nil {
			r.PublishDate = t
		}
		releases = append(releases, r)
	}
	return releases, nil
}
