# Reference: HTTP API

| | |
|---|---|
| Status | Implemented |
| Owner | Fouchger |
| Verified against | `224795d` (`dev`), `internal/server/*_api.go` and `server.go` |
| Issues | [#2](https://github.com/Fouchger/Castrarium/issues/2) |
| Related | [permissions](permissions.md), [auth and first-run design](../features/auth-and-first-run.md) |

This page owns the list of routes and who may call them. How each flow behaves is in the feature design.

## Request identity

1. `X-API-Key`, compared in constant time against the stored hash, acts as user 1, or as the user in `X-API-User`.
2. Otherwise the session cookie `castrarium.sid`.
3. For a session, every state-changing request (`POST`, `PUT`, `DELETE`) must send the session's CSRF token in
   `X-CSRF-Token`. The token is returned as `csrfToken` by every sign-in route and by `auth/me`. Requests that use
   `X-API-Key` do not need it.

Errors are JSON. A failed permission check is a 403. JSON request bodies are limited to 16 KB.

"Own profile or manager" below means the user themselves, or a caller with `MANAGE_USERS` who is allowed to manage
that user (the owner is managed only by the owner, other admins only by the owner).

## Application and sign-in

| Method and path | Needs | Purpose |
|---|---|---|
| `GET /livez`, `/readyz`, `/healthz` | none | Liveness and readiness (`healthz` is an alias of `readyz`) |
| `GET /api/v1/settings/public` | none | `initialized`, application title, `localLogin`, `mediaServerLogin`, `mediaServerType`, `emailConfigured` |
| `POST /api/v1/auth/local` | none | Sign in with email and password; sets the cookie |
| `GET /api/v1/auth/me` | sign-in | Current user, `csrfToken`, `warnings` |
| `POST /api/v1/auth/logout` | none | End the session and clear the cookie. For Jellyfin and Emby users the device registration on the server is removed in the background (failures are logged) |
| `POST /api/v1/auth/reset-password` | none | Request a reset. Always answers ok |
| `POST /api/v1/auth/reset-password/{token}` | none | Complete a reset |
| `POST /api/v1/auth/jellyfin` | none | Jellyfin and Emby sign-in. While setup is open it also creates the owner |
| `POST /api/v1/auth/jellyfin/server-info` | none | Test a Jellyfin or Emby address. Only while setup is open. Rate limited. The setup wizard does not call it yet |
| `POST /api/v1/auth/jellyfin/quickconnect/initiate` | none | Start Quick Connect (Jellyfin only; refused before setup finishes or when media-server sign-in is off) |
| `GET /api/v1/auth/jellyfin/quickconnect/check?secret=` | none | Poll Quick Connect |
| `POST /api/v1/auth/jellyfin/quickconnect/authenticate` | none | Sign in with the approved secret |
| `POST /api/v1/auth/plex/pin` | none | Create a Plex PIN. Returns `handle`, `authUrl` (the app.plex.tv page to open in a popup) and `expiresIn` |
| `POST /api/v1/auth/plex/pin/{handle}/check` | none | Poll the PIN. Answers `authenticated: false` until approved, then signs in. The handle works once |
| `POST /api/v1/auth/plex` | none | Plex sign-in with a token the caller already has, body `{authToken}` |

Error codes used by the media-server sign-in routes: `SETUP_CLOSED` (403), `SETUP_IN_PROGRESS` (409),
`MEDIA_SERVER_LOGIN_DISABLED`, `NO_HOSTNAME`, `HOSTNAME_ALREADY_CONFIGURED`, `INVALID_SERVER_TYPE`,
`INVALID_URL`, `CONNECTION_ERROR`, `INVALID_CREDENTIALS`, `NOT_ADMIN`, `ACCESS_DENIED` (403), `INVALID_TOKEN` (400),
`PIN_EXPIRED` (404).

## Settings

| Method and path | Needs | Purpose |
|---|---|---|
| `POST /api/v1/settings/initialize` | `ADMIN` | Mark first run finished |
| `GET`, `POST /api/v1/settings/main` | `MANAGE_SETTINGS` | Read and change the [application settings](configuration.md) |
| `POST /api/v1/settings/main/regenerate` | `ADMIN` | New API key, shown once, only its hash is stored |
| `GET`, `POST /api/v1/settings/jellyfin` | `MANAGE_SETTINGS` | Read the server (the API key is never returned); change its address. The new address must answer with the stored key and be the same server id, otherwise `SERVER_MISMATCH` (400) |
| `GET`, `POST /api/v1/settings/plex` | `MANAGE_SETTINGS` | Read the server; choose it with `{ip, port, useSsl, webAppUrl}`. Its machine id must belong to the owner's Plex account, otherwise `NOT_OWNED` (403) |
| `GET /api/v1/settings/plex/devices/servers` | `MANAGE_SETTINGS` | Servers the owner's Plex account owns, each connection tested (at most 16 probes) |
| `GET /api/v1/settings/{plex\|jellyfin}/library` | `MANAGE_SETTINGS` | List libraries. `?sync=true` re-reads them from the server first. `?enable=id,id` makes exactly those enabled (a GET that changes state) |
| `PUT /api/v1/settings/{plex\|jellyfin}/library/{id}` | `MANAGE_SETTINGS` | Enable or disable one library, body `{enabled}` |
| `POST /api/v1/settings/{plex\|jellyfin}/library/sync` | `MANAGE_SETTINGS` | Re-read the libraries from the server |
| `GET /api/v1/settings/{plex\|jellyfin}/sync` | `MANAGE_SETTINGS` | Scan status: `running`, `progress`, `total`, `currentLibrary`, `libraries` |
| `POST /api/v1/settings/{plex\|jellyfin}/sync` | `MANAGE_SETTINGS` | Start or cancel a scan, body `{start: true}` or `{cancel: true}` |
| `GET /api/v1/settings/{plex\|jellyfin}/users` | `MANAGE_USERS` | Accounts on the media server that are not yet Castrarium users |

## Users

| Method and path | Needs | Purpose |
|---|---|---|
| `GET`, `POST /api/v1/user` | `MANAGE_USERS` | List users, create a local user |
| `PUT /api/v1/user` | `MANAGE_USERS` | Bulk permission update |
| `GET /api/v1/user/{id}` | own profile or manager | Read a user |
| `PUT`, `DELETE /api/v1/user/{id}` | `MANAGE_USERS` | Edit, delete |
| `POST /api/v1/user/import-from-plex` | `MANAGE_USERS` | Import media-server users, body `{plexIds: [...]}` (1 to 500) |
| `POST /api/v1/user/import-from-jellyfin` | `MANAGE_USERS` | Import media-server users, body `{jellyfinUserIds: [...]}` (1 to 500) |
| `GET`, `POST /api/v1/user/{id}/settings/main` | own profile or manager | Username, email, locale, regions, original language, watchlist-sync flags |
| `GET`, `POST /api/v1/user/{id}/settings/password` | own profile or manager | Password status, change password |
| `GET`, `POST /api/v1/user/{id}/settings/notifications` | own profile or manager | Per-user notification details. Tokens are returned masked. Nothing is delivered yet |
| `GET`, `POST /api/v1/user/{id}/settings/permissions` | `MANAGE_USERS` | Read, change a user's [permissions](permissions.md) |
| `DELETE /api/v1/user/{id}/settings/linked-accounts/{provider}` | own profile or manager | Unlink `plex` or `jellyfin`; the user becomes a local user. Refused for the owner and for a user with no local password |

The rules these routes enforce (owner protection, local-user creation, import, password and permission changes) are
in section 7 of the [feature design](../features/auth-and-first-run.md). A taken email on `settings/main` answers
400 `INVALID_EMAIL`.

## Other

| Method and path | Needs | Purpose |
|---|---|---|
| `GET /api/v1/backdrops` | none | Sign-in background images (TMDB trending, cached) |
| `GET /imageproxy/tmdb/t/p/{size}/{file}` | none | TMDB images from our own origin |
| `GET /api/v1/modules` | none | The registered feature modules |
