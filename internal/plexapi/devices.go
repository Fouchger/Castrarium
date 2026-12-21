package plexapi

import (
	"encoding/xml"
	"fmt"
	"net/http"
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

// BestConnection picks a preferred connection for a server: a local
// connection first (same network), otherwise the first remote one.
func BestConnection(d Device) (Connection, bool) {
	var fallback Connection
	haveFallback := false
	for _, c := range d.Connections {
		if c.Local == "1" {
			return c, true
		}
		if !haveFallback {
			fallback = c
			haveFallback = true
		}
	}
	return fallback, haveFallback
}

func (c Connection) UseSSL() bool {
	return c.Protocol == "https"
}

func (c Connection) PortString() string {
	return strconv.Itoa(c.Port)
}
