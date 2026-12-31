// NOT USED YET: nothing calls this package. It is kept for the Indexers work (see the indexer issues on the project
// board), which will send challenged requests through the sidecar. Delete it only if that plan is dropped.
//
// Package solver is the client for the Cloudflare-bypass sidecar, which runs a
// Camoucat/Camouwolf browser and exposes a FlareSolverr-compatible API.
package solver

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

type Client struct {
	base string
	http *http.Client
}

func New(base string) *Client {
	return &Client{base: base, http: &http.Client{Timeout: 90 * time.Second}}
}

type Request struct {
	Cmd        string `json:"cmd"`
	URL        string `json:"url"`
	MaxTimeout int    `json:"maxTimeout,omitempty"`
	Engine     string `json:"engine,omitempty"` // "camoucat" (default) or "camouwolf"
	Proxy      string `json:"proxy,omitempty"`
}

type Response struct {
	Status   string `json:"status"`
	Message  string `json:"message"`
	Solution struct {
		URL       string `json:"url"`
		Status    int    `json:"status"`
		Response  string `json:"response"`
		UserAgent string `json:"userAgent"`
		Cookies   []struct {
			Name  string `json:"name"`
			Value string `json:"value"`
		} `json:"cookies"`
	} `json:"solution"`
}

func (c *Client) Get(ctx context.Context, url, engine string) (*Response, error) {
	body, _ := json.Marshal(Request{Cmd: "request.get", URL: url, MaxTimeout: 60000, Engine: engine})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/v1", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var out Response
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	if out.Status != "ok" {
		return &out, fmt.Errorf("solver: %s", out.Message)
	}
	return &out, nil
}
