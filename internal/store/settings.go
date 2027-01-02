// Package store is the PostgreSQL access layer for users and settings.
package store

import (
	"context"
	"encoding/json"
	"errors"

	"castrarium/internal/auth"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Media server types (Seerr's values).
const (
	MediaServerPlex          = 1
	MediaServerJellyfin      = 2
	MediaServerEmby          = 3
	MediaServerNotConfigured = 4
)

// Main is the "main" settings group. Missing fields take the defaults below.
type Main struct {
	ApplicationTitle    string `json:"applicationTitle"`
	ApplicationURL      string `json:"applicationUrl"`
	LocalLogin          bool   `json:"localLogin"`
	MediaServerLogin    bool   `json:"mediaServerLogin"`
	NewMediaServerLogin bool   `json:"newMediaServerLogin"`
	DefaultPermissions  int64  `json:"defaultPermissions"`
	MediaServerType     int    `json:"mediaServerType"`
	Locale              string `json:"locale"`           // TMDB language when a user has none of their own; "" means en
	DiscoverRegion      string `json:"discoverRegion"`   // "" means US
	StreamingRegion     string `json:"streamingRegion"`  // "" means US
	OriginalLanguage    string `json:"originalLanguage"` // default original-language filter of Discover; "" or all for none
	APIKeyHash          string `json:"apiKeyHash,omitempty"`
	DefaultQuotas       DefaultQuotas `json:"defaultQuotas"`
	PartialRequests     bool   `json:"partialRequestsEnabled"` // a series may be requested by season (default on)
	SpecialEpisodes     bool   `json:"enableSpecialEpisodes"`  // season 0 may be requested (default off)
	YoutubeURL          string `json:"youtubeUrl"`             // base address of trailer links; "" means youtube.com
	BlocklistedTags     string `json:"blocklistedTags"`      // TMDB keyword ids, comma separated; titles filed under them are blocklisted
	BlocklistedTagsLimit int   `json:"blocklistedTagsLimit"` // pages of each listing read per tag
	HideAvailable       bool   `json:"hideAvailable"`   // Discover lists leave out titles that are in the library
	HideBlocklisted     bool   `json:"hideBlocklisted"` // ... titles on the blocklist
	HideRequested       bool   `json:"hideRequested"`   // ... titles with a waiting or approved request
	CacheImages         bool   `json:"cacheImages"`            // keep proxied TMDB images on disk (default off)
}

// Quota is a request limit: Limit requests (movies) or seasons (series) per Days days. 0 means unlimited.
type Quota struct {
	Limit int `json:"limit"`
	Days  int `json:"days"`
}

// DefaultQuotas is the global request limit (Seerr: Settings > Users, Global Movie/Series Request Limit).
type DefaultQuotas struct {
	Movie Quota `json:"movie"`
	TV    Quota `json:"tv"`
}

func DefaultMain() Main {
	return Main{
		ApplicationTitle:    "Castrarium",
		BlocklistedTagsLimit: 50,
		LocalLogin:          true,
		MediaServerLogin:    true,
		NewMediaServerLogin: true,
		DefaultPermissions:  int64(auth.Request),
		MediaServerType:     MediaServerNotConfigured,
		PartialRequests:     true,
		DefaultQuotas:       DefaultQuotas{Movie: Quota{Days: 7}, TV: Quota{Days: 7}},
	}
}

type Settings struct{ db *pgxpool.Pool }

func NewSettings(db *pgxpool.Pool) *Settings { return &Settings{db: db} }

func (s *Settings) get(ctx context.Context, key string, into any) error {
	var raw []byte
	err := s.db.QueryRow(ctx, `SELECT value FROM settings WHERE key=$1`, key).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, into)
}

func (s *Settings) set(ctx context.Context, key string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(ctx, `INSERT INTO settings(key, value, updated_at) VALUES($1,$2,now())
		ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value, updated_at=now()`, key, b)
	return err
}

// Main loads the main settings with defaults applied to anything not stored.
func (s *Settings) Main(ctx context.Context) (Main, error) {
	m := DefaultMain() // json.Unmarshal only overwrites the fields present
	return m, s.get(ctx, "main", &m)
}

func (s *Settings) SaveMain(ctx context.Context, m Main) error { return s.set(ctx, "main", m) }

// Updates is the "updates" settings group: whether the app looks for a newer release (default on).
type Updates struct {
	Check bool `json:"check"`
}

func (s *Settings) Updates(ctx context.Context) (Updates, error) {
	u := Updates{Check: true}
	return u, s.get(ctx, "updates", &u)
}

// IMDbSettings is the "imdb" group: whether Castrarium downloads IMDb's ratings dataset and shows the IMDb rating (default on).
type IMDbSettings struct {
	Enabled bool `json:"enabled"`
}

func (s *Settings) IMDb(ctx context.Context) (IMDbSettings, error) {
	c := IMDbSettings{Enabled: true}
	return c, s.get(ctx, "imdb", &c)
}

func (s *Settings) SaveIMDb(ctx context.Context, c IMDbSettings) error { return s.set(ctx, "imdb", c) }

func (s *Settings) SaveUpdates(ctx context.Context, u Updates) error { return s.set(ctx, "updates", u) }

func (s *Settings) Initialized(ctx context.Context) (bool, error) {
	var v bool
	return v, s.get(ctx, "public.initialized", &v)
}

func (s *Settings) SetInitialized(ctx context.Context, v bool) error {
	return s.set(ctx, "public.initialized", v)
}

// JellyfinLibrary is one library on the media server and whether Castrarium should use it.
type JellyfinLibrary struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Type    string `json:"type"` // movie or show
	Enabled bool   `json:"enabled"`
}

