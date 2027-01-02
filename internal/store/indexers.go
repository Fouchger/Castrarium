package store

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrIndexerExists   = errors.New("an indexer with that name exists already")
	ErrIndexerNotFound = errors.New("indexer not found")
)

// Indexer is a row of the indexers table. APIKeyEnc is the sealed key; it is never sent to the browser.
type Indexer struct {
	ID            int64
	Name          string
	Protocol      string
	BaseURL       string
	APIKeyEnc     string
	DefinitionID  string // for protocol "cardigann"
	SettingsEnc   string // sealed JSON of the definition settings
	Enabled       bool
	Priority      int
	Caps          json.RawMessage // null until the indexer has been tested once
	CapsAt        *time.Time
	Failures      int
	DisabledUntil *time.Time
	LastError     string
	LastOK        *time.Time
	CreatedAt     time.Time
	QueryLimit    int // searches per hour; 0 means no limit
}

// Indexers stores the indexers table.
type Indexers struct{ db *pgxpool.Pool }

func NewIndexers(db *pgxpool.Pool) *Indexers { return &Indexers{db: db} }

const indexerCols = `id, name, protocol, base_url, api_key_enc, definition_id, settings_enc, enabled, priority, caps, caps_at, failures, disabled_until, last_error, last_ok, created_at, query_limit`

func scanIndexer(row pgx.Row) (Indexer, error) {
	var x Indexer
	err := row.Scan(&x.ID, &x.Name, &x.Protocol, &x.BaseURL, &x.APIKeyEnc, &x.DefinitionID, &x.SettingsEnc, &x.Enabled, &x.Priority, &x.Caps, &x.CapsAt, &x.Failures, &x.DisabledUntil, &x.LastError, &x.LastOK, &x.CreatedAt, &x.QueryLimit)
	if errors.Is(err, pgx.ErrNoRows) {
		return x, ErrIndexerNotFound
	}
	return x, err
}

func indexerErr(err error) error {
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" {
		return ErrIndexerExists
	}
	return err
}

// List returns every indexer, most preferred first.
func (s *Indexers) List(ctx context.Context) ([]Indexer, error) {
	rows, err := s.db.Query(ctx, `SELECT `+indexerCols+` FROM indexers ORDER BY priority, lower(name)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Indexer{}
	for rows.Next() {
		x, err := scanIndexer(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Indexers) Get(ctx context.Context, id int64) (Indexer, error) {
	return scanIndexer(s.db.QueryRow(ctx, `SELECT `+indexerCols+` FROM indexers WHERE id=$1`, id))
}

// Add inserts an indexer. ErrIndexerExists when the name is taken (names compare without regard to case).
func (s *Indexers) Add(ctx context.Context, x Indexer) (Indexer, error) {
	got, err := scanIndexer(s.db.QueryRow(ctx, `INSERT INTO indexers (name, protocol, base_url, api_key_enc, definition_id, settings_enc, enabled, priority, query_limit)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING `+indexerCols, strings.TrimSpace(x.Name), x.Protocol, x.BaseURL, x.APIKeyEnc, x.DefinitionID, x.SettingsEnc, x.Enabled, x.Priority, x.QueryLimit))
	return got, indexerErr(err)
}

// Update changes the settings of an indexer. Changing the address, the key or the protocol forgets what was learned from
// the old one (its caps and its health), because they may no longer be true.
func (s *Indexers) Update(ctx context.Context, x Indexer) (Indexer, error) {
	const same = `protocol=$3 AND base_url=$4 AND api_key_enc=$5 AND definition_id=$8 AND settings_enc=$9`
	got, err := scanIndexer(s.db.QueryRow(ctx, `UPDATE indexers SET
		name=$2, protocol=$3, base_url=$4, api_key_enc=$5, enabled=$6, priority=$7, definition_id=$8, settings_enc=$9, query_limit=$10,
		caps = CASE WHEN `+same+` THEN caps ELSE NULL END,
		caps_at = CASE WHEN `+same+` THEN caps_at ELSE NULL END,
		failures = CASE WHEN `+same+` THEN failures ELSE 0 END,
		disabled_until = CASE WHEN `+same+` THEN disabled_until ELSE NULL END,
		last_error = CASE WHEN `+same+` THEN last_error ELSE '' END
		WHERE id=$1 RETURNING `+indexerCols, x.ID, strings.TrimSpace(x.Name), x.Protocol, x.BaseURL, x.APIKeyEnc, x.Enabled, x.Priority, x.DefinitionID, x.SettingsEnc, x.QueryLimit))
	return got, indexerErr(err)
}

func (s *Indexers) Delete(ctx context.Context, id int64) error {
	tag, err := s.db.Exec(ctx, `DELETE FROM indexers WHERE id=$1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrIndexerNotFound
	}
	return nil
}

// SaveCaps remembers what the indexer said it can do.
func (s *Indexers) SaveCaps(ctx context.Context, id int64, caps json.RawMessage) error {
	_, err := s.db.Exec(ctx, `UPDATE indexers SET caps=$2, caps_at=now() WHERE id=$1`, id, caps)
	return err
}

// RecordOK notes a request that worked: the failure count starts again from zero.
func (s *Indexers) RecordOK(ctx context.Context, id int64) error {
	_, err := s.db.Exec(ctx, `UPDATE indexers SET failures=0, disabled_until=NULL, last_error='', last_ok=now() WHERE id=$1`, id)
	return err
}

// Backoff is how long an indexer is left alone after its nth failure in a row: one minute, doubling each time, up to six
// hours. The first failure is a blip and costs a minute; a tracker that stays down is probed about four times a day.
func Backoff(failures int) time.Duration {
	if failures < 1 {
		return 0
	}
	d := time.Minute
	for i := 1; i < failures && d < 6*time.Hour; i++ {
		d *= 2
	}
	if d > 6*time.Hour {
		d = 6 * time.Hour
	}
	return d
}

// RecordFailure notes a failed request and works out when to try again.
func (s *Indexers) RecordFailure(ctx context.Context, id int64, msg string) error {
	var failures int
	if err := s.db.QueryRow(ctx, `UPDATE indexers SET failures=failures+1, last_error=$2 WHERE id=$1 RETURNING failures`, id, msg).Scan(&failures); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // deleted meanwhile
		}
		return err
	}
	_, err := s.db.Exec(ctx, `UPDATE indexers SET disabled_until=now() + make_interval(secs => $2) WHERE id=$1`, id, Backoff(failures).Seconds())
	return err
}
