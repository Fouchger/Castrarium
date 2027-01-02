# Reference: data model

| | |
|---|---|
| Status | Implemented |
| Owner | Fouchger |
| Verified against | `538db6f` (`dev`), migrations `0001` to `0034`, `internal/auth/session.go`, `internal/store`, `internal/server` |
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
    users ||--o{ media_requests : "requested_by (cascade delete)"
    quality_profiles ||--o{ media_requests : "profile_id (set null on delete)"
    quality_profiles {
        bigserial id PK
        text media_type "movie or tv"
        text name
        boolean is_default "one per kind"
    }
    users ||--o{ issues : "created_by (cascade delete)"
    issues ||--o{ issue_comments : "has (cascade delete)"
    users ||--o{ user_watchlist_items : "has (cascade delete)"
    media_requests {
        bigserial id PK
        text media_type "movie or tv"
        bigint tmdb_id
        bigint tvdb_id
        bigint requested_by FK
        bigint modified_by FK "set null on delete"
        smallint status "1 pending, 2 approved, 3 declined, 4 failed, 5 completed"
        boolean is_4k "always false"
        int_array seasons "tv only"
        boolean ignore_quota "migration 0020, default false"
        bigint profile_id FK "migration 0022, set null when the profile is deleted"
    }
    issues {
        bigserial id PK
        smallint issue_type "1 video, 2 audio, 3 subtitles, 4 other"
        smallint status "1 open, 2 resolved"
        text media_type
        bigint tmdb_id
        int problem_season "0 = all"
        int problem_episode "0 = all"
        bigint created_by FK
        bigint modified_by FK
    }
    issue_comments {
        bigserial id PK
        bigint issue_id FK
        bigint user_id FK
        text message
    }
    user_watchlist_items {
        bigserial id PK
        bigint user_id FK
        bigint tmdb_id
        text media_type
        text title "as sent by the browser"
    }
    media_blocklist {
        bigserial id PK
        bigint tmdb_id
        text media_type
        text title
        bigint user_id FK "set null on delete"
    }
    media_overrides {
        text media_type PK
        bigint tmdb_id PK
        int_array seasons "tv: the seasons marked"
        bigint created_by FK "set null on delete"
    }
    root_folders ||--o{ library_movies : "holds (restrict delete)"
    library_movies ||--o{ library_movie_files : "has (cascade delete)"
    root_folders {
        bigserial id PK
        text path "unique, under /data"
        text media_type "movie, tv, music or other"
        text label
    }
    external_mounts {
        bigserial id PK
        text name "unique, shown as /data/name"
        text host_path "absolute host path"
        text media_type
    }
    library_movies {
        bigserial id PK
        bigint tmdb_id "unique"
        text title
        int year
        bool monitored
        bool collection_monitored "stored by Movie and Collection; not read yet"
        bigint root_folder_id FK
        text path "unique when set"
        text source "import, request or manual"
        timestamptz last_scan_at
        timestamptz metadata_at
    }
    library_movie_files {
        bigserial id PK
        bigint movie_id FK
        text relative_path "unique per movie"
        bigint size
        text quality
        text_array languages
    }
    library_series ||--o{ library_seasons : "has (cascade delete)"
    library_series ||--o{ library_episodes : "has (cascade delete)"
    library_series ||--o{ library_episode_files : "has (cascade delete)"
    root_folders ||--o{ library_series : "holds (restrict delete)"
    library_series {
        bigserial id PK
        bigint tmdb_id "unique"
        text title
        text status "continuing, ended or upcoming"
        bool monitored
        text monitor_new_seasons "all or none"
        text series_type "standard, daily or anime"
        text language "TMDB language for this series, default en"
        text_array alt_titles "other names, migration 0021"
        text episode_order "aired or group:TMDB-group-id"
        text_array tags
        bigint root_folder_id FK
        text path "unique when set"
        text source "import, request or manual"
    }
    library_seasons {
        bigint series_id PK
        int season_number PK
        bool monitored
    }
    library_episodes {
        bigserial id PK
        bigint series_id FK
        int season_number
        int episode_number
        date air_date
        text finale "midseason, season or series"
        bool monitored
    }
    library_episode_files {
        bigserial id PK
        bigint series_id FK
        int season_number
        int_array episode_numbers
        text relative_path "unique per series"
        bigint size
        text quality
    }
    naming_config {
        text media_type PK "series, movie or music"
        jsonb config
        timestamptz updated_at
    }
    indexers {
        bigserial id PK
        text name "unique, any case"
        text protocol "torznab or newznab"
        text base_url
        text api_key_enc "sealed"
        bool enabled
        int priority "1 to 50"
        jsonb caps
        int failures
        timestamptz disabled_until
        text last_error
        timestamptz last_ok
    }
    library_artists ||--o{ library_albums : "has (cascade delete)"
    library_albums ||--o{ library_tracks : "has (cascade delete)"
    library_artists ||--o{ library_track_files : "has (cascade delete)"
    library_tracks ||--o{ library_track_files : "matched (set null)"
    root_folders ||--o{ library_artists : "holds (restrict delete)"
    library_artists {
        bigserial id PK
        text mbid "MusicBrainz id, unique"
        text name
        text status "continuing or ended"
        bool monitored
        text monitor_new_albums "all or none"
        text cover_mbid "latest album, used as the picture"
        bigint root_folder_id FK
        text path "unique when set"
        text source "import (request and manual are never written)"
        text match_state "ready, matching, busy, blocked, timeout or notfound (0019)"
        text match_note
        int match_attempts
        timestamptz match_next_at
    }
    library_albums {
        bigserial id PK
        bigint artist_id FK
        text mbid "release-group id, unique per artist"
        text primary_type
        date release_date
        bool monitored
        bool tracks_fetched
    }
    library_tracks {
        bigserial id PK
        bigint album_id FK
        int disc
        int number
        text title
    }
    library_track_files {
        bigserial id PK
        bigint artist_id FK
        bigint album_id FK
        bigint track_id FK
        text relative_path "unique per artist"
        text quality "from the file extension"
    }
    media_items ||--o{ media_item_seasons : "has (cascade delete)"
    media_item_seasons {
        bigint media_item_id PK "FK to media_items"
        int season_number PK
        int episode_count
    }
    tv_season_totals {
        bigint tmdb_id PK
        int_array seasons "TMDB season numbers"
        timestamptz updated_at "refreshed after 7 days"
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

*Caption: tables created by migrations 0001 to 0014, plus `quality_profiles` (0022) and the columns of 0020 and 0021 (the later tables are in the notes below). `settings`, `media_items`, `media_blocklist` and `media_overrides`
have no relations to the others except the user references shown. `media_items` is unique on (`source`, `external_id`).
The request, issue, watchlist, blocklist and override tables are described in [Discover, requests and watchlist](../features/discover-and-requests.md).*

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
- The scanner only adds and updates rows; it never deletes, so a title removed from
  the media server stays. Only "Clear data" in a title's Manage panel deletes `media_items` rows (and that title's requests, issues and override).
- Titles are keyed by (`media_type`, `tmdb_id`) in the request, issue, watchlist, blocklist and override tables. There is no
  media table. A title is "in the library" when `media_items` has a row for it, whichever source or library.
- `quality_profiles` (migration 0022): `id`, `media_type` (`movie` or `tv`), `name` (unique per kind, ignoring case, at most 100 characters), `is_default` (one per kind). They are Castrarium's own; nothing reads a profile for a download yet. `media_requests.profile_id` points at one and is cleared when it is deleted. So do `library_series.profile_id` and `library_movies.profile_id` (migration 0024, cleared when the profile is deleted; a new item takes its kind's default, existing items got the default when it ran). `library_movies` also has `digital_release`, `physical_release`, `rating`, `popularity` and `original_title` (migration 0023). `media_requests.ignore_quota` (migration 0020) marks a request that does not count towards the request limit. `library_series.alt_titles` (migration 0021, `TEXT[]`) holds the other names of a series from TMDB's `alternative_titles`, filled when a series is added or refreshed (a series added earlier has none until it is refreshed) and returned as `alternateTitles`.
- **Migrations 0025 to 0034 (since 0.0.4; `0032_release_blocklist` adds `release_blocklist`, the releases that must not be grabbed again, unique on `info_hash`):** `0025` a column for Blocklisted Tags; `0026_quality_profile_rules` adds `upgrade_allowed`, `cutoff` and `items` (JSON; null reads as the stock Any) to `quality_profiles`; `0027` sets the avatar of existing Jellyfin and Emby users to `/avatarproxy/<jellyfin_user_id>`; `0028` adds the minimum availability and tags of `library_movies`; `0029` adds `media_requests.is_auto` (a request made by Auto-Request); `0030` adds `indexers.query_limit`; `0033_download_eta` adds `downloads.eta` and `downloads.speed`, and `0034_regrab` narrows the unique index so a torrent may be grabbed again once its download is over; `0031_downloads` adds `downloads`, `download_history` and `recent_releases` (see the [download pipeline](../features/downloads.md#5-the-downloads-table-and-the-queue-api)). `recent_releases` keeps what a search returned for two hours, key (`indexer_id`, `guid`), with the download link sealed in `download_enc`. A unique index allows one live download per `info_hash`, where live is queued, downloading, stalled or paused.
- `media_requests.status` and `issues.status` are Seerr's numbers. The status shown on a title (`mediaInfo.status`: 2, 3, 4, 5, 6)
  is derived at read time and is not stored. See the feature design.
- `root_folders` are the places the library reads, as the app sees them (under `/data`). `external_mounts` are host folders mapped into the app at `/data/<name>`; the app writes `docker-compose.override.yml` from these rows. Neither stores any credential. See [folders and movies](../features/folders-and-movies.md).
- `library_series_dismissed` (`tmdb_id` primary key, `dismissed_at`) remembers series deleted from the library, so request pick-up does not add them again until an approved or completed request for them is updated after `dismissed_at`.
- `naming_config` (migration `0016`) holds the [naming settings](../features/naming-settings.md), one JSON row per app; no row means the defaults. It has no relation to the other tables.
- `indexers` holds the Torznab, Newznab and definition-based indexers (migration `0015`; `0017` adds protocol `cardigann`, `definition_id` and the sealed `settings_enc`): the address, the sealed API key, priority, the caps the indexer reported (`caps`, `caps_at`) and its health (`failures`, `disabled_until`, `last_error`, `last_ok`). It has no relation to the other tables yet. See [Indexers](../features/indexers.md).
- `library_artists` is the music library, keyed by the MusicBrainz id; `library_albums` (one per MusicBrainz release group, an Album, EP or Single), `library_tracks` (read from MusicBrainz when an album is first opened) and `library_track_files` (one row per audio file found, linked to its track when disc and number match). Only `source = import` is ever written. Everything cascades from the artist; a root folder cannot be deleted while an artist uses it. See [the Music library](../features/music-library.md).
- `library_match_queue` (migration `0019`) holds music folders waiting to be matched with an artist by the background worker: `root_folder_id` (cascade delete), `path` (unique), `name`, `monitor`, `monitor_new_albums`, `state` (`matching`, `busy`, `nomatch`, `blocked`, `timeout`), `attempts`, `next_try_at`, `last_reason` and `added_at`. `library_artists` gained `match_state` (default `ready`, so existing artists are unaffected), `match_note`, `match_attempts` and `match_next_at`.
- `library_series` is the series library, keyed by TMDB id (`language` is the per-series metadata language, default `en`; `episode_order` is `aired` or `group:<TMDB episode group id>`, and the seasons and episodes are numbered that way); `library_seasons` and `library_episodes` hold the seasons and episodes read from TMDB with their monitored flags; `library_episode_files` holds one row per video file found on disk (a file with several episodes lists them all in `episode_numbers`). Tags are a text array on the series, not a table. Everything cascades from the series; a root folder cannot be deleted while a series uses it. See [the Series library](../features/series-library.md).
- `library_movies` is the movie library, keyed by TMDB id (about 25 columns of TMDB metadata, plus the release dates, collection, monitored flag, `collection_monitored` (migration `0018_movie_collection_monitored`; set by Movie and Collection at import, read by nothing yet), folder and path). `source` is `request` or `import`; nothing writes `manual`. `library_movie_files` holds one row per video file found on disk. A movie with at least one file row is Available on title pages and the request filters, independently of `media_items`.
- `media_item_seasons` holds, for each scanned series, the seasons the library has (written by the scan, one extra call per series, replaced on every scan of that series). `tv_season_totals` caches TMDB's season list for a series, refreshed lazily when older than 7 days. Together they decide Partially Available. A series scanned before migration 0008 has no seasons and stays Available until it is scanned again.
- `media_overrides` holds titles marked available by hand. For a series, `seasons` lists the seasons marked. Any row makes the
  whole title Available.

### Settings keys

| Key | Holds |
|---|---|
| `main` | `applicationTitle`, `applicationUrl`, `localLogin`, `mediaServerLogin`, `newMediaServerLogin`, `defaultPermissions`, `mediaServerType`, `apiKeyHash`, and the TMDB defaults `locale`, `discoverRegion`, `streamingRegion` and `originalLanguage`. Meanings and defaults: [configuration](configuration.md) |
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
| `tmdb:get:v1:<path>?<query>` | A TMDB response body (no user data), keyed with the language and region asked for | 15 minutes for lists, trending, related and keyword or company search; 3 hours for title, season, person and collection pages; 24 hours for genre, language, region and provider lists, companies, networks and keywords |
| `tmdb:genreslider:v2:<movie or tv>:<locale>:<discover region>:<original language>` | Genre names with their backdrop pictures | 6 hours |
| `ratings:v1:<movie or tv>:<tmdb id>` | Rotten Tomatoes and IMDb scores (`{}` when none found) | 24 hours |
| `tmdb:backdrops:v1` | The list of backdrop pictures for the sign-in page | 1 hour (5 minutes after a failure) |
| `img:tmdb:<size>:<file>` | A proxied TMDB image | 7 days |
| `img:flag:<size>:<file>` | A flag image from flagcdn.com | 24 hours |

Album covers are not in Redis or the database: the server keeps them as files in `<CASTRARIUM_CONFIG_DIR>/covers/albums/<album id>/`, one folder per library album.

The session id in the cookie is never stored as is: only its hash is the Redis key. The TMDB backdrop list and
proxied images are also cached in Redis (the backdrop list for 1 hour, images for 7 days). Scan progress is held in
the process's memory, not in Redis, so it is lost on restart. Quick Connect holds no server-side state; its secret
passes through the browser.
