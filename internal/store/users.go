package store

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// User types (Seerr's values).
const (
	UserTypePlex     = 1
	UserTypeLocal    = 2
	UserTypeJellyfin = 3
	UserTypeEmby     = 4
)

// OwnerID is the id of the owner account, created first and protected from deletion.
const OwnerID = 1

var (
	ErrNotFound     = errors.New("not found")
	ErrEmailTaken   = errors.New("email already in use")
	ErrOwnerExists  = errors.New("users already exist")
	errAdvisoryLock = int64(0x43415354) // "CAST"
)

type User struct {
	ID              int64     `json:"id"`
	Email           string    `json:"email"`
	Username        string    `json:"username"`
	PasswordHash    string    `json:"-"`
	UserType        int       `json:"userType"`
	Permissions     int64     `json:"permissions"`
	Avatar          string    `json:"avatar"`
	MovieQuotaLimit *int      `json:"movieQuotaLimit"`
	MovieQuotaDays  *int      `json:"movieQuotaDays"`
	TVQuotaLimit    *int      `json:"tvQuotaLimit"`
	TVQuotaDays     *int      `json:"tvQuotaDays"`
	CreatedAt       time.Time `json:"createdAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
}

// DisplayName is what the UI shows for a user.
func (u User) DisplayName() string {
	if u.Username != "" {
		return u.Username
	}
	return u.Email
}

type UserSettings struct {
	Locale           string `json:"locale"`
	DiscoverRegion   string `json:"discoverRegion"`
	StreamingRegion  string `json:"streamingRegion"`
	OriginalLanguage string `json:"originalLanguage"`
}

type Users struct{ db *pgxpool.Pool }

func NewUsers(db *pgxpool.Pool) *Users { return &Users{db: db} }

// NormalizeEmail lower-cases and trims an address; it is the identity key for local users.
func NormalizeEmail(e string) string { return strings.ToLower(strings.TrimSpace(e)) }

const userCols = `id, email, COALESCE(username,''), COALESCE(password_hash,''), user_type, permissions, avatar,
	movie_quota_limit, movie_quota_days, tv_quota_limit, tv_quota_days, created_at, updated_at`

func scanUser(row pgx.Row) (User, error) {
	var u User
	err := row.Scan(&u.ID, &u.Email, &u.Username, &u.PasswordHash, &u.UserType, &u.Permissions, &u.Avatar,
		&u.MovieQuotaLimit, &u.MovieQuotaDays, &u.TVQuotaLimit, &u.TVQuotaDays, &u.CreatedAt, &u.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return u, ErrNotFound
	}
	return u, err
}

func isUnique(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == "23505"
}

func (s *Users) Count(ctx context.Context) (n int64, err error) {
	err = s.db.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&n)
	return
}

func (s *Users) ByID(ctx context.Context, id int64) (User, error) {
	return scanUser(s.db.QueryRow(ctx, `SELECT `+userCols+` FROM users WHERE id=$1`, id))
}

func (s *Users) ByEmail(ctx context.Context, email string) (User, error) {
	return scanUser(s.db.QueryRow(ctx, `SELECT `+userCols+` FROM users WHERE email=$1`, NormalizeEmail(email)))
}

// List returns one page of users and the total count. sort is created, updated or displayname.
func (s *Users) List(ctx context.Context, sort string, take, skip int) ([]User, int64, error) {
	order := "id ASC"
	switch sort {
	case "updated":
		order = "updated_at DESC, id ASC"
	case "displayname":
		order = "lower(COALESCE(NULLIF(username,''), email)) ASC, id ASC"
	}
	total, err := s.Count(ctx)
	if err != nil {
		return nil, 0, err
	}
	rows, err := s.db.Query(ctx, `SELECT `+userCols+` FROM users ORDER BY `+order+` LIMIT $1 OFFSET $2`, take, skip)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []User{}
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, u)
	}
	return out, total, rows.Err()
}

// Create adds a user. The email must be unused.
func (s *Users) Create(ctx context.Context, u User) (User, error) {
	n, err := scanUser(s.db.QueryRow(ctx, `INSERT INTO users(email, username, password_hash, user_type, permissions, avatar)
		VALUES($1, NULLIF($2,''), NULLIF($3,''), $4, $5, $6) RETURNING `+userCols,
		NormalizeEmail(u.Email), u.Username, u.PasswordHash, u.UserType, u.Permissions, u.Avatar))
	if isUnique(err) {
		return User{}, ErrEmailTaken
	}
	if err == nil {
		_, err = s.db.Exec(ctx, `INSERT INTO user_settings(user_id) VALUES($1) ON CONFLICT DO NOTHING`, n.ID)
	}
	return n, err
}

// CreateOwner creates the first user only if the table is empty. Two concurrent callers are
// serialised by an advisory lock, so exactly one owner can ever be created.
func (s *Users) CreateOwner(ctx context.Context, u User) (User, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return User{}, err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, errAdvisoryLock); err != nil {
		return User{}, err
	}
	var n int64
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&n); err != nil {
		return User{}, err
	}
	if n > 0 {
		return User{}, ErrOwnerExists
	}
	owner, err := scanUser(tx.QueryRow(ctx, `INSERT INTO users(id, email, username, password_hash, user_type, permissions, avatar)
		VALUES(1, $1, NULLIF($2,''), NULLIF($3,''), $4, $5, $6) RETURNING `+userCols,
		NormalizeEmail(u.Email), u.Username, u.PasswordHash, u.UserType, u.Permissions, u.Avatar))
	if err != nil {
		return User{}, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO user_settings(user_id) VALUES(1)`); err != nil {
		return User{}, err
	}
	// Keep the sequence ahead of the explicit id.
	if _, err := tx.Exec(ctx, `SELECT setval(pg_get_serial_sequence('users','id'), 1)`); err != nil {
		return User{}, err
	}
	return owner, tx.Commit(ctx)
}

