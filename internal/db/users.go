package db

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrNotFound = errors.New("not found")

func scanUser(row pgx.Row) (models.User, error) {
	var u models.User
	err := row.Scan(
		&u.ID, &u.Email, &u.Username, &u.Password, &u.UserType,
		&u.PlexID, &u.PlexUsername, &u.PlexToken, &u.Permissions,
		&u.Avatar, &u.CreatedAt, &u.UpdatedAt,
		&u.Locale, &u.DiscoverRegion, &u.OriginalLanguage, &u.StreamingRegion,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return models.User{}, ErrNotFound
	}
	return u, err
}

// username/password/plex_username/plex_token are nullable columns scanned
// into plain (non-pointer) strings, so NULL must be coalesced to "".
const userColumns = `id, email, COALESCE(username, ''), COALESCE(password, ''), user_type, plex_id, COALESCE(plex_username, ''), COALESCE(plex_token, ''), permissions, avatar, created_at, updated_at, locale, discover_region, original_language, streaming_region`

// GetUserRequestCount returns how many requests a user has made, for
// PublicUser.requestCount, mirroring upstream's User.requestCount relation count.
func GetUserRequestCount(ctx context.Context, pool *pgxpool.Pool, userID int) (int, error) {
	var count int
	err := pool.QueryRow(ctx, `SELECT count(*) FROM media_request WHERE requested_by_id = $1`, userID).Scan(&count)
	return count, err
}

func GetUserByID(ctx context.Context, pool *pgxpool.Pool, id int) (models.User, error) {
	row := pool.QueryRow(ctx, `SELECT `+userColumns+` FROM "user" WHERE id = $1`, id)
	return scanUser(row)
}

func GetUserByEmail(ctx context.Context, pool *pgxpool.Pool, email string) (models.User, error) {
	row := pool.QueryRow(ctx, `SELECT `+userColumns+` FROM "user" WHERE email = lower($1)`, email)
	return scanUser(row)
}

func GetUserByPlexID(ctx context.Context, pool *pgxpool.Pool, plexID int) (models.User, error) {
	row := pool.QueryRow(ctx, `SELECT `+userColumns+` FROM "user" WHERE plex_id = $1`, plexID)
	return scanUser(row)
}

func CountUsers(ctx context.Context, pool *pgxpool.Pool) (int, error) {
	var count int
	err := pool.QueryRow(ctx, `SELECT count(*) FROM "user"`).Scan(&count)
	return count, err
}

