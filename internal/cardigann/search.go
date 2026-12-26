package cardigann

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Fouchger/Castrarium/internal/cfsolver"
	"github.com/PuerkitoBio/goquery"
)

// Query is a search request against a definition. v1 only supports a
// free-text keyword search; per-mode params (season/ep/imdbid, ...) and
// category-based path selection are a later phase.
type Query struct {
	Keywords string
}

// Result is one row of a search response, normalized to the handful of
// fields the UI needs regardless of which site produced it.
type Result struct {
	Title    string
	Details  string
	Download string
	Size     string
	Seeders  int
	Leechers int
	Date     string
}

const defaultTimeout = 20 * time.Second

// BuildSearchURL renders the definition's first search path against q and
// resolves it against the definition's base link. Split out from Search
// so a caller that needs a non-default fetch path -- e.g. routing a
// Cloudflare-protected indexer's request through internal/cfsolver instead
// of a plain http.Client -- can fetch the URL itself and hand the response
// HTML to ParseResults.
func BuildSearchURL(def *Definition, q Query) (string, error) {
	base, err := url.Parse(def.Links[0])
	if err != nil {
		return "", fmt.Errorf("cardigann: %s: invalid base link %q: %w", def.ID, def.Links[0], err)
	}
	// Render with a placeholder so the term can be escaped to suit wherever
	// the template puts it: a path segment or the query string.
	const placeholder = "__KEYWORDS__"
	keywords := ""
	if q.Keywords != "" {
		keywords = placeholder
	}
	rendered, err := renderTemplate(def.Search.Paths[0].Path, templateContext{Keywords: keywords})
	if err != nil {
		return "", fmt.Errorf("cardigann: %s: render search path: %w", def.ID, err)
	}
	relPath, query, hasQuery := strings.Cut(rendered, "?")
	relPath = strings.ReplaceAll(relPath, placeholder, url.PathEscape(q.Keywords))
	if hasQuery {
		relPath += "?" + strings.ReplaceAll(query, placeholder, url.QueryEscape(q.Keywords))
	}
	rel, err := url.Parse(relPath)
	if err != nil {
		return "", fmt.Errorf("cardigann: %s: invalid rendered path %q: %w", def.ID, relPath, err)
	}
	return base.ResolveReference(rel).String(), nil
}

// Search renders the definition's first search path, fetches it over
// plain HTTP, and parses the response into Results. Sites that block
// plain HTTP clients (most public torrent trackers sit behind Cloudflare)
// need BuildSearchURL + a cfsolver-backed fetch + ParseResults instead --
// see catalog_manual_test.go for that path.
func Search(ctx context.Context, def *Definition, q Query, client *http.Client) ([]Result, error) {
	if client == nil {
		client = &http.Client{Timeout: defaultTimeout}
	}

	reqURL, err := BuildSearchURL(def, q)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return nil, fmt.Errorf("cardigann: %s: build request: %w", def.ID, err)
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("cardigann: %s: fetch %s: %w", def.ID, reqURL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("cardigann: %s: %s returned %s", def.ID, reqURL, resp.Status)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("cardigann: %s: read response: %w", def.ID, err)
	}
	return ParseResults(def, string(body))
}

// SearchViaCfsolver is Search's counterpart for a site that blocks a plain
// HTTP client behind Cloudflare: it builds the same search URL this
// definition would otherwise fetch directly, routes that single request
// through internal/cfsolver's browser-driven solver instead, and parses
// the result the same way Search does. See cfsolver's own package doc for
// how/why, and catalog_manual_test.go's TestManualCatalog1337x for this
// package's one cataloged Cloudflare-protected site — and the known,
// separately-tracked limitation where cfsolver doesn't clear its specific
// challenge variant, which this function inherits rather than works
// around (that's a cfsolver fix, not a cardigann one).
func SearchViaCfsolver(ctx context.Context, def *Definition, q Query) ([]Result, error) {
	reqURL, err := BuildSearchURL(def, q)
	if err != nil {
		return nil, err
	}
	solved, err := cfsolver.Solve(ctx, reqURL)
	if err != nil {
		return nil, fmt.Errorf("cardigann: %s: cfsolver: %w", def.ID, err)
	}
	return ParseResults(def, solved.HTML)
}

// ParseResults parses already-fetched response HTML into Results using
// the definition's row selector and field extraction rules.
func ParseResults(def *Definition, html string) ([]Result, error) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return nil, fmt.Errorf("cardigann: %s: parse response: %w", def.ID, err)
	}

	var results []Result
	var rowErr error
	doc.Find(def.Search.Rows.Selector).EachWithBreak(func(_ int, row *goquery.Selection) bool {
		values, err := extractRow(row, def.Search.Fields)
		if err != nil {
			rowErr = fmt.Errorf("cardigann: %s: row %d: %w", def.ID, len(results), err)
			return false
		}
		results = append(results, resultFromValues(values))
		return true
	})
	if rowErr != nil {
		return nil, rowErr
	}
	return results, nil
}

// extractRow resolves every field for one row. Selector/attribute fields
// are resolved first; text (template) fields are resolved second so they
// can reference the first pass's values via .Result.<name> -- Cardigann's
// own two-pass composition pattern. A field with no match and no
// `optional: true` fails the row; an optional one is left empty.
func extractRow(row *goquery.Selection, fields map[string]Field) (map[string]string, error) {
	values := make(map[string]string, len(fields))

	for name, field := range fields {
		if field.Text != "" {
			continue
		}
		raw, found := extractSelectorField(row, field)
		if !found && !field.Optional {
			return nil, fmt.Errorf("field %s: no match for selector %q", name, field.Selector)
		}
		val, err := applyFilters(raw, field.Filters)
		if err != nil {
			return nil, fmt.Errorf("field %s: %w", name, err)
		}
		values[name] = val
	}

	for name, field := range fields {
		if field.Text == "" {
			continue
		}
		raw, err := renderTemplate(field.Text, templateContext{Result: values})
		if err != nil {
			return nil, fmt.Errorf("field %s: %w", name, err)
		}
		val, err := applyFilters(raw, field.Filters)
		if err != nil {
			return nil, fmt.Errorf("field %s: %w", name, err)
		}
		values[name] = val
	}

	return values, nil
}

func extractSelectorField(row *goquery.Selection, field Field) (value string, found bool) {
	sel := row
	if field.Selector != "" {
		sel = row.Find(field.Selector)
		if sel.Length() == 0 {
			return "", false
		}
	}
	if field.Attribute != "" {
		return sel.Attr(field.Attribute)
	}
	return strings.TrimSpace(sel.Text()), true
}

func resultFromValues(v map[string]string) Result {
	seeders, _ := strconv.Atoi(strings.TrimSpace(v["seeders"]))
	leechers, _ := strconv.Atoi(strings.TrimSpace(v["leechers"]))
	return Result{
		Title:    v["title"],
		Details:  v["details"],
		Download: v["download"],
		Size:     v["size"],
		Seeders:  seeders,
		Leechers: leechers,
		Date:     v["date"],
	}
}
