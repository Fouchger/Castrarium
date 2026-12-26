// Package applog is Castrarium's structured application log: every entry
// still goes to stdout (so `docker logs` keeps working unchanged) and is
// also appended as a JSON line to a log file, so Settings > Logs can read
// history back after a restart without keeping anything in memory.
package applog

import (
	"bufio"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Fouchger/Castrarium/internal/redact"
)

type Entry struct {
	Timestamp time.Time      `json:"timestamp"`
	Level     string         `json:"level"`
	Label     string         `json:"label,omitempty"`
	Message   string         `json:"message"`
	Data      map[string]any `json:"data,omitempty"`
}

var (
	mu       sync.Mutex
	file     *os.File
	filePath string
	fileSize int64
)

// maxFileSize is where the log rolls over to a single ".1" backup, so the two
// together stay under twice this. A variable so tests can shrink it.
var maxFileSize int64 = 10 << 20

// rotate moves the current file aside and starts a new one. The caller must
// hold mu. On failure logging carries on in the old file.
func rotate() {
	if err := os.Rename(filePath, filePath+".1"); err != nil {
		return
	}
	f, err := os.OpenFile(filePath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	file.Close()
	file, fileSize = f, 0
}

// Init opens (creating if needed) the log file at path, which every
// subsequent call in this package appends to. Safe to call with an empty
// path (e.g. in tests) — entries then only go to stdout.
func Init(path string) error {
	if path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("applog: create log directory: %w", err)
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("applog: open log file: %w", err)
	}
	var size int64
	if info, err := f.Stat(); err == nil {
		size = info.Size()
	}
	mu.Lock()
	file, filePath, fileSize = f, path, size
	mu.Unlock()
	return nil
}

func write(level, label, message string, data map[string]any) {
	message = redact.String(message)
	e := Entry{Timestamp: time.Now().UTC(), Level: level, Label: label, Message: message, Data: data}

	if b, err := json.Marshal(e); err == nil {
		mu.Lock()
		if file != nil {
			if fileSize >= maxFileSize {
				rotate()
			}
			n, _ := file.Write(append(b, '\n'))
			fileSize += int64(n)
		}
		mu.Unlock()
	}

	if label != "" {
		log.Printf("[%s] %s: %s", strings.ToUpper(level), label, message)
	} else {
		log.Printf("[%s] %s", strings.ToUpper(level), message)
	}
}

func Debugf(label, format string, args ...any) { write("debug", label, fmt.Sprintf(format, args...), nil) }
func Infof(label, format string, args ...any)  { write("info", label, fmt.Sprintf(format, args...), nil) }
func Warnf(label, format string, args ...any)  { write("warn", label, fmt.Sprintf(format, args...), nil) }
func Errorf(label, format string, args ...any) { write("error", label, fmt.Sprintf(format, args...), nil) }

// Fatalf logs at error level, same as the others, then exits the process —
// a drop-in replacement for the standard library's log.Fatalf.
func Fatalf(label, format string, args ...any) {
	write("error", label, fmt.Sprintf(format, args...), nil)
	os.Exit(1)
}

// levelsAtOrAbove mirrors upstream Seerr's own cascading severity filter:
// picking "warn" shows warn and error, "info" shows info/warn/error, and so
// on, with "debug" (the default) showing everything.
func levelsAtOrAbove(filter string) map[string]bool {
	order := []string{"debug", "info", "warn", "error"}
	start := 0
	for i, l := range order {
		if l == filter {
			start = i
			break
		}
	}
	allowed := make(map[string]bool, len(order)-start)
	for _, l := range order[start:] {
		allowed[l] = true
	}
	return allowed
}

type QueryOptions struct {
	Take   int
	Skip   int
	Filter string // "debug" (default), "info", "warn" or "error"
	Search string
}

type QueryResult struct {
	Entries []Entry
	Total   int
}

// Query reads the log file back (most recent first), applying the same
// filter/search/pagination semantics as upstream's GET /api/v1/settings/logs.
func Query(path string, opts QueryOptions) (QueryResult, error) {
	take := opts.Take
	if take <= 0 {
		take = 25
	}
	allowed := levelsAtOrAbove(opts.Filter)

	var searchRe *regexp.Regexp
	if opts.Search != "" {
		searchRe = regexp.MustCompile("(?i)" + regexp.QuoteMeta(opts.Search))
	}

	mu.Lock()
	if file != nil {
		file.Sync()
	}
	mu.Unlock()

	matched := []Entry{}
	for _, p := range []string{path + ".1", path} {
		if err := readEntries(p, func(e Entry) {
			if allowed[e.Level] && (searchRe == nil || matchesSearch(e, searchRe)) {
				matched = append(matched, e)
			}
		}); err != nil {
			return QueryResult{}, err
		}
	}

	sort.SliceStable(matched, func(i, j int) bool {
		return matched[i].Timestamp.After(matched[j].Timestamp)
	})

	total := len(matched)
	start := max(opts.Skip, 0)
	if start > total {
		start = total
	}
	end := start + take
	if end > total {
		end = total
	}

	return QueryResult{Entries: matched[start:end], Total: total}, nil
}

// readEntries calls add for every entry in the file at path, if it exists.
func readEntries(path string, add func(Entry)) error {
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		var e Entry
		if err := json.Unmarshal(line, &e); err != nil {
			continue
		}
		// Entries written before redaction was added may still hold URLs.
		e.Message = redact.String(e.Message)
		add(e)
	}
	return scanner.Err()
}

func matchesSearch(e Entry, re *regexp.Regexp) bool {
	if re.MatchString(e.Label) || re.MatchString(e.Message) {
		return true
	}
	for _, v := range deepValueStrings(e.Data) {
		if re.MatchString(v) {
			return true
		}
	}
	return false
}

func deepValueStrings(data map[string]any) []string {
	var values []string
	for _, v := range data {
		switch val := v.(type) {
		case string:
			values = append(values, val)
		case float64:
			values = append(values, fmt.Sprintf("%v", val))
		case map[string]any:
			values = append(values, deepValueStrings(val)...)
		}
	}
	return values
}
