// Translated from Lidarr (GPL-3.0), https://github.com/Lidarr/Lidarr:
// src/NzbDrone.Core/MediaCover/MediaCoverProxy.cs and src/Lidarr.Http/Frontend/Mappers/MediaCoverProxyMapper.cs.
// See THIRD_PARTY_LICENSES/lidarr/NOTICE.md.

package server

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"sort"
	"sync"
	"time"

	"castrarium/internal/musicbrainz"

	"golang.org/x/sync/singleflight"
)

// Covers of artists that are not in the library yet (the candidates of Library Import) go through a proxy, the way
// Lidarr's MediaCoverProxy does it: the server makes a hash for each artist it shows, remembers it for 24 hours, and
// hands the browser /api/v1/library/cover-proxy/<hash>. That route looks the hash up (one the server never made is
// refused), finds the artist's cover on the Cover Art Archive when it is asked for, and streams it. Nothing is
// stored on disk, and the browser never contacts the archive.

const (
	coverProxyTTL  = 24 * time.Hour
	coverProxyMax  = 2000 // hashes kept at once; the oldest go first
	coverProxySize = 250
)

type coverProxyEntry struct {
	artist  string // MusicBrainz id of the artist
	expires time.Time
	rg      string // the release group whose cover shows; "" until looked up
	none    bool   // the artist has no cover
}

type coverProxyCache struct {
	mu     sync.Mutex
	m      map[string]*coverProxyEntry
	flight singleflight.Group
}

func proxyHash(artistMBID string) string {
	sum := sha256.Sum256([]byte(artistMBID))
	return hex.EncodeToString(sum[:])
}

// coverProxyURL registers an artist and returns the address of its cover.
func (d *discoverAPI) coverProxyURL(artistMBID string) string {
	c := &d.cproxy
	h := proxyHash(artistMBID)
	now := time.Now()
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.m == nil {
		c.m = map[string]*coverProxyEntry{}
	}
	if e, ok := c.m[h]; ok {
		e.expires = now.Add(coverProxyTTL)
	} else {
		if len(c.m) >= coverProxyMax {
			for k, e := range c.m {
				if now.After(e.expires) {
					delete(c.m, k)
				}
			}
			if len(c.m) >= coverProxyMax { // still full: drop the ones that expire first
				type kv struct {
					k string
					t time.Time
				}
				all := make([]kv, 0, len(c.m))
				for k, e := range c.m {
					all = append(all, kv{k, e.expires})
				}
				sort.Slice(all, func(i, j int) bool { return all[i].t.Before(all[j].t) })
				for _, x := range all[:len(all)/10+1] {
					delete(c.m, x.k)
				}
			}
		}
		c.m[h] = &coverProxyEntry{artist: artistMBID, expires: now.Add(coverProxyTTL)}
	}
	return "/api/v1/library/cover-proxy/" + h
}

func (c *coverProxyCache) find(h string) (coverProxyEntry, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.m[h]
	if !ok || time.Now().After(e.expires) {
		delete(c.m, h)
		return coverProxyEntry{}, false
	}
	return *e, true
}

func (c *coverProxyCache) setRG(h, rg string, none bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if e, ok := c.m[h]; ok {
		e.rg, e.none = rg, none
	}
}

// latestAlbum picks the release group whose cover stands for an artist: the latest one already released, else the
// earliest one still to come (the same choice the library makes for an artist it holds).
func latestAlbum(rgs []musicbrainz.ReleaseGroup) string {
	now := time.Now()
	best := -1
	for i, g := range rgs {
		if best < 0 {
			best = i
			continue
		}
		b := rgs[best]
		released := func(x musicbrainz.ReleaseGroup) bool { return x.Date != nil && !x.Date.After(now) }
		switch {
		case released(g) && !released(b):
			best = i
		case released(g) && released(b) && g.Date.After(*b.Date):
			best = i
		case !released(g) && !released(b) && g.Date != nil && (b.Date == nil || g.Date.Before(*b.Date)):
			best = i
		}
	}
	if best < 0 {
		return ""
	}
	return rgs[best].MBID
}

// coverProxy is GET /api/v1/library/cover-proxy/{hash}.
func (lm *libraryMusic) coverProxy(w http.ResponseWriter, r *http.Request) {
	h := r.PathValue("hash")
	c := &lm.d.cproxy
	e, ok := c.find(h)
	if !ok {
		writeErr(w, http.StatusNotFound, "Cover not found.")
		return
	}
	if e.none {
		writeErr(w, http.StatusNotFound, "No cover.")
		return
	}
	rg := e.rg
	if rg == "" {
		v, err, _ := c.flight.Do("rg:"+h, func() (any, error) {
			rgs, err := lm.d.mb.ReleaseGroups(r.Context(), e.artist)
			if err != nil {
				return "", err
			}
			id := latestAlbum(standardAlbums(rgs))
			c.setRG(h, id, id == "")
			return id, nil
		})
		if err != nil {
			lm.d.log.Warn("library: could not look up a cover", "artist", e.artist, "err", err)
			writeErr(w, http.StatusBadGateway, "The cover could not be fetched.")
			return
		}
		if rg, _ = v.(string); rg == "" {
			writeErr(w, http.StatusNotFound, "No cover.")
			return
		}
	}
	b, ct, err := lm.d.mb.Cover(r.Context(), rg, coverProxySize)
	if errors.Is(err, musicbrainz.ErrNotFound) {
		c.setRG(h, rg, true)
		writeErr(w, http.StatusNotFound, "No cover.")
		return
	}
	if err != nil {
		lm.d.log.Warn("library: could not fetch a cover", "artist", e.artist, "err", err)
		writeErr(w, http.StatusBadGateway, "The cover could not be fetched.")
		return
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "private, max-age=3600")
	_, _ = w.Write(b)
}
