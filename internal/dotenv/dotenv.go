// Package dotenv reads and writes a simple KEY=VALUE .env file, preserving
// every line it doesn't touch (comments, blank lines, unrelated keys) so
// that Settings > Downloaders can update just the gluetun/qbittorrent keys
// it owns in the project's single .env file without clobbering the rest.
package dotenv

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// Read parses a .env file into a key->value map. A missing file is not an
// error: it's treated as empty, since the file is created lazily on first
// save (see Write).
func Read(path string) (map[string]string, error) {
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()

	out := map[string]string{}
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		out[strings.TrimSpace(key)] = unquote(strings.TrimSpace(value))
	}
	return out, scanner.Err()
}

// ErrInvalidValue is returned for a value that cannot be stored on one line.
var ErrInvalidValue = errors.New("values cannot contain line breaks")

// writeMu keeps two saves from each rewriting the file from the same old copy.
var writeMu sync.Mutex

// Write merges updates into the .env file at path, creating it if it
// doesn't exist. Existing lines (including comments) are kept as-is except
// for keys present in updates, which are replaced in place; keys in
// updates that aren't already in the file are appended at the end.
func Write(path string, updates map[string]string) error {
	// The file holds one setting per line.
	for key, value := range updates {
		if strings.ContainsAny(key, "\r\n\x00=") || strings.ContainsAny(value, "\r\n\x00") {
			return fmt.Errorf("%s: %w", key, ErrInvalidValue)
		}
	}

	writeMu.Lock()
	defer writeMu.Unlock()

	// A file that exists but cannot be read must not be rewritten: every key
	// not in updates would be lost.
	existingLines, err := readLines(path)
	if err != nil {
		return err
	}
	seen := map[string]bool{}

	var out []string
	for _, line := range existingLines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			out = append(out, line)
			continue
		}
		key, _, ok := strings.Cut(trimmed, "=")
		if !ok {
			out = append(out, line)
			continue
		}
		key = strings.TrimSpace(key)
		if value, isUpdate := updates[key]; isUpdate {
			out = append(out, key+"="+quote(value))
			seen[key] = true
			continue
		}
		out = append(out, line)
	}

	for _, key := range sortedNewKeys(updates, seen) {
		out = append(out, key+"="+quote(updates[key]))
	}
	return os.WriteFile(path, []byte(strings.Join(out, "\n")+"\n"), 0o600)
}

func readLines(path string) ([]string, error) {
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var lines []string
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
	}
	return lines, scanner.Err()
}

// sortedNewKeys returns the keys of updates not already in seen, sorted, so
// repeated writes append new keys in a stable, deterministic order.
func sortedNewKeys(updates map[string]string, seen map[string]bool) []string {
	keys := make([]string, 0, len(updates))
	for k := range updates {
		if !seen[k] {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	return keys
}

// quote wraps a value in double quotes if it contains whitespace, a '#',
// quotes or a backslash, which a shell or Compose's own .env parser would
// otherwise read as a comment, a word boundary or an escape.
func quote(v string) string {
	if v == "" {
		return v
	}
	if strings.ContainsAny(v, " \t#\"'\\") {
		return strconv.Quote(v)
	}
	return v
}

func unquote(v string) string {
	if len(v) >= 2 && v[0] == '"' && v[len(v)-1] == '"' {
		if u, err := strconv.Unquote(v); err == nil {
			return u
		}
	}
	return v
}
