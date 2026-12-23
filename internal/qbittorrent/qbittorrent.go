// Package qbittorrent writes qBittorrent's own WebUI username/password
// directly into its config file, in its own on-disk format, instead of
// logging into its WebUI API after the fact: qbittorrent has no
// environment variable for this (see docker-compose.yml's qbittorrent
// service), and the only alternative — scraping its auto-generated
// first-boot password out of container logs, then calling its WebUI API —
// raced qbittorrent's own startup (and gluetun's, which it shares a
// network with) in practice. Pre-seeding the config file avoids all of
// that: qbittorrent simply reads the credentials we wrote the next time it
// starts.
package qbittorrent

import (
	"crypto/rand"
	"crypto/sha512"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/crypto/pbkdf2"
)

// These match qBittorrent's own choices exactly (see its
// src/base/utils/password.cpp): a password hashed any other way, or with
// different parameters, is simply rejected as invalid — there is no
// flexibility here to get "close enough".
const (
	pbkdf2Iterations = 100000
	pbkdf2KeyLength  = 64
	pbkdf2SaltLength = 16
)

// hashPassword computes qBittorrent's own PBKDF2-HMAC-SHA512 password
// hash, formatted exactly as qBittorrent.conf stores it: a Qt QByteArray
// literal wrapping "base64(salt):base64(key)" (see
// Preferences::setWebUIPassword and Utils::Password::PBKDF2::generate in
// qBittorrent's source), quoted — Qt's own INI writer quotes a value
// containing "/" (both base64 fields can contain one), confirmed against a
// real qBittorrent.conf's Password_PBKDF2 line.
func hashPassword(password string) (string, error) {
	salt := make([]byte, pbkdf2SaltLength)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generating salt: %w", err)
	}
	key := pbkdf2.Key([]byte(password), salt, pbkdf2Iterations, pbkdf2KeyLength, sha512.New)
	return fmt.Sprintf(`"@ByteArray(%s:%s)"`, base64.StdEncoding.EncodeToString(salt), base64.StdEncoding.EncodeToString(key)), nil
}

// ConfigPath is where qBittorrent.conf lives under the appdata directory
// bind-mounted into the qbittorrent container's /config (the
// lscr.io/linuxserver/qbittorrent image's standard layout).
func ConfigPath(appdataDir string) string {
	return filepath.Join(appdataDir, "qBittorrent", "qBittorrent.conf")
}

// SetWebUICredentials writes username/password directly into
// qBittorrent.conf's own [WebUI] section (confirmed against a real
// qBittorrent.conf — Qt's QSettings nests a "/"-separated key like
// "WebUI/Username" into a section of its own rather than keeping it flat
// under [Preferences], which is where an earlier version of this function
// mistakenly wrote it instead: that config just never took effect),
// preserving every other line already in the file (qBittorrent itself
// writes many more settings there that this package has no business
// reformatting) and creating the file and section if either is missing.
//
// Only safe to call while qbittorrent is not running: it has its own
// in-memory copy of this file and can flush it back to disk at any time,
// which would silently undo this change. Callers should stop qbittorrent
// first (if it was running) and start it again afterward — see
// handleSaveQbittorrentSettings.
func SetWebUICredentials(confPath, username, password string) error {
	hash, err := hashPassword(password)
	if err != nil {
		return err
	}

	existing, err := os.ReadFile(confPath)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("reading %s: %w", confPath, err)
	}

	var lines []string
	if len(existing) > 0 {
		lines = strings.Split(strings.TrimRight(string(existing), "\n"), "\n")
	}

	// Cleans up the dead [Preferences] entries an earlier, broken version
	// of this function wrote (WebUI\Username / WebUI\Password_PBKDF2):
	// qbittorrent never read them from there, so they never took effect,
	// but they'd otherwise sit in the file as confusing, inert clutter
	// once the real ones below start working.
	lines = removeINIKey(lines, "Preferences", `WebUI\Username`)
	lines = removeINIKey(lines, "Preferences", `WebUI\Password_PBKDF2`)

	lines = setINIKey(lines, "WebUI", "Username", username)
	lines = setINIKey(lines, "WebUI", "Password_PBKDF2", hash)

	if err := os.MkdirAll(filepath.Dir(confPath), 0o755); err != nil {
		return fmt.Errorf("creating %s: %w", filepath.Dir(confPath), err)
	}
	if err := os.WriteFile(confPath, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		return fmt.Errorf("writing %s: %w", confPath, err)
	}
	return nil
}

