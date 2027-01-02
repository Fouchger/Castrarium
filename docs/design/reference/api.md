# Reference: HTTP API

| | |
|---|---|
| Status | Implemented |
| Owner | Fouchger |
| Verified against | `538db6f` (`dev`), `internal/server/*_api.go`, `library_movies_*.go`, `host_browse.go`, `requests_manage.go` and `server.go`. The sign-in and user routes are unchanged since `224795d` apart from the language and region settings |
| Issues | [#2](https://github.com/Fouchger/Castrarium/issues/2) |
| Related | [permissions](permissions.md), [auth and first-run design](../features/auth-and-first-run.md) |

This page owns the list of routes and who may call them. How each flow behaves is in the feature design.

## Request identity

1. `X-API-Key`, compared in constant time against the stored hash, acts as user 1, or as the user in `X-API-User`.
2. Otherwise the session cookie `castrarium.sid`.
3. For a session, every state-changing request (any method except `GET`, `HEAD` and `OPTIONS`) must send the session's CSRF token in
   `X-CSRF-Token`. The token is returned as `csrfToken` by every sign-in route and by `auth/me`. Requests that use
   `X-API-Key` do not need it.

Errors are JSON. A failed permission check is a 403. JSON request bodies are limited to 16 KB, except the three library-import POSTs (movies, series, music), which take 1 MiB. Every request is also capped at 10 MiB (413).

"Own profile or manager" below means the user themselves, or a caller with `MANAGE_USERS` who is allowed to manage
that user (the owner is managed only by the owner, other admins only by the owner).

## Application and sign-in

| Method and path | Needs | Purpose |
|---|---|---|
| `GET /livez`, `/readyz`, `/healthz` | none | Liveness and readiness (`healthz` is an alias of `readyz`) |
| `GET /api/v1/settings/public` | none | `initialized`, `applicationTitle`, `localLogin`, `mediaServerLogin`, `mediaServerType`, `mediaServerName`, `newMediaServerLogin`, `applicationUrl`, `emailConfigured` |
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
| `POST /api/v1/settings/initialize` | `ADMIN` | Mark first run finished. 400 `SETUP_INCOMPLETE` (setup stays open) unless a media server is saved and at least one of its libraries is enabled. `settings/plex` and `settings/jellyfin` answer 400 `INVALID_PORT` for a port below 0 or above 65535 (0 or none means the default) |
| `GET`, `POST /api/v1/settings/main` | `MANAGE_SETTINGS` | Read and change the [application settings](configuration.md). Besides the earlier keys: `defaultQuotas` (#485), `partialRequestsEnabled`, `enableSpecialEpisodes`, `youtubeUrl` (400 `INVALID_URL`) (#353 to #355), `hideAvailable`, `hideBlocklisted`, `hideRequested` (#352), `blocklistedTags` (TMDB keyword ids, comma separated) and `blocklistedTagsLimit` (#351; saving starts the blocklist job) and `cacheImages` (#350) |
| `GET`, `POST /api/v1/settings/network` | `MANAGE_SETTINGS` | Settings > Network (#358): `{trustProxy, trustProxyFromEnv, csrfProtection, forceIpv4First, dnsCache: {enabled, forceMinTtl, forceMaxTtl}, apiRequestTimeout (ms), proxy: {enabled, hostname, port, ssl, user, passwordSet, bypassFilter, bypassLocalAddresses}}`. The proxy password is write-only. 400 `INVALID_HOST`, `INVALID_PROXY`, `INVALID_TIMEOUT`, `INVALID_TTL` or `TOO_LONG`. Applies at once; `CASTRARIUM_TRUST_PROXY` wins over `trustProxy` |
| `GET /api/v1/settings/about` | `MANAGE_SETTINGS` | System > About: `{version, totalMediaItems, totalRequests, appDataPath, tz?}` (`tz` from the `TZ` variable). The version badge also reads `GET /api/v1/system/update` |
| `GET`, `POST /api/v1/settings/notifications/email` | `MANAGE_SETTINGS` | The mail server: `{enabled, host, port, encryption (starttls, tls or none), allowSelfSigned, user, password (write-only; empty keeps the stored one), fromAddress, fromName}`. The password is encrypted at rest and never returned. Validation errors are 400 |
| `POST /api/v1/settings/notifications/email/test` | `MANAGE_SETTINGS` | Saves the form and sends a test message to the caller's own address. The mail server's error is returned (502 when it cannot be reached) |
| `POST /api/v1/settings/main/regenerate` | `ADMIN` | New API key, shown once, only its hash is stored |
| `GET`, `POST /api/v1/settings/jellyfin` | `MANAGE_SETTINGS` | Read the server (the API key is never returned; `externalUrl` and `forgotPasswordUrl` are); change its address, and optionally `externalUrl`, `forgotPasswordUrl` (an http or https address, empty clears it; only the forgot-password link may carry a query or fragment) and a new write-only `apiKey` (proven against the server before it is kept; refused with `INVALID_AUTH_TOKEN` 403 when the server does not accept it, 400 when malformed). #369. The new address must answer with the stored key and be the same server id, otherwise `SERVER_MISMATCH` (400) |
| `POST /api/v1/settings/jellyfin/signin` | `ADMIN` | Sign in again at the stored address with `{username, password}` and keep the fresh API key. 404 when no Jellyfin or Emby server is set; 403 `NOT_ADMIN` for a non-administrator account; 400 `SERVER_MISMATCH` when it is not the stored server. The key is never returned |
| `GET`, `POST`, `DELETE /api/v1/settings/tautulli` | `MANAGE_SETTINGS` | The optional Tautulli connection: `{hostname, port, useSsl, urlBase, externalUrl, apiKey}` (the key is write-only; empty keeps the stored one; GET answers `apiKeySet`). Saving asks Tautulli `get_server_info` first: 403 `INVALID_AUTH_TOKEN`, 502 `CONNECTION_ERROR`, 400 `INVALID_URL`, `INVALID_PORT`. DELETE clears it. **Nothing uses the connection yet** (#369) |
| `GET`, `POST /api/v1/settings/plex` | `MANAGE_SETTINGS` | Read the server; choose it with `{ip, port, useSsl, webAppUrl}` (a trailing `/` on the web app URL is dropped). Its machine id must belong to the owner's Plex account, otherwise `NOT_OWNED` (403) |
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
| `GET`, `POST /api/v1/user` | `MANAGE_USERS` | List users (query `take` 1 to 100, default 10; `skip`; `sort`; `q`; the answer has `pageInfo`), create a local user |
| `PUT /api/v1/user` | `MANAGE_USERS` | Bulk permission update |
| `GET /api/v1/user/{id}` | own profile or manager | Read a user |
| `PUT`, `DELETE /api/v1/user/{id}` | `MANAGE_USERS` | Edit, delete |
| `POST /api/v1/user/import-from-plex` | `MANAGE_USERS` | Body `{plexIds: [...]}` (up to 500). Answers `{createdUsers, refreshedUsers}`. The chosen friends with access to the server are created; every friend who is already a user (by Plex id or email) is refreshed (email, Plex username, avatar). An empty `plexIds` imports nobody and only refreshes (the dialog's **Sync**) |
| `POST /api/v1/user/import-from-jellyfin` | `MANAGE_USERS` | Import media-server users, body `{jellyfinUserIds: [...]}` (1 to 500) |
| `GET`, `POST /api/v1/user/{id}/settings/main` | own profile or manager | Username, email, locale, regions, original language, watchlist-sync flags. Also `movieQuotaLimit`, `movieQuotaDays`, `tvQuotaLimit`, `tvQuotaDays` (the override; null means none; written only by someone who manages users, for a user who does not) and read-only `globalMovieQuotaLimit`, `globalMovieQuotaDays`, `globalTvQuotaLimit`, `globalTvQuotaDays` |
| `GET /api/v1/user/{id}/quota` | the user, or `MANAGE_USERS` and `MANAGE_REQUESTS` | `{movie, tv}`, each `{days, limit, used, remaining, restricted}`. 403 `You do not have permission to view this user's request limits.`; 404 `User not found.` A user who may manage users has no limit. Declined requests and requests made with `ignoreQuota` do not count; a series counts seasons |
| `GET`, `POST /api/v1/user/{id}/settings/password` | own profile or manager | Password status, change password |
| `GET`, `POST /api/v1/user/{id}/settings/notifications` | own profile or manager | Per-user notification details (Discord user IDs, Pushbullet, Pushover). Tokens are returned masked. Nothing is delivered yet |
| `GET`, `POST /api/v1/user/{id}/settings/permissions` | `MANAGE_USERS` | Read, change a user's [permissions](permissions.md) |
| `POST /api/v1/user/{id}/settings/linked-accounts/jellyfin` | the person themselves | Link a Jellyfin or Emby account: `{username, password}` (checked by the media server, not kept). 409 when an account is already linked; 422 `ALREADY_LINKED` when another user holds it (#504) |
| `POST /api/v1/user/{id}/settings/linked-accounts/plex`, `.../plex/pin`, `.../plex/pin/{handle}/check` | the person themselves | Link a Plex account by token, or by the plex.tv window (PIN) flow; the token stays on the server. Same refusals |
| `DELETE /api/v1/user/{id}/settings/linked-accounts/{provider}` | own profile or manager | Unlink `plex` or `jellyfin`; the user becomes a local user. Refused for the owner and for a user with no local password |

The rules these routes enforce (owner protection, local-user creation, import, password and permission changes) are
in section 7 of the [feature design](../features/auth-and-first-run.md). A taken email on `settings/main` answers
400 `INVALID_EMAIL`.

## Discover and metadata

All of these need a signed-in user, and the two noted below need one more permission. Page numbers (`page`) must be 1 to 500; anything else becomes 1. TMDB is asked
in the caller's language and region: the user's setting, else the global one, else `en` and `US` (see [configuration](configuration.md#application-settings-built)). Invalid filter values are dropped without an error. Cache lifetimes are in the
[data model](data-model.md#redis).

Errors from TMDB: 404 `<thing> not found.` when TMDB has no such item, 503 `TMDB is not configured.` when there is no
key at all, and 502 `Unable to retrieve <thing>.` for anything else, including a path the allow-list refuses. A
non-numeric, zero or non-canonical `{id}` (for example `007`) on a title, genre, studio, network, request, issue, watchlist or media route is a 404 `not found` (`Genre not found.`, `Studio not found.`, `Network not found.`, `Language not found.` on the discover routes).

| Method and path | Purpose |
|---|---|
| `GET /api/v1/discover/movies`, `/discover/tv` | Filtered, sorted list (parameters below) |
| `GET /api/v1/discover/{movies\|tv}/upcoming` | The same list from today onwards (release date for movies, first air date for series) |
| `GET /api/v1/discover/{movies\|tv}/genre/{id}` | List for a genre; adds `genre`. Unknown genre: 404 `Genre not found.` |
| `GET /api/v1/discover/movies/studio/{id}` | List for a studio; adds `studio` |
| `GET /api/v1/discover/tv/network/{id}` | List for a network; adds `network` |
| `GET /api/v1/discover/{movies\|tv}/language/{lang}` | List for an original language; adds `language`. Unknown code: 404 `Language not found.` |
| `GET /api/v1/discover/trending` | `mediaType` `movie` or `tv` (otherwise all), `timeWindow` `week` (otherwise `day`), `page` |
| `GET /api/v1/discover/preferences` | The caller's resolved `{locale, discoverRegion, streamingRegion}` (profile, else the global setting, else `en` and `US`) |
| `GET /api/v1/discover/genreslider/{kind}` | `kind` `movie` or `tv`. Each genre with backdrop pictures, sorted by name |
| `GET /api/v1/search` | sign-in | `?query=&page=` (page 1 to 500). TMDB multi search in the caller's language, adult titles off, in Seerr's result shape with `mediaInfo` (library, request and blocklist state) like the discover lists. An empty query, or a TMDB failure, answers an empty list, as Seerr. The providers are `tmdb:<id>` (a movie, a series and a person with that id), `imdb:tt...` or `imdb:nm...` and `tvdb:<id>` (through TMDB find, with the media type set) and `year:2021 words` (movies and series of that year) |
| `GET /api/v1/regions` | sign-in | All countries `[{iso_3166_1, english_name}]` from TMDB, for the Discover Region lists |
| `GET /api/v1/discover/recentlyadded` | `RECENT_VIEW` (403 `You do not have permission to view recently added titles.`). The 20 most recently scanned titles that have a TMDB id. No paging |
| `GET /api/v1/user/{id}/watchlist` | own, or `MANAGE_USERS` or `WATCHLIST_VIEW` | A person's watchlist as result cards, 20 a page (#75). 403 for a stranger without either permission; 404 for an unknown user |
| `GET /api/v1/discover/watchlist` | `WATCHLIST_VIEW` (403 `You do not have permission to view the watchlist.`). The caller's own watchlist, newest first, 20 a page |
| `GET /api/v1/genres/{kind}` | `[{id, name}]` |
| `GET /api/v1/languages` | `[{iso_639_1, english_name, name}]` |
| `GET /api/v1/search/keyword`, `/search/company` | `?query=` (up to 100 characters; empty or longer gives `[]`) returns at most 20 `{id, name}`; `?ids=1,2,3` (digits, at most 20) looks them up |
| `GET /api/v1/watchproviders/regions` | `[{iso_3166_1, english_name}]` |
| `GET /api/v1/watchproviders/{movies\|tv}` | `?watchRegion=XX` (default: the caller's streaming region) returns `[{id, name, logoPath}]` |

Discover list parameters (movies and series): `sortBy` (a fixed list, default `popularity.desc`), release or first-air
date range (`primaryReleaseDateGte`/`Lte`, `firstAirDateGte`/`Lte`, `YYYY-MM-DD`; one bound alone gets the other
filled in), `genre`, `studio` (movies), `network` (series), `keywords`, `excludeKeywords`, `status` (series, `|`
separated), `language` (original language, not `all`), `withRuntimeGte`/`Lte`, `voteAverageGte`/`Lte`,
`voteCountGte`/`Lte`, `watchRegion` with `watchProviders` (`|` separated; both needed), `certification` with
`certificationCountry`. Adult titles are always excluded. The reply is
`{page, totalPages, totalResults, results}`, plus `keywords` when `keywords` was used. A result card carries `id`,
`mediaType` and the TMDB fields, and `mediaInfo` when the title has a status (see the
[feature design](../features/discover-and-requests.md#42-the-status-shown-on-a-title-mediainfostatus)).

## Titles and ratings

Signed-in users only.

| Method and path | Purpose |
|---|---|
| `GET /api/v1/movie/{id}`, `/tv/{id}` | Title detail (cast, crew, videos, keywords, certifications, streaming services, external ids), `mediaInfo`, `onUserWatchlist`, and the `locale`, `discoverRegion` and `streamingRegion` used |
| `GET /api/v1/tv/{id}/season/{n}` | One season with its episodes. `n` is 0 to 999 |
| `GET /api/v1/{movie\|tv}/{id}/recommendations`, `/similar` | Same envelope as a discover list, `?page=` |
| `GET /api/v1/person/{id}`, `/person/{id}/combined_credits` | A person, and `{cast, crew}` as cards (adult entries removed) |
| `GET /api/v1/collection/{id}` | `{id, name, overview, posterPath, backdropPath, parts}`, parts sorted by release date |
| `GET /api/v1/movie/{id}/ratingscombined` | `{rt?, imdb?}`. Neither found: 404 `No ratings found.` |
| `GET /api/v1/tv/{id}/ratings` | Rotten Tomatoes only. None found: 404 `Rotten Tomatoes ratings not found.` |

## Requests, issues, watchlist and blocklist

All need a signed-in user, plus what the table says. `take` is 1 to 100 (default 10; blocklist 25), `skip` defaults to 0.

| Method and path | Needs | Purpose |
|---|---|---|
| `POST /api/v1/request` | `REQUEST`, or `REQUEST_MOVIE` / `REQUEST_TV` | Body `{mediaType, mediaId, seasons?, tvdbId?}`; `seasons` is `"all"` or a list (series only). Answers 201. `profileId` (a quality profile of that kind) and `ignoreQuota` are also accepted: the profile only from someone with `REQUEST_ADVANCED` or `MANAGE_REQUESTS`, and `ignoreQuota` only from `MANAGE_REQUESTS`, else 403; with no `profileId` the kind's default profile is used. 403 `Movie Quota exceeded.` or `Series Quota exceeded.` 400 `Invalid media type or id.`, `4K requests are not supported.`, `Invalid seasons.`, `No seasons selected.`; 403; 404 unknown title; 409 `This title is already available.` or `Request for this media already exists.`; 412 `This title is blocklisted.` |
| `GET /api/v1/request` | sign-in | List. `filter` (`all`, `pending`, `approved`, `processing`, `unavailable`, `available`, `completed`, `failed`, `deleted`; anything else is `all`, which includes declined requests; meanings in the [feature design](../features/discover-and-requests.md#5-rules)), `mediaType`, `sort` (`added` by creation, `modified`; anything else by id), `sortDirection` (`asc`, otherwise newest first), `take`, `skip`, `requestedBy` (only for `MANAGE_REQUESTS` or `REQUEST_VIEW`; for anyone else a value other than themselves is 403 `You do not have permission to view this user's requests.`). Reply `{pageInfo, results, serviceErrors: {radarr: [], sonarr: []}}`; `serviceErrors` is always empty. A result carries `isAutoRequest: false` and a `media` block (with `mediaUrl` when the title is in the library) |
| `GET /api/v1/request/count` | sign-in | `{total, movie, tv, pending, approved, declined, processing, available, completed}`. `processing` is approved requests whose title is not available; `available` is completed requests whose title is available. A request's `media.downloadStatus` lists what is downloading for the title. Own requests unless the caller can view all |
| `GET /api/v1/request/{id}` | owner, `MANAGE_REQUESTS` or `REQUEST_VIEW` | One request. 404 `Request not found.` |
| `PUT /api/v1/request/{id}` | `MANAGE_REQUESTS`, or the requester (series; a movie also needs `REQUEST_ADVANCED`) | Edit a **pending** request. Body `{seasons?, userId?, profileId?}` (`profileId` needs `REQUEST_ADVANCED` or `MANAGE_REQUESTS`, else 403). Series: replaces the seasons (400 `Missing seasons. If you want to cancel a series request, use the DELETE method.`, 400 `Invalid seasons.`); if every chosen season is already taken the answer is **202** `{"error":"No seasons available to request"}` and nothing changes. `userId` moves the request, and needs `MANAGE_USERS` or `MANAGE_REQUESTS` (403 `You do not have permission to modify the request user.`, 404 `User not found.`). 403 `You do not have permission to modify this request.`; 409 `Only pending requests can be modified.`. Never changes the status. Reply 200 with the request |
| `POST /api/v1/request/{id}/approve`, `/decline` | `MANAGE_REQUESTS` | Set status 2 or 3. 409 `Only pending requests can be approved or declined.` |
| `POST /api/v1/request/{id}/retry` | `MANAGE_REQUESTS` | Set a **failed** request back to approved. 409 `Only failed requests can be retried.` Contacts nothing |
| `DELETE /api/v1/request/{id}` | `MANAGE_REQUESTS`, or the requester while pending | 204. Refused with **401** `You do not have permission to delete this request.` (not 403, as in Seerr). 404 `Request not found.` is checked first |
| `GET /api/v1/qualityprofile` | `MANAGE_SETTINGS`, `MANAGE_REQUESTS` or `REQUEST_ADVANCED` | `?mediaType=movie\|tv`. `[{id, mediaType, name, isDefault, upgradeAllowed, cutoff, items}]`; `items` is the ordered list of qualities and groups as Radarr and Sonarr keep it (a profile made before #481 reads as the stock Any) |
| `POST /api/v1/qualityprofile`, `PUT /api/v1/qualityprofile/{id}`, `DELETE /api/v1/qualityprofile/{id}`, `POST /api/v1/qualityprofile/{id}/default` | `MANAGE_SETTINGS` | Add `{mediaType, name, upgradeAllowed?, cutoff?, items?}` (name 1 to 100 characters; no items means the stock Any selection), change `{name, upgradeAllowed?, cutoff?, items?}` (400 with a message when the rules break: every quality exactly once; a group needs a unique name, its own id from 1000 and at least two qualities; at least one allowed quality; the cutoff an allowed item; #481), delete, make the default of its kind. The first profile of a kind becomes its default; deleting the default hands it to another; requests that named a deleted profile lose it. Requests carry `profileId` and `profileName` |
| `POST /api/v1/issue` | `CREATE_ISSUES` or `MANAGE_ISSUES` | Body `{issueType, message, mediaId, mediaType?, problemSeason?, problemEpisode?}`. 400 `Invalid issue.`; 404 `Media does not exist.` when there is no record of the title; 409 when the title is only requested or pending (it must be Available; a partly available series counts) (#76). Answers 201 |
| `GET /api/v1/issue`, `/issue/count` | `MANAGE_ISSUES`, `VIEW_ISSUES` or `CREATE_ISSUES` | List (`filter` `open` or `resolved`, `sort`, `createdBy` only for `MANAGE_ISSUES` / `VIEW_ISSUES`); counts `{total, video, audio, subtitles, others, open, closed}` |
| `GET /api/v1/issue/{id}` | creator, `MANAGE_ISSUES` or `VIEW_ISSUES` | One issue with its comments |
| `POST /api/v1/issue/{id}/comment` | creator or `MANAGE_ISSUES` | Body `{message}`. 400 `Invalid comment.` |
| `POST /api/v1/issue/{id}/{open\|resolved}` | creator or `MANAGE_ISSUES` | Change status. Anything else: 400 `You must provide a valid status.` |
| `DELETE /api/v1/issue/{id}` | creator or `MANAGE_ISSUES` | 204; comments go with it |
| `POST /api/v1/watchlist` | sign-in | Body `{tmdbId, mediaType, title}`. 201; 409 `This item is already on the watchlist.` |
| `DELETE /api/v1/watchlist/{tmdbId}` | sign-in | `?mediaType=` optional (omitted: both kinds). 204; 404 `Watchlist item not found.` |
| `GET /api/v1/blocklist` | `MANAGE_BLOCKLIST` or `VIEW_BLOCKLIST` | `take`, `skip`, `search` (title). Reply `{pageInfo, results}` |
| `POST /api/v1/blocklist` | `MANAGE_BLOCKLIST` | Body `{tmdbId, mediaType, title}`. 201 with no body; 412 `Item already blocklisted.` |
| `DELETE /api/v1/blocklist/{tmdbId}` | `MANAGE_BLOCKLIST` | `?mediaType=` required. 204; 404 `Blocklist item not found.` |
| `DELETE /api/v1/media/{tmdbId}` | `MANAGE_REQUESTS` | Clear data. `?mediaType=` required (400 `Invalid or missing mediaType query parameter.`). 204 |
| `POST /api/v1/media/{tmdbId}/available` | `MANAGE_REQUESTS` | Mark available. `?mediaType=` required; optional body `{seasons: [n]}`. Reply `{tmdbId, mediaType, status: 5, seasons, mediaInfo}` |

What the rules mean (statuses, who may see or change what, what "clear data" deletes) is in the
[feature design](../features/discover-and-requests.md#5-rules). A status or permission check on `{id}` routes is
made after the id is checked, so an unknown id is 404 and a known id you may not see is 403.

## Folders and the Movies library

Errors are `{"error": "<message>"}`. Folder and mount routes need `MANAGE_SETTINGS`. Details: [feature design](../features/folders-and-movies.md).

| Method and path | Needs | Purpose |
|---|---|---|
| `GET /api/v1/rootfolder` | `MANAGE_SETTINGS` | Root folders, `?mediaType=` (`movie`, `tv`, `music`, `other`; else 400). Each `{id, path, mediaType, label, freeSpace, totalSpace, accessible, empty}`; `empty` is true when the folder opens but has no entries |
| `POST /api/v1/rootfolder` | `MANAGE_SETTINGS` | Body `{path, mediaType, label}`. 201. 400 for a bad kind, label (100 characters, no control characters), a path outside `/data` or `/data` itself, a path that is not a folder, or one that resolves outside `/data`; 409 if already a root or nested in or containing another root |
| `PUT /api/v1/rootfolder/{id}` | `MANAGE_SETTINGS` | Body `{mediaType, label}`. 404 `Root folder not found.`; 409 `Library items still use this folder, so its type cannot change.` |
| `DELETE /api/v1/rootfolder/{id}` | `MANAGE_SETTINGS` | 204. 409 `Library items still use this folder. Remove or move them first.` |
| `GET /api/v1/filesystem?path=` | `MANAGE_SETTINGS` | Sub-folder names below `/data` (empty path is `/data`), `{path, parent, directories}`. 400 for `..`, a path outside `/data` or a symlink that leaves it |
| `GET /api/v1/settings/externalmounts` | `MANAGE_SETTINGS` | Mapped host folders `{id, name, hostPath, mediaType, containerPath, rootFolderId, accessible, empty, freeSpace, totalSpace, createdAt}` |
| `GET /api/v1/settings/externalmounts/status` | `MANAGE_SETTINGS` | `{available, reason, hostDir, mounts, bootId}`; `reason` says what is missing when `available` is false. `bootId` is random for each start of the app, so it changes when the app restarts |
| `GET /api/v1/settings/externalmounts/browse?path=` | `MANAGE_SETTINGS` | Folder names below the host's `/mnt` and `/srv` only, read through `/hostfs`. 400 for any other path, when `/hostfs` is not mounted, or for a symlink that leaves it |
| `POST /api/v1/settings/externalmounts` | `MANAGE_SETTINGS` | Body `{name, hostPath, mediaType}`. Creates the mount and a root folder `/data/<name>`, rewrites the override file and restarts the app. 201 `{..., applied, message, bootId}`. 400 name or host path; 409 name or host path already used, or overlaps a root folder; 503 when Docker access is unavailable (checked first); 500 if the override cannot be written (rolled back). If only the restart fails, still 201 with `applied: false` |
| `PATCH /api/v1/settings/externalmounts/{id}` | `MANAGE_SETTINGS` | Body `{hostPath?, mediaType?}`. Restarts only when the host path changes; the 200 reply has the same fields as POST, including `bootId`. 400 `Nothing to change...`; 404; 409; 503 |
| `DELETE /api/v1/settings/externalmounts/{id}` | `MANAGE_SETTINGS` | Removes the mount and its root folder, rewrites the override, restarts. 200 `{applied, message, bootId}`. 409 if library items use it. Host files are not touched |
| `GET /api/v1/library/movies` | sign-in | `page`, `pageSize` (1 to 200, default 50), `filter` (`monitored`, `unmonitored`, `missing`, `downloaded`, `requested`), `q`, `sort` (`title`, `added`, `year`, `size`, `release`), `dir`. Reply `{pageInfo, results}`; each movie also has `digitalRelease`, `physicalRelease`, `rating`, `popularity`, `originalTitle` (the last three empty until the movie is refreshed after migration 0023), `qualityProfileId` and `qualityProfileName` (null when none). The Movies page asks for 200 at a time and filters and sorts in the browser |
| `GET /api/v1/library/movies/{id}` | sign-in | One movie with `files` and `requests`. 404 `Movie not found.` |
| `GET /api/v1/library/movies/lookup?tmdbId=` | sign-in | `{id, tmdbId}`. 400 `tmdbId is required.`; 404 |
| `GET /api/v1/library/movies/refresh/status` | sign-in | `{running, total, done, errors, startedAt, finishedAt}` (in memory, lost on restart) |
| `POST /api/v1/library/movies/refresh` | `MANAGE_SETTINGS` | Add pending request movies, then refresh and rescan every movie in the background (4 at a time, 6 hours at most). 202 |
| `GET /api/v1/library/movies/{id}/rename` | sign-in | Preview Rename: `{items: [{fileId, from, to, status, extras: [{from, to, status}]}], folder}`; `extras` are the subtitle files that go with the video (#333); `folder` is `null` or `{from, to, status}`. 404 `Movie not found.`; 409 when the movie has no folder or its folder is missing, outside a root folder, or is the root folder. See [Folders and Movies](../features/folders-and-movies.md#4-the-movies-library) |
| `POST /api/v1/library/movies/{id}/rename` | `MANAGE_SETTINGS` | Body `{fileIds, renameFolder}` (400 when nothing is chosen or over 500 files). Renames the ticked files and, if asked, the folder, after working the names out again; never overwrites. `{renamed, extrasRenamed, extrasNotRenamed, folder, results: [{fileId, status}]}` (`extrasNotRenamed` names subtitle files that kept their old name) |
| `POST /api/v1/library/movies/{id}/refresh` | `MANAGE_SETTINGS` | Refresh one movie's metadata (not cached) and rescan it. 200 |
| `PUT /api/v1/library/movies/{id}` | `MANAGE_SETTINGS` | Body `{monitored?, rootFolderId?, path?, moveFiles?, qualityProfileId?, minimumAvailability?, tags?}` (`qualityProfileId` null clears it; `minimumAvailability` is `announced`, `inCinemas` or `released`, anything else is 400; `tags` are lower-cased, sorted and de-duplicated). 400 not a movie root, or path not inside it; 409 `Another movie already uses this path.`. An empty `path` clears it. Rescans after a change. `moveFiles` (boolean) moves the folder to the new root folder or path first ([Move Files](../features/folders-and-movies.md#4a-move-files-101)): 409 for a move that is refused, including one to another file system. |
| `DELETE /api/v1/library/movies/{id}?deleteFiles=` | `MANAGE_SETTINGS` | 204. With `deleteFiles=true` the movie's folder is **deleted from disk** if it is strictly inside a movie root and no other movie is in it (409 `Another movie lives inside this folder.`) |
| `GET /api/v1/libraryimport/folders` | sign-in | Movie root folders `{id, path, label, accessible, freeSpace, unmappedFolders}`; `freeSpace` is -1 when unknown |
| `GET /api/v1/libraryimport/folders/{id}/movies` | `MANAGE_SETTINGS` | With `lookup=false` (what the page uses): every unmapped folder at once, `{total, results: [{folderName, path, parsed}]}`, no paging, no file scan, no TMDB call. Without it (older mode, unused by the page): `page`, `pageSize` (1 to 100, default 25), each folder scanned and matched, with `quality`, `size`, `candidates`, `selected` and `lookupFailed`. `language` (such as `fr`, `de-DE`; anything else means `en`) sets the TMDB language of searches and IMDb look-ups, not of a TMDB-id match. Changes nothing |
| `GET /api/v1/libraryimport/folders/{id}/lookup?name=&language=` | `MANAGE_SETTINGS` | One folder: its `quality`, `size`, `fileCount`, up to five `candidates` and `selected`. 400 unless `name` is one folder name (no `/`, `\`, `.` or `..`); 404 `Root folder not found.` or `The folder does not exist.`; 502 `TMDB could not be reached.`. `language` sets the language of searches and of a match by TMDB id in the folder name. Does not check that the folder is unmapped |
| `GET /api/v1/libraryimport/lookup?term=&language=` | `MANAGE_SETTINGS` | The Library Import search box. `term` is a title with an optional year, an IMDb id (`tt0133093`) or `tmdb:<id>`; 1 to 200 characters (400 otherwise). Returns up to five `candidates` `[{tmdbId, title, year, posterPath, overview, inLibrary}]`; 502 `TMDB could not be reached.` |
| `POST /api/v1/libraryimport/movies` | `MANAGE_SETTINGS` | Body `[{path, tmdbId, monitor?, monitored?, qualityProfileId?}]`, 1 to 200. `monitor` is `movieOnly` (default), `movieAndCollection` or `none`; anything else gives that item a 400 "That is not a monitoring option."; `monitored: false` still means `none`, and `monitor` wins when both are sent; see [Movies, section 5](../features/folders-and-movies.md#5-library-import). Body limit 1 MiB. Always 200 with a `status` per item (201, 400, 404, 409, 500, 502). Reads and writes the database only. If the movie is already in the library **without a folder** (it came from a request), it is given this folder, its root and the chosen monitor choice, and the folder is scanned: 201 with that movie's id. If it already has a folder: 409 `This movie is already in the library at <path>.`; if another movie uses the folder: 409 `Another movie already uses this folder.` |

## The Series library

Reading needs sign-in, writing `MANAGE_SETTINGS`. Errors are `{"error": "<message>"}`. A non-numeric or zero id in a path is 404 `not found`. Details: [feature design](../features/series-library.md).

| Method and path | Needs | Purpose |
|---|---|---|
| `GET /api/v1/library/series` | sign-in | Series by sort title. Without `limit` it returns every series; `limit` (1 to 5000, else 400 `limit must be between 1 and 5000.`) and `offset` (0 or more) page it. First adds approved or completed TV requests (up to 8). `{results: [series], total}`; `total` is the number of series in the library. `status` is `continuing`, `ended` or `upcoming` |
| `GET /api/v1/library/series/lookup?tmdbId=` | sign-in | `{id, tmdbId}`. 400 `tmdbId is required.`; 404 `Series not found.` |
| `GET /api/v1/library/series/refresh/status` | sign-in | `{running, total, done, errors, startedAt, finishedAt}` (in memory) |
| `POST /api/v1/library/series/refresh` | `MANAGE_SETTINGS` | Refresh and rescan every series in the background (3 at a time, 6 hours at most). 202; if one is running, returns its state |
| `PUT /api/v1/library/series/editor` | `MANAGE_SETTINGS` | Bulk edit. Body `{seriesIds, applyTags?, ...edit fields}`, 1 to 2000 ids (else 400 `Choose between 1 and 2000 series.`). `applyTags` is `add`, `remove` or `replace` (default). The whole request is checked first: if any part is bad, nothing changes. A root that does not fit (`N of the series have a folder outside that root folder. Nothing was changed.`) is also a 400. With `moveFiles` and a `rootFolderId` each folder is moved in turn and keeping its name (not all-or-nothing, see [Move Files](../features/folders-and-movies.md#4a-move-files-101)). 200 `{updated}` is the number of series really changed (unknown ids are skipped) |
| `POST /api/v1/library/series/editor/delete` | `MANAGE_SETTINGS` | Body `{seriesIds, deleteFiles}`, 1 to 2000 ids. 200 `{removed, errors}`; one refusal does not stop the rest |
| `GET /api/v1/library/series/{id}` | sign-in | One series with `files`, `seasons` and `episodes`. 404 `Series not found.` |
| `GET /api/v1/library/series/{id}/episode-orders` | sign-in | `{orders: [{id, name, type, seasons, episodes}], unavailable}`: `aired` first, then the series' TMDB episode groups. 404 `Series not found.`. If TMDB cannot be reached, only `aired` is listed and `unavailable` is true |
| `PUT /api/v1/library/series/{id}` | `MANAGE_SETTINGS` | Body, all optional: `qualityProfileId` (null clears it), `monitored`, `monitorNewSeasons` (`all`, `none`), `seasonFolder`, `seriesType` (`standard`, `daily`, `anime`), `language`, `episodeOrder` (`aired` or `group:<TMDB group id>`; 400 for anything else, 502 when the group cannot be read from TMDB and the old order stays; a change renumbers the seasons and episodes and rescans, see [Series, section 4a](../features/series-library.md#4a-episode-order-86)), `moveFiles`, `rootFolderId`, `path`, `tags`. 400 for a bad value, a root that is not a series root, a path not inside a series root; 400 `The series' folder is not inside that root folder. Give a path inside it too.` when only the root changes and the current folder would be outside it; 409 `Another series already uses this path.`. Rescans after a root or path change. `moveFiles` (boolean) moves the folder to the new root folder or path first ([Move Files](../features/folders-and-movies.md#4a-move-files-101)): 409 for a move that is refused, including one to another file system.. Only a real change of `monitored` touches episodes: `false` unmonitors every episode and season, `true` re-monitors every season and episode except Specials |
| `DELETE /api/v1/library/series/{id}?deleteFiles=true` | `MANAGE_SETTINGS` | 204. With `deleteFiles=true` the series folder is **deleted from disk** if it is strictly inside a series root and holds no other series (409 `Another series lives inside this folder.`). 400 if the folder is not inside a series root, and then nothing is deleted. The series is remembered as dismissed so a request does not bring it back until the request is updated later |
| `POST /api/v1/library/series/{id}/refresh` | `MANAGE_SETTINGS` | Re-read TMDB (uncached) and rescan. 200. 500 if the scan fails; 502 if TMDB fails |
| `GET /api/v1/library/series/{id}/rename` | sign-in | Preview Rename: `{items: [{fileId, seasonNumber, episodeNumbers, from, to, status, extras: [{from, to, status}]}]}` for the files whose name would change (`extras`: subtitle files renamed with the video, #333) (`status` `rename`, `exists`, `conflict`, `missing`). 404 `Series not found.`; 409 when the series has no folder or its folder is missing or outside a root folder. See the [feature design](../features/series-library.md#5a-renaming-files-preview-rename) |
| `POST /api/v1/library/series/{id}/rename` | `MANAGE_SETTINGS` | Body `{fileIds}`, 1 to 5000 (400 otherwise). Renames the ticked files after working the names out again; never overwrites. `{renamed, extrasRenamed, extrasNotRenamed, results: [{fileId, status}]}` |
| `POST /api/v1/library/series/{id}/files/delete` | `MANAGE_SETTINGS` | Manage Episodes' Delete (#255): body `{fileIds}`, 1 to 5000 (400 otherwise). Removes those episode files from disk (regular files inside the series folder only, never through a link) and from the library; the episodes stay and show Missing. `{results: [{fileId, status}], deleted}`. 404 unknown series, 409 no folder or the folder is gone or outside a root |
| `GET /api/v1/library/series` (`alternateTitles`) | sign-in | Every series also carries `alternateTitles`, its other names from TMDB (empty until the series is added or refreshed after migration 0021); the Series page search reads them |
| `PUT /api/v1/library/series/{id}/monitoring` | `MANAGE_SETTINGS` | Body `{monitor}`: `all`, `future`, `missing`, `existing`, `recent`, `pilot`, `firstSeason`, `lastSeason`, `monitorSpecials`, `unmonitorSpecials`, `none`, `noChange`. 400 `That is not a monitoring option.` |
| `PUT /api/v1/library/series/{id}/episodes/monitor` | `MANAGE_SETTINGS` | Body `{episodeIds, monitored}`, at least one (400 `Choose at least one episode.`). Season flags follow their episodes |
| `PUT /api/v1/library/series/{id}/seasons/{season}/monitor` | `MANAGE_SETTINGS` | Body `{monitored}`. Season 0 (Specials) up to 999 are accepted; anything else is 404. A season the series does not have gives 404 `Season not found.` Monitoring a season also monitors the series |
| `GET /api/v1/libraryimport/series/folders` | sign-in | TV root folders `{id, path, label, mediaType, accessible, freeSpace, unmappedFolders}` |
| `GET /api/v1/libraryimport/series/folders/{id}/series` | `MANAGE_SETTINGS` | Every unmapped folder `{total, results: [{folderName, path, parsed}]}`, no paging, no TMDB. 404 `Root folder not found.`; 502 `The root folder cannot be read.` |
| `GET /api/v1/libraryimport/series/folders/{id}/lookup?name=&language=` | `MANAGE_SETTINGS` | One folder's `quality`, `size`, `fileCount`, `seasonCount`, up to five TMDB `candidates` and `selected`. 400 unless `name` is a single folder name; 404; 502 `TMDB could not be reached.` |
| `GET /api/v1/libraryimport/series/lookup?term=&language=` | `MANAGE_SETTINGS` | Search box: a title and year, `tt...` or `tmdb:<id>`; 1 to 200 characters. Array of candidates |
| `POST /api/v1/libraryimport/series` | `MANAGE_SETTINGS` | Body `[{path, tmdbId, monitor, seasonFolder, seriesType, language, qualityProfileId?}]`, 1 to 25. Always 200 with a `status` per item: 201 (with `id`), 400 (no TMDB id, bad monitor, series type, language, folder not in a series root or unreadable), 404, 409 (folder or series already in the library, with the path), 502, 500. `noChange` is refused here. A requested series with no folder is given the folder. Reads and writes the database only |

## The Music library

Reading needs sign-in, writing `MANAGE_SETTINGS`. Errors are `{"error": "<message>"}`. A non-numeric or zero id in a path is 404 `not found`. JSON bodies are limited to 16 KB (1 MiB for the import). Details: [feature design](../features/music-library.md).

| Method and path | Needs | Purpose |
|---|---|---|
| `GET /api/v1/library/artists` | sign-in | Every artist by sort name, no paging. `{results: [artist]}` with counts (`albumCount`, `trackCount`, `trackFileCount`, `sizeOnDisk`...), `coverMbid`, `quality`, `nextAlbum`, `lastAlbum` |
| `GET /api/v1/library/artists/lookup?mbid=` | sign-in | `{id, mbid}` from the database only. 400 `mbid is required.`; 404 `Artist not found.` |
| `GET /api/v1/library/artists/refresh/status` | sign-in | `{running, total, done, errors, startedAt, finishedAt}` (in memory) |
| `POST /api/v1/library/artists/refresh` | `MANAGE_SETTINGS` | Refresh and rescan every artist one after another in the background (6 hours at most). 202; if one is running, returns its state |
| `PUT /api/v1/library/artists/editor` | `MANAGE_SETTINGS` | Bulk edit: `{artistIds, monitored?, monitorNewAlbums?, rootFolderId?, tags?, applyTags?}`. 1 to 2000 ids (400 `Choose between 1 and 2000 artists.`). `applyTags` is `add`, `remove` or `replace`. The whole request is checked first, so a bad one changes nothing: 400 for a bad `monitorNewAlbums`, a root that is not a music root, or `N of the artists have a folder outside that root folder. Nothing was changed.`. With `moveFiles` and a `rootFolderId` each folder is moved in turn and keeping its name (not all-or-nothing, see [Move Files](../features/folders-and-movies.md#4a-move-files-101)). 200 `{updated}` is the number of artists really changed (unknown ids are skipped) |
| `PUT /api/v1/library/artists/editor/monitoring` | `MANAGE_SETTINGS` | Artist Monitoring for many artists in one request: `{artistIds, monitor}` (1 to 2000 ids; `monitor` is `noChange` or one of the Monitor options, else 400 `That is not a monitoring option.`). 200 `{updated}` counts the artists whose albums were changed (0 for `noChange`; unknown ids are skipped) |
| `POST /api/v1/library/artists/editor/delete` | `MANAGE_SETTINGS` | `{artistIds, deleteFiles}`, 1 to 2000 ids. 200 `{removed, errors}` |
| `GET /api/v1/library/artists/{id}` | sign-in | One artist with `albums`. 404 `Artist not found.` |
| `PUT /api/v1/library/artists/{id}` | `MANAGE_SETTINGS` | `{monitored?, monitorNewAlbums?, rootFolderId?, path?, moveFiles?, tags?}`. 400 for a bad value, a root that is not a music root, or a path not inside a music root; 400 `The artist's folder is not inside that root folder. Give a path inside it too.` when only the root changes and the current folder would be outside it; 409 `Another artist already uses this path.`. `monitored: false` unmonitors every album. Rescans after a root or path change. `moveFiles` (boolean) moves the folder to the new root folder or path first ([Move Files](../features/folders-and-movies.md#4a-move-files-101)): 409 for a move that is refused, including one to another file system. |
| `DELETE /api/v1/library/artists/{id}?deleteFiles=true` | `MANAGE_SETTINGS` | 204. With `deleteFiles=true` the artist folder is **deleted from disk** if strictly inside a music root and no other artist is in it and it is not inside another artist's folder (409 `Another artist lives inside this folder.`). 400 if outside a music root, and then nothing is deleted |
| `GET /api/v1/library/artists/{id}/rename` | sign-in | Preview Rename: `{items: [{fileId, album, from, to, status}]}` (`status` `rename`, `exists`, `conflict`, `missing`, `unknown`). 404 `Artist not found.`; 409 when the artist has no folder or its folder is missing or outside a root folder. See [Music library](../features/music-library.md#6a-renaming-files-preview-rename) |
| `POST /api/v1/library/artists/{id}/rename` | `MANAGE_SETTINGS` | Body `{fileIds}`, 1 to 5000 (400 otherwise). Renames the ticked files after working the names out again; never overwrites. `{renamed, results: [{fileId, status}]}` |
| `POST /api/v1/library/artists/{id}/refresh` | `MANAGE_SETTINGS` | Re-read MusicBrainz (uncached) and rescan. 500 if the scan fails; 502 if MusicBrainz fails (the scan has still run). An album MusicBrainz no longer lists is removed only if it has no files, and an answer with no albums removes none |
| `PUT /api/v1/library/artists/{id}/monitoring` | `MANAGE_SETTINGS` | `{monitor}`: `all`, `future`, `missing`, `existing`, `latest`, `first`, `none`, `noChange`. 400 `That is not a monitoring option.` |
| `PUT /api/v1/library/artists/{id}/albums/monitor` | `MANAGE_SETTINGS` | `{albumIds, monitored}`. 400 `Choose at least one album.`; other artists' ids are ignored. Monitoring also monitors the artist |
| `GET /api/v1/library/albums/{id}` | sign-in | One album with tracks, files and the previous and next album. **For a caller with `MANAGE_SETTINGS` it reads the tracklist from MusicBrainz and saves it the first time**; anyone else gets what is stored. If MusicBrainz fails the answer is still 200 with `tracksFetched: false` |
| `PUT /api/v1/library/albums/{id}/monitor` | `MANAGE_SETTINGS` | `{monitored}`. Returns the album as stored (it does not fetch a tracklist) |
| `GET /api/v1/library/covers/albums/{id}/{size}` | sign-in | An album cover (an image) from disk, `Cache-Control: private, max-age=86400`. `size` is 250 or 500. Never downloads on request: an album that is not in the library, a bad size or a cover not stored is 404 (`Cover not found.` for a bad size, `No cover.` for a missing file) |
| `GET /api/v1/library/covers/artists/{id}/{size}` | sign-in | An artist's cover: the cover of its latest album, as above. 404 `Cover not found.` when the artist has no such album |
| `GET /api/v1/library/cover-proxy/{hash}` | sign-in | The cover of an artist that is not in the library yet (Library Import candidates carry this address as `cover`). `hash` must be one the server issued in the last 24 hours (404 `Cover not found.` otherwise). Looks the cover up when asked, streams the 250 size image and stores nothing; 404 `No cover.` when the artist has none |
| `GET /api/v1/libraryimport/music/folders` | sign-in | Music root folders `{id, path, label, mediaType, accessible, freeSpace, unmappedFolders}` |
| `GET /api/v1/libraryimport/music/folders/{id}/artists` | `MANAGE_SETTINGS` | Every unmapped folder `{total, results: [{folderName, path, parsed: {title, mbid}, duplicateOf?}], looseFiles}` (`looseFiles` counts audio sitting directly in the root; `duplicateOf` names an earlier folder that gives the same artist names); no scan, no MusicBrainz call |
| `GET /api/v1/libraryimport/music/folders/{id}/lookup?name=` | `MANAGE_SETTINGS` | One folder's `quality`, `size`, `fileCount`, `albumCount`, `kind` (`artist`, `library` or `empty`; for the last two `candidates` is empty and `message` says why), `tagged` (`{mbid, name, albums, tagged, read}` or null, from the file tags), up to five `candidates` (each with a `cover` address, see the cover-proxy route, and `fromTags` when only the file tags name it) and `selected` (the tag artist when one is among the candidates, else exact name only), and `problem` (`{kind, status?, message}`) when MusicBrainz failed. 400 unless `name` is one folder name; 404; 502 `MusicBrainz could not be reached.`. There is no `language` parameter |
| `GET /api/v1/libraryimport/music/lookup?term=` | `MANAGE_SETTINGS` | Search box: an artist name, `mbid:<id>` or a bare id; 1 to 200 characters (400 `Enter an artist name or mbid:<id>.`). Each candidate has a `cover` address |
| `POST /api/v1/libraryimport/music` | `MANAGE_SETTINGS` | `[{path, mbid, monitor?, monitorNewAlbums?}]`, 1 to 10. Always 200 with a `status` per item: 201 (with `id`), 400, 404, 409 (folder or artist already in the library, with the path), 502, 500. `noChange` is refused. An artist already in the library without a folder is given the folder |
| `GET /api/v1/libraryimport/music/queue` | `MANAGE_SETTINGS` | The folders waiting to be matched `{results: [...], mbBusy}` (each with its state `matching`, `busy`, `nomatch`, `blocked` or `timeout`, the reason, the attempts and the next try); `mbBusy` is true during the 60-second pause after a MusicBrainz failure |
| `POST /api/v1/libraryimport/music/queue` | `MANAGE_SETTINGS` | Match later: `[{path, monitor?, monitorNewAlbums?}]`, 1 to 500. Answers `{queued, skipped: [{path, reason}]}` |
| `POST /api/v1/libraryimport/music/queue/{id}/retry` | `MANAGE_SETTINGS` | Try this folder again now |
| `DELETE /api/v1/libraryimport/music/queue/{id}` | `MANAGE_SETTINGS` | Remove it from the queue |
| `POST /api/v1/library/artists/{id}/match/retry` | `MANAGE_SETTINGS` | Read the details of an artist made from tags again now (404 when it is not waiting) |

## Naming settings

See the [feature design](../features/naming-settings.md). `{media}` is `series`, `movie` or `music`; anything else is 404 `Unknown media type.`

| Method and path | Needs | Purpose |
|---|---|---|
| `GET /api/v1/settings/naming` | sign-in | `{settings, defaults, colonReplacements, multiEpisodeStyles}`: the saved settings and the defaults of each app (keys `series`, `movie`, `music`) and the allowed values of the two selects. With nothing saved, `settings` equals `defaults` |
| `PUT /api/v1/settings/naming/{media}` | `MANAGE_SETTINGS` | Body: the settings of that app (`rename`, `replaceIllegalCharacters`, `colonReplacement`, and the formats; a field left out keeps its default). Validated; 400 with the first problem (unknown token, unclosed brace, a slash or `..`, a missing token the scan needs, a bad colon or style). 200 with the saved settings |
| `POST /api/v1/settings/naming/{media}/example` | `MANAGE_SETTINGS` | Same body, nothing saved. 200 `{examples: [{label, name}]}`, or 200 `{error}` when the settings do not validate |

## Indexers

See the [feature design](../features/indexers.md). Every route needs `MANAGE_SETTINGS`. Errors are `{"error": "<message>"}`. The API key is never returned (`hasApiKey` says whether one is stored) and neither is a result's download address.

| Method and path | Needs | Purpose |
|---|---|---|
| `GET /api/v1/indexers/definitions` | `MANAGE_SETTINGS` | `{definitions: [{id, name, description?, language?, type?, links, settings: [{name, type, label, default?, options?}]}], problems}`: the installed definitions ordered by name and the settings form each one asks for (types `text`, `password`, `checkbox`, `select`, `info`), and the files in the config folder `definitions` that could not be read |
| `GET /api/v1/indexers` | `MANAGE_SETTINGS` | The list: `[{id, name, protocol, baseUrl, hasApiKey, definitionId?, settings?, secretsSet?, enabled, priority, status, failures, lastError?, lastOk?, disabledUntil?, caps?}]`. `status` is `off`, `paused`, `failing`, `untested` or `ok`; `caps` is `{title, modes, categories}` once known |
| `POST /api/v1/indexers` | `MANAGE_SETTINGS` | Body `{name, protocol, baseUrl, apiKey?, definitionId?, settings?, enabled?, priority?}` (name 1 to 64 characters, `protocol` `torznab` or `newznab`, an http(s) address, priority 1 to 50, default 25). 201 with the indexer. 400 with the first wrong field; 409 `An indexer with that name exists already.`; 503 when the key cannot be stored (no secret key) For `protocol` `cardigann`: `definitionId` is required (400 "Choose a definition.", 400 "That definition is not installed."), `settings` is an object of the definition's settings, `baseUrl` is optional; 503 when settings must be stored and the app has no secret key |
| `PUT /api/v1/indexers/{id}` | `MANAGE_SETTINGS` | Same body. `apiKey` omitted keeps the stored key, `""` removes it; `enabled` and `priority` omitted keep theirs. Changing the address, key or protocol forgets the remembered caps and health. 404 `No such indexer.`; 400, 409, 503 as for POST For a definition-based indexer a secret setting left out of `settings` keeps its stored value, and `GET` only names the secrets that are set (`secretsSet`) |
| `DELETE /api/v1/indexers/{id}` | `MANAGE_SETTINGS` | 204. 404 `No such indexer.` |
| `POST /api/v1/indexers/{id}/test` | `MANAGE_SETTINGS` | Asks the indexer for its caps, always (even when paused), records the health and saves the caps. 200 `{ok: true, indexer}` or 200 `{ok: false, error}`; 404 `No such indexer.` A definition-based indexer is run end to end (address, login, a search; 60 second limit) |
| `GET /api/v1/indexers/search` | `MANAGE_SETTINGS` | Query: `q`, `type` (`search`, `movie`, `tv`, `music`, `book`), `tmdbId`, `imdbId`, `tvdbId`, `season`, `ep`, `year`, `artist`, `album`, `cat` (comma-separated numbers), `limit` (at most 200), `indexer` (one indexer only, tried even when paused). Asks every enabled, not paused indexer at once. 200 `{results: [{title, guid, indexerId, indexer, protocol, size, publishDate, categories, seeders, peers, grabs, infoHash?, magnetUrl?, infoUrl?, freeleech}], indexers: [{id, name, count, millis, error?, skipped?}]}`, at most 500 results. 400 for a bad `type`, `cat`, `indexer` or a search text over 200 characters |

## Downloads

See the [feature design](../features/downloads.md). These routes need `MANAGE_DOWNLOADS` (536870912). Errors are `{"error": "<message>"}`.

| Method and path | Needs | Purpose |
|---|---|---|
| `GET /api/v1/settings/downloaders` | `MANAGE_DOWNLOADS` | The VPN, qBittorrent and category settings **without secrets** (`openvpnPasswordSet`, `wgPrivateKeySet`, `wgPresharedKeySet`, `passwordSet`), and `available: {ok, reason?}` (whether this install can start containers) |
| `PUT /api/v1/settings/downloaders` | `MANAGE_DOWNLOADS` | Save. An empty secret keeps the stored one. Secrets are sealed in the database |
| `GET /api/v1/settings/downloaders/status` | `MANAGE_DOWNLOADS` | `{job, containers}`: the latest action (`action`, `state` running, done or failed, `output`, `error`, times) and the state of gluetun and qBittorrent |
| `POST /api/v1/settings/downloaders/test` | `MANAGE_DOWNLOADS` | Reads the containers and asks qBittorrent; changes nothing. `{ok, vpnUp, reachable, message, version?, apiVersion?, savePath?}` |
| `POST /api/v1/settings/downloaders/categories` | `MANAGE_DOWNLOADS` | Create the missing categories in qBittorrent and correct their save paths |
| `POST /api/v1/settings/downloaders/{start\|stop\|restart\|pull}` | `MANAGE_DOWNLOADS` | Run the action on the `downloaders` compose profile in the background: 202; 404 unknown action; 409 when containers cannot be controlled, when the VPN setup is incomplete (start and restart) or when another action is running; 503 without secret storage |
| `GET /api/v1/download?type=movie\|tv\|music` | `MANAGE_DOWNLOADS` | `{items, downloader: {reachable (null until the downloader has been looked at), error, since}}`: up to 500 downloads that are not `removed` or `imported`, newest first. Each item also has `eta` (seconds, -1 unknown), `speed` and `languages` (read from the release title). 400 for another `type` |
| `POST /api/v1/download/grab` | `MANAGE_DOWNLOADS` | Body `{indexerId, guid, mediaType (movie, tv or music), tmdbId?}`. 201 `{id, infoHash, category}`. 400 missing fields; 404 the release is not in a search from the last two hours; 409 downloader not set up, no category for the kind, not a torrent, no usable link, or already being downloaded; 502 the indexer's file or qBittorrent failed (the row is marked `failed`) |
| `GET /api/v1/activity/history` | `MANAGE_DOWNLOADS` | `?type=movie\|tv` (empty is all; anything else 400), `event`, `tmdbId` (one title: the movie page's History), `page`, `pageSize` (default 20, at most 200). `{items, total, page, pageSize}` (#506) |
| `GET`, `POST /api/v1/activity/blocklist` | `MANAGE_DOWNLOADS` | The blocked releases `{items, ...}` (`?type`, paged); `POST {downloadId, reason (at most 500)}` blocks a download's release (404 unknown download; 409 already blocked) |
| `POST /api/v1/activity/blocklist/clear`, `DELETE /api/v1/activity/blocklist/{id}` | `MANAGE_DOWNLOADS` | Clear every entry of the type filter; remove one (404 unknown) |
| `POST /api/v1/activity/queue/remove`, `POST /api/v1/activity/queue/import` | `MANAGE_DOWNLOADS` | `{ids (1 to 500), blocklist?}`: remove from qBittorrent (its own tag only) and mark `removed`, optionally blocklisting the release; or send finished downloads back to `completed` for the importer (409 unless finished). Also: `POST /download/grab` answers 409 for a blocked release |
| `POST /api/v1/activity/queue/grab` | `MANAGE_DOWNLOADS` | Grab Selected (#514): `{ids (1 to 500)}`. Force starts the downloads that are queued, paused, stalled or downloading; `{started}`. 400 bad ids; 409 when none qualifies or the downloader is not set up; 502 when qBittorrent cannot be reached |
| `GET /api/v1/indexers/categories` | `MANAGE_SETTINGS` | The standard Newznab and Torznab category list `[{id, name}]`, for the category pickers |

`GET /api/v1/indexers/search` (see Indexers) also takes `cat` and `refresh=1` and answers `cached` and `cachedAt`. An indexer over its `queryLimit` comes back in `indexers` as skipped, with the error "Query limit reached: N searches per hour". `queryLimit` is a field of an indexer (0 to 100000; 0 means none).

## Other

| Method and path | Needs | Purpose |
|---|---|---|
| `GET /api/v1/backdrops` | none | Sign-in background images (TMDB trending, cached) |
| `GET /imageproxy/tmdb/t/p/{size}/{file}` | none | TMDB images from our own origin |
| `GET /imageproxy/flags/{size}/{file}` | none | Country flags from flagcdn.com, cached 24 hours. `size` is `16x12`, `32x24` or `48x36`, `file` is two lower-case letters and `.png`; otherwise 400 |
| `GET /api/v1/modules` | none | The registered feature modules |
| `GET /api/v1/system/update` | `MANAGE_SETTINGS` | The upgrade notice (#271): `{enabled, setting, forcedOff, current, dev, failed}`, plus `latest`, `checkedAt` when a version is known, and `available: true` with `notesUrl` (the GitHub release page of that version) when it is newer than `current`. `enabled` is the stored setting and not `CASTRARIUM_UPDATE_CHECK=false`; a dev build (`current` not plain `X.Y.Z`) never asks GitHub. `?refresh=1` asks again, but never sooner than 5 minutes after the last request, whoever asked |
| `POST /api/v1/indexers/{id}/interactive` | `MANAGE_SETTINGS` | Solve in browser (#212): starts a live browser session on the indexer's own address (never one from the request) and answers `{sessionId}`; 429 when Locksmith has 3 sessions, 503 when there is no solver |
| `GET /api/v1/indexers/{id}/interactive/{sid}/frame` | `MANAGE_SETTINGS` | The latest picture (JPEG) of the session |
| `POST /api/v1/indexers/{id}/interactive/{sid}/input` | `MANAGE_SETTINGS` | Mouse, wheel, key and text events, at most 50 a call |
| `POST /api/v1/indexers/{id}/interactive/{sid}/finish` | `MANAGE_SETTINGS` | Saves the session's cookies and user agent (sealed, never returned) with the indexer and tests it |
| `DELETE /api/v1/indexers/{id}/interactive/{sid}` | `MANAGE_SETTINGS` | Ends the session without saving. Only sessions this app started, for that indexer and that user, are reachable; others answer 404 |
| `GET /api/v1/system/upgrade` | `MANAGE_SETTINGS` | The Upgrade button (#276): `{current, supported, reason?, status?}`; `supported` is false for a dev build or an install not set up for it (with `reason`); `status` is the helper's last `upgrade-status.json` (`state`, `phase`, `from`, `by`, steps, backup path) |
| `POST /api/v1/system/upgrade` | `MANAGE_SETTINGS` | Starts the helper container and answers at once; **the body is ignored** (the helper reads the version and files itself). 409 with instructions for a refusal or another upgrade running |
| `PUT /api/v1/system/update` | `MANAGE_SETTINGS` | Body `{enabled: true or false}` (400 otherwise) saves the setting (settings group `updates`, default on) and answers like the GET. It cannot turn the check on when `CASTRARIUM_UPDATE_CHECK=false` |