func (s *Users) SetPermissions(ctx context.Context, id, perms int64) error {
	_, err := s.db.Exec(ctx, `UPDATE users SET permissions=$2, updated_at=now() WHERE id=$1`, id, perms)
	return err
}

func (s *Users) SetUsername(ctx context.Context, id int64, username string) error {
	_, err := s.db.Exec(ctx, `UPDATE users SET username=NULLIF($2,''), updated_at=now() WHERE id=$1`, id, username)
	return err
}

func (s *Users) SetPasswordHash(ctx context.Context, id int64, hash string) error {
	_, err := s.db.Exec(ctx, `UPDATE users SET password_hash=NULLIF($2,''), updated_at=now() WHERE id=$1`, id, hash)
	return err
}

func (s *Users) Delete(ctx context.Context, id int64) error {
	_, err := s.db.Exec(ctx, `DELETE FROM users WHERE id=$1`, id)
	return err
}

func (s *Users) Settings(ctx context.Context, id int64) (UserSettings, error) {
	var us UserSettings
	err := s.db.QueryRow(ctx, `SELECT locale, discover_region, streaming_region, original_language
		FROM user_settings WHERE user_id=$1`, id).Scan(&us.Locale, &us.DiscoverRegion, &us.StreamingRegion, &us.OriginalLanguage)
	if errors.Is(err, pgx.ErrNoRows) {
		return us, nil
	}
	return us, err
}

func (s *Users) SaveSettings(ctx context.Context, id int64, us UserSettings) error {
	_, err := s.db.Exec(ctx, `INSERT INTO user_settings(user_id, locale, discover_region, streaming_region, original_language)
		VALUES($1,$2,$3,$4,$5) ON CONFLICT (user_id) DO UPDATE SET locale=EXCLUDED.locale,
		discover_region=EXCLUDED.discover_region, streaming_region=EXCLUDED.streaming_region,
		original_language=EXCLUDED.original_language`, id, us.Locale, us.DiscoverRegion, us.StreamingRegion, us.OriginalLanguage)
	return err
}

// CreateReset stores a reset token hash for a user, replacing any earlier ones.
func (s *Users) CreateReset(ctx context.Context, userID int64, tokenHash string, expires time.Time) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `DELETE FROM password_resets WHERE user_id=$1 OR expires_at < now()`, userID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO password_resets(token_hash, user_id, expires_at) VALUES($1,$2,$3)`, tokenHash, userID, expires); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// ConsumeReset atomically deletes a valid, unexpired token and returns its user id.
func (s *Users) ConsumeReset(ctx context.Context, tokenHash string) (int64, error) {
	var id int64
	err := s.db.QueryRow(ctx, `DELETE FROM password_resets WHERE token_hash=$1 AND expires_at > now() RETURNING user_id`, tokenHash).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrNotFound
	}
	return id, err
}