// setINIKey finds "key=" inside "[section]" among lines and replaces its
// value, or appends the section and/or key if either is missing. A
// minimal, dependency-free INI editor: it only ever touches the one line
// it's asked for, leaving every comment, blank line and unrelated setting
// exactly where it found them.
func setINIKey(lines []string, section, key, value string) []string {
	sectionHeader := "[" + section + "]"
	keyPrefix := key + "="

	sectionStart := -1
	for i, line := range lines {
		if strings.TrimSpace(line) == sectionHeader {
			sectionStart = i
			break
		}
	}
	if sectionStart == -1 {
		return append(lines, sectionHeader, keyPrefix+value)
	}

	sectionEnd := len(lines)
	for i := sectionStart + 1; i < len(lines); i++ {
		if strings.HasPrefix(strings.TrimSpace(lines[i]), "[") {
			sectionEnd = i
			break
		}
	}
	for i := sectionStart + 1; i < sectionEnd; i++ {
		if strings.HasPrefix(lines[i], keyPrefix) {
			lines[i] = keyPrefix + value
			return lines
		}
	}

	out := make([]string, 0, len(lines)+1)
	out = append(out, lines[:sectionStart+1]...)
	out = append(out, keyPrefix+value)
	out = append(out, lines[sectionStart+1:]...)
	return out
}

// removeINIKey deletes "key=..." from inside "[section]" among lines, if
// present. A no-op if the section or key doesn't exist.
func removeINIKey(lines []string, section, key string) []string {
	sectionHeader := "[" + section + "]"
	keyPrefix := key + "="

	sectionStart := -1
	for i, line := range lines {
		if strings.TrimSpace(line) == sectionHeader {
			sectionStart = i
			break
		}
	}
	if sectionStart == -1 {
		return lines
	}

	sectionEnd := len(lines)
	for i := sectionStart + 1; i < len(lines); i++ {
		if strings.HasPrefix(strings.TrimSpace(lines[i]), "[") {
			sectionEnd = i
			break
		}
	}
	for i := sectionStart + 1; i < sectionEnd; i++ {
		if strings.HasPrefix(lines[i], keyPrefix) {
			return append(lines[:i], lines[i+1:]...)
		}
	}
	return lines
}

// setINIKeyIfAbsent is setINIKey, but only when "key=" isn't already present
// inside "[section]" — used for pre-seeding shipped defaults (see
// AdvancedSettings.SeedIntoConfig) without ever overwriting a value
// qbittorrent itself, or a user, has already set.
func setINIKeyIfAbsent(lines []string, section, key, value string) []string {
	sectionHeader := "[" + section + "]"
	keyPrefix := key + "="

	sectionStart := -1
	for i, line := range lines {
		if strings.TrimSpace(line) == sectionHeader {
			sectionStart = i
			break
		}
	}
	if sectionStart != -1 {
		sectionEnd := len(lines)
		for i := sectionStart + 1; i < len(lines); i++ {
			if strings.HasPrefix(strings.TrimSpace(lines[i]), "[") {
				sectionEnd = i
				break
			}
		}
		for i := sectionStart + 1; i < sectionEnd; i++ {
			if strings.HasPrefix(lines[i], keyPrefix) {
				return lines
			}
		}
	}

	return setINIKey(lines, section, key, value)
}
