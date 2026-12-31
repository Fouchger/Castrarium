# Castrarium to-do

- [ ] **Add Caddy as an optional reverse proxy (later).**
  - New `caddy` service in `docker-compose.yml` plus a `deploy/Caddyfile` that proxies to `castrarium:6969`.
  - Stop publishing 6969 on the app container (`expose` instead of `ports`) so Caddy is the only public entry.
  - Decide the public port first: Let's Encrypt only validates on 80/443. On 6969 it is plain HTTP, a local-CA certificate, or a DNS challenge.
  - The app already honours `X-Forwarded-Proto` (HSTS), so it needs no code change.
  - A working config was tested and rolled back on 2026-12-30: `caddy:2-alpine`, `admin off`, `encode zstd gzip`, `reverse_proxy castrarium:6969` with `health_uri /livez`, site address from `CASTRARIUM_SITE` (default `http://:6969`).

- [ ] **Replace the temporary TMDB API key with Castrarium's own.**
  - Today `internal/tmdb/defaultkey.go` holds the key published in the Seerr source, used when `CASTRARIUM_TMDB_API_KEY` is not set. Its rate limits are shared with Seerr and TMDB's terms tie a key to its owner.
  - Register a key at themoviedb.org, ship or document it, remove `TemporaryDefaultKey` and the startup warning, and add the key field to the metadata settings page (phase 4).
  - Check that TMDB's attribution (its logo and the "This product uses the TMDB API but is not endorsed or certified by TMDB" line) is shown wherever its data appears.

- [ ] **Jackett licence: find out whether it grants "or later".** The licence file is plain GPL-2.0 and no "or later" grant was found (autobrr has one in its source headers; Jackett does not). Until the project confirms, treat it as GPL-2.0-only and port no Jackett code or definitions. Ask upstream, or find the grant. Record the answer in `THIRD_PARTY_LICENSES/jackett/NOTICE.md` and the ledger README table. The V1 ledger treats it as "or later".
- [ ] **Record where the logos came from.** `web/static/img/` `plex.svg`, `jellyfin*.svg`, `emby*.svg` and `web/static/img/ext/` `letterboxd.svg`, `simkl.svg` match no file in the upstream clones. Record each source and its terms of use in `THIRD_PARTY_LICENSES/`, or replace the file. The ten files in `img/ext/` copied from Seerr (TMDB, IMDb, Rotten Tomatoes, Trakt, TheTVDB marks) are covered by their owners' terms, not by Seerr's MIT licence.
- [ ] **Licence report for Go modules and container images.** List every module in `go.mod` with its licence, regenerate it on release, and note which images in `docker-compose.yml` are shipped to users. Add it to `THIRD_PARTY_LICENSES/`.
- [ ] **Source headers for ported files.** Every close port or copy names its upstream project and file in a header comment (ledger rule 1). The Go files in the Seerr table do; the JavaScript and CSS files only partly. Add the missing ones.

- [ ] **Replace the placeholder `web/static/login.html` with the real sign-in** (phase 1 of `docs/design/auth-and-first-run.md`), and add the matching `/setup` and `/resetpassword` pages. They reuse `css/auth.css` and `js/backdrop.js`.

- [ ] **SMTP mailer for password-reset and new-user e-mails** (implements `server.Mailer`; settings page in the notifications module). Until then reset uses `castrarium user set-password`.
- [ ] **Setup wizard with media-server sign-in** (phases 2 Jellyfin/Emby and 3 Plex). Replaces `castrarium user create-owner` as the normal first-run path.
- [ ] **Encrypt media-server tokens and the Jellyfin API key at rest** when those are first stored (design section 9, item 4).
- [ ] **Users, profile and general-settings pages** in the existing shell (the API exists; the screens do not).

- [ ] **Test Jellyfin and Emby sign-in against real servers** (phase 2 was built against a stub). Needs a Jellyfin container or server and an Emby one; check sign-in, Quick Connect, API key creation, library list and device removal.
- [ ] **Fetch and proxy Jellyfin/Emby avatars** (users have none yet).

- [ ] **Test Plex sign-in against the real plex.tv and a real Plex server** (phase 3 was built against stubs): PIN popup, owner creation, server list and connection tests (including `*.plex.direct` HTTPS), libraries, shared-user access, import.
- [ ] **Optional setup token** (`CASTRARIUM_SETUP_TOKEN`) so that the first-run owner cannot be claimed by a stranger on an internet-facing system. Applies to Plex (any account can become owner) and Jellyfin/Emby (any admin of a reachable server).

