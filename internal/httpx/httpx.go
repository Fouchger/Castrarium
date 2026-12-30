// Package httpx builds the HTTP clients used to call media servers and plex.tv.
package httpx

import (
	"errors"
	"net"
	"net/http"
	"syscall"
	"time"
)

// safeControl refuses connections to addresses a media server is never at: the link-local range
// (cloud metadata services live there), unspecified and multicast addresses. It runs after DNS, on
// the address actually dialled, so a name that resolves there later is caught too. Private LAN and
// loopback addresses stay allowed, because that is where media servers live.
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

// New returns a client with short timeouts, no redirects and the address guard above.
func New(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			DialContext:           (&net.Dialer{Timeout: 5 * time.Second, Control: safeControl}).DialContext,
			TLSHandshakeTimeout:   5 * time.Second,
			ResponseHeaderTimeout: timeout,
			MaxIdleConns:          2,
			DisableKeepAlives:     true,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}
