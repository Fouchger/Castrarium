// Package downloaders holds the Gluetun and qBittorrent settings exposed on
// Settings > Downloaders. Unlike every other setting in this app (see
// internal/settingsapi), these live in the project's .env file, not the
// Postgres settings row — docker-compose.yml's gluetun/qbittorrent services
// read their configuration from .env directly (env_file:), so writing
// settings anywhere else would leave the containers unconfigured.
package downloaders

import (
	"github.com/Fouchger/Castrarium/internal/dockerctl"
	"github.com/Fouchger/Castrarium/internal/dotenv"
)

// GluetunSettings mirrors the subset of Gluetun's own environment variables
// (see https://github.com/qdm12/gluetun-wiki/tree/main/setup) that this
// rewrite's guided setup page exposes — the ones common to most providers,
// not every provider-specific option the wiki documents.
type GluetunSettings struct {
	VPNServiceProvider string `json:"vpnServiceProvider"`
	VPNType             string `json:"vpnType"` // "openvpn" or "wireguard"

	// VPNType=openvpn
	OpenVPNUser     string `json:"openvpnUser"`
	OpenVPNPassword string `json:"openvpnPassword"`

	// VPNType=wireguard
	WireguardPrivateKey   string `json:"wireguardPrivateKey"`
	WireguardAddresses    string `json:"wireguardAddresses"`
	WireguardPresharedKey string `json:"wireguardPresharedKey"`
	WireguardPublicKey    string `json:"wireguardPublicKey"`
	WireguardEndpointIP   string `json:"wireguardEndpointIp"`
	WireguardEndpointPort string `json:"wireguardEndpointPort"`

	ServerCountries string `json:"serverCountries"`
	Firewall        string `json:"firewall"` // "on" or "off"
	TZ              string `json:"tz"`
	LogLevel        string `json:"logLevel"` // debug|info|warn|error
}

// GetGluetunSettings reads the gluetun keys currently in .env (blank values
// for anything not yet set).
func GetGluetunSettings() (GluetunSettings, error) {
	env, err := dotenv.Read(dockerctl.EnvPath())
	if err != nil {
		return GluetunSettings{}, err
	}
	return GluetunSettings{
		VPNServiceProvider:    env["VPN_SERVICE_PROVIDER"],
		VPNType:               orDefault(env["VPN_TYPE"], "openvpn"),
		OpenVPNUser:           env["OPENVPN_USER"],
		OpenVPNPassword:       env["OPENVPN_PASSWORD"],
		WireguardPrivateKey:   env["WIREGUARD_PRIVATE_KEY"],
		WireguardAddresses:    env["WIREGUARD_ADDRESSES"],
		WireguardPresharedKey: env["WIREGUARD_PRESHARED_KEY"],
		WireguardPublicKey:    env["WIREGUARD_PUBLIC_KEY"],
		WireguardEndpointIP:   env["WIREGUARD_ENDPOINT_IP"],
		WireguardEndpointPort: env["WIREGUARD_ENDPOINT_PORT"],
		ServerCountries:       env["SERVER_COUNTRIES"],
		Firewall:              orDefault(env["FIREWALL"], "on"),
		TZ:                    env["TZ"],
		LogLevel:              orDefault(env["LOG_LEVEL"], "info"),
	}, nil
}

// SaveGluetunSettings writes the gluetun keys into .env, leaving every
// other key (qbittorrent's included) untouched.
func SaveGluetunSettings(s GluetunSettings) error {
	return dotenv.Write(dockerctl.EnvPath(), map[string]string{
		"VPN_SERVICE_PROVIDER":   s.VPNServiceProvider,
		"VPN_TYPE":               s.VPNType,
		"OPENVPN_USER":           s.OpenVPNUser,
		"OPENVPN_PASSWORD":       s.OpenVPNPassword,
		"WIREGUARD_PRIVATE_KEY":   s.WireguardPrivateKey,
		"WIREGUARD_ADDRESSES":    s.WireguardAddresses,
		"WIREGUARD_PRESHARED_KEY": s.WireguardPresharedKey,
		"WIREGUARD_PUBLIC_KEY":   s.WireguardPublicKey,
		"WIREGUARD_ENDPOINT_IP":  s.WireguardEndpointIP,
		"WIREGUARD_ENDPOINT_PORT": s.WireguardEndpointPort,
		"SERVER_COUNTRIES":       s.ServerCountries,
		"FIREWALL":               s.Firewall,
		"TZ":                     s.TZ,
		"LOG_LEVEL":              s.LogLevel,
	})
}