## Seerr UI/UX port: what is not the same yet
- [ ] Setup step 4 "Configure Services": Seerr connects Radarr/Sonarr servers here; Castrarium has them built in, so the step only shows a note and Finish Setup.
- [ ] Jellyfin/Emby settings form (setup step 3): External URL, Forgot Password URL and API key fields are missing (backend does not store them).
- [ ] Plex settings: Tautulli section (not shown in setup, but in the settings page).
- [ ] Scheduled library scans (Seerr: full scan every 24 hours, recently-added scan more often). Only the manual scan exists.
- [ ] Scans match titles on the provider ids the media server already holds. Seerr also looks titles up on TMDB when the ids are missing.
- [ ] Language picker (top right on Seerr's screens) and translations.
- [ ] "Forgot Password?" opens an inline form here; Seerr opens a /resetpassword page.
- [ ] Jellyfin sign-in sends the username as email only when it looks like an address (Seerr always sends it).
- [ ] Jellyfin "Forgot Password?" link to the Jellyfin server's own page.

## Seerr Users pages port: parts held back (spec: `docs/design/upstream/seerr-users-area.md`)
These parts of the user pages need features Castrarium does not have yet. The pages show an honest empty state (or hide the part) until then.
- [ ] **Requests**: the "Requests" column and sort on the user list, the Total Requests card, the Recent Requests row on the profile, the `/users/:id/requests` page and the "Requests" item in the user menu. Needs the requests module. `requestCount` is 0 until then.
- [ ] **Watchlist**: the watchlist row and page, the "Auto-Request Movies/Series" switches (stored, but nothing acts on them), the Auto-Request permissions and the "Request Automatically Submitted" notification type.
- [ ] **Quotas**: the Movie/Series request-limit cards, the per-user "Override Global Limit" rows, the mini quota in the user menu and `GET /user/:id/quota`. Needs requests and the global default quotas.
- [ ] **Recently Watched row and `/user/:id/watch_data`**: needs Tautulli.
- [ ] **Notification delivery**: the Notifications tab can store each user's Discord IDs, Pushbullet token, Pushover keys, Telegram chat and notification types, but nothing is sent. Email (and its PGP key) needs the SMTP mailer; Web Push needs VAPID keys and a service worker. Needs the notifications module.
- [ ] **Request, issue and blocklist permissions**: the bits are defined and editable, but nothing enforces them until those modules exist. The 4K rows stay disabled (no 4K support).
- [ ] **Discover Region / Discover Language / Streaming Region**: stored, but the lists come from TMDB (`/regions`, `/languages`) and nothing filters content by them yet.
- [ ] **Import users from Plex or Jellyfin/Emby** and **linking another media-server account** (Plex OAuth link, Jellyfin password and Quick Connect link): backend and modals are built after the list, profile and settings pages.
- [ ] **"Automatically Generate Password"** when creating a local user: needs the SMTP mailer and an application URL.
- [ ] **Avatars**: Jellyfin/Emby avatars need an image proxy; local users show initials until a Gravatar or upload exists.
- [ ] **Language picker**: the Display Language setting is saved but the interface is English only.

## Seerr Users pages port: user settings tabs (build status per tab)
Tabs are General, Password, Linked Accounts, Notifications and Permissions, at `#/profile/settings/...` (own) and `#/users/:id/settings/...` (admin).
- [ ] **General**: built = display name, email (with the "already taken" check), display language, discover/streaming region and language (stored), watchlist switches (stored). Held back = the Movie/Series request-limit override rows (needs quotas), the region and language lists from TMDB, the "email required" warning (needs the mailer).
- [ ] **Password**: built = set or change the local password, the rules for who may change whose. Held back = nothing known; verify "hide the tab when local sign-in is off" once that setting has a screen.
- [ ] **Linked Accounts**: built = list of linked media-server accounts and unlink. Held back = "Link Account" for Plex (OAuth popup), Jellyfin/Emby (password) and Jellyfin Quick Connect.
- [ ] **Notifications**: built = the form for each agent (Discord, Pushbullet, Pushover, Telegram) that stores the user's own details and the notification types. Held back = Email (PGP key; needs the mailer), Web Push (needs VAPID and a service worker), Pushover sounds list, and all delivery.
- [ ] **Permissions**: built = the full permission tree with Seerr's checkbox rules and the owner/admin protections. Held back = the rules do nothing for requests, issues and blocklist until those modules exist.

- [ ] **Get Castrarium's own TheTVDB API key** (Sonarr has none to reuse: it reaches TheTVDB through its own metadata server). Series use TMDB, which also carries TVDB ids; a key is only needed for TVDB-only data (alternate episode orders). Register at thetvdb.com, add the key setting to the metadata page, document it.
- [ ] **Windows equivalent of `scripts/setup-shared-drive.sh`.** The Linux script mounts NAS shares on an LXC or VM host for External Folders. On Windows with Docker Desktop, a network share has to be visible to the Docker VM as a host folder; find and document a method that works, then script it (`scripts/setup-shared-drive.ps1`). Until then run Castrarium in a Linux VM or LXC.
- [ ] **Series page and Music page** (PR B and PR C of the library work). Series are based on Sonarr (seasons, episodes, partial availability); Music is based on Lidarr (artists, albums, MusicBrainz and Cover Art Archive, artist photos from a keyless source). Both reuse the root folders, Library Import and the library UI kit from the Movies PR.
- [ ] **Add an origin and licence line to the header of `scripts/setup-shared-drive.sh`** (ported from Castrarium_V1, same author, GPL-3.0). The file has none today. Also decide whether to pin the `tecnativa/docker-socket-proxy` image and whether the proxy and the project-folder mount should be opt-in: see [ADR 0003](docs/design/adr/0003-docker-access-for-external-folders.md).