// Jellyfin is the stored connection to a Jellyfin or Emby server. The API key is encrypted.
type Jellyfin struct {
	Name      string            `json:"name"`
	ServerID  string            `json:"serverId"`
	Host      string            `json:"ip"`
	Port      int               `json:"port"`
	URLBase   string            `json:"urlBase"`
	UseSSL    bool              `json:"useSsl"`
	APIKeyEnc string            `json:"apiKeyEnc,omitempty"`
	Libraries []JellyfinLibrary `json:"libraries"`
	// ExternalURL is the address people outside the network use; ForgotPasswordURL is where the sign-in page
	// sends someone who forgot the media-server password (Seerr: externalHostname, jellyfinForgotPasswordUrl).
	ExternalURL       string `json:"externalUrl,omitempty"`
	ForgotPasswordURL string `json:"forgotPasswordUrl,omitempty"`
}

func (j Jellyfin) Configured() bool { return j.Host != "" }

func (s *Settings) Jellyfin(ctx context.Context) (Jellyfin, error) {
	j := Jellyfin{Port: 8096, Libraries: []JellyfinLibrary{}}
	err := s.get(ctx, "jellyfin", &j)
	if j.Libraries == nil {
		j.Libraries = []JellyfinLibrary{}
	}
	return j, err
}

func (s *Settings) SaveJellyfin(ctx context.Context, j Jellyfin) error {
	return s.set(ctx, "jellyfin", j)
}

// Tautulli is the optional connection to a Tautulli server (Plex watch statistics). The API key is encrypted.
type Tautulli struct {
	Host        string `json:"hostname"`
	Port        int    `json:"port"`
	UseSSL      bool   `json:"useSsl"`
	URLBase     string `json:"urlBase"`
	ExternalURL string `json:"externalUrl"`
	APIKeyEnc   string `json:"apiKeyEnc,omitempty"`
}

func (t Tautulli) Configured() bool { return t.Host != "" }

func (s *Settings) Tautulli(ctx context.Context) (Tautulli, error) {
	t := Tautulli{Port: 8181}
	err := s.get(ctx, "tautulli", &t)
	return t, err
}

func (s *Settings) SaveTautulli(ctx context.Context, t Tautulli) error { return s.set(ctx, "tautulli", t) }

