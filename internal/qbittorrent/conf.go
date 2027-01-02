package qbittorrent

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha512"
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"
)

// ConfInput is what Castrarium sets in qBittorrent.conf. The rest of the file is qBittorrent's own and is kept.
type ConfInput struct {
	User     string
	Password string // plain text; empty keeps the password the file already has
	SavePath string
	TempPath string
	Port     int
}

type kv struct{ key, val string }

// managed returns the sections and keys Castrarium writes: the defaults of the project owner's own setup (the
// qBittorrent.conf pasted on issue #135, with every secret and site-specific value left out) plus the input.
func managed(in ConfInput) []struct {
	section string
	keys    []kv
} {
	type sec = struct {
		section string
		keys    []kv
	}
	bt := []kv{
		{`Session\AddTorrentStopped`, "false"},
		{`Session\DefaultSavePath`, in.SavePath},
		{`Session\DisableAutoTMMByDefault`, "false"},
		{`Session\DisableAutoTMMTriggers\CategorySavePathChanged`, "false"},
		{`Session\DisableAutoTMMTriggers\DefaultSavePathChanged`, "false"},
		{`Session\ExcludedFileNames`, ""},
		{`Session\FinishedTorrentBackupDirectory`, "/data/downloads/torrents/indexes/completed"},
		{`Session\FinishedTorrentBackupDirectoryEnabled`, "true"},
		{`Session\Port`, strconv.Itoa(in.Port)},
		{`Session\QueueingSystemEnabled`, "false"},
		{`Session\SSL\Port`, "1495"},
		{`Session\ShareLimitAction`, "Stop"},
		{`Session\TempPath`, in.TempPath},
		{`Session\TempPathEnabled`, "true"},
		{`Session\TorrentBackupDirectory`, "/data/downloads/torrents/indexes"},
		{`Session\TorrentBackupEnabled`, "true"},
	}
	return []sec{
		{"Application", []kv{
			{`FileLogger\Age`, "1"}, {`FileLogger\AgeType`, "1"}, {`FileLogger\Backup`, "true"}, {`FileLogger\DeleteOld`, "true"},
			{`FileLogger\Enabled`, "true"}, {`FileLogger\MaxSizeBytes`, "66560"}, {`FileLogger\Path`, "/config/qBittorrent/logs"}}},
		{"AutoRun", []kv{{"enabled", "false"}, {"program", ""}}},
		{"BitTorrent", bt},
		{"Core", []kv{{"AutoDeleteAddedTorrentFile", "Never"}}},
		{"LegalNotice", []kv{{"Accepted", "true"}}},
		{"Network", []kv{{"PortForwardingEnabled", "false"}, {`Proxy\HostnameLookupEnabled`, "false"},
			{`Proxy\Profiles\BitTorrent`, "true"}, {`Proxy\Profiles\Misc`, "true"}, {`Proxy\Profiles\RSS`, "true"}}},
		{"Preferences", []kv{{`Connection\ResolvePeerCountries`, "true"}, {`General\Locale`, "en"}, {`MailNotification\req_auth`, "true"}}},
		{"RSS", []kv{{`AutoDownloader\DownloadRepacks`, "true"}}},
		{"WebUI", []kv{{"Address", "*"}, {`HTTPS\Enabled`, "false"}, {"ServerDomains", "*"}}},
	}
}

// PasswordHash is how qBittorrent stores a Web UI password: PBKDF2-HMAC-SHA512, 100000 rounds, a random 16 byte salt.
func PasswordHash(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	return passwordHashWith(password, salt)
}

func passwordHashWith(password string, salt []byte) (string, error) {
	key, err := pbkdf2.Key(sha512.New, password, salt, 100000, 64)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("@ByteArray(%s:%s)", base64.StdEncoding.EncodeToString(salt), base64.StdEncoding.EncodeToString(key)), nil
}

// MergeConf returns the text of qBittorrent.conf after Castrarium's keys are set in existing (which may be empty).
// Keys that are not Castrarium's, and comments, stay as they are. A section or key that is missing is added.
func MergeConf(existing string, in ConfInput) (string, error) {
	set := managed(in)
	if in.User != "" {
		pref := []kv{{`WebUI\Username`, in.User}}
		if in.Password != "" {
			h, err := PasswordHash(in.Password)
			if err != nil {
				return "", err
			}
			pref = append(pref, kv{`WebUI\Password_PBKDF2`, h})
		}
		for i := range set {
			if set[i].section == "Preferences" {
				set[i].keys = append(set[i].keys, pref...)
			}
		}
	}
	lines := strings.Split(strings.ReplaceAll(existing, "\r\n", "\n"), "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	// Section name -> [start, end) line range of its key lines.
	find := func(name string) (start, end int, ok bool) {
		for i, l := range lines {
			if strings.TrimSpace(l) == "["+name+"]" {
				start, ok = i+1, true
				end = len(lines)
				for j := start; j < len(lines); j++ {
					if t := strings.TrimSpace(lines[j]); strings.HasPrefix(t, "[") && strings.HasSuffix(t, "]") {
						end = j
						break
					}
				}
				return
			}
		}
		return 0, 0, false
	}
	for _, s := range set {
		start, end, ok := find(s.section)
		if !ok {
			if len(lines) > 0 {
				lines = append(lines, "")
			}
			lines = append(lines, "["+s.section+"]")
			for _, k := range s.keys {
				lines = append(lines, k.key+"="+k.val)
			}
			continue
		}
		for _, k := range s.keys {
			done := false
			for i := start; i < end; i++ {
				if key, _, found := strings.Cut(lines[i], "="); found && strings.TrimSpace(key) == k.key {
					lines[i] = k.key + "=" + k.val
					done = true
					break
				}
			}
			if !done {
				lines = append(lines[:end], append([]string{k.key + "=" + k.val}, lines[end:]...)...)
				end++
			}
		}
	}
	return strings.Join(lines, "\n") + "\n", nil
}
