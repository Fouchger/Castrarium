// Package scan reads the titles in a media server's enabled libraries into the database, in the
// background, with progress that the setup wizard and settings pages can show and cancel.
package scan

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Library is one library to scan.
type Library struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Type    string `json:"type"` // movie or show
	Enabled bool   `json:"enabled"`
}

// Item is one title found on the media server.
type Item struct {
	ExternalID string
	Title      string
	Year       int
	TMDB, TVDB int64
	IMDB       string
	AddedAt    time.Time
	// Seasons is what a series holds on the server; nil means unknown, and the stored seasons are left alone.
	Seasons []Season
}

// Season is one season of a series on the media server. Episodes is 0 when the server did not say.
type Season struct{ Number, Episodes int }

// Source lists the titles of a library, a page at a time. total is the number of titles in the library.
type Source interface {
	Items(ctx context.Context, lib Library, start, size int) (items []Item, total int, err error)
}

// Status is what the progress bar shows: progress through the current library.
type Status struct {
	Running        bool      `json:"running"`
	Progress       int       `json:"progress"`
	Total          int       `json:"total"`
	CurrentLibrary *Library  `json:"currentLibrary,omitempty"`
	Libraries      []Library `json:"libraries"`
}

const pageSize = 50

// Scanner runs one scan at a time.
type Scanner struct {
	db     *pgxpool.Pool
	mu     sync.Mutex
	st     Status
	cancel context.CancelFunc
	done   chan struct{}
	err    error
	// resolve finds the TMDB id of a title the server holds without one (Seerr looks it up by IMDb or TVDB id); nil: no lookup.
	resolve func(ctx context.Context, it Item, mediaType string) int64
	// onDone runs after a scan has ended (finished, failed or stopped).
	onDone func()
}

// SetDone sets what runs after every scan.
func (s *Scanner) SetDone(f func()) { s.onDone = f }

// SetResolver sets the lookup used for titles whose provider ids hold no TMDB id.
func (s *Scanner) SetResolver(f func(ctx context.Context, it Item, mediaType string) int64) { s.resolve = f }

func New(db *pgxpool.Pool) *Scanner { return &Scanner{db: db, st: Status{Libraries: []Library{}}} }

func (s *Scanner) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.st
	st.Libraries = append([]Library{}, s.st.Libraries...)
	return st
}

// Err is the reason the last scan stopped early, if it did.
func (s *Scanner) Err() error { s.mu.Lock(); defer s.mu.Unlock(); return s.err }

