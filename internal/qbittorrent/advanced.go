// Advanced WebUI/path settings. Changing them once qbittorrent is already
// running goes through its own documented WebUI setPreferences API rather
// than hand-editing qBittorrent.conf, to avoid re-guessing its on-disk
// format a second time (see the credentials bug this package's git history
// fixed). But — like the WebUI login credentials (SetWebUICredentials) —
// this app's shipped defaults are also pre-seeded directly into the file
// the first time qBittorrent credentials are saved (see SeedIntoConfig),
// so a fresh install needs no separate manual trip through the Advanced
// Settings page to match the real, working config this app replicates.
package qbittorrent

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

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

// DefaultAdvancedSettings mirrors the paths from a real, working
// qBittorrent.conf, used both as this app's shipped defaults and as the
// fallback whenever qbittorrent can't currently be reached to read its live
// values (not running yet, wrong credentials, etc.). No network may skip the
// WebUI login unless the user adds it.
func DefaultAdvancedSettings() AdvancedSettings {
	return AdvancedSettings{
		AuthSubnetWhitelist:            "",
		AuthSubnetWhitelistEnabled:     false,
		LocalHostAuth:                  false,
		HostHeaderValidation:           true,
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

// SeedIntoConfig pre-seeds s directly into qBittorrent.conf — one key at a
// time, and only when that key isn't already present — so a fresh install
// starts out matching the real, working config this app replicates without
// anyone having to separately visit the Advanced Settings page first. Never
// overwrites a key that's already there: once qbittorrent itself has
// written a value (or a user has changed one via the live API), this must
// not clobber it. Also sets LegalNotice/Accepted so qbittorrent doesn't
// show its EULA prompt on first login.
//
// Like SetWebUICredentials, only safe to call while qbittorrent is not
// running.
func SeedIntoConfig(confPath string, s AdvancedSettings) error {
	existing, err := os.ReadFile(confPath)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("reading %s: %w", confPath, err)
	}

	var lines []string
	if len(existing) > 0 {
		lines = strings.Split(strings.TrimRight(string(existing), "\n"), "\n")
	}

	lines = setINIKeyIfAbsent(lines, "WebUI", "AuthSubnetWhitelist", s.AuthSubnetWhitelist)
	lines = setINIKeyIfAbsent(lines, "WebUI", "AuthSubnetWhitelistEnabled", strconv.FormatBool(s.AuthSubnetWhitelistEnabled))
	lines = setINIKeyIfAbsent(lines, "WebUI", "LocalHostAuth", strconv.FormatBool(s.LocalHostAuth))
	lines = setINIKeyIfAbsent(lines, "WebUI", "HostHeaderValidation", strconv.FormatBool(s.HostHeaderValidation))

	lines = setINIKeyIfAbsent(lines, "BitTorrent", `Session\DefaultSavePath`, s.DefaultSavePath)
	lines = setINIKeyIfAbsent(lines, "BitTorrent", `Session\TempPath`, s.TempPath)
	lines = setINIKeyIfAbsent(lines, "BitTorrent", `Session\TempPathEnabled`, strconv.FormatBool(s.TempPath != ""))
	lines = setINIKeyIfAbsent(lines, "BitTorrent", `Session\FinishedTorrentBackupDirectory`, s.FinishedTorrentBackupDirectory)
	lines = setINIKeyIfAbsent(lines, "BitTorrent", `Session\TorrentBackupDirectory`, s.TorrentBackupDirectory)

	lines = setINIKeyIfAbsent(lines, "LegalNotice", "Accepted", "true")

	if err := os.MkdirAll(filepath.Dir(confPath), 0o755); err != nil {
		return fmt.Errorf("creating %s: %w", filepath.Dir(confPath), err)
	}
	if err := os.WriteFile(confPath, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		return fmt.Errorf("writing %s: %w", confPath, err)
	}
	return nil
}
