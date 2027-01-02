// Parts of this file are a translation of Seerr (MIT), https://github.com/seerr-team/seerr: the user types and
// permissions (server/constants/user.ts, server/entity/User.ts) and how the user list is sorted and paged.
// See THIRD_PARTY_LICENSES/seerr/NOTICE.md.

package store

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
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

	// Jellyfin/Emby identity. The token is stored encrypted and never sent to clients.
	JellyfinUserID   string `json:"-"`
	JellyfinUsername string `json:"-"`
	JellyfinDeviceID string `json:"-"`
	JellyfinToken    string `json:"-"`

	// Plex identity. The token is stored encrypted and never sent to clients.
	PlexID       int64  `json:"-"`
	PlexUsername string `json:"-"`
	PlexToken    string `json:"-"`
}

// DisplayName is what the UI shows for a user.
func (u User) DisplayName() string {
	for _, n := range []string{u.Username, u.PlexUsername, u.JellyfinUsername} {
		if n != "" {
			return n
		}
	}
	return u.Email
}

type UserSettings struct {
	Locale              string `json:"locale"`
	DiscoverRegion      string `json:"discoverRegion"`
	StreamingRegion     string `json:"streamingRegion"`
	OriginalLanguage    string `json:"originalLanguage"`
	WatchlistSyncMovies bool   `json:"watchlistSyncMovies"`
	WatchlistSyncTV     bool   `json:"watchlistSyncTv"`
}

type Users struct{ db *pgxpool.Pool }

func NewUsers(db *pgxpool.Pool) *Users { return &Users{db: db} }

// NormalizeEmail lower-cases and trims an address; it is the identity key for local users.
func NormalizeEmail(e string) string { return strings.ToLower(strings.TrimSpace(e)) }

const userCols = `id, email, COALESCE(username,''), COALESCE(password_hash,''), user_type, permissions, avatar,
	movie_quota_limit, movie_quota_days, tv_quota_limit, tv_quota_days, created_at, updated_at,
	COALESCE(jellyfin_user_id,''), COALESCE(jellyfin_username,''), COALESCE(jellyfin_device_id,''), COALESCE(jellyfin_auth_token,''),
	COALESCE(plex_id,0), COALESCE(plex_username,''), COALESCE(plex_token,'')`