// Plex is the stored connection to a Plex Media Server. Which server it is, is chosen by the owner
// from the servers their Plex account owns. Tokens are not kept here: the owner's token lives,
// encrypted, on the owner's user row.
type Plex struct {
	Name      string            `json:"name"`
	MachineID string            `json:"machineId"`
	Host      string            `json:"ip"`
	Port      int               `json:"port"`
	UseSSL    bool              `json:"useSsl"`
	WebAppURL string            `json:"webAppUrl"`
	Libraries []JellyfinLibrary `json:"libraries"` // same shape: id, name, type, enabled
}

func (p Plex) Configured() bool { return p.MachineID != "" }

func (s *Settings) Plex(ctx context.Context) (Plex, error) {
	p := Plex{Port: 32400, Libraries: []JellyfinLibrary{}}
	err := s.get(ctx, "plex", &p)
	if p.Libraries == nil {
		p.Libraries = []JellyfinLibrary{}
	}
	return p, err
}

func (s *Settings) SavePlex(ctx context.Context, p Plex) error { return s.set(ctx, "plex", p) }

// ClientID is the random identifier this installation presents to plex.tv. It is created once.
func (s *Settings) ClientID(ctx context.Context, newID func() string) (string, error) {
	var id string
	if err := s.get(ctx, "clientId", &id); err != nil {
		return "", err
	}
	if id != "" {
		return id, nil
	}
	id = newID()
	// Insert only if still absent, so two first callers agree on one id.
	if _, err := s.db.Exec(ctx, `INSERT INTO settings(key, value, updated_at) VALUES('clientId', to_jsonb($1::text), now()) ON CONFLICT (key) DO NOTHING`, id); err != nil {
		return "", err
	}
	return id, s.get(ctx, "clientId", &id)
}

// SMTP is the mail server the account e-mails (password reset, a generated password) and the test message go through.
// The password is encrypted.
type SMTP struct {
	Enabled       bool   `json:"enabled"`
	Host          string `json:"host"`
	Port          int    `json:"port"`
	Encryption    string `json:"encryption"` // "starttls" (default), "tls" (implicit, usually port 465) or "none"
	User          string `json:"user"`
	PassEnc       string `json:"passEnc,omitempty"`
	FromAddress   string `json:"fromAddress"`
	FromName      string `json:"fromName"`
	AllowSelfSign bool   `json:"allowSelfSigned"`
}

// Configured reports whether a message can be sent: switched on, with a server and a sender.
func (c SMTP) Configured() bool { return c.Enabled && c.Host != "" && c.FromAddress != "" }

func (s *Settings) SMTP(ctx context.Context) (SMTP, error) {
	c := SMTP{Port: 587, Encryption: "starttls"}
	err := s.get(ctx, "smtp", &c)
	return c, err
}

func (s *Settings) SaveSMTP(ctx context.Context, c SMTP) error { return s.set(ctx, "smtp", c) }

// Network is Settings > Network (Seerr's network settings): proxy support, CSRF protection, IPv4/DNS, timeout and the proxy for
// outgoing requests. The proxy password is sealed; it is never sent back to the browser.
type Network struct {
	TrustProxy      bool   `json:"trustProxy"`
	CSRFProtection  bool   `json:"csrfProtection"`
	ForceIPv4First  bool   `json:"forceIpv4First"`
	DNSCache        bool   `json:"dnsCacheEnabled"`
	DNSMinTTL       int    `json:"dnsCacheForceMinTtl"` // milliseconds
	DNSMaxTTL       int    `json:"dnsCacheForceMaxTtl"` // milliseconds; -1 means no cap
	APIRequestMs    int    `json:"apiRequestTimeout"`   // milliseconds; 0 means none
	ProxyEnabled    bool   `json:"proxyEnabled"`
	ProxyHost       string `json:"proxyHostname"`
	ProxyPort       int    `json:"proxyPort"`
	ProxySSL        bool   `json:"proxySsl"`
	ProxyUser       string `json:"proxyUser"`
	ProxyPassEnc    string `json:"proxyPassEnc"`
	ProxyBypass     string `json:"proxyBypassFilter"`
	ProxyBypassHome bool   `json:"proxyBypassLocalAddresses"`
}

