// Package settingsapi holds the application's single settings row: its
// shape mirrors Seerr's own settings.json (same field names), just
// persisted as one JSONB row in Postgres instead of a config file.
package settingsapi

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

type PlexSettings struct {
	Name      string    `json:"name"`
	MachineID string    `json:"machineId,omitempty"`
	IP        string    `json:"ip"`
	Port      int       `json:"port"`
	UseSSL    bool      `json:"useSsl"`
	WebAppURL string    `json:"webAppUrl,omitempty"`
	Libraries []Library `json:"libraries"`
}

// Library mirrors upstream's Library interface (server/lib/settings/index.ts).
type Library struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Enabled  bool   `json:"enabled"`
	Type     string `json:"type"`
	LastScan *int64 `json:"lastScan,omitempty"`
}

// Main holds every setting, public and admin-only, in one struct — the
// public endpoint below picks the subset Seerr's PublicSettingsResponse
// exposes to unauthenticated clients.
type Main struct {
	Initialized            bool         `json:"initialized"`
	ApplicationTitle       string       `json:"applicationTitle"`
	ApplicationURL         string       `json:"applicationUrl"`
	HideAvailable          bool         `json:"hideAvailable"`
	HideBlocklisted        bool         `json:"hideBlocklisted"`
	HideRequested          bool         `json:"hideRequested"`
	LocalLogin             bool         `json:"localLogin"`
	MediaServerLogin       bool         `json:"mediaServerLogin"`
	NewPlexLogin           bool         `json:"newPlexLogin"`
	DiscoverRegion         string       `json:"discoverRegion"`
	StreamingRegion        string       `json:"streamingRegion"`
	OriginalLanguage       string       `json:"originalLanguage"`
	MediaServerType        int          `json:"mediaServerType"` // see models.MediaServerType* (PLEX=1, JELLYFIN=2, EMBY=3, NOT_CONFIGURED=4)
	PartialRequestsEnabled bool         `json:"partialRequestsEnabled"`
	EnableSpecialEpisodes  bool         `json:"enableSpecialEpisodes"`
	CacheImages            bool         `json:"cacheImages"`
	Locale                 string       `json:"locale"`
	YoutubeURL             string       `json:"youtubeUrl"`
	VersionCheck           bool         `json:"versionCheck"`
	DefaultPermissions     int          `json:"defaultPermissions"`
	PlexClientIdentifier   string       `json:"plexClientIdentifier"`
	Plex                   PlexSettings `json:"plex"`
}

// Public is the subset exposed at GET /api/v1/settings/public, matching
// Seerr's PublicSettingsResponse shape field-for-field. Fields for features
// not yet ported (movie4kEnabled, vapidPublic, emailEnabled, ...) are
// always their zero value until those features land.
type Public struct {
	Initialized            bool   `json:"initialized"`
	ApplicationTitle       string `json:"applicationTitle"`
	ApplicationURL         string `json:"applicationUrl"`
	HideAvailable          bool   `json:"hideAvailable"`
	HideBlocklisted        bool   `json:"hideBlocklisted"`
	HideRequested          bool   `json:"hideRequested"`
	LocalLogin             bool   `json:"localLogin"`
	MediaServerLogin       bool   `json:"mediaServerLogin"`
	Movie4kEnabled         bool   `json:"movie4kEnabled"`
	Series4kEnabled        bool   `json:"series4kEnabled"`
	DiscoverRegion         string `json:"discoverRegion"`
	StreamingRegion        string `json:"streamingRegion"`
	OriginalLanguage       string `json:"originalLanguage"`
	MediaServerType        int    `json:"mediaServerType"`
	PartialRequestsEnabled bool   `json:"partialRequestsEnabled"`
	EnableSpecialEpisodes  bool   `json:"enableSpecialEpisodes"`
	CacheImages            bool   `json:"cacheImages"`
	VapidPublic            string `json:"vapidPublic"`
	EnablePushRegistration bool   `json:"enablePushRegistration"`
	Locale                 string `json:"locale"`
	EmailEnabled           bool   `json:"emailEnabled"`
	NewPlexLogin           bool   `json:"newPlexLogin"`
	YoutubeURL             string `json:"youtubeUrl"`
	VersionCheck           bool   `json:"versionCheck"`
	PlexClientIdentifier   string `json:"plexClientIdentifier"`
}

func (m Main) Public() Public {
	return Public{
		Initialized:            m.Initialized,
		ApplicationTitle:       m.ApplicationTitle,
		ApplicationURL:         m.ApplicationURL,
		HideAvailable:          m.HideAvailable,
		HideBlocklisted:        m.HideBlocklisted,
		HideRequested:          m.HideRequested,
		LocalLogin:             m.LocalLogin,
		MediaServerLogin:       m.MediaServerLogin,
		DiscoverRegion:         m.DiscoverRegion,
		StreamingRegion:        m.StreamingRegion,
		OriginalLanguage:       m.OriginalLanguage,
		MediaServerType:        m.MediaServerType,
		PartialRequestsEnabled: m.PartialRequestsEnabled,
		EnableSpecialEpisodes:  m.EnableSpecialEpisodes,
		CacheImages:            m.CacheImages,
		Locale:                 m.Locale,
		NewPlexLogin:           m.NewPlexLogin,
		YoutubeURL:             m.YoutubeURL,
		VersionCheck:           m.VersionCheck,
		PlexClientIdentifier:   m.PlexClientIdentifier,
	}
}

func Get(ctx context.Context, pool *pgxpool.Pool) (Main, error) {
	var raw []byte
	if err := pool.QueryRow(ctx, `SELECT data FROM settings WHERE id = 1`).Scan(&raw); err != nil {
		return Main{}, err
	}
	var m Main
	if err := json.Unmarshal(raw, &m); err != nil {
		return Main{}, err
	}

	// Mirrors Seerr's own defensive check (server/lib/settings/index.ts):
	// the Plex OAuth flow needs a stable client identifier to tag PIN
	// requests with, generated lazily on first use if the seeded row has
	// none, since the migration's default settings.json leaves it blank.
	if m.PlexClientIdentifier == "" {
		id, err := randomUUID()
		if err != nil {
			return Main{}, err
		}
		m.PlexClientIdentifier = id
		if err := Save(ctx, pool, m); err != nil {
			return Main{}, err
		}
	}

	return m, nil
}

func randomUUID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}

func Save(ctx context.Context, pool *pgxpool.Pool, m Main) error {
	raw, err := json.Marshal(m)
	if err != nil {
		return err
	}
	_, err = pool.Exec(ctx, `UPDATE settings SET data = $1 WHERE id = 1`, raw)
	return err
}
