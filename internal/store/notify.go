package store

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
)

// AllNotifications is Seerr's "every type" bitmask for the user notification types.
const AllNotifications = 8190

// NotifyAgents are the agent keys Seerr stores per-user notification types under.
var NotifyAgents = []string{"discord", "email", "gotify", "ntfy", "pushbullet", "pushover", "slack", "telegram", "webhook", "webpush"}

// Notify is one user's own notification details. The three tokens are stored encrypted.
type Notify struct {
	PGPKey            string
	DiscordIDs        []string
	PushbulletTokenE  string
	PushoverAppTokenE string
	PushoverUserKeyE  string
	PushoverSound     string
	TelegramChatID    string
	TelegramThreadID  string
	TelegramSilent    bool
	Types             map[string]int
}

// DefaultTypes is what a user who never saved anything has: email and web push on for everything.
func DefaultTypes() map[string]int {
	m := map[string]int{}
	for _, a := range NotifyAgents {
		m[a] = 0
	}
	m["email"], m["webpush"] = AllNotifications, AllNotifications
	return m
}

func (s *Users) Notify(ctx context.Context, id int64) (Notify, error) {
	n := Notify{DiscordIDs: []string{}, Types: DefaultTypes()}
	var ids, types []byte
	err := s.db.QueryRow(ctx, `SELECT pgp_key, discord_ids, pushbullet_token_enc, pushover_app_token_enc, pushover_user_key_enc,
		pushover_sound, telegram_chat_id, telegram_thread_id, telegram_send_silently, notification_types
		FROM user_settings WHERE user_id=$1`, id).Scan(&n.PGPKey, &ids, &n.PushbulletTokenE, &n.PushoverAppTokenE, &n.PushoverUserKeyE,
		&n.PushoverSound, &n.TelegramChatID, &n.TelegramThreadID, &n.TelegramSilent, &types)
	if errors.Is(err, pgx.ErrNoRows) {
		return n, nil
	}
	if err != nil {
		return n, err
	}
	_ = json.Unmarshal(ids, &n.DiscordIDs)
	if n.DiscordIDs == nil {
		n.DiscordIDs = []string{}
	}
	saved := map[string]int{}
	if json.Unmarshal(types, &saved) == nil {
		for k, v := range saved {
			n.Types[k] = v
		}
	}
	return n, nil
}

// SaveNotify writes only the notification columns, so the rest of the user's settings are untouched.
func (s *Users) SaveNotify(ctx context.Context, id int64, n Notify) error {
	ids, _ := json.Marshal(n.DiscordIDs)
	types, _ := json.Marshal(n.Types)
	_, err := s.db.Exec(ctx, `INSERT INTO user_settings(user_id, pgp_key, discord_ids, pushbullet_token_enc, pushover_app_token_enc,
		pushover_user_key_enc, pushover_sound, telegram_chat_id, telegram_thread_id, telegram_send_silently, notification_types)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11) ON CONFLICT (user_id) DO UPDATE SET pgp_key=EXCLUDED.pgp_key,
		discord_ids=EXCLUDED.discord_ids, pushbullet_token_enc=EXCLUDED.pushbullet_token_enc,
		pushover_app_token_enc=EXCLUDED.pushover_app_token_enc, pushover_user_key_enc=EXCLUDED.pushover_user_key_enc,
		pushover_sound=EXCLUDED.pushover_sound, telegram_chat_id=EXCLUDED.telegram_chat_id,
		telegram_thread_id=EXCLUDED.telegram_thread_id, telegram_send_silently=EXCLUDED.telegram_send_silently,
		notification_types=EXCLUDED.notification_types`,
		id, n.PGPKey, ids, n.PushbulletTokenE, n.PushoverAppTokenE, n.PushoverUserKeyE, n.PushoverSound,
		n.TelegramChatID, n.TelegramThreadID, n.TelegramSilent, types)
	return err
}