// QbittorrentSettings mirrors the linuxserver/qbittorrent image's own
// environment variables (see
// https://docs.linuxserver.io/images/docker-qbittorrent/) this rewrite
// exposes. WebUI/torrenting ports are shown read-only: changing them also
// needs docker-compose.yml's port mapping updated, which these settings
// can't do on their own (see docker-compose.yml's gluetun service, which
// publishes qbittorrent's ports since it shares gluetun's network).
type QbittorrentSettings struct {
	PUID           string `json:"puid"`
	PGID           string `json:"pgid"`
	TZ             string `json:"tz"`
	WebUIPort      string `json:"webuiPort"`
	TorrentingPort string `json:"torrentingPort"`
	// Username/Password aren't consumed by docker-compose (qbittorrent has
	// no environment variable for its WebUI credentials): they're pushed
	// into the running container via its WebUI API instead — see
	// internal/qbittorrent and handleSaveQbittorrentSettings. Kept here,
	// and in .env alongside the rest, only so Settings has somewhere to
	// read them back from and reapply them (e.g. after the container is
	// recreated).
	Username string `json:"webuiUsername"`
	Password string `json:"webuiPassword"`
}

// GetQbittorrentSettings reads the qbittorrent keys currently in .env.
func GetQbittorrentSettings() (QbittorrentSettings, error) {
	env, err := dotenv.Read(dockerctl.EnvPath())
	if err != nil {
		return QbittorrentSettings{}, err
	}
	return QbittorrentSettings{
		PUID:           orDefault(env["PUID"], "1000"),
		PGID:           orDefault(env["PGID"], "1000"),
		TZ:             env["TZ"],
		WebUIPort:      orDefault(env["WEBUI_PORT"], "8080"),
		TorrentingPort: orDefault(env["TORRENTING_PORT"], "6881"),
		Username:       env["QBT_WEBUI_USERNAME"],
		Password:       env["QBT_WEBUI_PASSWORD"],
	}, nil
}

// SaveQbittorrentSettings writes the qbittorrent keys into .env, leaving
// gluetun's keys untouched. TZ is shared with gluetun's own TZ key by
// design (both containers should agree on timezone) and is written to the
// same env var.
func SaveQbittorrentSettings(s QbittorrentSettings) error {
	return dotenv.Write(dockerctl.EnvPath(), map[string]string{
		"PUID":               s.PUID,
		"PGID":               s.PGID,
		"TZ":                 s.TZ,
		"WEBUI_PORT":         s.WebUIPort,
		"TORRENTING_PORT":    s.TorrentingPort,
		"QBT_WEBUI_USERNAME": s.Username,
		"QBT_WEBUI_PASSWORD": s.Password,
	})
}

// DockerHubSettings holds optional Docker Hub credentials used to
// authenticate image pulls (see dockerctl.Login). Authenticated pulls get a
// higher rate allowance than anonymous ones, which otherwise can hit a
// transient throttle when pulling gluetun/qbittorrent's images.
type DockerHubSettings struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// GetDockerHubSettings reads the Docker Hub credentials currently in .env.
func GetDockerHubSettings() (DockerHubSettings, error) {
	env, err := dotenv.Read(dockerctl.EnvPath())
	if err != nil {
		return DockerHubSettings{}, err
	}
	return DockerHubSettings{
		Username: env["DOCKERHUB_USERNAME"],
		Password: env["DOCKERHUB_PASSWORD"],
	}, nil
}

// SaveDockerHubSettings writes the Docker Hub credentials into .env. They're
// kept here (in addition to docker's own credential store, which isn't
// persisted across an image rebuild) so the app can log back in on startup.
func SaveDockerHubSettings(s DockerHubSettings) error {
	return dotenv.Write(dockerctl.EnvPath(), map[string]string{
		"DOCKERHUB_USERNAME": s.Username,
		"DOCKERHUB_PASSWORD": s.Password,
	})
}

func orDefault(v, def string) string {
	if v == "" {
		return def
	}
	return v
}
