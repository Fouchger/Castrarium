package httpapi

import (
	"testing"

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
