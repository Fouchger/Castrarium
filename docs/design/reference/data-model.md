# Reference: data model

| | |
|---|---|
| Status | Implemented |
| Owner | Fouchger |
| Verified against | `224795d` (`dev`), migrations `0001` to `0005`, `internal/auth/session.go`, `internal/store`, `internal/server` |
| Issues | [#2](https://github.com/Fouchger/Castrarium/issues/2) |
| Related | [permissions](permissions.md), [configuration](configuration.md), [auth and first-run design](../features/auth-and-first-run.md) |

This page owns the tables, settings keys and Redis keys. The migrations in `internal/db/migrations/` are the
source; this page explains them.

## PostgreSQL

```mermaid
erDiagram
    users ||--o| user_settings : "has (cascade delete)"
    users ||--o{ password_resets : "has (cascade delete)"
    users {
        bigserial id PK
        text email "lower-case, unique"
        text username
        text password_hash "argon2id, null when no local password"
        smallint user_type "1 plex, 2 local, 3 jellyfin, 4 emby"
        bigint permissions "bitmask"
        text avatar "https URL, Plex only"
        int movie_quota_limit
        int movie_quota_days
        int tv_quota_limit
        int tv_quota_days
        bigint plex_id
        text plex_username
        text plex_token "encrypted"
        text jellyfin_user_id
        text jellyfin_username
        text jellyfin_device_id
        text jellyfin_auth_token "encrypted"
        timestamptz created_at
        timestamptz updated_at
    }
    user_settings {
        bigint user_id PK
        text locale
        text discover_region
        text streaming_region
        text original_language
        jsonb notification_types "agent to bitmask"
        boolean watchlist_sync_movies
        boolean watchlist_sync_tv
        text pgp_key
        jsonb discord_ids
        text pushbullet_token_enc
        text pushover_app_token_enc
        text pushover_user_key_enc
        text pushover_sound
        text telegram_chat_id
        text telegram_thread_id
        boolean telegram_send_silently
    }
    password_resets {
        text token_hash PK "sha256 of the emailed token"
        bigint user_id FK
        timestamptz expires_at
    }
    settings {
        text key PK
        jsonb value
        timestamptz updated_at
    }
    media_items {
        bigserial id PK
        text source "plex or jellyfin"
        text external_id "the media server's id"
        text library_id
        text media_type "movie or tv"
        text title
        int year
        bigint tmdb_id
        bigint tvdb_id
        text imdb_id
        timestamptz added_at
        timestamptz scanned_at
    }
```

*Caption: tables created by migrations 0001 to 0005. `settings` and `media_items` have no relations to the others.
`media_items` is unique on (`source`, `external_id`).*

Notes:

- `user_type` values are Seerr's, so imported data stays compatible. Emby users have type 4.
- Email is stored lower-case with a unique index (no `citext` extension needed). A Jellyfin or Emby user imported
  from the server has the server username in `email` until a real address is set.
- The columns marked "encrypted" hold `v1:` plus base64 AES-256-GCM output ([configuration](configuration.md)).
  They are never returned by the API. Users created by import get no token. The three `_enc` columns in
  `user_settings` are encrypted the same way and are returned masked.
- `user_id 1` is the owner by convention. Nothing in the schema enforces it; first-run creation is serialised by a
  Redis lock and a database advisory lock (see the feature design).
- Deleting a user deletes their `user_settings` and `password_resets` rows.
- The watchlist-sync flags and notification details are stored but nothing acts on them yet.
- Nothing reads `media_items` yet. The scanner only adds and updates rows; it never deletes, so a title removed from
  the media server stays.

### Settings keys

| Key | Holds |
|---|---|
| `main` | `applicationTitle`, `applicationUrl`, `localLogin`, `mediaServerLogin`, `newMediaServerLogin`, `defaultPermissions`, `mediaServerType`, `apiKeyHash`. Meanings and defaults: [configuration](configuration.md) |
| `public.initialized` | Boolean. Set when first run finishes, or by `castrarium user create-owner` |
| `jellyfin` | `name`, `serverId`, `ip` (the host), `port`, `urlBase`, `useSsl`, `apiKeyEnc` (encrypted), `libraries` (`id`, `name`, `type`, `enabled`). Also used for Emby |
| `plex` | `name`, `machineId`, `ip`, `port`, `useSsl`, `webAppUrl`, `libraries`. Holds no token; the owner's Plex token is in `users.plex_token` |
| `clientId` | A random string created once and sent to plex.tv and the Plex server as the client identifier |

## Redis

| Key | Holds | Lifetime |
|---|---|---|
| `sess:<sha256 of the session id>` | JSON `{userId, csrf, created}` | 30 days, extended on each use |
| `user-sessions:<userId>` | Set of that user's session keys, so all can be ended at once (password change or reset) | 30 days |
| `login-fail:` + IP or identity | Failed sign-in counter (local and media server). `login-fail:pw:<id>` counts failed password changes | 15 minutes |
| `reset-try:` + IP or address | Password-reset request counter | 1 hour |
| `probe:ip:<ip>`, `probe:ip:<ip>\|pin`, `probe:ip:<ip>\|qc` | Counters for address tests, Plex PIN creation and Quick Connect starts | 10 minutes |
| `poll:ip:<ip>\|poll` | Plex PIN polling counter | 15 minutes |
| `plexpin:<handle>` | The Plex PIN waiting for approval | 15 minutes, deleted on use |
| `setup-lock` | Serialises first-run attempts | 1 minute |

The session id in the cookie is never stored as is: only its hash is the Redis key. The TMDB backdrop list and
proxied images are also cached in Redis (the backdrop list for 1 hour, images for 7 days). Scan progress is held in
the process's memory, not in Redis, so it is lost on restart. Quick Connect holds no server-side state; its secret
passes through the browser.
