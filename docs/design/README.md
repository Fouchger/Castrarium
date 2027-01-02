# Design documentation (developers)

How Castrarium is built, and why. Start with the [architecture overview](architecture/overview.md) and the
[glossary](architecture/glossary.md). Conventions and the "where does it live" table are in the
[documentation guide](../README.md).

## Index

| Document | Kind | Status |
|---|---|---|
| [Architecture overview](architecture/overview.md) | Architecture | Accepted |
| [Release process](architecture/release-process.md) | Architecture | Implemented |
| [Glossary](architecture/glossary.md) | Architecture | Accepted |
| [First run, sign-in, sessions and users](features/auth-and-first-run.md) | Feature | Draft (phases 1 to 3 built and verified) |
| [Discover, title pages, requests, issues and watchlist](features/discover-and-requests.md) | Feature | Implemented |
| [Folders, External Folders and the Movies library](features/folders-and-movies.md) | Feature | Implemented |
| [The Series library](features/series-library.md) | Feature | Implemented (no downloading) |
| [The Music library](features/music-library.md) | Feature | Implemented (no downloading) |
| [Calendar, Wanted, Statistics, Queue, History and Blocklist](features/activity-pages.md) | Feature | Queue, History and Blocklist built; Calendar, Wanted and Statistics specified, not built |
| [Movie collections](features/movie-collections.md) | Feature | Specified, not built yet |
| [Settings pages as Sonarr and Radarr have them](features/settings-pages.md) | Feature | Specified, not built yet (epic #444) |
| [Naming settings (Preview Rename)](features/naming-settings.md) | Feature | Implemented |
| [Locksmith (Cloudflare solver sidecar)](features/locksmith.md) | Feature | Implemented (part of the stack; human-solve session built) |
| [The download pipeline (qBittorrent behind gluetun)](features/downloads.md) | Feature | Built, with gaps (setup, grab, queue, Activity pages, import of movies and series, Processing on request cards; music import, Custom Formats, automatic search and usenet are not built) |
| [Indexers (Torznab and Newznab)](features/indexers.md) | Feature | Implemented (Torznab, Newznab and site definitions, Interactive Search; grabbing is in the download pipeline) |
| [Reference: permissions](reference/permissions.md) | Reference | Implemented |
| [Reference: configuration](reference/configuration.md) | Reference | Implemented |
| [Reference: data model](reference/data-model.md) | Reference | Implemented |
| [Reference: HTTP API](reference/api.md) | Reference | Implemented |
| [Reference: the fresh-install and UI test pack](reference/test-pack.md) | Reference | Implemented (upgrade checks not yet run on a real release) |
| [Reference: upstream map (which upstream page each Castrarium page comes from)](reference/upstream-map.md) | Reference | Implemented |
| [Upstream analysis: Seerr users area](upstream/seerr-users-area.md) | Upstream | Accepted |
| [Upstream analysis: Seerr Discover](upstream/seerr-discover-spec.md) | Upstream | Accepted |
| [Upstream analysis: Seerr title pages](upstream/seerr-title-spec.md) | Upstream | Accepted |
| [Upstream analysis: Seerr requests page](upstream/seerr-requests-spec.md) | Upstream | Accepted |
| [ADR 0001: the media server holds the identities](adr/0001-media-server-holds-identities.md) | Decision | Accepted |
| [ADR 0002: one source for documentation, generated wiki](adr/0002-single-source-documentation.md) | Decision | Accepted |
| [ADR 0003: the app reaches Docker through a socket proxy to map External Folders](adr/0003-docker-access-for-external-folders.md) | Decision | Accepted |
| [ADR 0004: Castrarium never connects to Radarr, Sonarr or Seerr](adr/0004-never-connect-to-radarr-sonarr-seerr.md) | Decision | Accepted |
| [ADR 0005: downloads go to qBittorrent behind gluetun, and a finished download is copied](adr/0005-downloads-qbittorrent-behind-gluetun.md) | Decision | Accepted |

Still to do (tracked on the project board): only approved movie requests can fail (TMDB no longer has the title), there is no Issues list page, and there is no downloading in any library.

## Status values

`Draft` (under review, may change) → `Accepted` (agreed, being or ready to be built) → `Implemented` (built and
verified against the commit named in the control block) → `Superseded` (replaced; link to the successor).

## Adding a document

Copy [`_template-feature.md`](_template-feature.md) into `features/`, fill the control block, add a row to the
index above. For a decision, copy [`adr/_template.md`](adr/_template.md) and take the next number.
