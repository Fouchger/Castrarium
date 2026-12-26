package db

import (
	"errors"
	"testing"
)

func TestPasswordResetTokenWorksOnceAndEndsSessions(t *testing.T) {
	ctx, pool, _, _ := testDB(t)
	var email string
	var userID int
	must(t, pool.QueryRow(ctx, `SELECT id, email FROM "user" ORDER BY id LIMIT 1`).Scan(&userID, &email))
	session, _, err := CreateSession(ctx, pool, userID)
	must(t, err)

	token, err := CreatePasswordReset(ctx, pool, email)
	must(t, err)
	if _, err := CreatePasswordReset(ctx, pool, email); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second request within a minute: %v", err)
	}
	if err := ResetPassword(ctx, pool, "wrong", "hash"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("wrong token: %v", err)
	}
	must(t, ResetPassword(ctx, pool, token, "hash"))
	if err := ResetPassword(ctx, pool, token, "hash2"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("reused token: %v", err)
	}
	if _, err := GetSessionUserID(ctx, pool, session); !errors.Is(err, ErrNotFound) {
		t.Fatalf("session survived the reset: %v", err)
	}
}
