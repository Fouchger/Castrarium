package db

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const SessionTTL = 30 * 24 * time.Hour // 30 days, mirroring Seerr's express-session default

func NewSessionID() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func CreateSession(ctx context.Context, pool *pgxpool.Pool, userID int) (string, time.Time, error) {
	id, err := NewSessionID()
	if err != nil {
		return "", time.Time{}, err
	}
	expiresAt := time.Now().Add(SessionTTL)
	_, err = pool.Exec(ctx,
		`INSERT INTO session (id, user_id, expires_at) VALUES ($1, $2, $3)`,
		id, userID, expiresAt,
	)
	return id, expiresAt, err
}

// TouchSession extends a session's expiry, mirroring express-session's
// rolling-cookie renewal on each authenticated request.
func TouchSession(ctx context.Context, pool *pgxpool.Pool, id string) (time.Time, error) {
	expiresAt := time.Now().Add(SessionTTL)
	_, err := pool.Exec(ctx, `UPDATE session SET expires_at = $2 WHERE id = $1`, id, expiresAt)
	return expiresAt, err
}

func GetSessionUserID(ctx context.Context, pool *pgxpool.Pool, id string) (int, error) {
	var userID int
	var expiresAt time.Time
	err := pool.QueryRow(ctx,
		`SELECT user_id, expires_at FROM session WHERE id = $1`, id,
	).Scan(&userID, &expiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	if time.Now().After(expiresAt) {
		return 0, ErrNotFound
	}
	return userID, nil
}

func DeleteSession(ctx context.Context, pool *pgxpool.Pool, id string) error {
	_, err := pool.Exec(ctx, `DELETE FROM session WHERE id = $1`, id)
	return err
}
