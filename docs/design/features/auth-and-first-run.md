# Design: first run, sign-in, sessions and users (the Seerr model)

| | |
|---|---|
| Status | Draft. Phase 1 is built and this document describes it as built. Sections 15 and 16 (phases 2 and 3) are build notes for code that is not on `dev` yet; they are folded into the sections above when that code lands |
| Owner | Fouchger |
| Verified against | `814705f` (`dev`) for everything about phase 1 (local sign-in, sessions, permissions, users, reset). Not verified against code: media-server sign-in (sections 2.1, 2.2, 8 and 15 to 16) |
| Issues | [#2](https://github.com/Fouchger/Castrarium/issues/2) |
| Related | [ADR 0001](../adr/0001-media-server-holds-identities.md), [architecture overview](../architecture/overview.md) |

Status: draft for review (revision 3: media server is external and holds the identities, as in Seerr; the whole of Seerr is to be ported)
Scope: this document designs the first slice of a 100% port of Seerr: first-run setup and the signed-in-user lifecycle (setup, media-server sign-in, local sign-in, sessions, permissions, user management, password reset). Section 1.1 inventories the rest of Seerr and section 12 orders the whole port.
Source of the behaviour: Seerr, commit `40978f2` (2026-12-29), read from `.upstream_apps/seerr` (not committed). File references below are paths inside that repository.
Stack: Go, PostgreSQL, Redis, Docker. The UI is plain HTML/CSS/JS embedded in the binary.

## 1. Goal and the decision behind it

We follow Seerr's process, including its central idea: **the media server stays external and holds the identities.** Castrarium does not run its own sign-up. A person proves who they are to Plex, Jellyfin or Emby, and Castrarium trusts the server's answer. The first person to do so, while Castrarium has no users, becomes the owner.

Consequences accepted with this decision:

- A media server (Plex, Jellyfin or Emby) must exist and be reachable at first run. First-run setup is impossible without one.
- The owner of Castrarium must be an administrator on that media server (Jellyfin/Emby enforce this explicitly; Plex ties the owner to the server's owning account).
- Local users (email and password stored by Castrarium) still exist, as in Seerr, for people without a media-server account, and as a fallback for any user who sets a password.

### 1.1 The port is 100% of Seerr

The target is feature parity with Seerr, not a subset. What Seerr contains (counted from the repository at the commit above):

| Area | Contents |
|---|---|
| HTTP API | 169 documented paths in `seerr-api.yml` (OpenAPI, with request validation). Largest groups: settings 62, user 20, discover 15, auth 10, then tv, movie, media, request, issue, service (5 each), search, blocklist, overrideRule, watchproviders, and smaller ones (person, collection, genres, regions, languages, status, and others). |
| Data | 14 entities: User, UserSettings, UserPushSubscription, Session, Media, Season, MediaRequest, SeasonRequest, Issue, IssueComment, Blocklist, Watchlist, OverrideRule, DiscoverSlider. |
| Background jobs | At least 13 scheduled jobs: Plex recently-added and full scan, Plex token refresh, Plex watchlist sync, Jellyfin recently-added and full scan, Radarr and Sonarr scan, media availability sync, download sync and its reset, image cache cleanup, blocklisted-tags processing. Schedules are user-editable. |
| External services | TMDB and TVDB (metadata), Radarr and Sonarr, Plex (plex.tv and the server), Jellyfin and Emby, Tautulli, Rotten Tomatoes and an IMDb proxy (ratings), an anime list, GitHub (version check), Pushover. |
| Notifications | 10 agents: Discord, email, Gotify, ntfy, Pushbullet, Pushover, Slack, Telegram, webhook, web push. |
| Other server features | Image proxy and cache, avatar proxy, request quotas, 4K handling, override rules, discover sliders, blocklist and blocklisted tags, watchlist auto-request, issue tracking with comments, availability tracking, optional CSRF protection, SQLite or PostgreSQL. |
| UI | Discover, search, movie, tv, person, collection, requests, issues, blocklist, users, profile, login, setup, reset password, and settings pages (main, users, Plex, Jellyfin, services, metadata, notifications, jobs, logs, network, about). 42 locales. |

Method: Seerr's OpenAPI file is the contract for our API, and its existing test suites (`*.test.ts` next to the routes, entities and libraries) are ported as acceptance tests, so "100%" is measured, not assumed.

Licences: Seerr is MIT, so porting it is straightforward and its copyright notice is kept. The other upstreams this project draws from include GPL-3.0 projects (Radarr, Sonarr, Lidarr, Prowlarr, Jackett, autobrr, Bazarr, Byparr), so Castrarium as a whole is licensed GPL-3.0. Apache-2.0 (cross-seed), MIT (qbit_manage, camoucore), BSD-3 (Camouwolf) and MPL-2.0 (Camoucat) are compatible with that.

Where Seerr and Castrarium overlap: Seerr sends approved requests to external Radarr and Sonarr servers. Castrarium also has its own movie and TV managers. The port keeps Seerr's "services" feature (connect to external Radarr and Sonarr servers) unchanged, and adds Castrarium's built-in managers as another target type, so a request can be routed to either.

## 2. How Seerr does it (reference)

| Topic | Seerr behaviour | Seerr file |
|---|---|---|
| Owner creation | The first successful media-server sign-in while the user table is empty creates user `id 1` with `ADMIN`, and records the server type (Plex, Jellyfin or Emby) in settings. | `server/routes/auth.ts` |
| First-run wizard | 1 choose server type, 2 sign in with that server, 3 configure the server and enable libraries, 4 configure Radarr/Sonarr, finish. Finish calls `POST /settings/initialize` (admin only), which sets `public.initialized`. | `src/components/Setup`, `server/routes/settings/index.ts` |
| Page-load gate | Read `/settings/public`. Not initialized: `/setup`. Otherwise call `/auth/me`; failure: `/login`. Signed in on `/login` or `/setup`: `/`. | `src/pages/_app.tsx` |
| Sessions | 30-day rolling cookie, `httpOnly`, `SameSite` lax (strict with CSRF protection), `secure: auto`, stored in a database table. | `server/index.ts`, `server/lib/sessionStore.ts` |
| Request identity | `X-API-Key` equal to the global key acts as user 1, or as user `X-API-User`. Otherwise the session's `userId`. | `server/middleware/auth.ts` |
| Permissions | Integer bitmask, 30 flags, `ADMIN` passes every check, failure is a 403 JSON error. | `server/lib/permissions.ts` |
| Plex sign-in | The browser gets a Plex token through plex.tv's PIN flow (popup to `app.plex.tv/auth`, polling `plex.tv/api/v2/pins/{id}`). `POST /auth/plex {authToken}`. The server asks plex.tv for the account, matches an existing user by Plex id or email, and applies the rules in 2.1. | `src/utils/plex.ts`, `server/routes/auth.ts`, `server/api/plextv.ts` |
| Jellyfin/Emby sign-in | `POST /auth/jellyfin {username, password, hostname, port, urlBase, useSsl, email, serverType}`. The server calls `/Users/AuthenticateByName` on the media server and applies the rules in 2.2. | `server/routes/auth.ts`, `server/api/jellyfin.ts` |
| Quick Connect | Jellyfin only. Initiate returns a code and secret, the client polls, then authenticates with the secret. Refused during initial setup. Secret: 8 to 128 hex characters. | `server/routes/auth.ts` |
| Local sign-in | `POST /auth/local {email, password}`, bcrypt cost 12, generic 403 on any failure, disabled by `localLogin`. | `server/routes/auth.ts` |
| Logout | Destroys the session. For Jellyfin/Emby it also deletes that user's device registration on the media server, using the stored API key. | `server/routes/auth.ts` |
| Password reset | Request always answers ok; existing user gets a UUID link valid 24 hours by email; new password at least 8 characters. | `server/routes/auth.ts`, `server/entity/User.ts` |
| User import | `POST /user/import-from-plex` and `/import-from-jellyfin` (`MANAGE_USERS`) create Castrarium users from the media server's user list with default permissions. Importing is optional. | `server/routes/user/index.ts` |
| Login toggles | `localLogin`, `mediaServerLogin` (both default true), `newPlexLogin` (default true; also gates new Jellyfin/Emby users), `defaultPermissions` (default `REQUEST`), `defaultQuotas`. | `server/lib/settings/index.ts` |

Not present in this Seerr version: OIDC/SSO.

### 2.1 Plex rules (`POST /auth/plex`)

1. The server calls plex.tv with the posted token to get the account (id, email, username, avatar).
2. It looks for a user whose `plexId` equals the account id or whose email equals the account email.
3. No user found and the user table is empty: create the owner (`id 1`, `ADMIN`, type Plex, token stored), set the server type to Plex, start background jobs.
4. Otherwise the account must have access to the configured server. Access is true if the account is the owner's Plex account, or has the owner's email and no stored Plex id yet, or appears in the owner's plex.tv shared-user list with the configured server's machine identifier (`checkUserAccess`).
5. Access true and a matching user exists: update its token, id, avatar, email, username and type. Access true and no user: create one only when `newPlexLogin` is on, with `defaultPermissions`. Otherwise respond 403.
6. No access: 403 `Access denied.`
7. Create the session and return the filtered user.

### 2.2 Jellyfin and Emby rules (`POST /auth/jellyfin`)

1. If a media server is already configured, the request is refused when `mediaServerLogin` is off or the configured type is Plex. A hostname in the body is refused once a server is configured (no redirecting sign-in to another server). A hostname is required while none is configured.
2. A per-user device id is derived (`BOT_seerr` for the owner, otherwise a base64 of `BOT_seerr_<username>`), the client IP is passed through, and the server authenticates the user by name.
3. A matching user by Jellyfin user id is looked up.
4. No users yet, or server not configured: the account must be a Jellyfin administrator (`Policy.IsAdministrator`), otherwise 403 `NOT_ADMIN`. The server type must be Jellyfin or Emby. The owner (`id 1`, `ADMIN`) is created, with email `body.email` or the username. Castrarium then creates a Jellyfin API key named after the app, and stores the server name, id, host, port, URL base, SSL flag and key in settings, then starts jobs.
5. Existing user: refresh username and avatar.
6. Unknown user: 403 unless `newPlexLogin` is on, in which case a user is created with `defaultPermissions`, the supplied email, and optionally a local password so they can also use local sign-in.
7. Create the session and return the filtered user. Errors map to `INVALID_URL`, `CONNECTION_ERROR`, `INVALID_CREDENTIALS`, `NOT_ADMIN`, `NO_ADMIN_USER`.

## 3. Where Castrarium follows, and where it adds

Follows Seerr: everything in section 2, in the same order and with the same outcomes, including permission bit values, the setup gate, the owner rules, the sign-in toggles, import and the reset flow.

Castrarium choices (implementation details that do not change the process):

1. Sessions in Redis with a native TTL. Durable data in PostgreSQL.
2. Local passwords use argon2id instead of bcrypt.
3. Gaps found in Seerr are closed (section 9).
4. Seerr's wizard step 4 configures Radarr and Sonarr. Castrarium has those capabilities built in, so this step becomes optional pages for indexers and download clients, all skippable.

Out of scope here: scanning the media server's libraries for availability. The first-run step 3 only selects which libraries are enabled; the scanner belongs to the library design.

## 4. Process flow

```mermaid
flowchart TD
    A[Browser opens app] --> B[GET /api/v1/settings/public]
    B --> C{initialized?}
    C -- No --> D[Choose media server type]
    D --> E[Sign in with the media server]
    E --> F[Owner created, server stored]
    F --> G[Configure server and libraries]
    G --> H[Optional: indexers, download clients]
    H --> I[POST /api/v1/settings/initialize]
    I --> Z[Signed-in app]
    C -- Yes --> J[GET /api/v1/auth/me]
    J --> K{valid session?}
    K -- Yes --> Z
    K -- No --> L[Sign in: media server or local]
    L --> Z
```

### 4.1 First run

1. `/settings/public` returns `initialized: false`. Every route except `/setup` redirects to `/setup`.
2. The wizard offers Plex, Jellyfin and Emby. The choice is held in the browser until sign-in succeeds.
3. Sign in with that server:
   - Jellyfin or Emby: host, port, URL base, SSL, username, password and an optional email. The account must be a server administrator.
   - Plex: the plex.tv PIN popup produces a token, which is posted to Castrarium.
4. On success the owner exists and the browser is signed in.
5. Configure the server (Plex: pick the owned server, which records its machine id and name; Jellyfin/Emby: already stored) and enable libraries.
6. Optional pages: indexers and download clients.
7. Finish calls `POST /settings/initialize`. From then on setup-only behaviour is refused (server hostnames in the sign-in body, Quick Connect during setup, and so on).

Until media-server sign-in is built (phases 2 and 3), the owner is created from the command line instead: `castrarium user create-owner <email>`, with the password read from stdin. It works only on an empty system and marks the system initialised. When the wizard exists it is the normal path, and `create-owner` stays as an emergency tool.

Race: two browsers completing step 4 at once must not create two owners. The "table is empty" check and the insert run in one transaction under an advisory lock, and `id 1` is the owner by convention, enforced by a partial unique index.

### 4.2 Every other visit

1. `/settings/public` says initialized.
2. `/auth/me` returns the user, including a `warnings` list, or 401.
3. 401 goes to `/login`. A signed-in user on `/login` or `/setup` goes to `/`.

### 4.3 Sign in and out

The login page shows the methods allowed by settings: the media server's button or form (`mediaServerLogin`), and email plus password (`localLogin`). Quick Connect appears for Jellyfin once setup is finished. Local sign-in cannot be turned off while no media server is configured (it would lock everyone out), and at least one method must stay on.

Local sign-in as built (phase 1):

```mermaid
sequenceDiagram
    participant B as Browser
    participant A as Castrarium
    participant R as Redis
    participant P as PostgreSQL
    B->>A: POST /auth/local {email, password}
    A->>R: failures for this IP and email under the limit?
    A->>P: load user by email
    A->>A: verify argon2id hash
    alt wrong, unknown or blocked
        A-->>B: 403 generic error (429 with Retry-After when blocked)
        A->>R: count the failure
    else correct
        A->>R: store session (30 days) and add to the user's session set
        A-->>B: user, csrfToken, Set-Cookie castrarium.sid
    end
    B->>A: POST /api/v1/... with cookie and X-CSRF-Token
    A->>R: read session, extend its lifetime
```

*Caption: the CSRF token lives in the session and is returned by `auth/local` and `auth/me`. Requests that use `X-API-Key` need no token.*

A session's life:

```mermaid
stateDiagram-v2
    [*] --> Active: sign in
    Active --> Active: any request (lifetime extended to 30 days)
    Active --> Ended: sign out
    Active --> Ended: password change or reset (all the user's sessions)
    Active --> Ended: 30 days without use
    Ended --> [*]
```

*Caption: a session is a Redis key whose lifetime is renewed on use.*

Logout deletes the Redis session, clears the cookie and, for Jellyfin/Emby, removes the user's device registration on the media server with the stored API key (failures are logged, not fatal).

### 4.4 Password reset (local passwords)

- `POST /auth/reset-password {email}` always answers ok. If the user exists, email (SMTP) is configured and the application URL is set, a random token is stored hashed with a 24-hour expiry and a link is emailed. The link is built from the stored application URL, never from the request's `Host` header. SMTP settings arrive with the notifications module, so until then reset is done from the command line (below).
- `POST /auth/reset-password/:token {password}` checks token and expiry, enforces the minimum length, sets the password, clears the token and ends the user's sessions.
- The owner can add a local password in their profile. That is the recovery path if the media server is unreachable or its token is invalidated. As in Seerr, signing in again with the media server refreshes the owner's stored credentials.
- Until SMTP is configured, `castrarium user set-password <email>` resets a local password from the command line.

## 5. Data model

Tables, Redis keys and settings keys are in the [data model](../reference/data-model.md). Rules that belong to this feature:

- Sessions live in Redis; durable data lives in PostgreSQL.
- Tokens (`plex_token`, `jellyfin_auth_token`, the Jellyfin API key) are secrets. They are encrypted at rest with a key from the environment or a generated key file (see [configuration](../reference/configuration.md), planned), and are never included in API responses (Seerr's `filteredFields` list is the model). Phase 1 stores none of them.

## 6. Permissions

Permissions are Seerr's integer bitmask with the same bit values, listed in [permissions](../reference/permissions.md). A check passes if the user has `ADMIN`, or has all (`and`, the default) or any (`or`) of the wanted permissions. Flags for features not built yet stay defined so stored values stay valid.

## 7. API surface

The routes, who may call them, and how a request is identified (API key, session cookie, CSRF token) are in the [API reference](../reference/api.md). Routes for phases 2 and 3 are listed there as planned until that code is on `dev`.

User rules, from Seerr (the routes that enforce them are in the [API reference](../reference/api.md)):

- The owner (id 1) cannot be deleted. Only the owner can edit the owner. Only the owner can edit or delete other admins.
- A local user needs a unique email and a typed password of 8 to 128 characters. (Seerr can also generate one and email it; that waits for the mailer.) The email cannot be changed afterwards.
- Changing your own password needs the current password when one exists.
- New users, whether imported or created on first sign-in, receive `defaultPermissions` and `defaultQuotas`. Users with `MANAGE_USERS` are exempt from request limits.

## 8. Media-server integration contract

One small interface per server type, so the auth code does not depend on a vendor:

- Plex: `Account(token)`, `SharedUsers(ownerToken)`, `OwnedServers(ownerToken)`, `ServerStatus(token)`, PIN helpers kept in the browser. All calls go to `plex.tv` or the configured server, sending a stable client identifier and product name.
- Jellyfin and Emby: `Authenticate(user, pass, deviceId, clientIP)`, `QuickConnect{Initiate,Check,Authenticate}` (Jellyfin only), `Users()`, `Libraries()`, `CreateAPIKey(app)`, `ServerName()`, `DeleteDevice(id)`.

Authentication never sends a user's media-server password anywhere except to the configured media server. Passwords are not logged (Seerr redacts them; we do the same).

## 9. Security requirements

Carried over from Seerr: generic login errors, an enumeration-safe reset endpoint, `httpOnly` cookies, secrets filtered from responses, owner protection, refusal to change the configured server host after setup.

Added here, because Seerr does not do them:

1. Rate limiting and lockout on all sign-in and reset endpoints, per IP and per identity, in Redis. Built: 5 failed sign-ins per identity and per IP in 15 minutes, then a block with a `Retry-After` header; password-reset requests 5 per hour per IP and per address (exact values in [configuration](../reference/configuration.md)). A rising delay is not built. Failures are logged.
2. A new session ID on every sign-in. A password change or reset ends the user's other sessions.
3. The media-server host is supplied by an unauthenticated visitor during first run, so the server could be made to call an arbitrary address. Mitigations: the host is accepted only while not initialized and while no users exist, schemes are limited to http and https, redirects are not followed, the response size and time are capped, and the owner confirms the resolved server name before the owner account is created.
4. Stored media-server tokens and the Jellyfin API key are encrypted at rest.
5. API key stored hashed, compared in constant time. Reset tokens stored hashed, single use.
6. argon2id for local passwords with parameters recorded in the hash, so they can be raised and rehashed on the next sign-in.
7. CSRF protection, always on (there is no toggle): a `SameSite=Strict` cookie plus a token held in the Redis session, returned by `auth/local` and `auth/me`, and sent as `X-CSRF-Token` on every state-changing request. Requests that use `X-API-Key` do not need it.
8. Cookie `Secure` when the request is HTTPS or `X-Forwarded-Proto` is https.
9. Request bodies are already capped at 10 MB. Auth endpoints use a much smaller limit.

## 10. UI and UX

Rule: the application UI that is already built stays as it is. That is the Sonarr-style shell in `web/static` (header, sidebar, toolbar, pages) with the Castrarium purple theme in `theme.css`. Seerr's UI and UX are followed only for the screens a visitor sees before they are signed in: the first-run wizard that creates the owner, and the login (with password reset). Seerr's own colours and branding are not copied; these screens use the Castrarium theme and logos.

Screens that follow Seerr (reference: `src/components/Setup`, `src/components/Login`, `src/pages/resetpassword`):

- First-run wizard (`/setup`): a step indicator with four steps (choose server type, sign in, configure media server and libraries, configure services), a language picker, a centred card on a faded backdrop, and a Finish button that calls initialize. Step 4 becomes the optional indexer and download-client pages described in section 3.
- Login (`/login`): the same card layout, the heading "Sign in to continue", the media-server button or form on top and "Or sign in with" the local form below, the language picker, the Jellyfin/Emby email prompt (`AddEmailModal`) and the Quick Connect modal.
- Reset password: the request form reached from the login card, and the new-password page at `/resetpassword/{token}`.

Backdrop (built): the pre-login screens show a rotating backdrop of this week's trending titles, as Seerr does.

- `GET /api/v1/backdrops` is public (no sign-in). It asks TMDB for the week's trending titles, keeps only validated backdrop paths, caches the list in Redis for 1 hour (5 minutes after a failure) and returns `[]` when there is no key or TMDB fails, so the screens fall back to the plain purple background.
- `GET /imageproxy/tmdb/t/p/{size}/{file}` serves the images from our own origin. Only the sizes `w300`, `w780`, `w1280` and `original`, plain file names and the fixed host `image.tmdb.org` are accepted, redirects are not followed, the response must be a JPEG, PNG or WebP under 5 MB, and images are cached in Redis for 7 days. It cannot be pointed at another host.
- `js/backdrop.js` stacks the images and cross-fades every 6 seconds under a dark gradient, loads each image only when it is first shown, pauses when the tab is hidden, and does not rotate for users who prefer reduced motion. `css/auth.css` holds the card and backdrop styles.
- TMDB key: `CASTRARIUM_TMDB_API_KEY`. Until we have our own key the key published in the Seerr source is used as a temporary default (`internal/tmdb/defaultkey.go`, logged as a warning at start-up). Replacing it is on `TODO.md`. A v3 key or a v4 read token both work.

Strings use the same message keys as Seerr so its translations can be adopted later.

Screens inside the existing shell (Castrarium look, Seerr behaviour): this module adds only what user management needs, built with the existing shell and components and the behaviour described in sections 4 and 7.

- Settings, General: application URL, login toggles (local, media server, new media-server users), default permissions and quotas.
- Settings, Media server: Plex or Jellyfin/Emby connection and library selection.
- Users: list with search, import from the media server, bulk permission edit, create local user, edit and delete.
- Profile: local password, locale and regions.

Where these pages sit in the existing navigation is decided when they are built. The shell itself is not reworked.

Pages in this module: `/setup`, `/login`, `/resetpassword/{token}` (Seerr style), and Settings, Users and Profile pages inside the existing shell.

## 11. Configuration

Environment variables, fixed values (session lifetime, limits, password hashing) and application settings are in the [configuration reference](../reference/configuration.md), which marks what is built and what is planned.

## 12. Phases

The order of the whole port. Each phase ends with its Seerr tests passing and its endpoints matching `seerr-api.yml`. Only phases 1 to 3 are designed in detail in this document; later phases each get their own design document before they start.

| Phase | Delivers | Seerr parts |
|---|---|---|
| 1 Core | Settings store, setup gate, sessions in Redis, permissions, request identity (session and API key), users and user settings, local sign-in, logout, password reset, rate limiting, CSRF, job scheduler framework, logging, setup and login screens | Session, User, UserSettings, auth, user, settings (main, network, public, initialize, jobs framework) |
| 2 Jellyfin and Emby | Sign-in, owner creation, API key, server and library settings, logout device removal, user import, Quick Connect | auth/jellyfin, settings/jellyfin, import-from-jellyfin |
| 3 Plex | PIN flow, account lookup, access check, owned-server selection, libraries, user import | auth/plex, settings/plex, import-from-plex |
| 4 Metadata and discovery | TMDB and TVDB clients (a minimal TMDB trending client, the backdrops endpoint and the image proxy already exist, see section 10), search, discover and sliders, movie, tv, person, collection, genres, regions, languages, watch providers, ratings, image proxy and cache | search, discover, movie, tv, person, collection, DiscoverSlider |
| 5 Media and requests | Media and season tracking, library scanners and availability sync, the request lifecycle (create, approve, decline, edit, retry), quotas, 4K, advanced options, override rules, blocklist, watchlist and its auto-request | Media, Season, MediaRequest, SeasonRequest, Blocklist, Watchlist, OverrideRule, media, request, blocklist, watchlist |
| 6 Services | External Radarr and Sonarr connectors, service defaults, scans, download sync, and the built-in Castrarium managers as additional request targets | service, settings/radarr, settings/sonarr, download tracker |
| 7 Issues and notifications | Issues with comments, the 10 notification agents, per-user notification preferences, web push | Issue, IssueComment, UserPushSubscription, notification agents |
| 8 Completion | Remaining settings pages (metadata, jobs, logs, about, cache), Tautulli, version check, the other 33 locales, API documentation and full OpenAPI conformance | everything left |

First run needs at least one of phases 2 and 3 finished, because the owner can only be created through a media server. Until then the owner is created with `castrarium user create-owner` (section 4.1).

Phase 1 is built. It deliberately leaves out: encryption of media-server tokens (none are stored yet), user import, Quick Connect, per-user notification settings, and avatars.

Order of build inside the later phases is flexible, but phase 5 cannot start before phase 4, and phase 6 cannot start before phase 5.

## 13. Tests

- Unit: permission checks (single, `and`, `or`, `ADMIN` bypass), password hashing and rehash, token expiry, rate limiter, tokens at rest.
- HTTP tests against real Postgres and Redis, plus a Jellyfin container for phase 2 and a stub plex.tv for phase 3: full first run, non-admin media-server account refused as owner, concurrent owner creation, hostname rejected after setup, unknown user with `newMediaServerLogin` on and off, Quick Connect refused during setup, lockout, session end on logout and password change, reset happy path and expired token, owner protection, API key with and without `X-API-User`.
- Browser check of the redirect rules in 4.2.

## 14. Open questions

1. Which servers in the first release: all three, or Jellyfin and Emby first and Plex after? (The phases above assume Jellyfin and Emby first.)
2. The wizard's step 4 in Seerr configures Radarr and Sonarr. Confirm it becomes optional indexer and download-client pages here.
3. Password minimum length: Seerr uses 8. Keep 8?
4. Should the API key be settable from the environment for automation, or generated only?
5. Is SMTP expected at first run, or can reset stay command-line only until the owner configures it?
6. The UI for later phases. For this module the decision is made: the existing Sonarr-style shell stays, and only the first-run wizard and login follow Seerr. For later modules (discover, requests, issues and so on) decide per module whether they follow the existing shell or Seerr's screens. Separately, the current plain HTML/CSS/JS has no build step; if the UI grows large, a small framework built inside the Docker image (nothing needed on the host) can be considered before phase 4.
7. Confirm routing requests to either external Radarr/Sonarr or the built-in managers (section 1.1) is the intended meaning of "port Seerr 100%" for the services feature.

## 15. Phase 2 build notes (Jellyfin and Emby)

> Status: describes code that is not on `dev` yet, so it is not verified here. When that code is merged these notes are folded into sections 2, 4, 7 and 9 and this section is removed.

Built and tested with a stub Jellyfin server (`internal/server/jellyfin_api_test.go`). Not yet exercised against a real Jellyfin or Emby server.

- `internal/jellyfin`: client (sign-in by name with `X-Forwarded-For` and retry, Quick Connect, API key creation, users, libraries, device removal, public info). `internal/secrets`: AES-256-GCM sealing; the key comes from `CASTRARIUM_SECRET_KEY` or a generated `secret.key` in the `/config` volume (back it up: without it stored tokens cannot be read).
- Endpoints: `auth/jellyfin` (first run and normal sign-in), `auth/jellyfin/server-info` (wizard connection test, only while setup is open), the three Quick Connect endpoints, `settings/jellyfin` (read, change address), `settings/jellyfin/library` (`?sync=true`, `?enable=id,id`), `settings/jellyfin/users`, `user/import-from-jellyfin`. Logout removes the device registration.
- Wizard (`/setup`): choose server, connect and sign in (with a "Test connection" step that shows the server's name), libraries, finish. Login shows the media-server form and, for Jellyfin, Quick Connect, above the local form.

Security choices beyond Seerr:

1. Setup is open only while the system is not initialised and no media server is set. A system created with `create-owner` is initialised, so nobody can attach a server to it later.
2. First-run attempts are serialised with a Redis lock; the owner is created under a database advisory lock. A half-finished attempt (owner created, API key failed) is repaired by repeating the sign-in, and cannot be taken over once the server is configured.
3. Addresses are validated (host, port, URL base), redirects are not followed, responses are capped at 8 MB with 10-second timeouts, and the connection itself refuses link-local addresses such as the cloud metadata address (checked on the dialled IP, so DNS tricks do not help). Private LAN and localhost addresses are allowed, because that is where media servers live.
4. The address in Settings can only move to a server with the same server id, so stored identities stay valid.
5. The Jellyfin token of each user and the API key are encrypted at rest and never returned.
6. Failed media-server sign-ins use the same limiter as local sign-in; a blocked attempt does not reach the media server. Probing the server address is limited to 30 per 10 minutes per IP.

Differences: the owner's device id is `BOT_castrarium`; Emby has no Quick Connect; the first-run email defaults to the media-server username as in Seerr; avatars are not fetched yet.

## 16. Phase 3 build notes (Plex)

> Status: describes code that is not on `dev` yet, so it is not verified here. When that code is merged these notes are folded into sections 2, 4, 7 and 9 and this section is removed.

Built and tested with stub plex.tv and Plex Media Server (`internal/server/plex_api_test.go`). Not yet exercised against the real plex.tv or a real server.

- `internal/plex`: plex.tv client (PIN create and poll, account, shared users, owned servers) and a Plex Media Server client (status, libraries). `internal/httpx` holds the HTTP client both Plex and Jellyfin use (short timeouts, no redirects, link-local addresses refused at connect time).
- Sign-in is the PIN flow, run on the server so the browser never holds a Plex token: `POST auth/plex/pin` creates the PIN and returns an opaque handle plus the `app.plex.tv` URL; the browser opens that URL in a popup and polls `POST auth/plex/pin/{handle}/check`; when Plex reports approval the server signs the user in. A PIN is bound to its handle, so another visitor cannot collect the result, and it is used once. `POST auth/plex {authToken}` also exists, as in Seerr.
- Rules follow section 2.1: the first Plex account on an uninitialised system becomes the owner; later sign-ins need to be the owner, or a user the owner shared the configured server with; unknown users are created only when `newMediaServerLogin` is on; users are matched by Plex id or email.
- Settings: `settings/plex` (read, choose server), `settings/plex/devices/servers` (servers the owner's account owns, with each connection tested), `settings/plex/library`, `settings/plex/users`, `user/import-from-plex`. The server choice is accepted only if its machine id is one the owner's account owns.
- Wizard: Plex button, popup sign-in, server selection, libraries, finish. Login: "Sign in with Plex".
- Tokens (the owner's and each user's) are encrypted at rest.

Choices beyond Seerr:

1. A Plex account whose email matches an existing user that is already linked to a different Plex id is refused, so a reused email address cannot take over an account.
2. A half-finished first run can only be completed by the same account (Jellyfin: same Jellyfin id; Plex: same Plex id, or the owner's email before an id is linked). Before, any administrator could have taken it over.
3. PIN polling is limited per IP (1000 requests per 15 minutes) and PIN creation to 30 per 10 minutes.

Known risk, as in Seerr: on a new system that is reachable from the internet, whoever signs in with Plex first becomes the owner. Do the first-run setup before exposing the app. A setup token would remove this; it is on the to-do list.

Differences: avatars are only stored when they are https URLs; the Plex "watchlist sync", library scanning and token refresh jobs are later phases.