func scanUser(row pgx.Row) (User, error) {
	var u User
	err := row.Scan(&u.ID, &u.Email, &u.Username, &u.PasswordHash, &u.UserType, &u.Permissions, &u.Avatar,
		&u.MovieQuotaLimit, &u.MovieQuotaDays, &u.TVQuotaLimit, &u.TVQuotaDays, &u.CreatedAt, &u.UpdatedAt,
		&u.JellyfinUserID, &u.JellyfinUsername, &u.JellyfinDeviceID, &u.JellyfinToken,
		&u.PlexID, &u.PlexUsername, &u.PlexToken)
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
// ListOpts selects a page of users the way Seerr's list does.
type ListOpts struct {
	Q          string // matches username, email, Plex or Jellyfin name, case-insensitive
	Sort       string // created (default), updated, displayname, requests, usertype, role
	Desc       *bool  // nil picks the sort's own default direction
	Take, Skip int
}

// SortDesc is the direction Seerr uses when none is asked for: newest first for "updated" and "requests".
func SortDesc(sort string) bool { return sort == "updated" || sort == "requests" }

func (s *Users) List(ctx context.Context, o ListOpts) ([]User, int64, error) {
	desc := SortDesc(o.Sort)
	if o.Desc != nil {
		desc = *o.Desc
	}
	dir := "ASC"
	if desc {
		dir = "DESC"
	}
	var key string
	switch o.Sort {
	case "updated":
		key = "updated_at"
	case "displayname":
		key = "lower(COALESCE(NULLIF(username,''), NULLIF(plex_username,''), NULLIF(jellyfin_username,''), email))"
	case "usertype":
		key = "user_type"
	case "role":
		key = "CASE WHEN id=1 THEN 0 WHEN permissions & 2 <> 0 THEN 1 ELSE 2 END"
	case "requests":
		key = "(SELECT count(*) FROM media_requests r WHERE r.requested_by = users.id)"
	default:
		key = "created_at"
	}
	where, args := "", []any{}
	if q := strings.ToLower(strings.TrimSpace(o.Q)); q != "" {
		where = ` WHERE lower(COALESCE(username,'')) LIKE $1 OR lower(email) LIKE $1 OR lower(COALESCE(plex_username,'')) LIKE $1 OR lower(COALESCE(jellyfin_username,'')) LIKE $1`
		args = append(args, "%"+strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(q)+"%")
	}
	var total int64
	if err := s.db.QueryRow(ctx, `SELECT count(*) FROM users`+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	n := len(args)
	args = append(args, o.Take, o.Skip)
	rows, err := s.db.Query(ctx, `SELECT `+userCols+` FROM users`+where+` ORDER BY `+key+` `+dir+`, id ASC LIMIT $`+strconv.Itoa(n+1)+` OFFSET $`+strconv.Itoa(n+2), args...)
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

// SetEmail changes a user's email. It returns ErrEmailTaken when another user has it.
func (s *Users) SetEmail(ctx context.Context, id int64, email string) error {
	_, err := s.db.Exec(ctx, `UPDATE users SET email=$2, updated_at=now() WHERE id=$1`, id, NormalizeEmail(email))
	if isUnique(err) {
		return ErrEmailTaken
	}
	return err
}

// Unlink turns a media-server account back into a local one by removing its identity fields.
func (s *Users) Unlink(ctx context.Context, id int64, provider string) error {
	q := `UPDATE users SET user_type=2, plex_id=NULL, plex_username=NULL, plex_token=NULL, updated_at=now() WHERE id=$1`
	if provider == "jellyfin" {
		q = `UPDATE users SET user_type=2, jellyfin_user_id=NULL, jellyfin_username=NULL, jellyfin_device_id=NULL, jellyfin_auth_token=NULL, updated_at=now() WHERE id=$1`
	}
	_, err := s.db.Exec(ctx, q, id)
	return err
}

// Create adds a user. The email must be unused.
func (s *Users) Create(ctx context.Context, u User) (User, error) {
	if u.Avatar == "" && u.JellyfinUserID != "" {
		u.Avatar = "/avatarproxy/" + u.JellyfinUserID // the picture the media server holds, through the proxy
	}
	n, err := scanUser(s.db.QueryRow(ctx, `INSERT INTO users(email, username, password_hash, user_type, permissions, avatar,
		jellyfin_user_id, jellyfin_username, jellyfin_device_id, jellyfin_auth_token, plex_id, plex_username, plex_token)
		VALUES($1, NULLIF($2,''), NULLIF($3,''), $4, $5, $6, NULLIF($7,''), NULLIF($8,''), NULLIF($9,''), NULLIF($10,''),
		NULLIF($11::bigint,0), NULLIF($12,''), NULLIF($13,'')) RETURNING `+userCols,
		NormalizeEmail(u.Email), u.Username, u.PasswordHash, u.UserType, u.Permissions, u.Avatar,
		u.JellyfinUserID, u.JellyfinUsername, u.JellyfinDeviceID, u.JellyfinToken,
		u.PlexID, u.PlexUsername, u.PlexToken))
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

// SetQuotas stores a user's own request limits; nil means "use the global limit".
func (s *Users) SetQuotas(ctx context.Context, id int64, movieLimit, movieDays, tvLimit, tvDays *int) error {
	_, err := s.db.Exec(ctx, `UPDATE users SET movie_quota_limit=$2, movie_quota_days=$3, tv_quota_limit=$4, tv_quota_days=$5, updated_at=now() WHERE id=$1`,
		id, movieLimit, movieDays, tvLimit, tvDays)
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
	err := s.db.QueryRow(ctx, `SELECT locale, discover_region, streaming_region, original_language, watchlist_sync_movies, watchlist_sync_tv
		FROM user_settings WHERE user_id=$1`, id).Scan(&us.Locale, &us.DiscoverRegion, &us.StreamingRegion, &us.OriginalLanguage,
		&us.WatchlistSyncMovies, &us.WatchlistSyncTV)
	if errors.Is(err, pgx.ErrNoRows) {
		return us, nil
	}
	return us, err
}

func (s *Users) SaveSettings(ctx context.Context, id int64, us UserSettings) error {
	_, err := s.db.Exec(ctx, `INSERT INTO user_settings(user_id, locale, discover_region, streaming_region, original_language, watchlist_sync_movies, watchlist_sync_tv)
		VALUES($1,$2,$3,$4,$5,$6,$7) ON CONFLICT (user_id) DO UPDATE SET locale=EXCLUDED.locale,
		discover_region=EXCLUDED.discover_region, streaming_region=EXCLUDED.streaming_region,
		original_language=EXCLUDED.original_language, watchlist_sync_movies=EXCLUDED.watchlist_sync_movies,
		watchlist_sync_tv=EXCLUDED.watchlist_sync_tv`, id, us.Locale, us.DiscoverRegion, us.StreamingRegion, us.OriginalLanguage,
		us.WatchlistSyncMovies, us.WatchlistSyncTV)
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

func (s *Users) ByJellyfinID(ctx context.Context, jellyfinID string) (User, error) {
	return scanUser(s.db.QueryRow(ctx, `SELECT `+userCols+` FROM users WHERE jellyfin_user_id=$1`, jellyfinID))
}

// JellyfinDeviceFor returns the device id already used for a Jellyfin username, or "".
func (s *Users) JellyfinDeviceFor(ctx context.Context, username string) (id int64, device string, err error) {
	err = s.db.QueryRow(ctx, `SELECT id, COALESCE(jellyfin_device_id,'') FROM users WHERE jellyfin_username=$1`, username).Scan(&id, &device)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, "", nil
	}
	return
}

// UpdateJellyfin refreshes the media-server fields of a user after a sign-in.
func (s *Users) UpdateJellyfin(ctx context.Context, id int64, jfUsername, deviceID, tokenEnc string) error {
	_, err := s.db.Exec(ctx, `UPDATE users SET jellyfin_username=NULLIF($2,''), jellyfin_device_id=NULLIF($3,''),
		jellyfin_auth_token=COALESCE(NULLIF($4,''), jellyfin_auth_token),
		avatar=CASE WHEN COALESCE(avatar,'')='' AND jellyfin_user_id IS NOT NULL THEN '/avatarproxy/'||jellyfin_user_id ELSE avatar END, updated_at=now() WHERE id=$1`, id, jfUsername, deviceID, tokenEnc)
	return err
}

func (s *Users) ByPlexOrEmail(ctx context.Context, plexID int64, email string) (User, error) {
	return scanUser(s.db.QueryRow(ctx, `SELECT `+userCols+` FROM users WHERE plex_id=$1 OR email=$2 ORDER BY (plex_id=$1) DESC NULLS LAST LIMIT 1`,
		plexID, NormalizeEmail(email)))
}

func (s *Users) ByPlexID(ctx context.Context, plexID int64) (User, error) {
	return scanUser(s.db.QueryRow(ctx, `SELECT `+userCols+` FROM users WHERE plex_id=$1`, plexID))
}

// UpdatePlex refreshes the Plex fields of a user after a sign-in.
func (s *Users) UpdatePlex(ctx context.Context, id, plexID int64, email, plexUsername, avatar, tokenEnc string) error {
	_, err := s.db.Exec(ctx, `UPDATE users SET plex_id=$2, email=$3, plex_username=NULLIF($4,''), avatar=$5,
		plex_token=NULLIF($6,''), user_type=1, updated_at=now() WHERE id=$1`, id, plexID, NormalizeEmail(email), plexUsername, avatar, tokenEnc)
	if isUnique(err) {
		return ErrEmailTaken
	}
	return err
}

// RefreshPlex brings an existing user up to date from the Plex account list (the import dialog's Sync): email, Plex
// username and avatar change; the Plex token is left alone, and a local account becomes a Plex account.
func (s *Users) RefreshPlex(ctx context.Context, id, plexID int64, email, plexUsername, avatar string) error {
	_, err := s.db.Exec(ctx, `UPDATE users SET email=$3, plex_username=NULLIF($4,''), avatar=CASE WHEN $5='' THEN avatar ELSE $5 END,
		plex_id=CASE WHEN user_type=2 THEN $2 ELSE plex_id END, user_type=CASE WHEN user_type=2 THEN 1 ELSE user_type END,
		updated_at=now() WHERE id=$1`, id, plexID, NormalizeEmail(email), plexUsername, avatar)
	if isUnique(err) {
		return ErrEmailTaken
	}
	return err
}

// BecomeOwner makes a signed-in media-server account the owner. It is the only way to create the
// owner through a media server, and it only works while the system is still being set up: not
// initialised and no media server configured. With no users it inserts id 1. If an earlier attempt
// left user 1 behind (the setup stopped half-way), user 1 is taken over only when match(existing)
// is true, so a different account cannot hijack a half-finished setup. The advisory lock makes
// concurrent attempts safe.
func (s *Users) BecomeOwner(ctx context.Context, u User, match func(existing User) bool) (User, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return User{}, err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, errAdvisoryLock); err != nil {
		return User{}, err
	}
	var raw []byte
	if err := tx.QueryRow(ctx, `SELECT value FROM settings WHERE key='public.initialized'`).Scan(&raw); err == nil && string(raw) == "true" {
		return User{}, ErrOwnerExists
	} else if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return User{}, err
	}
	raw = nil
	if err := tx.QueryRow(ctx, `SELECT value FROM settings WHERE key='main'`).Scan(&raw); err == nil {
		var m struct {
			MediaServerType int `json:"mediaServerType"`
		}
		if json.Unmarshal(raw, &m) == nil && m.MediaServerType != 0 && m.MediaServerType != MediaServerNotConfigured {
			return User{}, ErrOwnerExists
		}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return User{}, err
	}
	var n int64
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&n); err != nil {
		return User{}, err
	}
	var owner User
	if n == 0 {
		owner, err = scanUser(tx.QueryRow(ctx, `INSERT INTO users(id, email, user_type, permissions, avatar,
			jellyfin_user_id, jellyfin_username, jellyfin_device_id, jellyfin_auth_token, plex_id, plex_username, plex_token)
			VALUES(1, $1, $2, $3, $4, NULLIF($5,''), NULLIF($6,''), NULLIF($7,''), NULLIF($8,''), NULLIF($9::bigint,0), NULLIF($10,''), NULLIF($11,''))
			RETURNING `+userCols,
			NormalizeEmail(u.Email), u.UserType, u.Permissions, u.Avatar,
			u.JellyfinUserID, u.JellyfinUsername, u.JellyfinDeviceID, u.JellyfinToken, u.PlexID, u.PlexUsername, u.PlexToken))
		if err == nil {
			_, err = tx.Exec(ctx, `INSERT INTO user_settings(user_id) VALUES(1)`)
		}
		if err == nil {
			_, err = tx.Exec(ctx, `SELECT setval(pg_get_serial_sequence('users','id'), 1)`)
		}
	} else {
		var existing User
		existing, err = scanUser(tx.QueryRow(ctx, `SELECT `+userCols+` FROM users WHERE id=1 FOR UPDATE`))
		if errors.Is(err, ErrNotFound) || (err == nil && (match == nil || !match(existing))) {
			return User{}, ErrOwnerExists
		}
		if err == nil {
			owner, err = scanUser(tx.QueryRow(ctx, `UPDATE users SET email=$1, user_type=$2, permissions=$3, avatar=$4,
				jellyfin_user_id=NULLIF($5,''), jellyfin_username=NULLIF($6,''), jellyfin_device_id=NULLIF($7,''), jellyfin_auth_token=NULLIF($8,''),
				plex_id=NULLIF($9::bigint,0), plex_username=NULLIF($10,''), plex_token=NULLIF($11,''), updated_at=now()
				WHERE id=1 RETURNING `+userCols,
				NormalizeEmail(u.Email), u.UserType, u.Permissions, u.Avatar,
				u.JellyfinUserID, u.JellyfinUsername, u.JellyfinDeviceID, u.JellyfinToken, u.PlexID, u.PlexUsername, u.PlexToken))
		}
	}
	if isUnique(err) {
		return User{}, ErrEmailTaken
	}
	if err != nil {
		return User{}, err
	}
	return owner, tx.Commit(ctx)
}

// RequestCounts says how many requests each of the users has made.
func (s *Users) RequestCounts(ctx context.Context, ids []int64) (map[int64]int, error) {
	rows, err := s.db.Query(ctx, `SELECT requested_by, count(*) FROM media_requests WHERE requested_by = ANY($1) GROUP BY requested_by`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]int{}
	for rows.Next() {
		var id int64
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		out[id] = n
	}
	return out, rows.Err()
}

// LinkPlex ties a Plex account to an existing user (Link Account): the user becomes a Plex user and keeps their
// email. The picture Plex holds is used only when the user has none.
func (s *Users) LinkPlex(ctx context.Context, id, plexID int64, plexUsername, avatar, tokenEnc string) error {
	_, err := s.db.Exec(ctx, `UPDATE users SET plex_id=$2, plex_username=NULLIF($3,''), plex_token=NULLIF($5,''), user_type=1,
		avatar=CASE WHEN COALESCE(avatar,'')='' THEN $4 ELSE avatar END, updated_at=now() WHERE id=$1`, id, plexID, plexUsername, avatar, tokenEnc)
	return err
}

// LinkJellyfin ties a Jellyfin or Emby account to an existing user (Link Account): userType is Jellyfin or Emby.
func (s *Users) LinkJellyfin(ctx context.Context, id int64, jfUserID, jfUsername, deviceID, tokenEnc string, userType int) error {
	_, err := s.db.Exec(ctx, `UPDATE users SET jellyfin_user_id=$2, jellyfin_username=NULLIF($3,''), jellyfin_device_id=NULLIF($4,''),
		jellyfin_auth_token=NULLIF($5,''), user_type=$6,
		avatar=CASE WHEN COALESCE(avatar,'')='' THEN '/avatarproxy/'||$2 ELSE avatar END, updated_at=now() WHERE id=$1`,
		id, jfUserID, jfUsername, deviceID, tokenEnc, userType)
	return err
}
