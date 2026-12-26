package db

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// passwordResetTTL matches upstream's one-day recovery link.
const passwordResetTTL = 24 * time.Hour

// resetCooldown stops repeated requests from mailing the same user again.
const resetCooldown = time.Minute

func hashResetToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// CreatePasswordReset issues a new recovery token for the account with this
// email. It returns ErrNotFound when there is no such account, or one was
// issued within the last minute.
func CreatePasswordReset(ctx context.Context, pool *pgxpool.Pool, email string) (string, error) {
	token, err := NewSessionID() // 32 random bytes
	if err != nil {
		return "", err
	}
	now := time.Now()
	tag, err := pool.Exec(ctx, `
		UPDATE "user" SET reset_password_hash = $2, reset_password_expires = $3
		WHERE email = lower($1)
		  AND (reset_password_expires IS NULL OR reset_password_expires < $4)`,
		email, hashResetToken(token), now.Add(passwordResetTTL), now.Add(passwordResetTTL-resetCooldown))
	if err != nil {
		return "", err
	}
	if tag.RowsAffected() == 0 {
		return "", ErrNotFound
	}
	return token, nil
}

// ResetPassword spends a recovery token: it sets the new password and signs
// the user out everywhere. ErrNotFound means the link is invalid or expired.
func ResetPassword(ctx context.Context, pool *pgxpool.Pool, token, bcryptHash string) error {
	return inTx(ctx, pool, func(tx pgx.Tx) error {
		var userID int
		err := tx.QueryRow(ctx, `
			UPDATE "user" SET password = $2, reset_password_hash = NULL,
				reset_password_expires = NULL, updated_at = now()
			WHERE reset_password_hash = $1 AND reset_password_expires > now()
			RETURNING id`, hashResetToken(token), bcryptHash).Scan(&userID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `DELETE FROM session WHERE user_id = $1`, userID)
		return err
	})
}

// DeleteMedia removes a media row and, by cascade, its requests and seasons.
func DeleteMedia(ctx context.Context, pool *pgxpool.Pool, id int) error {
	tag, err := pool.Exec(ctx, `DELETE FROM media WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
