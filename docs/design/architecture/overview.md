# Architecture overview

| | |
|---|---|
| Status | Accepted |
| Owner | Fouchger |
| Verified against | `3b60b67` (`dev`) |
| Issues | [#2](https://github.com/Fouchger/Castrarium/issues/2) |

Castrarium is one self-hosted application (Go, shipped as a Docker image) that brings together the request, library
and automation modules of Seerr, Radarr, Sonarr, Lidarr, Bazarr, Prowlarr, autobrr, cross-seed and qbit_manage.

## 1. System context

Who and what Castrarium talks to.

```mermaid
flowchart LR
    user([User's browser])
    admin([Administrator])
    subgraph host[Self-hosted]
        cast[Castrarium]
    end
    ms[(Media server:<br/>Plex, Jellyfin or Emby)]
    tmdb[TMDB<br/>metadata and artwork]
    smtp[SMTP server<br/>password-reset email]
    other[MusicBrainz, Cover Art Archive,<br/>Algolia, api.radarr.video, flagcdn.com]

    user -->|HTTPS| cast
    admin -->|HTTPS and CLI| cast
    cast -->|sign-in, libraries, users| ms
    cast -->|trending, images| tmdb
    cast -->|artists, covers, scores, flags| other
    cast -.->|planned| smtp
```

*Caption: the media server holds the identities and Castrarium trusts its answer
([ADR 0001](../adr/0001-media-server-holds-identities.md)).*

## 2. Containers

What runs when you `docker compose up`, taken from `docker-compose.yml`.

```mermaid
flowchart LR
    browser([Browser]) -->|:6969| app
    subgraph compose[Docker Compose]
        app[castrarium<br/>Go service, serves the UI]
        pg[(PostgreSQL<br/>durable data)]
        redis[(Redis<br/>sessions, rate limits, caches)]
        solver[solver<br/>Locksmith, Cloudflare sidecar]
        proxy[socket-proxy<br/>limited Docker API]
    end
    app --> pg
    app --> redis
    app -->|CASTRARIUM_SOLVER_URL| solver
    app -->|"internal network, External Folders only"| proxy
```

*Caption: ports and addresses are configuration, see `.env.example`. The hosts the server contacts, and what for, are listed in [configuration](../reference/configuration.md#outbound-connections).*

How it reaches a server: a release publishes the images to `ghcr.io` and a `release/` package (`docker-compose.yml`, `.env.example`, `install.sh`, `upgrade.sh`, `scripts/setup-shared-drive.sh`) that is put on `main` by a release pull request the administrator merges, after which the release is published automatically. `release/install.sh` is the one-line Linux installer; what it does is in [Production deployment](../../wiki/Production-Deployment.md). `release/docker-compose.yml` must stay in step with the root `docker-compose.yml`, which builds from source instead. The steps of a release are in [Release process](release-process.md).

| Container | Holds | Notes |
|---|---|---|
| `castrarium` | HTTP API, the embedded plain HTML/CSS/JS UI, background jobs, and the album cover cache (files in the `/config` volume under `covers/`) | One binary. The UI needs no build step. |
| `postgres` | Users, settings, media records, requests, issues, the movie, series and music libraries and folders | The durable store. |
| `redis` | Sessions (30-day sliding), rate-limit counters, image and backdrop caches, TMDB response and ratings caches | Loss signs everyone out but loses no data. |
| `solver` | [Locksmith](../features/locksmith.md): passes Cloudflare challenges with an impersonating GET and then an anti-detect browser | Part of the stack since #305 (no profile; the app does not wait for it and works without it), published on `127.0.0.1:6970` only, and every definition-based indexer uses it through `CASTRARIUM_SOLVER_URL` (default `http://solver:6970`). It also runs the live browser for **Solve in browser**. |
| `socket-proxy` | The only service that mounts the Docker socket. The app uses it to recreate itself when an External Folder changes | Runs in every install. See [ADR 0003](../adr/0003-docker-access-for-external-folders.md). |

## 3. Code layout

| Path | Responsibility |
|---|---|
| `cmd/castrarium` | Entry point and command-line tools (`user create-owner`, `user set-password`, and `healthcheck`, which the container health check runs) |
| `internal/server` | HTTP routing, middleware, API handlers |
| `internal/auth` | Permissions, password hashing, sessions, rate limiting |
| `internal/store` | Database access for users, settings, reset tokens, notification details, root folders, external mounts and indexers (requests, issues, watchlist, blocklist and library queries live in `internal/server`) |
| `internal/jellyfin`, `internal/plex` | Clients for Jellyfin and Emby, and for plex.tv and a Plex Media Server: sign-in, access checks, libraries, user import |
| `internal/httpx` | The HTTP client used for those calls (short timeouts, no redirects, link-local addresses refused) |
| `internal/scan` | Background scan that reads the titles in enabled libraries into the database, with progress and cancel |
| `internal/secrets` | Encrypts media-server tokens and API keys before they are stored |
| `internal/cardigann` | Runs Cardigann-format indexer definitions against a tracker's website (login, search, selectors, filters); used by the Indexers page for definition-based indexers, with no definitions shipped yet ([Indexers, section 10](../features/indexers.md#10-the-cardigann-engine-205-and-definition-based-indexers-215)) |
| `internal/indexers` | Torznab and Newznab client (caps, search, health rules) and the merging search across indexers; the page is [Indexers](../features/indexers.md) |
| `internal/db` | Migrations |
| `internal/cache` | Redis helpers |
| `internal/tmdb` | TMDB client, with the allow-list of paths the server may fetch |
| `internal/dockerctl` | Runs the Docker CLI through the socket proxy to recreate the app with a new `docker-compose.override.yml` (External Folders) |
| `internal/musicbrainz` | Client for the MusicBrainz and Cover Art Archive reads (rate limit, cache, retries) |
| `internal/organize` | Episode, movie and track file and folder names built from the [naming settings](../features/naming-settings.md) (defaults are Sonarr's, Radarr's and Lidarr's) and the safe movers used by Preview Rename |
| `internal/solver` | The adapter that lets the indexer engine use the solver sidecar ([Locksmith](../features/locksmith.md#3a-the-go-adapter-internalsolver-213)); set on every definition-based indexer when `CASTRARIUM_SOLVER_URL` is set |
| `internal/modules` | The contract every feature module implements |
| `internal/config` | Environment-driven configuration |
| `web/static` | The UI |

## 4. Decisions that shape everything else

- The media server stays external and holds the identities: [ADR 0001](../adr/0001-media-server-holds-identities.md).
- Documentation has a single source and the wiki is generated: [ADR 0002](../adr/0002-single-source-documentation.md).
- The app reaches Docker through a socket proxy to map External Folders: [ADR 0003](../adr/0003-docker-access-for-external-folders.md).
- Phase order of the whole port: see section 12 of the
  [auth and first-run design](../features/auth-and-first-run.md).