// ListUsers returns users matching an optional case-insensitive search
// across email/username/plexUsername, sorted per sort/sortDirection
// (mirroring upstream's subset of sort keys this rewrite supports), with
// pagination. take <= 0 means no limit.
func ListUsers(ctx context.Context, pool *pgxpool.Pool, query, sort, sortDirection string, skip, take int) ([]models.User, int, error) {
	where := ""
	args := []any{}
	if query != "" {
		args = append(args, "%"+strings.ToLower(query)+"%")
		where = `WHERE lower(email) LIKE $1 OR lower(COALESCE(username, '')) LIKE $1 OR lower(COALESCE(plex_username, '')) LIKE $1`
	}

	var total int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM "user" `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	dir := "ASC"
	if sortDirection == "desc" {
		dir = "DESC"
	}
	orderBy := "id " + dir
	switch sort {
	case "created":
		orderBy = "created_at " + dir
	case "updated":
		orderBy = "updated_at " + dir
	case "usertype":
		orderBy = "user_type " + dir
	case "displayname":
		orderBy = `lower(CASE WHEN COALESCE(username, '') = '' THEN
			CASE WHEN COALESCE(plex_username, '') = '' THEN email ELSE plex_username END
			ELSE username END) ` + dir
	case "role":
		orderBy = fmt.Sprintf(`CASE WHEN id = 1 THEN 0 WHEN permissions & %d != 0 THEN 1 ELSE 2 END %s`, models.PermissionAdmin, dir)
	case "requests":
		orderBy = `(SELECT count(*) FROM media_request WHERE requested_by_id = "user".id) ` + dir
	}

	sql := fmt.Sprintf(`SELECT %s FROM "user" %s ORDER BY %s`, userColumns, where, orderBy)
	listArgs := append([]any{}, args...)
	if take > 0 {
		listArgs = append(listArgs, take, skip)
		sql += fmt.Sprintf(" LIMIT $%d OFFSET $%d", len(listArgs)-1, len(listArgs))
	}

	rows, err := pool.Query(ctx, sql, listArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var users []models.User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, 0, err
		}
		users = append(users, u)
	}
	return users, total, rows.Err()
}

// UpdateUserProfile updates a local or Plex user's username, (for local
// accounts only, enforced by the caller) email, and Discover preferences,
// mirroring upstream's usersettings POST /main.
func UpdateUserProfile(ctx context.Context, pool *pgxpool.Pool, id int, username, email, locale, discoverRegion, originalLanguage, streamingRegion string) (models.User, error) {
	row := pool.QueryRow(ctx, `
		UPDATE "user" SET
			username = $2, email = lower($3), updated_at = now(),
			locale = $4, discover_region = $5, original_language = $6, streaming_region = $7
		WHERE id = $1
		RETURNING `+userColumns,
		id, username, email, locale, discoverRegion, originalLanguage, streamingRegion,
	)
	return scanUser(row)
}

func CreateUser(ctx context.Context, pool *pgxpool.Pool, u models.User) (models.User, error) {
	row := pool.QueryRow(ctx, `
		INSERT INTO "user" (email, username, password, user_type, plex_id, plex_username, plex_token, permissions, avatar)
		VALUES (lower($1), $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING `+userColumns,
		u.Email, u.Username, u.Password, u.UserType, u.PlexID, u.PlexUsername, u.PlexToken, u.Permissions, u.Avatar,
	)
	return scanUser(row)
}

func UpdateUserPlexFields(ctx context.Context, pool *pgxpool.Pool, u models.User) (models.User, error) {
	row := pool.QueryRow(ctx, `
		UPDATE "user" SET
			email = lower($2), plex_token = $3, plex_id = $4, plex_username = $5,
			avatar = $6, user_type = $7, updated_at = now()
		WHERE id = $1
		RETURNING `+userColumns,
		u.ID, u.Email, u.PlexToken, u.PlexID, u.PlexUsername, u.Avatar, u.UserType,
	)
	return scanUser(row)
}

func UpdateUserPermissions(ctx context.Context, pool *pgxpool.Pool, id int, permissions int) (models.User, error) {
	row := pool.QueryRow(ctx, `
		UPDATE "user" SET permissions = $2, updated_at = now() WHERE id = $1
		RETURNING `+userColumns,
		id, permissions,
	)
	return scanUser(row)
}

func UpdateUserPassword(ctx context.Context, pool *pgxpool.Pool, id int, bcryptHash string) error {
	_, err := pool.Exec(ctx, `UPDATE "user" SET password = $2, updated_at = now() WHERE id = $1`, id, bcryptHash)
	return err
}

// SetPasswordResetToken stores the one-time guid a /resetpassword email
// link carries, mirroring upstream's User.resetPasswordGuid/Expires.
func SetPasswordResetToken(ctx context.Context, pool *pgxpool.Pool, id int, guid string, expiresAt time.Time) error {
	_, err := pool.Exec(ctx,
		`UPDATE "user" SET reset_password_guid = $2, reset_password_expires_at = $3 WHERE id = $1`,
		id, guid, expiresAt)
	return err
}

// GetUserByResetToken looks up the user owning an unexpired
// reset_password_guid, for confirming a password reset.
func GetUserByResetToken(ctx context.Context, pool *pgxpool.Pool, guid string) (models.User, error) {
	row := pool.QueryRow(ctx,
		`SELECT `+userColumns+` FROM "user" WHERE reset_password_guid = $1 AND reset_password_expires_at > now()`,
		guid)
	return scanUser(row)
}

// ClearPasswordResetToken invalidates a reset_password_guid once it's been
// used (or to cancel an earlier request), so it can't be replayed.
func ClearPasswordResetToken(ctx context.Context, pool *pgxpool.Pool, id int) error {
	_, err := pool.Exec(ctx, `UPDATE "user" SET reset_password_guid = NULL, reset_password_expires_at = NULL WHERE id = $1`, id)
	return err
}

// DeleteUser removes a user's requests one at a time via DeleteRequest first
// (rather than relying on the FK's ON DELETE CASCADE), so each request's
// parent media status is correctly reverted, mirroring upstream's manual
// cleanup in its own DELETE /:id route.
func DeleteUser(ctx context.Context, pool *pgxpool.Pool, id int) error {
	rows, err := pool.Query(ctx, `SELECT id FROM media_request WHERE requested_by_id = $1`, id)
	if err != nil {
		return err
	}
	var requestIDs []int
	for rows.Next() {
		var requestID int
		if err := rows.Scan(&requestID); err != nil {
			rows.Close()
			return err
		}
		requestIDs = append(requestIDs, requestID)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, requestID := range requestIDs {
		if err := DeleteRequest(ctx, pool, requestID); err != nil {
			return err
		}
	}

	_, err = pool.Exec(ctx, `DELETE FROM "user" WHERE id = $1`, id)
	return err
}
