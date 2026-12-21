package plexapi

import (
	"encoding/xml"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
)

type Connection struct {
	Protocol string `xml:"protocol,attr"`
	Address  string `xml:"address,attr"`
	Port     int    `xml:"port,attr"`
	URI      string `xml:"uri,attr"`
	Local    string `xml:"local,attr"`

	// Status and Message are filled in by TestConnections, not by plex.tv
	// itself — the Go equivalent of upstream's per-connection `status`/
	// `message` fields it adds while probing each one (server/routes/
	// settings/index.ts).
	Status  int    `xml:"-"`
	Message string `xml:"-"`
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

// expandConnections mirrors upstream's `plexDirectConnections` derivation
// exactly (server/routes/settings/index.ts): a connection's `uri` names its
// plex.direct hostname (which its TLS certificate actually matches) while
// its `address` attribute is the server's raw LAN IP. For each connection
// where those differ, upstream keeps the raw-IP address but downgrades that
// connection's own protocol to http (an IP address can't satisfy the
// hostname-bound cert), and adds a second, separate candidate using the
// plex.direct hostname over the original (https) protocol. Getting the
// mutation backwards here previously produced the one combination that's
// always broken — the raw IP over https — instead of the one upstream
// trusts most, the plex.direct hostname over https.
func expandConnections(connections []Connection) []Connection {
	expanded := make([]Connection, 0, len(connections)*2)
	for _, c := range connections {
		if u, err := url.Parse(c.URI); err == nil && u.Hostname() != "" && u.Hostname() != c.Address {
			hostnameVariant := c
			hostnameVariant.Address = u.Hostname()
			expanded = append(expanded, hostnameVariant)
			c.Protocol = "http"
		}
		expanded = append(expanded, c)
	}
	return expanded
}

// TestConnections expands and probes every connection of every server
// device in place, the Go equivalent of upstream's GET /plex/devices/servers
// (server/routes/settings/index.ts): each candidate gets a real request
// (5s timeout, run in parallel) so the setup UI can show — and the caller
// can pick — one that's actually reachable, rather than trusting the
// advertised `local` flag and protocol blindly.
func TestConnections(servers []Device, authToken string) []Device {
	var wg sync.WaitGroup
	for i := range servers {
		servers[i].Connections = expandConnections(servers[i].Connections)
		for j := range servers[i].Connections {
			wg.Add(1)
			go func(c *Connection) {
				defer wg.Done()
				client := NewServerClient(c.Address, c.Port, c.UseSSL(), authToken)
				if _, err := client.GetStatus(); err != nil {
					c.Status = http.StatusInternalServerError
					c.Message = err.Error()
					return
				}
				c.Status = http.StatusOK
				c.Message = "OK"
			}(&servers[i].Connections[j])
		}
	}
	wg.Wait()
	return servers
}

func (c Connection) UseSSL() bool {
	return c.Protocol == "https"
}

func (c Connection) PortString() string {
	return strconv.Itoa(c.Port)
}
