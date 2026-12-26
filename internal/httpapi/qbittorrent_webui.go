package httpapi

import (
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"

	"github.com/Fouchger/Castrarium/internal/auth"
	"github.com/Fouchger/Castrarium/internal/downloaders"
)

// webuiPrefix is where qbittorrent's own WebUI is served from this app (#327).
// Its port answers on the host only, so a browser elsewhere cannot open it
// directly. qbittorrent's pages use relative URLs, so stripping the prefix is
// all the rewriting they need.
const webuiPrefix = "/qbittorrent"

// handleQbittorrentWebUI proxies to the WebUI port saved in Settings.
func (s *Server) handleQbittorrentWebUI(w http.ResponseWriter, r *http.Request) {
	settings, err := downloaders.GetQbittorrentSettings()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to load qbittorrent settings.")
		return
	}
	target, err := url.Parse(qbittorrentBaseURL(settings.WebUIPort))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "The qbittorrent WebUI port is not valid.")
		return
	}
	webuiProxy(target).ServeHTTP(w, r)
}

func webuiProxy(target *url.URL) http.Handler {
	proxy := &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			// SetURL also sends qbittorrent its own Host, not this app's.
			pr.Out.URL.Path = strings.TrimPrefix(pr.Out.URL.Path, webuiPrefix)
			pr.Out.URL.RawPath = strings.TrimPrefix(pr.Out.URL.RawPath, webuiPrefix)
			pr.SetURL(target)
			// qbittorrent rejects an Origin or Referer that differs from its
			// Host. sameOrigin below has already done that job.
			pr.Out.Header.Del("Origin")
			pr.Out.Header.Del("Referer")
			dropAppCredentials(pr.Out)
		},
		ModifyResponse: func(res *http.Response) error {
			// Keep qbittorrent's login cookie to its own part of this site.
			cookies := res.Cookies()
			if len(cookies) == 0 {
				return nil
			}
			res.Header.Del("Set-Cookie")
			for _, c := range cookies {
				c.Path = webuiPrefix + "/"
				res.Header.Add("Set-Cookie", c.String())
			}
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, _ error) {
			http.Error(w, "qBittorrent is not reachable. Check that it is running on the qBittorrent page.", http.StatusBadGateway)
		},
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !sameOrigin(r) {
			writeError(w, http.StatusForbidden, "Cross-origin request refused.")
			return
		}
		proxy.ServeHTTP(w, r)
	})
}

// dropAppCredentials stops this app's session and API key reaching qbittorrent.
func dropAppCredentials(r *http.Request) {
	cookies := r.Cookies()
	r.Header.Del("Cookie")
	for _, c := range cookies {
		if c.Name != auth.CookieName {
			r.AddCookie(c)
		}
	}
	r.Header.Del("X-API-Key")
	r.Header.Del("X-API-User")
}

// sameOrigin reports whether a request that can change something came from
// this site. A browser always sends Origin on a cross-origin POST.
func sameOrigin(r *http.Request) bool {
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		return true
	}
	from := r.Header.Get("Origin")
	if from == "" {
		from = r.Header.Get("Referer")
	}
	if from == "" {
		return true // not a browser
	}
	u, err := url.Parse(from)
	return err == nil && u.Host == r.Host
}
