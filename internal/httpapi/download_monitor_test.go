package httpapi

import "testing"

// TestCompletedTorrentStatesIncludesQbittorrent5Stopped guards against a
// regression (#289): qBittorrent 5 renamed "pausedUP" to "stoppedUP", and
// without it listed here a completed-and-stopped torrent on qBittorrent 5
// was never recognized as finished, so it never imported.
func TestCompletedTorrentStatesIncludesQbittorrent5Stopped(t *testing.T) {
	if !completedTorrentStates["stoppedUP"] {
		t.Error(`expected "stoppedUP" to be treated as a completed state`)
	}
}
