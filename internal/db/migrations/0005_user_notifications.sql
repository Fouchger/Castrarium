-- Each user's own notification details (Seerr's user notification settings). Stored now; nothing is sent until
-- the notifications module exists. Tokens are encrypted by the server before they are written.
ALTER TABLE user_settings
  ADD COLUMN pgp_key                   TEXT    NOT NULL DEFAULT '',
  ADD COLUMN discord_ids               JSONB   NOT NULL DEFAULT '[]',
  ADD COLUMN pushbullet_token_enc      TEXT    NOT NULL DEFAULT '',
  ADD COLUMN pushover_app_token_enc    TEXT    NOT NULL DEFAULT '',
  ADD COLUMN pushover_user_key_enc     TEXT    NOT NULL DEFAULT '',
  ADD COLUMN pushover_sound            TEXT    NOT NULL DEFAULT '',
  ADD COLUMN telegram_chat_id          TEXT    NOT NULL DEFAULT '',
  ADD COLUMN telegram_thread_id        TEXT    NOT NULL DEFAULT '',
  ADD COLUMN telegram_send_silently    BOOLEAN NOT NULL DEFAULT false;