// Run starts a scan of the enabled libraries unless one is already running. It returns at once.
func (s *Scanner) Run(source string, src Source, libs []Library) {
	s.mu.Lock()
	if s.st.Running {
		s.mu.Unlock()
		return
	}
	var enabled []Library
	for _, l := range libs {
		if l.Enabled {
			enabled = append(enabled, l)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel, s.done, s.err = cancel, make(chan struct{}), nil
	s.st = Status{Running: true, Libraries: enabled}
	done := s.done
	s.mu.Unlock()
	ready := make(chan struct{})
	var once sync.Once
	signal := func() { once.Do(func() { close(ready) }) }

	go func() {
		defer close(done)
		defer cancel()
		defer signal()
		var err error
		var started time.Time
		if e := s.db.QueryRow(ctx, `SELECT now()`).Scan(&started); e != nil {
			started = time.Time{}
		}
		for i := range enabled {
			lib := enabled[i]
			s.mu.Lock()
			s.st.CurrentLibrary, s.st.Progress, s.st.Total = &lib, 0, 0
			s.mu.Unlock()
			n, e := s.library(ctx, source, src, lib, signal)
			if err = e; err != nil {
				break
			}
			// Titles of a fully read library that the server no longer lists are gone from it (Seerr's availability sync).
			// A library that came back empty is not trusted: a server that is starting up would wipe everything.
			if n > 0 && !started.IsZero() {
				if _, e := s.db.Exec(ctx, `DELETE FROM media_items WHERE source=$1 AND library_id=$2 AND scanned_at < $3`, source, lib.ID, started); e != nil {
					slog.Warn("library scan: could not drop titles the server no longer lists", "err", e)
				}
			}
		}
		s.mu.Lock()
		s.st.Running = false
		if err != nil && !errors.Is(err, context.Canceled) {
			slog.Error("library scan stopped", "source", source, "err", err)
		}
		s.err = err
		s.mu.Unlock()
		if s.onDone != nil {
			s.onDone()
		}
	}()

	// Answer once the first library reports its size, so the first status already reads "0 of N".
	select {
	case <-ready:
	case <-time.After(5 * time.Second):
	}
}

// library reads one library and returns how many titles it listed.
func (s *Scanner) library(ctx context.Context, source string, src Source, lib Library, sized func()) (int, error) {
	seen := 0
	for start := 0; ; start += pageSize {
		items, total, err := src.Items(ctx, lib, start, pageSize)
		if err != nil {
			return seen, err
		}
		seen += len(items)
		s.mu.Lock()
		s.st.Total = total
		s.mu.Unlock()
		sized()
		s.fillTMDB(ctx, lib, items)
		if err := s.save(ctx, source, lib, items); err != nil {
			return seen, err
		}
		s.mu.Lock()
		s.st.Progress = min(start+len(items), total)
		s.mu.Unlock()
		if len(items) == 0 || start+len(items) >= total {
			return seen, nil
		}
	}
}

// fillTMDB gives titles that have an IMDb or TVDB id but no TMDB id the TMDB id that goes with them.
func (s *Scanner) fillTMDB(ctx context.Context, lib Library, items []Item) {
	if s.resolve == nil {
		return
	}
	mediaType := "movie"
	if lib.Type == "show" {
		mediaType = "tv"
	}
	for i := range items {
		if items[i].TMDB == 0 && (items[i].IMDB != "" || items[i].TVDB != 0) && ctx.Err() == nil {
			items[i].TMDB = s.resolve(ctx, items[i], mediaType)
		}
	}
}

func (s *Scanner) save(ctx context.Context, source string, lib Library, items []Item) error {
	if len(items) == 0 {
		return nil
	}
	mediaType := "movie"
	if lib.Type == "show" {
		mediaType = "tv"
	}
	b := &pgx.Batch{}
	for _, it := range items {
		if it.ExternalID == "" || it.Title == "" {
			continue
		}
		var added *time.Time
		if !it.AddedAt.IsZero() {
			t := it.AddedAt
			added = &t
		}
		b.Queue(`INSERT INTO media_items(source, external_id, library_id, media_type, title, year, tmdb_id, tvdb_id, imdb_id, added_at)
			VALUES($1,$2,$3,$4,$5,NULLIF($6,0),NULLIF($7::bigint,0),NULLIF($8::bigint,0),NULLIF($9,''),$10)
			ON CONFLICT (source, external_id) DO UPDATE SET library_id=EXCLUDED.library_id, media_type=EXCLUDED.media_type, title=EXCLUDED.title,
			  year=EXCLUDED.year, tmdb_id=EXCLUDED.tmdb_id, tvdb_id=EXCLUDED.tvdb_id, imdb_id=EXCLUDED.imdb_id, added_at=EXCLUDED.added_at, scanned_at=now()`,
			source, it.ExternalID, lib.ID, mediaType, it.Title, it.Year, it.TMDB, it.TVDB, it.IMDB, added)
		if mediaType == "tv" && it.Seasons != nil {
			nums, eps := []int32{}, []int32{}
			for _, s := range it.Seasons {
				nums, eps = append(nums, int32(s.Number)), append(eps, int32(s.Episodes))
			}
			b.Queue(`DELETE FROM media_item_seasons WHERE media_item_id = (SELECT id FROM media_items WHERE source=$1 AND external_id=$2)`, source, it.ExternalID)
			b.Queue(`INSERT INTO media_item_seasons(media_item_id, season_number, episode_count)
				SELECT mi.id, s.n, s.c FROM media_items mi, unnest($3::int[], $4::int[]) AS s(n, c)
				WHERE mi.source=$1 AND mi.external_id=$2 ON CONFLICT DO NOTHING`, source, it.ExternalID, nums, eps)
		}
	}
	res := s.db.SendBatch(ctx, b)
	defer res.Close()
	for i := 0; i < b.Len(); i++ {
		if _, err := res.Exec(); err != nil {
			return err
		}
	}
	return nil
}

// Cancel stops a running scan and waits for it to wind down.
func (s *Scanner) Cancel() {
	s.mu.Lock()
	cancel, done := s.cancel, s.done
	running := s.st.Running
	s.mu.Unlock()
	if !running || cancel == nil {
		return
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
	}
}

// ErrCancelled is what a stopped scan reports.
var ErrCancelled = errors.New("scan cancelled")
