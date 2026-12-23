// Package qbittorrent talks to qBittorrent's WebUI API, solely to push the
// username/password set on Settings > Downloaders > qBittorrent into the
// running container. qBittorrent has no environment variable for this (see
// docker-compose.yml's qbittorrent service): the image generates a random
// one-time password on first boot and only ever prints it to its container
// logs, so the only way to set real credentials is to log in and call its
// own setPreferences endpoint.
package qbittorrent

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// BaseURL is where qbittorrent's WebUI is reachable from inside the app
// container. qbittorrent shares gluetun's network namespace (network_mode:
// service:gluetun in docker-compose.yml), so it has no hostname of its
// own: it's addressed via gluetun's, on whichever WebUI port the user
// configured.
func BaseURL(webUIPort string) string {
	return fmt.Sprintf("http://gluetun:%s", webUIPort)
}

var tempPasswordPattern = regexp.MustCompile(`temporary password is provided for this session: (\S+)`)

// ExtractTempPassword finds qbittorrent's auto-generated first-boot WebUI
// password in its container log output, if present (it's a one-time value:
// gone from the logs' relevance once a real password has been set).
func ExtractTempPassword(logs string) string {
	if m := tempPasswordPattern.FindStringSubmatch(logs); m != nil {
		return m[1]
	}
	return ""
}

var httpClient = &http.Client{Timeout: 5 * time.Second}

// login authenticates against qbittorrent's WebUI and returns its session
// cookie (SID) on success.
func login(ctx context.Context, baseURL, username, password string) (string, error) {
	form := url.Values{"username": {username}, "password": {password}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/api/v2/auth/login", strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	// qBittorrent's WebUI rejects cross-origin-looking requests (its own
	// CSRF protection) unless Referer/Origin name its own host.
	req.Header.Set("Referer", baseURL)
	req.Header.Set("Origin", baseURL)

	resp, err := httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode == http.StatusForbidden {
		return "", fmt.Errorf("qbittorrent is temporarily blocking logins after too many failed attempts; try again shortly")
	}
	if strings.TrimSpace(string(body)) != "Ok." {
		return "", fmt.Errorf("invalid credentials")
	}
	for _, c := range resp.Cookies() {
		if c.Name == "SID" {
			return c.Value, nil
		}
	}
	return "", fmt.Errorf("login succeeded but qbittorrent returned no session cookie")
}

// setCredentials changes qbittorrent's WebUI username/password using an
// authenticated session.
func setCredentials(ctx context.Context, baseURL, sid, username, password string) error {
	prefsJSON, err := json.Marshal(map[string]string{
		"web_ui_username": username,
		"web_ui_password": password,
	})
	if err != nil {
		return err
	}
	form := url.Values{"json": {string(prefsJSON)}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/api/v2/app/setPreferences", strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Referer", baseURL)
	req.Header.Set("Origin", baseURL)
	req.AddCookie(&http.Cookie{Name: "SID", Value: sid})

	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("qbittorrent rejected the new credentials (%s): %s", resp.Status, string(body))
	}
	return nil
}

// ApplyCredentials logs into qbittorrent's WebUI and sets it to the given
// username/password, so the user never has to dig the image's
// auto-generated first-boot password out of its container logs themselves.
// It tries, in order: the target credentials themselves (already applied,
// e.g. on a re-save with no change), then "admin" with tempPassword, if
// one was found in the container's logs. Capped at two attempts to stay
// well under qBittorrent's login-attempt-ban threshold.
func ApplyCredentials(ctx context.Context, webUIPort, tempPassword, username, password string) error {
	baseURL := BaseURL(webUIPort)

	type attempt struct{ user, pass string }
	attempts := []attempt{{username, password}}
	if tempPassword != "" {
		attempts = append(attempts, attempt{"admin", tempPassword})
	}

	var lastErr error
	for _, a := range attempts {
		sid, err := login(ctx, baseURL, a.user, a.pass)
		if err != nil {
			lastErr = err
			continue
		}
		return setCredentials(ctx, baseURL, sid, username, password)
	}
	return fmt.Errorf("could not log in to qbittorrent to apply the new credentials: %w", lastErr)
}
