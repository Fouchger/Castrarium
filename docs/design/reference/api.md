# Reference: HTTP API

| | |
|---|---|
| Status | Implemented (the Planned table is design only) |
| Owner | Fouchger |
| Verified against | `814705f` (`dev`), `internal/server/auth_api.go` and `internal/server/server.go` |
| Issues | [#2](https://github.com/Fouchger/Castrarium/issues/2) |
| Related | [permissions](permissions.md), [auth and first-run design](../features/auth-and-first-run.md) |

This page owns the list of routes and who may call them. The behaviour of each flow is in the feature design.

## Request identity

1. `X-API-Key`, compared in constant time against the stored hash, acts as user 1, or as the user in `X-API-User`.
2. Otherwise the session cookie `castrarium.sid`.
3. For a session, every state-changing request (`POST`, `PUT`, `DELETE`) must send the session's CSRF token in
   `X-CSRF-Token`. The token is returned as `csrfToken` by `auth/local` and `auth/me`. Requests that use
   `X-API-Key` do not need it.

Errors are JSON. A failed permission check is a 403.

## Built

| Method and path | Needs | Purpose |
|---|---|---|
| `GET /livez`, `/readyz`, `/healthz` | none | Liveness and readiness (`healthz` is an alias of `readyz`) |
| `GET /api/v1/settings/public` | none | `initialized`, application title, `localLogin`, `mediaServerLogin`, `mediaServerType`, `emailConfigured` |
| `POST /api/v1/auth/local` | none | Sign in with email and password; sets the cookie |
| `GET /api/v1/auth/me` | sign-in | Current user, `csrfToken`, `warnings` |
| `POST /api/v1/auth/logout` | none | End the session and clear the cookie |
| `POST /api/v1/auth/reset-password` | none | Request a reset. Always answers ok |
| `POST /api/v1/auth/reset-password/{token}` | none | Complete a reset |
| `POST /api/v1/settings/initialize` | `ADMIN` | Mark first run finished |
| `GET`, `POST /api/v1/settings/main` | `MANAGE_SETTINGS` | Read and change the [application settings](configuration.md) |
| `POST /api/v1/settings/main/regenerate` | `ADMIN` | New API key, shown once, only its hash is stored |
| `GET`, `POST /api/v1/user` | `MANAGE_USERS` | List users, create a local user |
| `PUT /api/v1/user` | `MANAGE_USERS` | Bulk permission update |
| `GET /api/v1/user/{id}` | own profile, or `MANAGE_USERS` | Read a user |
| `PUT`, `DELETE /api/v1/user/{id}` | `MANAGE_USERS` | Edit, delete |
| `GET`, `POST /api/v1/user/{id}/settings/password` | own profile, or `MANAGE_USERS` over that user | Password status, change password |
| `GET`, `POST /api/v1/user/{id}/settings/main` | own profile, or `MANAGE_USERS` over that user | Locale, regions, notification types |
| `GET /api/v1/backdrops` | none | Sign-in background images (TMDB trending, cached) |
| `GET /imageproxy/tmdb/t/p/{size}/{file}` | none | TMDB images from our own origin |
| `GET /api/v1/modules` | none | The registered feature modules |

The rules these routes enforce (owner protection, local-user creation, password changes) are in section 7 of the
[feature design](../features/auth-and-first-run.md).

## Planned (designed, not built on `dev`)

| Method and path | Needs | Purpose |
|---|---|---|
| `POST /api/v1/auth/plex` | none | Plex sign-in, body `{authToken}` |
| `POST /api/v1/auth/jellyfin` | none | Jellyfin and Emby sign-in |
| `POST /api/v1/auth/jellyfin/quickconnect/initiate`, `GET .../check`, `POST .../authenticate` | none | Jellyfin Quick Connect |
| `GET`, `POST /api/v1/settings/plex` and `/plex/devices/servers`, `/plex/library`, `/plex/library/sync` | `MANAGE_SETTINGS` | Plex server and libraries |
| `GET`, `POST /api/v1/settings/jellyfin` and `/jellyfin/library`, `/jellyfin/library/sync`, `/jellyfin/users` | `MANAGE_SETTINGS` | Jellyfin and Emby server, libraries, users |
| `POST /api/v1/user/import-from-plex`, `/import-from-jellyfin` | `MANAGE_USERS` | Import media-server users |

The built form of these routes is described in sections 15 and 16 of the
[feature design](../features/auth-and-first-run.md) until that code lands on `dev`.
