package db

import (
	"testing"
	"time"
)

func TestPasswordResetTokenAndSessions(t *testing.T) {
	ctx, pool, userID, _ := testDB(t)

	issued, err := SetPasswordResetToken(ctx, pool, userID, "token-one", time.Hour, 5*time.Minute)
	must(t, err)
	if !issued {
		t.Fatal("first token refused")
	}
	var stored string
	must(t, pool.QueryRow(ctx, `SELECT reset_password_guid FROM "user" WHERE id = $1`, userID).Scan(&stored))
	if stored == "token-one" {
		t.Fatal("token stored in plain text")
	}
	issued, err = SetPasswordResetToken(ctx, pool, userID, "token-two", time.Hour, 5*time.Minute)
	must(t, err)
	if issued {
		t.Fatal("second token issued inside the cooldown")
	}
	_, err = GetUserByResetToken(ctx, pool, "token-one")
	must(t, err)

	keep, _, err := CreateSession(ctx, pool, userID)
	must(t, err)
	other, _, err := CreateSession(ctx, pool, userID)
	must(t, err)

	must(t, UpdateUserPassword(ctx, pool, userID, "hash", keep))
	if _, err := GetSessionUserID(ctx, pool, keep); err != nil {
		t.Fatalf("the current session was ended: %v", err)
	}
	if _, err := GetSessionUserID(ctx, pool, other); err != ErrNotFound {
		t.Fatalf("other session survived: %v", err)
	}
	if _, err := GetUserByResetToken(ctx, pool, "token-one"); err != ErrNotFound {
		t.Fatalf("token survived the password change: %v", err)
	}
	must(t, UpdateUserPassword(ctx, pool, userID, "hash", ""))
	if _, err := GetSessionUserID(ctx, pool, keep); err != ErrNotFound {
		t.Fatalf("session survived a reset: %v", err)
	}
}
