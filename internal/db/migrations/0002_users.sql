-- Replaces the placeholder users table from 0001 (never used).
DROP TABLE IF EXISTS users;

CREATE TABLE users (
  id                  BIGSERIAL PRIMARY KEY,
  email               TEXT NOT NULL,                 -- stored lower-case
  username            TEXT,
  password_hash       TEXT,                          -- argon2id; NULL when no local password
  user_type           SMALLINT NOT NULL,             -- 1 plex, 2 local, 3 jellyfin, 4 emby (Seerr values)
  permissions         BIGINT NOT NULL DEFAULT 0,
  avatar              TEXT NOT NULL DEFAULT '',
  movie_quota_limit   INT, movie_quota_days INT,
  tv_quota_limit      INT, tv_quota_days    INT,
  plex_id             BIGINT, plex_username TEXT, plex_token TEXT,
  jellyfin_user_id    TEXT, jellyfin_username TEXT,
  jellyfin_device_id  TEXT, jellyfin_auth_token TEXT,
  created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX users_email_key ON users (email);

CREATE TABLE user_settings (
  user_id            BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  locale             TEXT NOT NULL DEFAULT '',
  discover_region    TEXT NOT NULL DEFAULT '',
  streaming_region   TEXT NOT NULL DEFAULT '',
  original_language  TEXT NOT NULL DEFAULT '',
  notification_types JSONB NOT NULL DEFAULT '{}'
);

CREATE TABLE password_resets (
  token_hash TEXT PRIMARY KEY,                       -- sha256 of the emailed token
  user_id    BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  expires_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX password_resets_user_idx ON password_resets (user_id);
