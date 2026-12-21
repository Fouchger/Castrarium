package plexapi

import (
	"encoding/xml"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

type Connection struct {
	Protocol string `xml:"protocol,attr"`
	Address  string `xml:"address,attr"`
	Port     int    `xml:"port,attr"`
	URI      string `xml:"uri,attr"`
	Local    string `xml:"local,attr"`
}

type Device struct {
	Name             string       `xml:"name,attr"`
	Product          string       `xml:"product,attr"`
	ClientIdentifier string       `xml:"clientIdentifier,attr"`
	Provides         string       `xml:"provides,attr"`
	Owned            string       `xml:"owned,attr"`
	Connections      []Connection `xml:"Connection"`
}

type resourcesXML struct {
	XMLName xml.Name `xml:"MediaContainer"`
	Devices []Device `xml:"Device"`
}

// GetDevices fetches the Plex resources (servers, players, ...) visible to
// this client's auth token, the Go equivalent of PlexTvAPI.getDevices()
// (GET /api/resources).
func (c *Client) GetDevices() ([]Device, error) {
	resp, err := c.do(http.MethodGet, "/api/resources?includeHttps=1", "application/xml")
	if err != nil {
		return nil, fmt.Errorf("unable to reach plex.tv: %w", err)
	}
	defer resp.Body.Close()

	var parsed resourcesXML
	if err := xml.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, fmt.Errorf("unable to parse plex.tv response: %w", err)
	}
	return parsed.Devices, nil
}

// Servers filters a device list down to owned Plex Media Servers, the
// equivalent of upstream's `provides.split(',').includes('server')` check.
func Servers(devices []Device) []Device {
	var servers []Device
	for _, d := range devices {
		if d.Owned != "1" {
			continue
		}
		for _, p := range strings.Split(d.Provides, ",") {
			if p == "server" {
				servers = append(servers, d)
				break
			}
		}
	}
	return servers
}

// candidateConnections expands a device's advertised connections the way
// upstream's GET /plex/devices/servers does: a "local" connection's `uri`
// names its plex.direct hostname (which its TLS certificate actually
// matches) while its `address` attribute is the server's raw LAN IP, so
// trying `address` over https fails certificate validation. We keep the
// original (its declared protocol, against the plex.direct hostname) and
// add a second candidate for the raw IP forced to http, exactly mirroring
// upstream's `plexDirectConnections` derivation.
func candidateConnections(d Device) []Connection {
	candidates := make([]Connection, 0, len(d.Connections)*2)
	for _, c := range d.Connections {
		candidates = append(candidates, c)
		if u, err := url.Parse(c.URI); err == nil && u.Hostname() != "" && u.Hostname() != c.Address {
			ipVariant := c
			ipVariant.Protocol = "http"
			candidates = append(candidates, ipVariant)
		}
	}
	return candidates
}

// BestConnection picks a reachable connection for a server: it tries local
// (same-network) candidates first, then remote ones, actually testing each
// against the live Plex server rather than trusting the advertised `local`
// flag and protocol blindly (upstream's GET /plex/devices/servers tests
// every candidate with a 5s-timeout getStatus() call before presenting it).
func BestConnection(d Device, authToken string) (Connection, bool) {
	candidates := candidateConnections(d)

	tryConnections := func(localOnly bool) (Connection, bool) {
		for _, c := range candidates {
			if localOnly != (c.Local == "1") {
				continue
			}
			client := NewServerClient(c.Address, c.Port, c.UseSSL(), authToken)
			if err := client.GetStatus(); err == nil {
				return c, true
			}
		}
		return Connection{}, false
	}

	if c, ok := tryConnections(true); ok {
		return c, true
	}
	return tryConnections(false)
}

func (c Connection) UseSSL() bool {
	return c.Protocol == "https"
}

func (c Connection) PortString() string {
	return strconv.Itoa(c.Port)
}
