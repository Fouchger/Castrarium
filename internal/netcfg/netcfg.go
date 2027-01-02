// Package netcfg holds the network settings that outgoing HTTP clients follow: an HTTP(S) proxy with a bypass list, a DNS cache,
// IPv4-first name resolution and the API request timeout (Settings > Network). The values can change while the app runs, so the
// clients read them on every request.
package netcfg

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type Proxy struct {
	Enabled     bool
	Host        string
	Port        int
	SSL         bool
	User        string
	Password    string
	Bypass      string // comma separated names; "*.example.com" matches sub-domains
	BypassLocal bool
}

type Config struct {
	Proxy       Proxy
	ForceIPv4   bool
	DNSCache    bool
	MinTTLms    int // how long a looked-up address is kept (60 s when 0)
	MaxTTLms    int // never kept longer than this; -1 means no cap
	TimeoutMs   int // API request timeout; 0 means none
	haveTimeout bool
}

var (
	cur   atomic.Pointer[Config]
	cache sync.Map // host -> entry
)

type entry struct {
	ips []net.IP
	at  time.Time
}

// Set replaces the settings the clients follow and empties the DNS cache.
func Set(c Config) {
	c.haveTimeout = true
	cur.Store(&c)
	cache.Range(func(k, _ any) bool { cache.Delete(k); return true })
}

// Get returns the settings in force; before Set is called they are the defaults (10 second timeout, nothing else on).
func Get() Config {
	if c := cur.Load(); c != nil {
		return *c
	}
	return Config{TimeoutMs: 10000, MaxTTLms: -1}
}

// Timeout is the API request timeout as a duration; 0 means none.
func Timeout() time.Duration { return time.Duration(Get().TimeoutMs) * time.Millisecond }

// isLocal reports whether host is on the local network: loopback, private and link-local addresses, ".local" / ".lan" / ".internal"
// names and names without a dot.
func isLocal(host string) bool {
	h := strings.ToLower(strings.TrimSuffix(host, "."))
	if h == "localhost" || !strings.Contains(h, ".") && net.ParseIP(h) == nil {
		return true
	}
	if ip := net.ParseIP(h); ip != nil {
		return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast()
	}
	for _, s := range []string{".local", ".lan", ".internal", ".home.arpa", ".localhost"} {
		if strings.HasSuffix(h, s) {
			return true
		}
	}
	return false
}

func bypassed(p Proxy, host string) bool {
	if p.BypassLocal && isLocal(host) {
		return true
	}
	h := strings.ToLower(host)
	for _, f := range strings.Split(p.Bypass, ",") {
		f = strings.ToLower(strings.TrimSpace(f))
		switch {
		case f == "":
		case strings.HasPrefix(f, "*."):
			if strings.HasSuffix(h, f[1:]) {
				return true
			}
		case f == h:
			return true
		}
	}
	return false
}

// ProxyFunc is the http.Transport.Proxy function: the configured proxy, or none for a bypassed address or when the proxy is off.
func ProxyFunc(r *http.Request) (*url.URL, error) {
	p := Get().Proxy
	if !p.Enabled || p.Host == "" || p.Port < 1 || bypassed(p, r.URL.Hostname()) {
		return nil, nil
	}
	scheme := "http"
	if p.SSL {
		scheme = "https"
	}
	u := &url.URL{Scheme: scheme, Host: net.JoinHostPort(p.Host, strconv.Itoa(p.Port))}
	if p.User != "" {
		u.User = url.UserPassword(p.User, p.Password)
	}
	return u, nil
}

// Dial returns a DialContext that follows the DNS settings and then dials with d. With neither the cache nor IPv4-first on it
// is d.DialContext itself.
func Dial(d *net.Dialer) func(ctx context.Context, network, addr string) (net.Conn, error) {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		c := Get()
		if !c.DNSCache && !c.ForceIPv4 {
			return d.DialContext(ctx, network, addr)
		}
		host, port, err := net.SplitHostPort(addr)
		if err != nil || net.ParseIP(host) != nil {
			return d.DialContext(ctx, network, addr)
		}
		ips, err := lookup(ctx, c, host)
		if err != nil {
			return nil, err
		}
		var last error
		for _, ip := range ips {
			conn, err := d.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
			if err == nil {
				return conn, nil
			}
			last = err
		}
		if last == nil {
			last = &net.DNSError{Err: "no addresses", Name: host}
		}
		return nil, last
	}
}

func lookup(ctx context.Context, c Config, host string) ([]net.IP, error) {
	if c.DNSCache {
		if v, ok := cache.Load(host); ok {
			e := v.(entry)
			if time.Since(e.at) < ttl(c) {
				return e.ips, nil
			}
			cache.Delete(host)
		}
	}
	addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, err
	}
	ips := make([]net.IP, 0, len(addrs))
	for _, a := range addrs {
		ips = append(ips, a.IP)
	}
	if c.ForceIPv4 { // IPv4 addresses first; IPv6 stays as a last resort
		sort.SliceStable(ips, func(i, j int) bool { return ips[i].To4() != nil && ips[j].To4() == nil })
	}
	if c.DNSCache && len(ips) > 0 && ttl(c) > 0 {
		cache.Store(host, entry{ips: ips, at: time.Now()})
	}
	return ips, nil
}

// ttl is how long an address is kept. Go does not pass on a record's own TTL, so the minimum TTL is used (60 seconds when it is 0),
// cut down to the maximum when that is set.
func ttl(c Config) time.Duration {
	d := time.Duration(c.MinTTLms) * time.Millisecond
	if d <= 0 {
		d = 60 * time.Second
	}
	if c.MaxTTLms >= 0 && d > time.Duration(c.MaxTTLms)*time.Millisecond {
		d = time.Duration(c.MaxTTLms) * time.Millisecond
	}
	return d
}

// Apply makes a transport follow the proxy and DNS settings.
func Apply(t *http.Transport, d *net.Dialer) {
	t.Proxy = ProxyFunc
	t.DialContext = Dial(d)
}

type timeoutRT struct{ next http.RoundTripper }

// WithTimeout limits every request to the API request timeout (no limit when it is 0). The client's own Timeout must be 0 for the
// setting to decide.
func WithTimeout(next http.RoundTripper) http.RoundTripper { return timeoutRT{next} }

func (t timeoutRT) RoundTrip(r *http.Request) (*http.Response, error) {
	d := Timeout()
	if d <= 0 {
		return t.next.RoundTrip(r)
	}
	ctx, cancel := context.WithTimeout(r.Context(), d)
	resp, err := t.next.RoundTrip(r.WithContext(ctx))
	if err != nil {
		cancel()
		return nil, err
	}
	resp.Body = &cancelBody{resp.Body, cancel}
	return resp, nil
}

type cancelBody struct {
	rc     interface{ Read([]byte) (int, error); Close() error }
	cancel context.CancelFunc
}

func (b *cancelBody) Read(p []byte) (int, error) { return b.rc.Read(p) }
func (b *cancelBody) Close() error               { defer b.cancel(); return b.rc.Close() }
