# Design: first run, sign-in, sessions and users (the Seerr model)

| | |
|---|---|
| Status | Draft. Phases 1 to 3 (local, Jellyfin and Emby, and Plex sign-in, users, library selection and scan) are built and described here as built. Later phases are design only |
| Owner | Fouchger |
| Verified against | `cfadd6b` (`dev`). Sections 2.1 and 2.2 describe Seerr, not Castrarium; where Castrarium differs, section 3 says so. Not yet exercised against a real Jellyfin, Emby or Plex server: all of it was tested with stub servers |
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
| Background jobs | At least 13 scheduled jobs: Plex recently-added and full scan, Plex token refresh, Plex watchlist sync, Jellyfin recently-added and full scan, Radarr and Sonarr scan (**not ported**, ADR 0004), media availability sync, download sync and its reset (**not ported**), image cache cleanup, blocklisted-tags processing. Schedules are user-editable. |
| External services | TMDB and TVDB (metadata), Radarr and Sonarr (**not ported: Castrarium never connects to them**, [ADR 0004](../adr/0004-never-connect-to-radarr-sonarr-seerr.md)), Plex (plex.tv and the server), Jellyfin and Emby, Tautulli, Rotten Tomatoes and an IMDb proxy (ratings), an anime list, GitHub (version check), Pushover. |
| Notifications | 10 agents: Discord, email, Gotify, ntfy, Pushbullet, Pushover, Slack, Telegram, webhook, web push. |
| Other server features | Image proxy and cache, avatar proxy, request quotas, 4K handling, override rules, discover sliders, blocklist and blocklisted tags, watchlist auto-request, issue tracking with comments, availability tracking, optional CSRF protection, SQLite or PostgreSQL. |
| UI | Discover, search, movie, tv, person, collection, requests, issues, blocklist, users, profile, login, setup, reset password, and settings pages (main, users, Plex, Jellyfin, services, metadata, notifications, jobs, logs, network, about). 42 locales. |

Method: Seerr's OpenAPI file is the contract for our API, and its existing test suites (`*.test.ts` next to the routes, entities and libraries) are ported as acceptance tests, so "100%" is measured, not assumed.

Licences: Seerr is MIT, so porting it is straightforward and its copyright notice is kept. The other upstreams this project draws from include GPL-3.0 projects (Radarr, Sonarr, Lidarr, Prowlarr, autobrr, Bazarr, Byparr), so Castrarium as a whole is licensed GPL-3.0. **Jackett is different:** its licence is GPL version 2 with no version stated, and Castrarium relies on section 9 of that licence to use it under version 3 (a decision by Fouchger on 2027-01-01, with the accepted risk, in the licence ledger entry for Jackett); **576 of Jackett's indexer definitions are ported** ([Indexers](indexers.md), section 10). Apache-2.0 (cross-seed), MIT (qbit_manage, camoucore), BSD-3 (Camouwolf) and MPL-2.0 (Camoucat) are compatible with that.

**What is not ported: the services feature.** Seerr sends approved requests to external Radarr and Sonarr servers. **Castrarium never connects to Radarr, Sonarr or Seerr** (decision of 2027-01-01, [ADR 0004](../adr/0004-never-connect-to-radarr-sonarr-seerr.md)): it has its own movie, series and music libraries and does that work itself. So the `service` API group, `settings/radarr`, `settings/sonarr`, the Radarr and Sonarr scan and download-sync jobs and the wizard's step 4 are outside the parity target; the counts above are Seerr's, not a list of what is built.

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
4. Seerr's wizard step 4 configures Radarr and Sonarr. **Castrarium has no such step**: it never connects to them (ADR 0004), so the wizard ends after step 3. The code change was made in #327 (merged in #328): the wizard has three steps and finishes after step 3.
5. The Plex sign-in PIN is created and checked on the server, not in the browser, so the browser never holds a Plex token. A PIN is tied to an opaque handle, works once, and expires after 15 minutes.
6. Device ids use `BOT_castrarium` for the owner and `base64("BOT_castrarium_" + username)` for other users, instead of `BOT_seerr`. A user who already has a stored device id keeps it.
7. Owner creation does not require an empty user table. It is allowed while the system is not initialised and no media server is set, which also lets the same account finish a half-finished first run (section 4.1).
8. A Plex account whose email matches a user already linked to a different Plex id is refused (403 `ACCESS_DENIED`), so a reused email cannot take over an account.
9. The toggle for creating users on first media-server sign-in is `newMediaServerLogin` (Seerr: `newPlexLogin`), and it covers Plex, Jellyfin and Emby.
10. No background jobs are started on first sign-in. The manual library scan (section 10) is the background work that belongs to this feature.
11. Jellyfin sign-in refreshes the username, device id and stored token, and does not fetch an avatar. Plex stores an avatar only when it is an https URL, and never fetches or proxies it.

