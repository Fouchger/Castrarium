# Reference: data model

| | |
|---|---|
| Status | Implemented (tables on `dev`); the Planned section is design only |
| Owner | Fouchger |
| Verified against | `814705f` (`dev`), migrations `0001_init.sql` and `0002_users.sql`, `internal/auth/session.go`, `internal/store/settings.go` |
| Issues | [#2](https://github.com/Fouchger/Castrarium/issues/2) |
| Related | [permissions](permissions.md), [configuration](configuration.md), [auth and first-run design](../features/auth-and-first-run.md) |

This page owns the tables and Redis keys. The migrations in `internal/db/migrations/` are the source; this page
explains them.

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
        text avatar
        int movie_quota_limit
        int movie_quota_days
        int tv_quota_limit
        int tv_quota_days
        bigint plex_id
        text plex_username
        text plex_token
        text jellyfin_user_id
        text jellyfin_username
        text jellyfin_device_id
        text jellyfin_auth_token
        timestamptz created_at
        timestamptz updated_at
    }
    user_settings {
        bigint user_id PK
        text locale
        text discover_region
        text streaming_region
        text original_language
        jsonb notification_types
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
```

*Caption: tables created by migrations 0001 and 0002. `settings` is a key-value table and has no relations.*

Notes:

- `user_type` values are Seerr's, so imported data stays compatible.
- Email is stored lower-case with a unique index (no `citext` extension needed).
- The token columns (`plex_token`, `jellyfin_auth_token`) exist but nothing writes them until media-server sign-in
  is built. They are secrets: they will be encrypted at rest and never returned by the API.
- Deleting a user deletes their `user_settings` and `password_resets` rows.

### Settings keys

| Key | Holds |
|---|---|
| `main` | One JSON object with `applicationTitle`, `applicationUrl`, `localLogin`, `mediaServerLogin`, `newMediaServerLogin`, `defaultPermissions`, `mediaServerType`, `apiKeyHash`. Meanings and defaults: [configuration](configuration.md) |
| `public.initialized` | Boolean. Set when first run finishes. See the [design](../features/auth-and-first-run.md) |

## Redis

| Key | Holds | Lifetime |
|---|---|---|
| `sess:<sha256 of the session id>` | JSON `{userId, csrf, created}` | 30 days, extended on each use |
| `user-sessions:<userId>` | Set of that user's session keys, so all can be ended at once (password change or reset) | 30 days |
| `login-fail:` + IP or identity | Failed sign-in counter | 15 minutes |
| `reset-try:` + IP or address | Password-reset request counter | 1 hour |

The session id in the cookie is never stored as is: only its hash is the Redis key. The TMDB backdrop list and
proxied images are also cached in Redis (the backdrop list for 1 hour, images for 7 days).

## Planned (designed, not built on `dev`)

- Settings keys for the media server: `plex.*`, `jellyfin.*`, `clientId`, and the quota and network groups.
- A Redis key for Quick Connect state, if any needs to be held.
- Encryption at rest for the token columns and the Jellyfin API key.
