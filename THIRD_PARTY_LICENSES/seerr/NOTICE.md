# Seerr

- **Upstream:** https://github.com/seerr-team/seerr (a community fork of Overseerr)
- **Licence:** MIT
- **Copyright:** Copyright (c) 2020 sct
- **Verified:** 2026-12-31, by reading the `LICENSE` file of a local clone at `40978f217a84` (commit date 2026-12-29)
- **Local copy of the licence text:** [`../LICENSES/MIT-seerr.txt`](../LICENSES/MIT-seerr.txt)
- **Status in Castrarium:** In use. Castrarium is a port of Seerr's behaviour and parts of its look, and uses some of its files as they are

## Compatibility with Castrarium's GPL-3.0

MIT is permissive and can be included in a GPL-3.0 work ([`LICENSE`](../../LICENSE)). The condition is that the
copyright and permission notice travel with "all copies or substantial portions". The licence text is kept in
`../LICENSES/`, and this page is the notice for what was taken.

## What is taken

Seerr is in Node and React; Castrarium is Go and plain JavaScript. Almost everything is a translation of behaviour,
shapes and numbers, not a copy of source. Each Go file that does this says so in its own header comment
("Seerr's …", "mirrors Seerr's …"), which remains the record for any one file. This table lists what was checked
on the audit date.

| Castrarium file(s) | Taken from Seerr | How |
|---|---|---|
| `internal/auth/permissions.go` | The permission bit values and names | Values copied so stored data and API clients stay compatible |
| `internal/db/migrations/0002_users.sql`, `0006_requests_issues.sql`, `0007_media_overrides.sql` | User-type numbers, request, issue and media status numbers, table and column shapes | Values and shapes mirrored |
| `internal/server/discover_api.go`, `title_api.go`, `title_state.go` | The `/discover`, `/movie`, `/tv`, `/person`, `/collection` routes, their query names and result shapes, and `mediaInfo` with its status numbers | Translated to Go |
| `internal/server/requests_api.go`, `issues_api.go`, `watchlist_api.go`, `media_api.go` | The `/request`, `/issue`, `/watchlist`, `/blocklist` and manage-media routes, defaults, filters and error cases | Translated to Go |
| `internal/server/ratings_api.go` | Rotten Tomatoes and IMDb response shapes, and the title-matching scores (`inexactTitleFactor`, `perYearPenalty`, `minimumScore` and the rest) | Algorithm and constants translated to Go |
| `internal/store/users.go` | The user types and how the user list is sorted and paged | Values and rules mirrored; the file header names Seerr |
| `internal/server/plex_api.go` (also the import and Sync answer), `internal/store/users.go` (`RefreshPlex`), `internal/jellyfin/client.go` | The Plex access rule, and the Jellyfin error codes the UI knows | Rules and strings mirrored |
| `web/static/css/auth.css`, `discover.css`, `users.css` | Layout, spacing and behaviour of the sign-in, setup, Discover and Users screens | Re-written in Castrarium's colours; the class and layout ideas follow Seerr |
| `internal/server/search_api.go`, `web/static/js/search.js` | `GET /api/v1/search` (TMDB multi search, the `tmdb:<id>` provider), the header search box and the Search Results page | Re-written in Go and plain JavaScript |
| `web/static/js/login.js`, `discover.js`, `title.js`, `request.js`, `kit.js`, `api.js` | Page structure, behaviour and English text | Re-written in plain JavaScript |
| `web/static/js/setup.js`, `users.js`, `notify.js`, `profile.js`, `perms.js`, `requestlist.js`, `ui.js` | The setup wizard, user list, profile and settings tabs, the permission tree and the request list: structure, behaviour and English text | Re-written in plain JavaScript; each file's header names the Seerr pages |
| `internal/server/scan_api.go`, `user_notify_api.go`, `requests_manage.go`, `internal/store/settings.go`, `notify.go` | The scan, notification-details and request-management routes and the settings they keep | Behaviour and shapes translated to Go; each file's header names Seerr |
| `internal/db/migrations/0004_user_watchlist.sql`, `0005_user_notifications.sql` | Watchlist and user notification tables | Shapes translated; each file's header names Seerr |
| `web/static/img/ext/imdb.svg`, `rt.svg`, `rt_fresh.svg`, `rt_rotten.svg`, `rt_aud_fresh.svg`, `rt_aud_rotten.svg`, `tmdb.svg`, `tmdb_logo.svg`, `trakt.svg`, `tvdb.svg` | Ten image files | **Byte-identical copies** of files under `src/assets/` in Seerr (checked by hash). See the note on brand marks in the [ledger README](../README.md#bundled-images) |
| `internal/tmdb/defaultkey.go` | The TMDB API key published in Seerr's source | Used only when `CASTRARIUM_TMDB_API_KEY` is empty. See the note below |
| `docs/design/upstream/seerr-*.md` | Analyses of Seerr's pages, quoting its English strings | Documentation of Seerr, not shipped in the program |
| `web/static/js/app.js` (`versionBadge`, `updateAbout`), `internal/server/about_api.go`, `web/static/css/app.css` (`.ver-badge`) | Seerr's `VersionStatus` sidebar badge and Settings > About page (`src/components/Layout/VersionStatus`, `src/components/Settings/SettingsAbout`, `server/routes/settings/index.ts` about route) | Re-implemented from the source: the same fields, wording, colours and 60-second refresh; no code copied. Upstream baseline `40978f217a84`. Added 2027-01-02 (#363) |
| `web/static/js/settings.js` (`email`), `internal/server/smtp_settings.go` | Seerr's `SettingsNotifications` Email page (`src/components/Settings/Notifications/NotificationsEmail`) and its `/settings/notifications/email` routes | Field names and texts follow Seerr; written fresh (Seerr sends through nodemailer, here Go's net/smtp). #111 |
| `web/static/js/settings.js` (`network`), `internal/server/network_settings.go` | Seerr's `SettingsNetwork` page (`src/components/Settings/SettingsNetwork`) and its `/settings/network` route | Field names, texts and default values follow Seerr; the behaviour behind them is Castrarium's own (`internal/netcfg`) |
| `internal/server/watchlist_sync.go`, `internal/plex/watchlist.go` | Seerr's Plex watchlist sync (`server/lib/watchlistsync.ts`) and `getWatchlist` in `server/api/plextv.ts` | The rules (20 newest titles, one auto-request per title and person, permission and switch per kind) and the Plex endpoints follow Seerr; the code is Castrarium's own |

## Open points

- **The temporary TMDB key** belongs to the Seerr project, and its rate limit is shared with every Seerr install.
  [`TODO.md`](../../TODO.md) tracks replacing it. Whether another product may use it under TMDB's terms is for the owner to check.
- **English strings.** The user interface text follows Seerr's `en.json`. Short UI strings are weak ground for
  copyright, but they are Seerr's text; this notice covers them.

## Upstream reference

Audit baseline: `40978f217a84` on the default branch, 2026-12-29. Record the upstream commit in the table for each
new port.

## Ported later

Add a row to the table for any file that is a close port or copy, with the date and the upstream file. Files that
only follow Seerr's behaviour are covered by the header comment convention in the ledger rules.
