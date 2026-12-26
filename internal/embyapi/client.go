// Package embyapi is Emby's media-server client (#297). Emby and Jellyfin
// share a common ancestor (Jellyfin forked Emby's open-source server in
// 2018) and still speak the same wire protocol for everything this app
// needs: X-Emby-Authorization/X-Emby-Token headers, AuthenticateByName,
// System/Info, Library/VirtualFolders, Items with ProviderIds, and
// Library/Refresh. Rather than duplicate internal/jellyfinapi's client for a
// protocol that is already identical, this package reuses it directly (the
// Castrarium ID P1.91/#297 scope explicitly asks to share this generalization
// with #296 rather than repeat it).
package embyapi

import "github.com/Fouchger/Castrarium/internal/jellyfinapi"

type (
	Client     = jellyfinapi.Client
	AuthUser   = jellyfinapi.AuthUser
	AuthResult = jellyfinapi.AuthResult
	SystemInfo = jellyfinapi.SystemInfo
	Library    = jellyfinapi.Library
	Item       = jellyfinapi.Item
)

// NewClient builds a client against an Emby server's base URL, e.g.
// "https://emby.example.com" or "http://192.168.1.10:8096".
func NewClient(baseURL string) *Client {
	return jellyfinapi.NewClient(baseURL)
}
