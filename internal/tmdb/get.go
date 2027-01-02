package tmdb

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
)

// ErrNotFound is returned when TMDB answers 404.
var ErrNotFound = errors.New("tmdb: not found")

// getPaths is every TMDB path Get will call. The list is closed on purpose: the paths are built from
// request input, and this keeps the client from being pointed at anything else.
var getPaths = regexp.MustCompile(`^/(discover/(movie|tv)|trending/(all|movie|tv)/(day|week)|genre/(movie|tv)/list|` +
	`search/(keyword|company|movie|tv|multi)|find/((tt|nm)[0-9]{7,10}|[0-9]{1,12})|configuration/(languages|countries)|watch/providers/(regions|movie|tv)|` +
	`(movie|tv|company|network|collection)/[0-9]{1,12}|list/[0-9]{1,12}|movie/(popular|top_rated|upcoming|now_playing)|tv/(popular|top_rated|on_the_air|airing_today)|keyword/[0-9]{1,12}|person/[0-9]{1,12}(/combined_credits)?|` +
	`(movie|tv)/[0-9]{1,12}/(recommendations|similar)|tv/[0-9]{1,12}/season/[0-9]{1,3}|tv/[0-9]{1,12}/episode_groups|tv/episode_group/[0-9a-f]{8,40})$`)

// Get calls a whitelisted TMDB path and returns the raw JSON body. The API key is added here and never
// appears in the returned error.
func (c *Client) Get(ctx context.Context, path string, q url.Values) ([]byte, error) {
	if !c.Enabled() {
		return nil, ErrNoKey
	}
	if !getPaths.MatchString(path) {
		return nil, fmt.Errorf("tmdb: path not allowed")
	}
	if q == nil {
		q = url.Values{}
	}
	bearer := isBearer(c.key)
	if !bearer {
		q.Set("api_key", c.key)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+path+"?"+q.Encode(), nil)
	if err != nil {
		return nil, errors.New("tmdb: bad request")
	}
	req.Header.Set("Accept", "application/json")
	if bearer {
		req.Header.Set("Authorization", "Bearer "+c.key)
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return nil, fmt.Errorf("tmdb request: %w", err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return nil, ErrNotFound
	default:
		return nil, fmt.Errorf("tmdb: unexpected status %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 8<<20))
}