func (s *Settings) Network(ctx context.Context) (Network, error) {
	n := Network{DNSMaxTTL: -1, APIRequestMs: 10000, ProxyPort: 8080, ProxyBypassHome: true}
	err := s.get(ctx, "network", &n)
	return n, err
}

func (s *Settings) SaveNetwork(ctx context.Context, n Network) error { return s.set(ctx, "network", n) }

// Downloaders is the setup of the download pipeline (Settings > Downloaders): the VPN container (gluetun) and
// qBittorrent behind it. Every secret is stored sealed (the *Enc fields) and is never sent back by the API.
type Downloaders struct {
	VPN struct {
		Provider        string   `json:"provider"` // gluetun's VPN_SERVICE_PROVIDER, e.g. "mullvad"
		Type            string   `json:"type"`     // openvpn or wireguard
		OpenVPNUser     string   `json:"openvpnUser"`
		OpenVPNPassEnc  string   `json:"openvpnPassEnc,omitempty"`
		WGPrivateKeyEnc string   `json:"wgPrivateKeyEnc,omitempty"`
		WGAddresses     string   `json:"wgAddresses"`
		WGPresharedEnc  string   `json:"wgPresharedEnc,omitempty"`
		WGPublicKey     string   `json:"wgPublicKey"` // the server's public key: not a secret
		EndpointIP      string   `json:"endpointIp"`
		EndpointPort    int      `json:"endpointPort"`
		Countries       []string `json:"countries"`
		Firewall        bool     `json:"firewall"`
		Timezone        string   `json:"timezone"`
		LogLevel        string   `json:"logLevel"`
	} `json:"vpn"`
	QBT struct {
		URL       string `json:"url"` // how Castrarium reaches the Web UI: http://gluetun:8080
		User      string `json:"user"`
		PassEnc   string `json:"passEnc,omitempty"`
		SavePath  string `json:"savePath"`
		TempPath  string `json:"tempPath"`
		Port      int    `json:"port"`
	} `json:"qbt"`
	Categories []DownloaderCategory `json:"categories"`
}

// DownloaderCategory is one qBittorrent category Castrarium manages: its name and where its downloads go.
type DownloaderCategory struct {
	Name     string `json:"name"`
	SavePath string `json:"savePath"`
}

// DefaultDownloaders is what the page starts with: the categories of the Sonarr/Radarr/Lidarr convention and qBittorrent's
// defaults from the project owner's own setup.
func DefaultDownloaders() Downloaders {
	var d Downloaders
	d.VPN.Type = "wireguard"
	d.VPN.Firewall = true
	d.VPN.Timezone = "UTC"
	d.VPN.LogLevel = "info"
	d.VPN.Countries = []string{}
	d.QBT.URL = "http://gluetun:8080"
	d.QBT.User = "castrarium"
	d.QBT.SavePath = "/data/downloads/torrents/others/"
	d.QBT.TempPath = "/data/downloads/torrents/incomplete/"
	d.QBT.Port = 6881
	for _, app := range []string{"radarr", "sonarr", "lidarr"} {
		d.Categories = append(d.Categories,
			DownloaderCategory{Name: app + "-download", SavePath: "/data/downloads/" + app + "/download"},
			DownloaderCategory{Name: app + "-complete", SavePath: "/data/downloads/" + app + "/complete"})
	}
	return d
}

func (s *Settings) Downloaders(ctx context.Context) (Downloaders, error) {
	d := DefaultDownloaders()
	err := s.get(ctx, "downloaders", &d)
	return d, err
}

func (s *Settings) SaveDownloaders(ctx context.Context, d Downloaders) error { return s.set(ctx, "downloaders", d) }
