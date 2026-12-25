package httpapi

import (
	"testing"

	"github.com/Fouchger/Castrarium/internal/dockerctl"
	"github.com/Fouchger/Castrarium/internal/qbittorrent"
)

func TestTorrentStillActiveByHash(t *testing.T) {
	torrents := []qbittorrent.Torrent{
		{Hash: "abc123", Name: "Some.Other.Release"},
	}
	if !torrentStillActive(torrents, "abc123", "Some.Release.Title") {
		t.Error("expected a hash match to report the torrent as still active")
	}
}

func TestTorrentStillActiveByName(t *testing.T) {
	torrents := []qbittorrent.Torrent{
		{Hash: "", Name: "Some.Release.Title"},
	}
	if !torrentStillActive(torrents, "", "Some.Release.Title") {
		t.Error("expected a name match (empty hash) to report the torrent as still active")
	}
}

func TestTorrentStillActiveNoMatch(t *testing.T) {
	torrents := []qbittorrent.Torrent{
		{Hash: "zzz999", Name: "Unrelated.Release"},
	}
	if torrentStillActive(torrents, "abc123", "Some.Release.Title") {
		t.Error("expected no match to report the torrent as not active")
	}
}

func TestTorrentStillActiveEmptyQueue(t *testing.T) {
	if torrentStillActive(nil, "abc123", "Some.Release.Title") {
		t.Error("expected an empty queue to report not active")
	}
}

func TestGluetunHealthy(t *testing.T) {
	cases := []struct {
		name   string
		status dockerctl.Status
		want   bool
	}{
		{"running and healthy", dockerctl.Status{Exists: true, Running: true, Health: "healthy"}, true},
		{"running but starting", dockerctl.Status{Exists: true, Running: true, Health: "starting"}, false},
		{"running but unhealthy", dockerctl.Status{Exists: true, Running: true, Health: "unhealthy"}, false},
		{"running with no healthcheck recorded", dockerctl.Status{Exists: true, Running: true, Health: ""}, false},
		{"not running", dockerctl.Status{Exists: true, Running: false, Health: "healthy"}, false},
		{"container not created", dockerctl.Status{Exists: false}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := gluetunHealthy(c.status); got != c.want {
				t.Errorf("gluetunHealthy(%+v) = %v, want %v", c.status, got, c.want)
			}
		})
	}
}
