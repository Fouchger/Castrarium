# Reference: configuration

| | |
|---|---|
| Status | Implemented (the Planned section is design only) |
| Owner | Fouchger |
| Verified against | `7fe65a8` (`dev`), `internal/config/config.go`, `internal/dockerctl`, `.env.example`, `docker-compose.yml`, `Dockerfile`, `internal/server/{discover,ratings}_api.go`, `flags.go` |
| Issues | [#2](https://github.com/Fouchger/Castrarium/issues/2) |
| Related | [user-facing configuration page](../../wiki/Configuration.md), [auth and first-run design](../features/auth-and-first-run.md) |

This page owns what each setting is and its default. `.env.example` lists the common settings; the tables below list every one.

## Environment variables (built)

| Variable | Default | Meaning |
|---|---|---|
| `CASTRARIUM_ADDR` | `:6969` | Address the HTTP server listens on |
| `CASTRARIUM_DATABASE_URL` | none, **required** | PostgreSQL connection string |
| `CASTRARIUM_REDIS_URL` | none, **required** | Redis connection string |
| `CASTRARIUM_SOLVER_URL` | `http://solver:6970` (set in the compose file; an older `.env` without the line works) | Address of the solver ([Locksmith](../features/locksmith.md)), used by definition-based indexers to pass Cloudflare checks and for Solve in browser. **Empty means no solver**: such sites then show a message telling the administrator to set it. Locksmith is part of the compose stack since #305 (no profile) |
| `CASTRARIUM_SKIP_DISK_CHECK` | unset | Read by `install.sh` and `upgrade.sh`, not by the app: `1` skips the free-disk check before the 6 GB of images are pulled |
| `CASTRARIUM_UPGRADE_NO_PULL`, `CASTRARIUM_UPGRADE_WAIT` | unset | **For tests only.** Read by the Upgrade button's helper (`internal/upgrade`): do not pull images (they were loaded by hand) and how long to wait for healthy. Not in the manual |
| `CASTRARIUM_MUSICBRAINZ_URL` | empty (the public `https://musicbrainz.org/ws/2`) | Address of a MusicBrainz mirror or caching proxy for the [Music library](../features/music-library.md), for example `http://musicbrainz.lan:5000/ws/2`. Must start with `http://` or `https://` (otherwise ignored with a warning). Read at start-up |
| `CASTRARIUM_LOG_LEVEL` | `info` | Log level |
| `CASTRARIUM_WEB_DIR` | empty | Serve the UI from this directory instead of the copy embedded in the binary (saves a rebuild while editing the UI) |
| `CASTRARIUM_TMDB_API_KEY` | empty | TMDB key for everything that reads TMDB: sign-in backdrops, Discover, title pages, requests. When empty a temporary shared key is used and a warning is logged. Set your own |
| `CASTRARIUM_TRUST_PROXY` | `false` | `true` makes Castrarium believe `X-Forwarded-For`. Set only behind a reverse proxy you control; it drives the per-IP sign-in limits |
| `CASTRARIUM_UPDATE_CHECK` | on | `false`, `0`, `no` or `off` (any case) stops the server from ever asking GitHub for a newer version, and the checkbox on System cannot turn it back on. The check is one request a day to the `RELEASE` file on `main` (see [Release process](../architecture/release-process.md#4b-the-upgrade-available-notice-271)) |
| `CASTRARIUM_SECRET_KEY` | empty | Key that encrypts stored media-server tokens and API keys: base64 of exactly 32 random bytes. When empty a key file is generated (see below) |
| `CASTRARIUM_CONFIG_DIR` | `/config` | Folder that holds the generated key file and the album cover cache (`covers/`, safe to delete: an artist's covers are fetched again at its next refresh). In Compose this is the `${CASTRARIUM_APPDATA}/castrarium` volume |

Downloader variables (compose profile `downloaders`, read by `docker-compose.yml`): `CASTRARIUM_QBT_PORT` (host port of the qBittorrent Web UI on `127.0.0.1`, default `8085`), `CASTRARIUM_PUID` and `CASTRARIUM_PGID` (default `65532`) and `CASTRARIUM_VPN_*` (provider, type, OpenVPN and WireGuard values, endpoint, countries, firewall, time zone, log level). **The `CASTRARIUM_VPN_*` values are not kept in `.env`: the app hands them to compose in its environment when Settings > Downloaders starts the containers.** The app itself reads `CASTRARIUM_DOWNLOADERS_DIR` (default `/downloaders/qbittorrent`), the folder where Settings > Downloaders writes `qBittorrent.conf`. Settings stored in the database since 0.0.4: `network` (Settings > Network) and `downloaders` (sealed secrets).

Compose-level variables (read by `docker-compose.yml`, not by the application): `CASTRARIUM_APPDATA` (host folder for
every container's data), `POSTGRES_PASSWORD`, `CASTRARIUM_PORT` (host port for the app, default `6969`) and
`CASTRARIUM_VERSION` (image tag of the published compose file; the package on `main` names the release it was built for, for example `0.0.5`, while `release/docker-compose.yml` on `dev` says `latest` and the release workflow rewrites it. The release compose file also passes it into the container, where `internal/server/version.go` uses it as the app's version and `User-Agent` when the image itself was built as `dev-<commit>` and the value is a plain `X.Y.Z`; in the source tree's `docker-compose.yml` it is the build name passed as the image's `VERSION` build argument, default `dev`, and shows in the `User-Agent`). The Linux installer
(`release/install.sh`, see [Production deployment](../../wiki/Production-Deployment.md)) reads `CASTRARIUM_DIR`, `CASTRARIUM_VERSION`,
`CASTRARIUM_PORT` and `CASTRARIUM_REPO_RAW` from its own environment and writes the settings above into `.env`.

## Fixed values (not configurable yet)

| Value | Setting | Where |
|---|---|---|
| Session lifetime | 30 days, extended on use | `internal/auth/session.go` |
| Session cookie | `castrarium.sid`, `HttpOnly`, `SameSite=Strict`, `Secure` when the request is HTTPS or `X-Forwarded-Proto` is https | `internal/server/identity.go` |
| Password length | 8 to 128 characters | `internal/auth/password.go` |
| Password hashing | argon2id, 19 MiB memory, 2 passes, 1 thread. The parameters are stored in each hash, so they can be raised later | `internal/auth/password.go` |
| Sign-in failures | 5 per identity and 5 per IP in 15 minutes, then blocked (`Retry-After` is sent) | `internal/server/auth_api.go` |
| Password-reset requests | 5 per hour per IP and per address | `internal/server/auth_api.go` |
| Password-reset link | valid 24 hours, single use | `internal/server/auth_api.go` |
| Media-server probing | 30 per 10 minutes per IP for address tests, Quick Connect starts and Plex PIN creation (each has its own counter); Plex PIN polling 1000 per 15 minutes per IP | `internal/server/auth_api.go` |
| Media-server calls | Response cap 8 MB; timeout 10 s (6 s for a Plex Media Server); redirects not followed; link-local addresses refused at connect time | `internal/httpx`, `internal/jellyfin`, `internal/plex` |
| First-run lock | Redis `setup-lock`, 1 minute, one first-run attempt at a time | `internal/server` |
| Plex PIN | Valid 15 minutes, single use | `internal/server/plex_api.go` |
| TMDB response cache | 15 minutes for lists, 3 hours for title, season, person and collection pages, 24 hours for lookup lists, 6 hours for the genre slider. See the [data model](data-model.md#redis) | `internal/server/discover_api.go` |
| Library movie limits | Movie list page up to 200; import list page up to 100 and import call up to 200 folders; refresh and import lookups 4 at a time, refresh job 6 hours at most; request pick-up 25 titles and 20 seconds per pass; no file size or time limit when scanning files | `internal/server/library_movies_*.go` |
| TMDB response size and paths | 8 MiB cap; only allow-listed paths (see the [feature design](../features/discover-and-requests.md)) | `internal/tmdb/get.go` |
| Rating lookups | 5 seconds for the whole lookup, results cached 24 hours | `internal/server/ratings_api.go` |
| Flag images | 15 second timeout, no redirects, cached 24 hours | `internal/server/flags.go` |
| TMDB language and region | Per user, else the global setting, else `en` and `US`. Not applied to season totals and request edits (always `en`), nor to dates on the Series and Music pages (always en-GB); title pages and the Discover filter drawer use the caller's locale and regions | `internal/server/locale.go`, `web/static/js/title.js` |
| JSON request bodies | 16 KB (1 MiB for the library imports, 10 MB for any request) | `internal/server/identity.go` |
| Secret encryption | AES-256-GCM, stored as `v1:` plus base64. Generated key: `<CASTRARIUM_CONFIG_DIR>/secret.key`, mode 0600, created once. **Back it up**: without it stored tokens cannot be read. When no key can be loaded the media-server routes answer 503 | `internal/secrets` |

## Outbound connections

What the server contacts, so you can allow it through a firewall or proxy. Browsers do not contact these hosts, except the one marked below, the `app.plex.tv` sign-in popup and the Plex avatar pictures (any https image is allowed by the page's security policy).

| Host | Used for | Needed |
|---|---|---|
| TMDB (`api.themoviedb.org`, images through our own proxy) | Metadata and pictures | Yes, for Discover and title pages |
| MusicBrainz (`musicbrainz.org`, `/ws/2`) | Artists, albums and tracklists for the [Music library](../features/music-library.md). One request at a time, 1.1 seconds apart, no key | Only when the Music library is used |
| Cover Art Archive (`coverartarchive.org`, which redirects to archive.org) | Album covers. **The server** fetches each cover when an artist is added or refreshed and keeps it in `<CASTRARIUM_CONFIG_DIR>/covers`; for Library Import candidates it streams one on demand and stores nothing; browsers never contact it | No: a grey tile is shown without them |
| `79frdp12pn-dsn.algolia.net` | Rotten Tomatoes scores | No. Scores are left out if it cannot be reached |
| TMDB `search/movie` and `find/<imdb id>` | Matching folders in Library Import and filling in library movies | Only when you use the Movies library |
| `api.radarr.video` | IMDb scores (a public service run by the Radarr project, asked for the title's IMDb id only) | No. As above |
| `flagcdn.com` | Country flag pictures | No. Flags are left out |
| Your Plex, Jellyfin or Emby server, `plex.tv` | Sign-in and library scans | As configured |

Play links on title pages point the user's browser at your media server using the address saved in settings. No new setting is needed for any of this.

## External Folders and Docker access

Read [ADR 0003](../adr/0003-docker-access-for-external-folders.md) first: these settings give the app a route to the Docker API.
External Folders is reported unavailable, with the reason, until all of them are set and the proxy answers.

| Variable | Default | Meaning |
|---|---|---|
| `CASTRARIUM_HOST_DIR` | none (the compose files pass `.`, which is not an absolute path, so External Folders stay unavailable) | The project folder (the one with `docker-compose.yml` and `.env`) as the **Docker host** sees it: an absolute path, for example `/srv/castrarium` or `D:/castrarium`. It is mounted at `/workspace` in the app and also used for `/data`. Must be writable by uid 65532, because the app writes `docker-compose.override.yml` there. Required for External Folders |
| `CASTRARIUM_HOSTFS_MNT` | an empty folder | Linux only: set to `/mnt` to let the host-folder picker browse the host's `/mnt` (mounted read-only at `/hostfs/mnt`). Leave unset on Windows and macOS |
| `CASTRARIUM_HOSTFS_SRV` | an empty folder | As above, for `/srv` |
| `COMPOSE_PROJECT_NAME` | read from the app container's own label | The compose project name, if it must be set by hand |
| `COMPOSE_PROJECT_DIR` | `/workspace` | Where the app finds `docker-compose.yml` inside its container |
| `DOCKER_HOST` | set in `docker-compose.yml` to `tcp://socket-proxy:2375` | Where the app finds the Docker socket proxy. Must start with `tcp://` |
| `CASTRARIUM_SOCKET_NETWORK` | `<project>_socket` | The network the recreate helper joins to reach the proxy |

Compose services and mounts that go with it: a `socket-proxy` service (`tecnativa/docker-socket-proxy`, pinned by digest, every install, no compose profile, on the internal network `castrarium_socket` with no published port, with a read-only root file system, all capabilities dropped and `no-new-privileges`, and without the registry-login endpoint) is the only service that mounts `/var/run/docker.sock`; the app container mounts the project folder at `/workspace` and `/data` at `/data`, both read-write. The app image is Alpine with `docker-cli` and `docker-cli-compose`, running as uid 65532 with a read-only root file system, all capabilities dropped and `no-new-privileges`.

## Application settings (built)

Stored in the database (see [data model](data-model.md)) and edited in Settings or through `settings/main`.

| Setting | Default | Meaning |
|---|---|---|
| `applicationTitle` | `Castrarium` | Name shown in the UI |
| `applicationUrl` | empty | Public address. Reset links are built from this, never from the request's `Host` header. Reset email is sent only when this and the SMTP settings below are set |
| `smtp` | disabled, port 587, STARTTLS | The mail server (Settings > Notifications > Email): `enabled`, `host`, `port`, `encryption` (`starttls`, `tls` or none), `allowSelfSigned`, `user`, `password` (encrypted), `fromAddress`, `fromName`. Used for the reset e-mail, a generated password and the test message. `emailConfigured` on the public settings is true when it is enabled with a host and a sender |
| `localLogin` | `true` | Allow email and password sign-in. Cannot be turned off while no media server is configured |
| `mediaServerLogin` | `true` | Allow media-server sign-in. At least one of the two sign-in methods must stay on |
| `newMediaServerLogin` | `true` | Allow new users to be created on their first media-server sign-in (Seerr's `newPlexLogin`) |
| `defaultPermissions` | `REQUEST` | Permissions given to new users. See [permissions](permissions.md) |
| `mediaServerType` | `4` | 1 Plex, 2 Jellyfin, 3 Emby, 4 not configured |
| `locale` | `en` | Language TMDB text is requested in. Used when a user has not chosen their own. 2 or 3 lower-case letters, optionally `-` and a region (`en`, `pt-BR`) |
| `discoverRegion` | `US` | Region for release dates, certifications and Discover. Two capital letters |
| `streamingRegion` | `US` | Region for "where to watch" and the streaming-services filter. Two capital letters |
| `originalLanguage` | none | Default original-language filter for Discover lists (**Discover Language** on the settings page). 2 or 3 lower-case letters, or empty or `all` for none |
| `defaultQuotas` | `movie` and `tv`, each `{limit: 0, days: 7}` | The global request limit (Settings > Users): `limit` 0 to 100 (0 = Unlimited) per `days`. A user's own override replaces both. Movies count requests, series count seasons |

## Planned (designed, not built on `dev`)

| Variable or setting | Intended meaning |
|---|---|
| `CASTRARIUM_SESSION_TTL` | Make the session lifetime configurable (default `720h`) |
| `CASTRARIUM_COOKIE_SECURE` | Force the cookie's `Secure` flag (default `auto`) |
| `CASTRARIUM_API_KEY` | Optional fixed API key. Today the key is generated in Settings and only its hash is stored |
| `network.trustProxy`, `network.csrfProtection` | Arrive with the request and notification modules. CSRF protection is always on today |
