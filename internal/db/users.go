package db

import (
	"context"
	"errors"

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
		&u.Avatar, &u.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return models.User{}, ErrNotFound
	}
	return u, err
}

// username/password/plex_username/plex_token are nullable columns scanned
// into plain (non-pointer) strings, so NULL must be coalesced to "".
const userColumns = `id, email, COALESCE(username, ''), COALESCE(password, ''), user_type, plex_id, COALESCE(plex_username, ''), COALESCE(plex_token, ''), permissions, avatar, created_at`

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

func ListUsers(ctx context.Context, pool *pgxpool.Pool) ([]models.User, error) {
	rows, err := pool.Query(ctx, `SELECT `+userColumns+` FROM "user" ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var users []models.User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		users = append(users, u)
	}
	return users, rows.Err()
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
			avatar = $6, user_type = $7
		WHERE id = $1
		RETURNING `+userColumns,
		u.ID, u.Email, u.PlexToken, u.PlexID, u.PlexUsername, u.Avatar, u.UserType,
	)
	return scanUser(row)
}

func UpdateUserPermissions(ctx context.Context, pool *pgxpool.Pool, id int, permissions int) (models.User, error) {
	row := pool.QueryRow(ctx, `
		UPDATE "user" SET permissions = $2 WHERE id = $1
		RETURNING `+userColumns,
		id, permissions,
	)
	return scanUser(row)
}

func UpdateUserPassword(ctx context.Context, pool *pgxpool.Pool, id int, bcryptHash string) error {
	_, err := pool.Exec(ctx, `UPDATE "user" SET password = $2 WHERE id = $1`, id, bcryptHash)
	return err
}

func DeleteUser(ctx context.Context, pool *pgxpool.Pool, id int) error {
	_, err := pool.Exec(ctx, `DELETE FROM "user" WHERE id = $1`, id)
	return err
}
