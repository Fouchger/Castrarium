// Advanced WebUI/path settings, applied through qBittorrent's own WebUI API
// rather than by hand-editing qBittorrent.conf: unlike the WebUI login
// credentials (SetWebUICredentials), which must be pre-seeded into the file
// before qbittorrent has ever started (there's no other way to log in the
// very first time), these only ever need to change once qbittorrent is
// already running and reachable — so going through its own documented
// setPreferences API avoids re-guessing qBittorrent.conf's on-disk format a
// second time (see the credentials bug this package's git history fixed).
package qbittorrent

// AdvancedSettings is the subset of qBittorrent's own preferences this app
// lets a user tune beyond the WebUI login credentials: the reverse-proxy/LAN
// auth toggles and the on-disk download paths, confirmed against a real,
// working qBittorrent.conf.
type AdvancedSettings struct {
	// AuthSubnetWhitelist/AuthSubnetWhitelistEnabled let requests from the
	// listed CIDR ranges (the user's own LAN) skip WebUI login entirely.
	AuthSubnetWhitelist        string `json:"authSubnetWhitelist"`
	AuthSubnetWhitelistEnabled bool   `json:"authSubnetWhitelistEnabled"`
	// LocalHostAuth, when false, skips WebUI login for requests from
	// qbittorrent's own loopback (useful when something inside the same
	// container/network calls its WebUI API without wanting to log in).
	LocalHostAuth bool `json:"localHostAuth"`
	// HostHeaderValidation, when false, stops qbittorrent rejecting WebUI
	// requests whose Host header isn't exactly "localhost" or its own
	// configured domain — needed whenever it's reached through a reverse
	// proxy, which is how Castrarium's own UI reaches it.
	HostHeaderValidation bool `json:"hostHeaderValidation"`

	DefaultSavePath                string `json:"defaultSavePath"`
	TempPath                       string `json:"tempPath"`
	FinishedTorrentBackupDirectory string `json:"finishedTorrentBackupDirectory"`
	TorrentBackupDirectory         string `json:"torrentBackupDirectory"`
}

// DefaultAdvancedSettings mirrors the values from a real, working
// qBittorrent.conf, used both as this app's shipped defaults and as the
// fallback whenever qbittorrent can't currently be reached to read its live
// values (not running yet, wrong credentials, etc.).
func DefaultAdvancedSettings() AdvancedSettings {
	return AdvancedSettings{
		AuthSubnetWhitelist:            "192.168.30.0/24, 192.168.20.0/24",
		AuthSubnetWhitelistEnabled:     true,
		LocalHostAuth:                  false,
		HostHeaderValidation:           false,
		DefaultSavePath:                "/data/downloads/torrents/others/",
		TempPath:                       "/data/downloads/torrents/incomplete/",
		FinishedTorrentBackupDirectory: "/data/downloads/torrents/indexes/completed",
		TorrentBackupDirectory:         "/data/downloads/torrents/indexes",
	}
}

// toPreferences converts s into the JSON keys qBittorrent's own
// /api/v2/app/setPreferences endpoint expects (see
// https://github.com/qbittorrent/qBittorrent/wiki/WebUI-API-(qBittorrent-5.0)#set-application-preferences).
func (s AdvancedSettings) toPreferences() map[string]interface{} {
	return map[string]interface{}{
		"web_ui_auth_subnet_whitelist_enabled":  s.AuthSubnetWhitelistEnabled,
		"web_ui_auth_subnet_whitelist":           s.AuthSubnetWhitelist,
		"bypass_local_auth":                      !s.LocalHostAuth,
		"web_ui_host_header_validation_enabled":  s.HostHeaderValidation,
		"save_path":                              s.DefaultSavePath,
		"temp_path_enabled":                      s.TempPath != "",
		"temp_path":                               s.TempPath,
		"export_dir_fin":                          s.FinishedTorrentBackupDirectory,
		"export_dir":                               s.TorrentBackupDirectory,
	}
}

// fromPreferences reads back the subset of qBittorrent's
// /api/v2/app/preferences response this package cares about, falling back
// to def for any key that's missing or the wrong type.
func fromPreferences(prefs map[string]interface{}, def AdvancedSettings) AdvancedSettings {
	return AdvancedSettings{
		AuthSubnetWhitelist:            prefString(prefs, "web_ui_auth_subnet_whitelist", def.AuthSubnetWhitelist),
		AuthSubnetWhitelistEnabled:     prefBool(prefs, "web_ui_auth_subnet_whitelist_enabled", def.AuthSubnetWhitelistEnabled),
		LocalHostAuth:                  !prefBool(prefs, "bypass_local_auth", !def.LocalHostAuth),
		HostHeaderValidation:           prefBool(prefs, "web_ui_host_header_validation_enabled", def.HostHeaderValidation),
		DefaultSavePath:                prefString(prefs, "save_path", def.DefaultSavePath),
		TempPath:                       prefString(prefs, "temp_path", def.TempPath),
		FinishedTorrentBackupDirectory: prefString(prefs, "export_dir_fin", def.FinishedTorrentBackupDirectory),
		TorrentBackupDirectory:         prefString(prefs, "export_dir", def.TorrentBackupDirectory),
	}
}

func prefString(prefs map[string]interface{}, key, def string) string {
	if v, ok := prefs[key].(string); ok {
		return v
	}
	return def
}

func prefBool(prefs map[string]interface{}, key string, def bool) bool {
	if v, ok := prefs[key].(bool); ok {
		return v
	}
	return def
}
