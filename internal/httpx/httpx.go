// Package httpx builds the HTTP clients used to call media servers and plex.tv.
package httpx

import (
	"errors"
	"net"
	"net/http"
	"syscall"
	"time"

	"castrarium/internal/netcfg"
)

// safeControl refuses connections to addresses a media server is never at: the link-local range
// (cloud metadata services live there), unspecified and multicast addresses. It runs after DNS, on
// the address actually dialled, so a name that resolves there later is caught too. Private LAN and
// loopback addresses stay allowed, because that is where media servers live. (With an outgoing proxy
// switched on, the address dialled is the proxy's, so the check sees the proxy, not the target.)
func safeControl(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	ip := net.ParseIP(host)
	if ip == nil || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast() {
		return errors.New("address not allowed")
	}
	return nil
}

func transport(respTimeout time.Duration) *http.Transport {
	t := &http.Transport{
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: respTimeout,
		MaxIdleConns:          2,
		DisableKeepAlives:     true,
	}
	netcfg.Apply(t, &net.Dialer{Timeout: 5 * time.Second, Control: safeControl})
	return t
}

// New returns a client with short timeouts, no redirects and the address guard above. It follows the outgoing proxy and DNS
// settings of Settings > Network.
func New(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout:       timeout,
		Transport:     transport(timeout),
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// NewAPI is New for calls to external services whose time limit is the API request timeout of Settings > Network (10 seconds
// unless changed; 0 means no limit).
func NewAPI() *http.Client {
	return &http.Client{
		Transport:     netcfg.WithTimeout(transport(0)),
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}