The library scan is built only as far as reading titles into `media_items` (section 10). Titles found by the scan show as Available and block new requests ([Discover, requests and watchlist](discover-and-requests.md)); matching to Radarr and Sonarr belongs to the library design.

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
2. The wizard has three steps: choose the media server (Plex, Jellyfin or Emby), sign in, libraries; **Finish Setup** sits under the libraries (step 4 was removed in #328). The choice is held in the browser until sign-in succeeds.
3. Sign in with that server:
   - Jellyfin or Emby: host, port, URL base, SSL, username, password and an optional email. The account must be a server administrator. Castrarium creates an API key on the server and stores the server's details. If no email is given, the owner's email is the server username.
   - Plex: Castrarium creates a PIN, the browser opens the plex.tv page for it in a popup and polls Castrarium until the PIN is approved. The browser never holds a Plex token. The first Plex account on an uninitialised system becomes the owner.
4. On success the owner exists and the browser is signed in.
5. Libraries. For Plex the owner first picks one of the servers their account owns, which records its machine id and name. The wizard lists the libraries and the owner enables the ones to use. A scan of the enabled libraries can be started from this step (section 10).
6. Finish calls `POST /settings/initialize`. It answers **400 `SETUP_INCOMPLETE`** and setup stays open unless a media server (Plex, Jellyfin or Emby) is saved and at least one of its libraries is enabled (#311); the page then says "Save a media server and enable at least one library before finishing setup." A port outside 1 to 65535 is refused (#306): the page says "You must provide a valid port number" and keeps Save off, and both save endpoints (`settings/plex`, `settings/jellyfin`) answer 400 `INVALID_PORT` for a port below 0 or above 65535; a port of 0 or none still means the default (32400, 8096) for API callers. The Plex and Jellyfin/Emby forms check the hostname as you type (#307): a scheme or path says "Enter the host name or IP address only, without http:// or a path", spaces say "The hostname must not contain spaces", and anything else the server would refuse (letters, digits, dots, hyphens or an IP are allowed) says "You must provide a valid hostname or IP address". Plex save errors are named by code: `INVALID_URL` or `INVALID_PORT` "The server address is not valid. Check the hostname and the port.", `CONNECTION_ERROR` "Could not reach a Plex server at that address. Check the hostname, the port and the SSL setting.", `NOT_OWNED` "That server is not owned by the Plex account you signed in with."; any other keeps "Failed to connect to Plex.". These page checks were run against example values in a browser, but the wizard was not clicked through (a fresh instance needs a media-server login). From then on setup-only behaviour is refused: sign-in routes that accept a server address answer 403 `SETUP_CLOSED`, and Quick Connect is refused.

Setup is open only while the system is not initialised **and** no media server is configured. A system created with `castrarium user create-owner` is initialised, so nobody can attach a server to it later. That command stays as an emergency tool: it creates the first account from the command line (`castrarium user create-owner <email>`, password read from stdin), works only on an empty system, and marks the system initialised.

Race: two browsers signing in at once must not create two owners. First-run attempts are serialised by a Redis lock (`setup-lock`, 1 minute; a second attempt gets 409 `SETUP_IN_PROGRESS`), and the owner is created in a transaction under a database advisory lock. `id 1` is the owner by convention; the schema does not enforce it. A half-finished attempt (owner created, but the API key or server details not stored) is repaired by repeating the sign-in with the same account: the same Jellyfin user id, or for Plex the same Plex id (or the owner's email before an id is linked). Nobody else can take it over, and nothing can once the server is configured.

Known risk, as in Seerr: on a new system that is reachable from the internet, whoever signs in first becomes the owner. Do the first-run setup before exposing the app. A setup token would remove this risk, but the owner decided to keep the first-run sign-in as it is ([#115](https://github.com/Fouchger/Castrarium/issues/115), closed as not planned).

### 4.2 Every other visit

1. `/settings/public` says initialized.
2. `/auth/me` returns the user, including a `warnings` list, or 401.
3. 401 goes to `/login`. A signed-in user on `/login` or `/setup` goes to `/`.

### 4.3 Sign in and out

At first-run setup, `POST /auth/jellyfin` (while no media server is configured) requires a valid email address and answers 400 "a valid email address is required" when it is missing or invalid; the setup form asks for it too. Later Jellyfin and Emby sign-ins send no email, and the user's email defaults to the user name.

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

Plex sign-in as built (the browser never holds a Plex token):

```mermaid
sequenceDiagram
    participant B as Browser
    participant A as Castrarium
    participant R as Redis
    participant T as plex.tv
    B->>A: POST /auth/plex/pin
    A->>T: create PIN
    A->>R: store PIN under an opaque handle (15 minutes)
    A-->>B: handle and the app.plex.tv URL
    B->>T: popup: the user approves
    loop about once a second
        B->>A: POST /auth/plex/pin/{handle}/check
        A->>T: has the PIN been approved?
    end
    A->>T: account for the token
    A->>A: apply the Plex rules (section 2.1, with the differences in section 3)
    A->>R: delete the PIN, create the session
    A-->>B: user, csrfToken, Set-Cookie
```

*Caption: the PIN belongs to its handle, so another visitor cannot collect the result, and it works once.*

Jellyfin and Emby first run as built:

```mermaid
sequenceDiagram
    participant B as Browser
    participant A as Castrarium
    participant R as Redis
    participant P as PostgreSQL
    participant J as Jellyfin or Emby
    B->>A: POST /auth/jellyfin {address, username, password, email}
    A->>A: setup open? not initialised and no server set
    A->>R: take setup-lock (1 minute)
    A->>J: authenticate by name
    A->>A: account must be a server administrator
    A->>P: create the owner under an advisory lock
    A->>J: create an API key
    A->>P: store server details, API key and user token (encrypted)
    A->>R: release lock, create session
    A-->>B: user, csrfToken, Set-Cookie
```

*Caption: a failure after the owner is created is repaired by repeating the sign-in with the same account.*

Logout deletes the Redis session, clears the cookie and, for Jellyfin/Emby, removes the user's device registration on the media server with the stored API key (failures are logged, not fatal).

### 4.4 Password reset (local passwords)

- `POST /auth/reset-password {email}` always answers ok. If the user exists, email (SMTP) is configured and the application URL is set, a random token is stored hashed with a 24-hour expiry and a link is emailed. The link is built from the stored application URL, never from the request's `Host` header. The mailer is built (#111, below): while e-mail is off, reset is done from the command line.
- `POST /auth/reset-password/:token {password}` checks token and expiry, enforces the minimum length, sets the password, clears the token and ends the user's sessions.
- The owner can add a local password in their profile. That is the recovery path if the media server is unreachable or its token is invalidated. As in Seerr, signing in again with the media server refreshes the owner's stored credentials.
- Until SMTP is configured, `castrarium user set-password <email>` resets a local password from the command line.
- **The SMTP mailer (#111).** `smtp_mailer.go` replaces the no-op `Mailer` when the server starts without a test mailer, and reads the stored settings on every use. The settings live under the settings key `smtp` (`GET` and `POST /settings/notifications/email`, `MANAGE_SETTINGS`): `enabled`, `host`, `port` (default 587), `encryption` (`starttls`, the default, `tls` or none), `allowSelfSigned`, `user`, `password` (encrypted at rest, never sent back; empty keeps the stored one), `fromAddress` and `fromName`. `POST /settings/notifications/email/test` saves the form and sends a message to the caller's own address; an error from the mail server is returned (502 when it cannot be reached). The settings page is `#/settings/notifications/email` (Settings > Notifications > Email, administrators). `emailConfigured` in `settings/public` is true only when e-mail is enabled with a host and a sender, and the Forgot Password page stays hidden while it is false; the reset e-mail also needs the Application URL. **Create Local User > Automatically Generate Password:** the server picks a password, e-mails it with the address of the application, and deletes the new user again if the e-mail cannot be sent (nobody would know the password); the checkbox is on only when e-mail is on and an Application URL is set (the page reads this when it loads, so reload after changing it). Safety: line breaks are stripped from header values, signing in to the mail server is refused over an unencrypted connection, the sender and recipient must be valid addresses, and the time limits are 10 s to connect and 30 s in all. Only the Email agent exists, and only for these two e-mails: no e-mail for requests or issues, and no other channel or per-user agent. **Checks (`email-sweep.js` and `email-checks.sh`, against Mailpit with no encryption, #470):** the Email page lists Enable Notifications, Sender Name and Address, SMTP Host and Port, Encryption, Self-Signed, Username and Password, Send Test and Save (E-01); Encryption offers STARTTLS, TLS and none, default STARTTLS on port 587 (E-02); a missing host answers 400 `MISSING_FIELDS` (E-03), a bad sender address 400 `INVALID_EMAIL` (E-04), port 70000 400 `INVALID_PORT` (E-05); line breaks in the Sender Name are stripped (E-06); `GET` never returns the password, it returns `passwordSet` (E-07); signing in to the mail server over an unencrypted connection answers 502 "unencrypted" (E-08); saving with an empty username clears the login (E-09); `emailConfigured` is true once e-mail is on (E-10); Send Test Notification and `POST .../email/test` succeed (E-11, E-12); STARTTLS against a server that lacks it answers 502 naming STARTTLS (E-13); Generate Password with an unreachable mail server answers 502 and creates no user (E-15) and with a working one creates the user, 201 (E-16); a typed password creates the user (E-17); no password and no Generate is refused, 400 (E-18); Forgot Password answers 200 for an existing and for an unknown address alike (E-19, E-20); the host half reads the mails: the test message, the new-account mail (application address, login e-mail, the password signs in) and the reset link that sets a new password. **Known: the Automatically Generate Password box stays disabled in a tab opened before e-mail was switched on, until the page is reloaded** (E-14 reloads first; a P3 issue is logged). **Tested against an in-process fake SMTP server and Mailpit only** (settings validation, the test message, the reset e-mail and link, switching e-mail off, an unreachable server, the generated password, a down server leaving no user); **a successful STARTTLS, TLS or sign-in against a real mail server has not been exercised** (587 and 465 are for the Tester to try).

## 5. Data model

Tables, Redis keys and settings keys are in the [data model](../reference/data-model.md). Rules that belong to this feature:

- Sessions live in Redis; durable data lives in PostgreSQL.
- Tokens (`plex_token`, `jellyfin_auth_token`, the Jellyfin API key) are secrets. They are encrypted at rest with a key from the environment or a generated key file (see [configuration](../reference/configuration.md)), and are never included in API responses (Seerr's `filteredFields` list is the model).

## 6. Permissions

Permissions are Seerr's integer bitmask with the same bit values, listed in [permissions](../reference/permissions.md). A check passes if the user has `ADMIN`, or has all (`and`, the default) or any (`or`) of the wanted permissions. Flags for features not built yet stay defined so stored values stay valid.

## 7. API surface

The routes, who may call them, and how a request is identified (API key, session cookie, CSRF token) are in the [API reference](../reference/api.md).

User rules, from Seerr (the routes that enforce them are in the [API reference](../reference/api.md)):

- The owner (id 1) cannot be deleted. Only the owner can edit the owner. Only the owner can edit or delete other admins.
- A local user needs a unique email and a typed password of 8 to 128 characters. (**Automatically Generate Password** e-mails one when e-mail is on; see the mailer above.) A user can change their own email in their settings, except a Plex user (the email comes from plex.tv); an email already in use is refused with `INVALID_EMAIL`.
- Changing your own password needs the current password when one exists.
- New users, whether imported or created on first sign-in, receive `defaultPermissions`. Request limits (quotas) are built (#121, #389): see below.
- Import (`import-from-plex`, `import-from-jellyfin`) takes a list of 1 to 500 chosen users and creates a Castrarium user for each one not already present by media-server id. New users get `defaultPermissions` and no token. Plex import needs the owner's linked Plex token and keeps only users who have access to the configured server and an email. Jellyfin import uses the stored API key and uses the server username as the email. A problem with one user (such as an email already taken) skips that user, and the response lists only the users created. **Plex, as Seerr (#392):** `import-from-plex` answers `{createdUsers, refreshedUsers}`. An empty or missing `plexIds` imports nobody and **refreshes** the existing Plex users (Sync): email, Plex username and avatar, matched by Plex id or by email; a local account with the same email becomes a Plex account with that Plex id; the Plex token is not touched. `settings/plex/users` offers every Plex friend with an email who is not a user yet (matched by Plex id or email), with or without access to this server; a chosen friend becomes a user only when they have access to the server (checked per user). The dialog, when empty, says "There are no Plex users to import." and "You can still click Sync to refresh existing Plex users, such as updated email or username details.", with the button **Sync**. For Jellyfin and Emby there is still no sync-only mode: at least one user must be chosen. Only the server side of Plex import and Sync was tested (Go tests); the dialog and toasts were compared with Seerr's source by reading, and no live Plex was used.
- **Request limits (#389, #121).** As Seerr. The global limits are `defaultQuotas` in the main settings: `movie` and `tv`, each `{limit, days}` (0 to 100; default limit 0 = Unlimited, 7 days). A user can override both (`movieQuotaLimit`/`Days`, `tvQuotaLimit`/`Days`, on the `settings/main` of the user, written by someone who manages users for a user who does not; saving with the override off clears it). `GET /user/{id}/quota` (the user, or someone with `MANAGE_USERS` and `MANAGE_REQUESTS`; else 403 `You do not have permission to view this user's request limits.`) answers `{movie, tv}`, each `{days, limit, used, remaining, restricted}`. A user who may manage users has no limit. Movies count requests and series count seasons; a declined request (status 3) and a request made with `ignoreQuota` (column `media_requests.ignore_quota`, migration 0020) do not count. Creating a request is refused with 403 `Movie Quota exceeded.` or `Series Quota exceeded.` (a series needs as many seasons left as it asks for). `ignoreQuota` is accepted from someone with `MANAGE_REQUESTS` and refused (403) from anyone else. **Not limit-checked:** changing the owner or seasons of an existing request (`PUT /request/{id}`). Notifications about quotas stay with #123.
- **The Users list name and tab titles (#394, #395).** The Users list names a user as Seerr does: username, then Jellyfin name, then Plex name, then email, with the email underneath unless it equals that name. `K.setTitle` in `kit.js` builds every tab title as `<page> - <Application Title>` (for example "Requests - Bob - My Media", "General - Settings"), follows a change of the title at once, and falls back to "Castrarium". The studio, network, language, genre and keyword pages set it from the name they load (#407: "Marvel Studios Movies", "Action Movies", ...), so while they load the tab shows the generic name.
- **User notifications tab (#390, from Seerr's `UserNotificationSettings`).** The agents are Discord, Pushbullet and Pushover (the default tab is Discord). Email and Web Push are shown by Seerr only when the server owner has enabled the agent (Telegram also needs a bot); Castrarium has no server-wide agents yet, so those conditions are false and **the Email, Web Push and Telegram tabs are not shown**. The types on offer follow the user's permissions as Seerr's `NotificationTypeSelector`: a user with only Request sees Request Approved, Request Declined and Request Available; Request Pending Approval, Automatically Approved and Processing Failed need `MANAGE_REQUESTS`; the issue types need `MANAGE_ISSUES` or `CREATE_ISSUES` (no 4K and no watchlist types, as those features are off). Discord takes a list of user IDs (each 17 to 20 digits, checked in the page, with "Each ID must be a valid Discord user ID" and no request sent; at least one is needed once a type is ticked); Pushbullet needs an access token ("You must provide an access token"); Pushover's application token and user key follow Seerr's rule (30 letters or digits), with a sound list that starts at "Device Default". Toasts read "<Agent> notification settings saved successfully!" or "failed to save.". The banner "Notification delivery is not available yet" stays while true.
- **Password tab (#391).** Every field is checked as you type, a message shows under a field once you leave it, **Save** is off while anything is wrong, and pressing it on an untouched form shows every message (this is Seerr's behaviour; it replaced an earlier one). One deliberate difference: a hint "At least 8 characters." under New Password.
- **Create Local User (#393).** The Create button comes first in the page, and the footer of every modal is laid out in reverse, so it reads and tabs as in Seerr (on screen Cancel is left, Create right). The inputs have `name` attributes `username`, `email`, `genpassword`, `password`.
- Permission changes (`PUT user/{id}`, `settings/permissions`): the owner cannot be changed, you cannot change yourself, only an admin may grant `ADMIN`, and the caller must be allowed to manage the target.
- Unlinking a media-server account (`DELETE .../linked-accounts/{provider}`) makes the user a local user. It is refused for the owner and for a user with no local password, and it does not end sessions.

### 7a. Built since 0.0.4 (verified against `cfadd6b`)

- **Request counts (#119).** `requestCount` is filled in on the user list, a single user and `/auth/me` (it was always 0); sorting by Requests uses the real number. The profile's Total Requests card and a **Recent Requests** row (the latest ten, shown only when there are requests) use it.
- **Avatars (#114).** A Jellyfin or Emby user's avatar is the proxy address `/avatarproxy/<id>` (migration 0027 fixes existing users). The server reads `/UserImage?UserId=` (Jellyfin) or `/Users/{id}/Images/Primary` (Emby), passes on only an image (never SVG) up to 5 MB, and answers 404 when there is none, so the initials show.
- **Forgot Password link (#116).** For Jellyfin and Emby sign-in the page shows **Forgot Password?** linking to the media server's own page when `GET /auth/jellyfin/links` returns a `forgotPasswordUrl`.
- **TMDB lookup in scans (#118).** A scanned title without a TMDB id is found by its IMDb id, for a series else its TVDB id, through TMDB's find call, as Seerr's scanners do; 0 (not found) leaves it as it was.
- **Link Account (#504).** `POST /user/{id}/settings/linked-accounts/jellyfin` (username and password, checked by the media server and not kept) and `.../plex`, `.../plex/pin`, `.../plex/pin/{handle}/check` (token or plex.tv window). Only the person themselves, only while no account is linked (409), only for the media server Castrarium is set up with, and an account that another user holds is refused (422 `ALREADY_LINKED`). The PIN check is shared with sign-in. **Not tried against a real media server.**
- **Auto-Request (#120).** Every 3 minutes, for each person who signed in with Plex, has an Auto-Request permission and switched it on, the newest 20 titles of their Plex watchlist (`discover.provider.plex.tv`) are requested for them through the ordinary request rules (blocklist, available, already requested, limit, auto-approve; refusals are skipped quietly). **Once per person** per title, even when declined; a deleted request can come back. Such requests have `media_requests.is_auto` (migration 0029) and `isAutoRequest: true`.
- **Settings > Network (#358)** (Seerr's page; `GET`, `POST /settings/network`): proxy support (`X-Forwarded-For`), CSRF protection, IPv4 first, DNS cache with minimum and maximum TTL, API request timeout (default 10 s) and an outgoing HTTP(S) proxy with a write-only password. Saved at once. `CASTRARIUM_TRUST_PROXY` wins over the proxy switch.
- **Settings > General additions:** the request limits (#485, the same `defaultQuotas` as Settings > Users; not run in a browser by the developer, test-pack check U-34), partial series requests, special episodes and a YouTube URL (#353 to #355), Version Check (#356; `CASTRARIUM_UPDATE_CHECK=false` wins), Hide Available, Blocklisted and Requested Media (#352), **Blocklisted Tags** (#351: TMDB keywords; every movie and series TMDB files under one is blocklisted, at most `blocklistedTagsLimit` pages (default 50) of each listing per tag, 250 ms between calls; runs on save and daily; titles blocklisted by hand are never touched) and **Enable Image Caching** (#350: an on-disk cache of proxied images, 1 GB, a week, oldest removed down to 90%; **unlike Seerr, images always come through Castrarium and never straight from TMDB**, and the switch decides only whether they are kept).
- Per-user notification details and the watchlist-sync flags are stored. Tokens are encrypted and returned masked. Nothing is delivered and no job acts on the flags until the notifications and requests modules exist.

## 8. Media-server integration contract

Each server type has a small client in its own package, so the auth code does not depend on a vendor. All calls go through `internal/httpx`: short timeouts, no redirects, link-local addresses refused when connecting, responses capped at 8 MB.

- Plex (`internal/plex`). plex.tv: `CreatePin`, `PinToken`, `AuthURL`, `Account`, `SharedUsers`, `OwnedServers`. Plex Media Server: `Status`, `Libraries`, `Items`. It sends a stored random client id (settings key `clientId`) and the product name `Castrarium`. PINs are created and checked on the server.
- Jellyfin and Emby (`internal/jellyfin`): `Login(user, password, clientIP)` (the device id is fixed when the client is built), Quick Connect initiate, check and authenticate (Jellyfin only), `Users`, `Libraries`, `Items`, `CreateAPIKey`, `PublicInfo` (name, version, id), `DeleteDevice`. It sends the client and device name `Castrarium`.
- Encryption (`internal/secrets`): tokens and API keys are sealed before they are stored ([configuration](../reference/configuration.md)).

Authentication never sends a user's media-server password anywhere except to the media server. During first run that is the address in the request, because none is configured yet. Passwords are not logged.

## 9. Security requirements

Carried over from Seerr: generic login errors, an enumeration-safe reset endpoint, `httpOnly` cookies, secrets filtered from responses, owner protection, refusal to change the configured server host after setup.

Added here, because Seerr does not do them:

1. Rate limiting and lockout on all sign-in and reset endpoints, per IP and per identity, in Redis. Built: 5 failed sign-ins per identity and per IP in 15 minutes, then a block with a `Retry-After` header; password-reset requests 5 per hour per IP and per address (exact values in [configuration](../reference/configuration.md)). A rising delay is not built. Failures are logged.
2. A new session ID on every sign-in. A password change or reset ends the user's other sessions.
3. The media-server address is supplied by an unauthenticated visitor during first run, so the server could be made to call an arbitrary address. Mitigations: addresses are validated (host, port, URL base); the address is accepted only while the system is not initialised and no media server is set; redirects are not followed; responses are capped at 8 MB and calls time out (10 seconds; 6 for a Plex Media Server); and the connection itself refuses link-local addresses such as the cloud metadata address, checked on the IP actually dialled so DNS tricks do not help. Private LAN and localhost addresses are allowed, because that is where media servers live. Not built: asking the owner to confirm the server name before the owner account is created (`auth/jellyfin/server-info` exists for that, but the wizard does not call it).
4. Stored media-server tokens, the Jellyfin API key and the per-user notification tokens are encrypted at rest (AES-256-GCM) and never returned. Once a media server is configured, its address can only move to a server with the same server id, so stored identities stay valid.
5. API key stored hashed, compared in constant time. Reset tokens stored hashed, single use.
6. argon2id for local passwords with parameters recorded in the hash, so they can be raised and rehashed on the next sign-in.
7. CSRF protection, always on (there is no toggle): a `SameSite=Strict` cookie plus a token held in the Redis session, returned by `auth/local` and `auth/me`, and sent as `X-CSRF-Token` on every state-changing request. Requests that use `X-API-Key` do not need it.
8. Cookie `Secure` when the request is HTTPS or `X-Forwarded-Proto` is https.
9. JSON request bodies are limited to 16 KB on the API (10 MB elsewhere).
10. Failed media-server sign-ins use the same limiter as local sign-in, and a blocked attempt never reaches the media server. Probing an address, starting Quick Connect and creating a Plex PIN are limited to 30 per 10 minutes per IP, and Plex PIN polling to 1000 per 15 minutes.
11. A half-finished first run can only be completed by the same account, and a Plex account whose email belongs to a user linked to a different Plex id is refused (section 3).

## 10. UI and UX

Rule: the application UI that is already built stays as it is. That is the Sonarr-style shell in `web/static` (header, sidebar, toolbar, pages) with the Castrarium purple theme in `theme.css`. Seerr's UI and UX are followed only for the screens a visitor sees before they are signed in: the first-run wizard that creates the owner, and the login (with password reset). Seerr's own colours and branding are not copied; these screens use the Castrarium theme and logos.

Screens that follow Seerr (reference: `src/components/Setup`, `src/components/Login`, `src/pages/resetpassword`):

- First-run wizard (`/setup`): a step indicator with three steps (choose server, sign in, libraries), a language picker, a centred card on a faded backdrop, and a **Finish Setup** button under the libraries that calls initialize (disabled until a library is enabled). The libraries step lists the libraries, lets the owner enable them, and has a scan with progress, Start and Cancel. Seerr's fourth step (Radarr and Sonarr) does not exist here: Castrarium never connects to them (ADR 0004), and #328 removed the step.
- **Setup page details (#328).** Each library switch has the library name as its accessible name; Space and Enter toggle it and the keyboard focus goes back to the same switch after the list is rebuilt. The "i" beside URL Base and Email Address is a `<button>` that shows or hides its hint (`aria-expanded`, `aria-controls`, `aria-describedby`; Escape closes it). Each step has one `h1` (step 3 has a visually hidden one, "Configure Media Server") and the section titles are `h2`. The SSL switch moves the port between the two defaults (8096 and 443) only when the field is empty or still holds the default it is leaving. **No first-visit 401:** the setup and sign-in pages skip `GET /auth/me` when this browser has never signed in here, tracked by a flag in `localStorage` (set whenever a response carries the session token, cleared on logout or on a 401), because a browser always logs a 401 in its console and the session cookie is HttpOnly so the page cannot see it. **Effect to know about:** a browser that holds a valid session cookie but lost its `localStorage` sees the sign-in form instead of being sent on; signing in once restores the flag. Every other page still asks as before. The notification text that implied a connection now says "fail to be processed". The developer's checks: the Tester's `scripts/test/setup/ui-step1-2.js` 35 of 35 on a fresh instance, and by hand through a fake Jellyfin with two libraries (switches announced as checkboxes, Space toggles, first load makes no `/auth/me` request, the wizard finishes end to end). Plex step 3 was checked through Jellyfin, not with a real Plex server.
- Login (`/login`): the same card layout, the heading "Sign in to continue", the media-server button or form on top and "Or sign in with" the local form below, the language picker, the Jellyfin/Emby email prompt (`AddEmailModal`) and the Quick Connect modal.
- Reset password: the request form reached from the login card, and the new-password page at `/resetpassword/{token}`.

Library scan (built, manual): from the libraries step of the wizard (there is no Settings page for it yet, so afterwards only the API), a `MANAGE_SETTINGS` user starts a scan (`POST settings/{plex|jellyfin}/sync`, body `{"start": true}`) and can cancel it. One scan runs at a time per process, in the background, over the enabled libraries only, 50 items per page. Each title is added or updated in `media_items` ([data model](../reference/data-model.md)); titles removed from the server are never deleted. For each series the scan makes one extra call (4 at a time) to read which seasons the server holds, and replaces that series' rows in `media_item_seasons`; a failed call leaves the old seasons in place. Progress is held in memory (lost on restart) and read with `GET settings/{plex|jellyfin}/sync`. There is no schedule. Discover and the title pages read `media_items` to show "Available" and the Play link ([Discover, requests and watchlist](discover-and-requests.md)), and "Clear data" deletes a title's rows. The wizard's text "Normally, this will only be run once every 24 hours" is therefore wrong until a schedule exists.

Backdrop (built): the pre-login screens show a rotating backdrop of this week's trending titles, as Seerr does.

- `GET /api/v1/backdrops` is public (no sign-in). It asks TMDB for the week's trending titles, keeps only validated backdrop paths, caches the list in Redis for 1 hour (5 minutes after a failure) and returns `[]` when there is no key or TMDB fails, so the screens fall back to the plain purple background.
- `GET /imageproxy/tmdb/t/p/{size}/{file}` serves the images from our own origin. Only the sizes `w300`, `w780`, `w1280` and `original`, plain file names and the fixed host `image.tmdb.org` are accepted, redirects are not followed, the response must be a JPEG, PNG or WebP under 5 MB, and images are cached in Redis for 7 days. It cannot be pointed at another host.
- `js/backdrop.js` stacks the images and cross-fades every 6 seconds under a dark gradient, loads each image only when it is first shown, pauses when the tab is hidden, and does not rotate for users who prefer reduced motion. `css/auth.css` holds the card and backdrop styles.
- TMDB key: `CASTRARIUM_TMDB_API_KEY`. Until we have our own key the key published in the Seerr source is used as a temporary default (`internal/tmdb/defaultkey.go`, logged as a warning at start-up). Replacing it is on `TODO.md`. A v3 key or a v4 read token both work.

Strings use the same message keys as Seerr so its translations can be adopted later.

Screens inside the existing shell (Castrarium look, Seerr behaviour): this module adds only what user management needs, built with the existing shell and components and the behaviour described in sections 4 and 7.

- Settings, General, Users, Media Server and Quality Profiles are built; see the [user manual](../../wiki/Settings.md) and section 15. **Settings > Users** (`/settings/users`, administrators) holds Enable Local Sign-In, Enable Jellyfin/Emby/Plex Sign-In, Enable New ... Sign-In, Global Movie and Series Request Limit and Default Permissions (#357); these left Settings > General.
- Users: list with search, import from the media server, bulk permission edit, create local user, edit and delete.
- Profile: General (display name, email, display language, Discover Region, Streaming Region, Discover Language, all drop-down lists; a blank region or language means the global default; and the request-limit override for someone who manages users), Password, Linked Accounts and Notifications (Discord user IDs, Pushbullet, Pushover; nothing is delivered yet).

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
| 7 Issues and notifications | Issues with comments, the 10 notification agents, per-user notification preferences, web push | Issue, IssueComment, UserPushSubscription, notification agents |
| 8 Completion | Remaining settings pages (metadata, jobs, logs, about, cache), Tautulli, version check, the other 33 locales, API documentation and full OpenAPI conformance | everything left |

First run needs at least one of phases 2 and 3, because the owner can only be created through a media server. The `castrarium user create-owner` command (section 4.1) remains as an emergency path.

Phases 1 to 3 are built. Left out on purpose: background jobs (none are started; the library scan runs only when started by hand and has no schedule), and delivery of notifications. (Avatars for Jellyfin and Emby users, linking an account to a local user and the watchlist sync are built since 0.0.4: section 7a.)

Order of build inside the later phases is flexible, but phase 5 cannot start before phase 4, (there is no phase 6: the services feature was dropped, [ADR 0004](../adr/0004-never-connect-to-radarr-sonarr-seerr.md); the later phases keep their numbers so references stay valid).

## 13. Tests

- Unit: permission checks (single, `and`, `or`, `ADMIN` bypass), password hashing and rehash, token expiry, rate limiter, tokens at rest.
- HTTP tests against real Postgres and Redis, plus a Jellyfin container for phase 2 and a stub plex.tv for phase 3: full first run, non-admin media-server account refused as owner, concurrent owner creation, hostname rejected after setup, unknown user with `newMediaServerLogin` on and off, Quick Connect refused during setup, lockout, session end on logout and password change, reset happy path and expired token, owner protection, API key with and without `X-API-User`.
- Browser check of the redirect rules in 4.2.

## 14. Open questions

1. Which servers in the first release? Answered by the build: Plex, Jellyfin and Emby are all built (Emby uses the Jellyfin client).
2. *Answered 2027-01-01:* the wizard's step 4 is removed, not replaced ([ADR 0004](../adr/0004-never-connect-to-radarr-sonarr-seerr.md), code in #327).
3. Password minimum length: Seerr uses 8. Keep 8?
4. Should the API key be settable from the environment for automation, or generated only?
5. Is SMTP expected at first run, or can reset stay command-line only until the owner configures it?
6. The UI for later phases. For this module the decision is made: the existing Sonarr-style shell stays, and only the first-run wizard and login follow Seerr. For later modules (discover, requests, issues and so on) decide per module whether they follow the existing shell or Seerr's screens. Separately, the current plain HTML/CSS/JS has no build step; if the UI grows large, a small framework built inside the Docker image (nothing needed on the host) can be considered before phase 4.
7. *Answered 2027-01-01:* no. The services feature is not ported and requests are never routed to external Radarr or Sonarr ([ADR 0004](../adr/0004-never-connect-to-radarr-sonarr-seerr.md)).

## 15. Known gaps

Tracked as issues on the project board; this page does not keep its own status.

- **Settings, General and Media Server are built as slice 1 of [#112](https://github.com/Fouchger/Castrarium/issues/112)** (#323 to #325, merged in #369; the user's wording is in [Settings](../../wiki/Settings.md)): both pages are administrator-only in the menu, while the API keeps its own checks. **Slice 2, changing the media server type ([#322](https://github.com/Fouchger/Castrarium/issues/322)), is not built and waits for Fouchger's decision.** Tautulli is stored but nothing uses it. The Plex page was checked only with made-up answers, not a live Plex. The remaining Seerr settings pages are tracked as #350 to #363.
- Mail is sent only for password reset, a generated password and the test message ([#111](https://github.com/Fouchger/Castrarium/issues/111) is built). Forgot Password stays hidden until e-mail is switched on. Not tested against a real mail server. No e-mail for requests or issues.
- Notifications are stored but never delivered ([#123](https://github.com/Fouchger/Castrarium/issues/123)); request limits (quotas, #121) are built, but `PUT /request/{id}` does not check them.
- The Manage Settings permission has no checkbox in the permission tree ([#77](https://github.com/Fouchger/Castrarium/issues/77)); the profile's watchlist pages, Link Account and header search are placeholders ([#75](https://github.com/Fouchger/Castrarium/issues/75)).
- The interface is English only ([#117](https://github.com/Fouchger/Castrarium/issues/117)).
- Jellyfin, Emby and Plex sign-in was built against stubs and is not tested against real servers ([#113](https://github.com/Fouchger/Castrarium/issues/113)).
- `internal/solver` and `CASTRARIUM_SOLVER_URL` are read but unused until the Indexers work ([#71](https://github.com/Fouchger/Castrarium/issues/71)).
