# Feature: Discover, title pages, requests, issues and watchlist

| | |
|---|---|
| Status | Implemented (Discover, title pages, requests and the Requests page, issues, watchlist and blocklist; see section 3 for what is not built) |
| Owner | Fouchger |
| Verified against | `538db6f` (`dev`), `internal/server/{discover,title,requests,requests_manage,issues,media,watchlist,ratings,season_state,locale}*.go`, `title_state.go`, `flags.go`, `internal/scan`, `internal/tmdb/get.go`, `web/static/js/{discover,title,request,requestlist}.js` |
| Issues | [#2](https://github.com/Fouchger/Castrarium/issues/2) |
| Related | [Folders, External Folders and the Movies library](folders-and-movies.md), [HTTP API](../reference/api.md), [data model](../reference/data-model.md), [permissions](../reference/permissions.md), [configuration](../reference/configuration.md), upstream analysis: [Discover](../upstream/seerr-discover-spec.md), [title pages](../upstream/seerr-title-spec.md), [requests page](../upstream/seerr-requests-spec.md) |

## 1. Summary

Signed-in users browse TMDB (the movie database) from the Discover home and the Movies and Series pages, open a title,
person or collection page, and ask for a title to be added. They can also report a problem with a title, keep a
personal watchlist, and (with the right permission) manage requests from the Requests page, mark a title available by
hand, clear its data, or blocklist it. It is a port of Seerr's Discover, title and Requests pages. The user's wording is
in the [user manual](../../wiki/Discover.md) and [Requests, issues and watchlist](../../wiki/Requests.md).

## 2. Goals and non-goals

Goals: Seerr's browsing, title and request pages, with its status numbers, so stored data and API clients stay
compatible; no browser ever talks to TMDB (the server fetches, caches and reshapes).

Non-goals today: 4K requests, quotas, notifications. **Requests are never sent to Radarr or Sonarr** ([ADR 0004](../adr/0004-never-connect-to-radarr-sonarr-seerr.md)). See section 3.

## 3. Where Castrarium differs from Seerr, and what is not built

| Area | Seerr | Castrarium today |
|---|---|---|
| Fulfilling a request | Sends it to Radarr or Sonarr | **Not ported, by decision** ([ADR 0004](../adr/0004-never-connect-to-radarr-sonarr-seerr.md)): Castrarium never connects to Radarr or Sonarr. A request is a row; approving it only changes its status (and adds the title to the library as Requested). No download happens yet. There is no Remove from Radarr or Sonarr and no folder choice. Quality profiles are Castrarium's own (see section 5): a request can name one, but nothing uses it until the downloader exists. `serviceErrors` is always empty |
| Failed requests | Set when the download service fails | An approved **movie** request is set to status 4 (failed) when TMDB answers 404 for the title (checked whenever approved movie requests are picked up into the Movies library: on approval, on the library list and at startup). A TMDB outage leaves it alone. TV requests are never marked failed. Nothing is sent to a download service |
| 4K | Separate requests and servers | `is4k: true` is refused (400). The `is_4k` column exists and is always false |
| Quotas | Per user | Built (#121, #389): global limits in Settings > Users, a per-user override, enforced when a request is made. Changing the owner or seasons of an existing request is not checked. See [auth and first run](auth-and-first-run.md) section 7 |
| Partial availability | Computed from seasons | Built, season level only: see 4.2. Existing libraries stay Available until they are scanned again |
| TMDB language and region | From the user's settings | Built: user setting, then the global setting, then `en` and `US`. Some lookups still use `en` (season totals, request edits). Title pages format dates and the budget in the caller's locale and the discover filter drawer starts from the caller's regions (`GET /discover/preferences`); the Series and Music pages still use en-GB dates |
| Library state | Radarr and Sonarr availability | Titles found by the [library scan](auth-and-first-run.md) (`media_items`, with their seasons), movies with a file in the [Movies library](folders-and-movies.md), or titles marked by hand (`media_overrides`) |
| Slider editor, hide-available and hide-requested settings | Yes | Not built |
| Header search | Search Results page | Built (#406): see section 6. The Movies and Music pages' own library search is not built; the Series page has one (#419) |
| Issues list page, issue thread page, blocklist page | Yes | Not built. The API exists for all of them |
| Profile and user watchlist pages | Yes | Built (#75, PR #503): `#/profile/watchlist` and `#/users/{id}/watchlist` show `GET /user/{id}/watchlist` (20 a page; own list, or anyone's with `MANAGE_USERS` or `WATCHLIST_VIEW`; 403 otherwise, 404 unknown user), titled "Plex Watchlist" for a Plex user and "<name>'s Watchlist" for others. `#/discover/watchlist` works |
| "Deleted" request filter | Titles removed from the library | Built (#94): a completed request whose title left the library |
| Ratings | Rotten Tomatoes and IMDb | Same, from the same two sources, best effort |

## 4. Flow

### 4.1 Where the data comes from

```mermaid
flowchart LR
    ui[Browser] -->|"/api/v1/..."| srv[Castrarium server]
    srv -->|"allow-listed paths only"| tmdb[TMDB]
    srv -->|"scores, 5 s limit"| rt[Rotten Tomatoes via Algolia]
    srv -->|"scores, 5 s limit"| imdb[api.radarr.video]
    srv -->|"flag images"| flags[flagcdn.com]
    srv <-->|"cached TMDB bodies, ratings, flags"| redis[(Redis)]
    srv <-->|"requests, issues, library, blocklist"| pg[(PostgreSQL)]
```

*Caption: the browser only ever talks to Castrarium. TMDB bodies are cached without any user data; each caller's
status, requests and watchlist flag are added after the cached body is read.*

TMDB paths are built on the server and must match a closed list (discover, trending, genre lists, keyword and company
search, languages, watch providers, movie, tv, person, collection, network, keyword, season, recommendations,
similar). Anything else is refused and surfaces as a 502. Lookups use the caller's language and region (4.4).

### 4.2 The status shown on a title (`mediaInfo.status`)

```mermaid
flowchart TD
    o{"Hand-marked row<br/>(media_overrides)?"} -->|yes| s5["5 Available"]
    o -->|no| p{"Series in the library with some,<br/>but not all, TMDB seasons?"}
    p -->|yes| s4["4 Partially available"]
    p -->|no| a{"Row in the library (media_items)<br/>or a movie file in the<br/>Movies library?"}
    a -->|yes| s5
    a -->|no| b{"On the blocklist?"}
    b -->|yes| s6["6 Blocklisted"]
    b -->|no| c{"Any approved request?"}
    c -->|yes| s3["3 Processing"]
    c -->|no| x{"A completed request,<br/>and no library row?"}
    x -->|yes| s7["7 Deleted"]
    x -->|no| d{"Any pending request?"}
    d -->|yes| s2["2 Pending"]
    d -->|no| s0["no mediaInfo"]
```

*Caption: the order of the checks. Available beats blocklisted.*

**Requests follow the library and the downloads (#94).** An approved request whose title is now in the library (a series: the requested seasons) becomes **Completed** (5) by itself, as in Seerr; the sweep runs when the Requests page reads and after every library scan. A title with a completed request that is no longer in the library is **Deleted** (7): the Requests page's `deleted` filter lists it and the title can be requested again (a completed request no longer blocks a new one). A library scan that read a whole library also drops the titles the server no longer lists, but not when the library came back empty. An approved movie or series request becomes **Failed** (4) when a download for it failed after the request was last changed and nothing is downloading or in the library for it; Retry puts it back to Approved. `media.downloadStatus` lists the running downloads of the title (section 9c of the [download pipeline](downloads.md#9c-processing-on-request-cards-431-pr-527)), and a request card shows **Processing** with the progress and episode chips `S1E3`; with nothing downloading it still says Requested.

`mediaInfo` is attached to every movie and tv card and to the title page when the status is not 0. Each request
inside it carries its own status on a different scale (section 5).

A movie counts as in the library if the media-server scan found it or the Movies library holds at least one video file for it. Approving a movie request also adds it to the Movies library as Requested, and a TV request is picked up into the [Series library](series-library.md) the next time the series list is opened or refreshed, or at startup (not at the moment of approval); only the movie library affects availability.

**Partial availability** is decided per season. The library scan records which seasons each series has (one extra call
per series to Plex or Jellyfin, 4 at a time). TMDB's season list is fetched when needed and kept for 7 days. A series is
Partially Available only if the library has at least one TMDB season and lacks at least one (season 0, specials, is
ignored). If either list is unknown or empty the series is Available, as before. `mediaInfo.seasons` lists every season
the library holds as 5, plus requested seasons as 2 or 3. A partial series can be requested for the missing seasons.

### 4.3 Making a request

```mermaid
sequenceDiagram
    participant B as Browser
    participant A as Castrarium
    participant T as TMDB
    participant P as PostgreSQL
    B->>A: POST /api/v1/request {mediaType, mediaId, seasons}
    A->>A: refuse 4K, check the REQUEST permissions
    A->>T: title (cached 24 h), to check it exists and list its seasons
    A->>P: begin, advisory lock on the title
    P-->>A: blocklisted? in library? seasons already requested?
    alt blocklisted
        A-->>B: 412 This title is blocklisted
    else fully in library
        A-->>B: 409 This title is already available
    else nothing new to request
        A-->>B: 409 Request for this media already exists
    else
        A->>P: insert, status 2 if the user auto-approves, else 1
        A-->>B: 201 the request
    end
```

*Caption: the checks run in this order, inside one transaction, so two people asking at once cannot both win.*

### 4.4 Language and region

For each of `locale`, `discoverRegion`, `streamingRegion` and `originalLanguage` the server uses the user's own setting,
else the global setting (`settings` key `main`), else the default (`en`, `US`, `US`, none). A stored value that does not
fit the pattern is treated as unset; saving one is refused (400). The values go to TMDB as `language`, `region`,
`watch_region` and `with_original_language`, and title pages return `locale`, `discoverRegion` and `streamingRegion`.
The cache key includes them, so users with different settings do not share an entry.

## 5. Rules

**Requests.** Status values: 1 pending, 2 approved, 3 declined, 4 failed, 5 completed.

- A user may request if they hold `REQUEST`, or `REQUEST_MOVIE` for a movie, or `REQUEST_TV` for a series. A user
  with `AUTO_APPROVE` (or the movie or tv form) has the request approved at once.
- A series request names seasons (`"all"` or a list). Season 0 (specials) is never requested. Seasons already
  covered by a pending, approved or completed request, marked available by hand, or held by the library, are dropped;
  if none are left the answer is 409. Declined and failed requests do not block a new one.
- A movie is "already available" when any library row exists for it, a file of it is in the [Movies library](folders-and-movies.md), or it was marked by hand. A series is only when
  it is not partial.
- **Approve and decline** need `MANAGE_REQUESTS` and act only on a pending request (409 otherwise).
- **Retry** needs `MANAGE_REQUESTS` and acts only on a failed request (409 otherwise). It sets the request to approved
  and picks it up again; a movie that TMDB still does not have fails again at once.
- **Edit** (`PUT`) acts only on a pending request (409 otherwise). It is allowed to `MANAGE_REQUESTS`, or to the
  requester for a series, or for a movie only with `REQUEST_ADVANCED`. A series edit replaces the seasons, with the
  same rules as creating; an empty list is refused, and if every chosen season is taken the answer is 202 and nothing
  changes. Moving a request to another user needs `MANAGE_USERS` or `MANAGE_REQUESTS`. Edit never changes the status.
- **Delete** (also what "Cancel Request" does): `MANAGE_REQUESTS`, or the requester while it is still pending. A
  refusal is **401**, not 403, as in Seerr.
- A request is seen by its owner, or by `MANAGE_REQUESTS` or `REQUEST_VIEW`. Others see only their own in lists, and
  asking for another user's (`requestedBy`) is 403.

**Request list filters.** The status of the title (4.2, computed in SQL) is combined with the request's own status.
Blocklisted titles are in no filter.

| Filter | Request status | Title status |
|---|---|---|
| `pending` | pending | not blocklisted |
| `approved` | approved | not blocklisted |
| `processing` | approved | pending, processing or partial, or no state |
| `unavailable` | pending or approved | as `processing` |
| `available` | completed | available |
| `completed` | completed | not blocklisted |
| `failed` | failed | not blocklisted |
| `deleted` | completed | deleted (7): a completed request exists and the title is in no library |
| `all`, or anything else | any | not blocklisted |

Declined requests appear only under `all`. The count route counts `available` as approved requests whose title is
available (`status=5` and the title is available, #94), and `processing` as approved requests whose title is not.

**Issues.** Types: 1 video, 2 audio, 3 subtitles, 4 other. Status: 1 open, 2 resolved.

- **Report Issue only for titles that are Available (#76, PR #497, as Seerr):** the button shows when the title is Available (a partly available series qualifies) and the person has `CREATE_ISSUES` or `MANAGE_ISSUES`. `POST /issue` answers 404 `Media does not exist.` when there is no record and 409 when the title is only requested or pending. The issue text said "Available" only; the series case follows Seerr.
- Create needs `CREATE_ISSUES` or `MANAGE_ISSUES`; the first message becomes the first comment (1 to 4000
  characters). A series issue may name a season (0 to 999) and episode (0 to 9999); 0 means all.
- The title is checked against TMDB, not against the library, so an issue can be raised for a title that is not
  in the library.
- Read: the creator, or `MANAGE_ISSUES` or `VIEW_ISSUES`. Comment, resolve, reopen and delete: the creator or
  `MANAGE_ISSUES` (`VIEW_ISSUES` alone cannot comment).
- `mediaInfo.issues` carries up to 50 issues for the title, open and resolved, newest first, each with its first
  message. Only callers with `MANAGE_ISSUES` or `VIEW_ISSUES` get them.

**Watchlist.** Per user, unique per title. Reading the watchlist slider and list needs `WATCHLIST_VIEW`; adding and
removing needs only sign-in. The title text is sent by the browser and stored as given (300 characters at most); TMDB
is not asked.

**Recently Added and Recent Requests.** Recently Added needs `RECENT_VIEW` (403 without; the Discover home only asks for it when the user has the permission). Recent Requests is shown to everyone (#403): the Discover row asks for the 10 newest requests of `GET /request`, which gives a plain user only their own. It draws Seerr's request card (below), and "Requested by" shows only to callers with `MANAGE_REQUESTS` or `REQUEST_VIEW`.

**Quality profiles (#415).** Seerr takes profiles from a Radarr or Sonarr server; Castrarium never connects to them, so the profiles are its own, in `quality_profiles`, managed in Settings > Quality Profiles (`MANAGE_SETTINGS`), separately for movies and series. The first profile of a kind is its default; deleting the default hands it to another. A request with no `profileId` gets its kind's default (or none if the kind has no profiles). `profileId` on `POST /request` and `PUT /request/{id}` needs `REQUEST_ADVANCED` or `MANAGE_REQUESTS` (else 403). The request modal and Edit Request / Approve Request show a Quality Profile picker to those callers (`AdvancedRequester`), and the request card shows "Profile <name>" under Modified. The quick Approve buttons approve with the profile already on the request. **What a profile asks of a download (qualities, sizes, cut-offs) and the Processing, progress and episode chips follow the downloader (#281); today a profile is only a name.** The series-detail and Series Library Import profile selectors are #426.

**Blocklist.** `MANAGE_BLOCKLIST` adds and removes; `MANAGE_BLOCKLIST` or `VIEW_BLOCKLIST` lists. Blocklisting stops
new requests (412) and shows status 6 unless the title is available. Existing requests, issues and watchlist rows are
left alone.

**Manage actions** (both need `MANAGE_REQUESTS`):

- *Mark as available* writes a `media_overrides` row (series: the seasons given, or every season above 0), and sets
  pending and approved requests it covers to completed. Any override makes the whole title status 5, so marking one
  season of a series makes the whole series Available.
- *Clear data* deletes, for that title, its requests, issues (with comments), **library rows** (and their seasons) and
  override. It keeps the blocklist and watchlist rows. A title still on the media server returns at the next scan.

**Play link.** `mediaInfo.mediaUrl` is built only when a library row exists and the server settings are complete:
Plex needs `machineId` (the link uses `webAppUrl` or `app.plex.tv`); Jellyfin needs host and `serverId` and uses the
stored address, which may be an internal one a user's device cannot reach. Emby never gets a link.

**Required notices.** Every page (the app, sign-in, setup and password reset) ends with a footer (`credits.js`, `credits.css`): TMDB's logo (11 px high) with "This product uses TMDB and the TMDB APIs but is not endorsed, certified, or otherwise approved by TMDB.", a line that the Plex, Jellyfin, Emby and other names and logos belong to their owners, and the Jellyfin icon's credit and CC BY-SA 4.0 licence link. The title page adds "Information courtesy of IMDb (https://www.imdb.com). Used with permission." under the ratings strip, only when an IMDb score is shown. TheTVDB has no notice, because only a link to it is shown, not its data. `web/embed_test.go` checks these. Whether each logo may be shown at all is [#163](https://github.com/Fouchger/Castrarium/issues/163).

**Ratings.** Movie pages show Rotten Tomatoes critics and audience and IMDb; series show Rotten Tomatoes only. Both are
best effort: the whole lookup stops after 5 seconds, a failure shows no score, never an error page, and a result is
cached 24 hours (a failed movie lookup is not cached). The Algolia key used for Rotten Tomatoes is public and
compiled into the program.

## 6. Pages

- **Requests page** (`#/requests`, and `#/users/{id}/requests`, which only the user and callers with
  `MANAGE_REQUESTS` or `REQUEST_VIEW` may open). Filters: media type, the filters above, sort (most recent or last
  modified) and direction, page size 5, 10, 25, 50 or 100. The choices are remembered in the browser
  (`rl-filter-settings`); a first visit shows pending requests. Row actions: Approve and Decline (`MANAGE_REQUESTS`,
  pending), Edit Request (a season picker for series; no server field; a Quality Profile picker for `REQUEST_ADVANCED` and `MANAGE_REQUESTS`), Retry (failed), Delete (not
  pending, two clicks), Cancel Request (the requester, pending, two clicks).
- **The request dialogs (#414).** The series dialog has Seerr's columns (Season, # of Episodes, Status) with a badge per season (Not Requested, Pending, Requested, Partially Available, Available); seasons already requested by anyone or in the library are ticked and locked. Its button is off and reads **Select Season(s)** with nothing ticked, then **Request 1 Season** / **Request N Seasons**, and **Already Requested** when every season is taken. The request limit card (remaining, expandable details; for a series what the chosen seasons leave) is at the top, and **Request** is off when they do not fit. The edit dialog is titled **Pending Movie Request** or **Pending Request** (series); only the movie dialog has the red **Cancel Request** button (the requester who may edit; no confirm step, as Seerr). The first visit to the Requests page shows Pending and saves the filter you pick, as Seerr (an auto-approved request is not pending, so it can look empty until All is chosen). A request whose title was deleted shows Deleted (or Pending); Failed and Pending-deleted badges link to the title's Manage panel, and a manager's badge links to `?manage=1`, which opens the panel on the title page (the mark is removed when it closes). Not checked against a running Seerr: the movie edit dialog as a requester with Request Advanced, and Seerr's Plex "Play on" badge link (managers go to Manage).
- **Header search and Search Results (#406).** The header box (placeholder "Search Movies & Series") goes to `#/search?query=...` 300 ms after typing: a new history entry the first time, a replaced one while already on the page. **Enter** only leaves the box, **clear** empties it and goes back to the page you came from (home when you arrived by a link). The page shows the same cards as the discover lists (movie, series and person), endless scrolling and "No results." `GET /api/v1/search` is in the [API reference](../reference/api.md#discover-and-metadata). Not compared live with Seerr: the look of the box (colours and rounding follow the source), and real TMDB results (a stub was used).
- **Discover request card (#409).** The Recent Requests card has Seerr's buttons through `RequestList.cardActions`, the same calls and edit dialog as the Requests page: **Retry** (failed, `MANAGE_REQUESTS`), **Approve** and **Decline** (pending, `MANAGE_REQUESTS`), **Edit** (pending, its owner without manage, for a series or with `REQUEST_ADVANCED`) and **Cancel** (pending, its owner without manage, no confirm). After a change the card repaints, a cancelled or deleted request leaves the row and the pending badge updates. A request whose title cannot be read shows the **Movie Not Found** / **Series Not Found** card (Seerr's `RequestCardError`) with its status and **Delete** for `MANAGE_REQUESTS`. Unlike Seerr, the card shows no download progress and is refreshed only after its own actions.
- **Watchlist and Filters (#403, #404).** Your Watchlist stays hidden while empty unless the person syncs their watchlist (movies or series), then shows "Media added to your Plex Watchlist will appear here." The Filters drawer closes when the address changes to another page (changing a filter uses `replaceState`, so it stays open).
- **Sidebar badge.** Callers with `MANAGE_REQUESTS` or `REQUEST_VIEW` see the number of pending requests (all users')
  beside Requests, refreshed whenever a request action succeeds. There is no polling.
- **Discover home sliders:** Recently Added, Recent Requests, Your Watchlist, Trending, Popular, Genres, Upcoming,
  Studios and Networks. Empty ones stay hidden.

## 7. Data

Tables and keys are in the [data model](../reference/data-model.md): `media_requests`, `issues`, `issue_comments`,
`user_watchlist_items`, `media_blocklist`, `media_overrides`, `media_item_seasons`, `tv_season_totals`. Titles are
keyed by (type, TMDB id); there is no separate media table. The library rows come from the
[library scan](auth-and-first-run.md).

## 8. API

The routes, permissions and error codes are in the [HTTP API reference](../reference/api.md#discover-and-metadata).

## 9. Security

- No browser request reaches TMDB or the rating sites. TMDB paths must match the allow-list, ids are canonical
  positive numbers (anything else is a 404), and keyword, company and genre-slider values are validated before they
  reach a query or a cache key. A Plex series key must be 1 to 12 digits before the scan will use it in a URL.
- Flag images: size must be `16x12`, `32x24` or `48x36` and the file two lower-case letters and `.png`; redirects are
  not followed; only JPEG, PNG and WebP are accepted. The flag route needs no sign-in, like the TMDB image route.
- Requester names and avatars appear in `mediaInfo.requests` for every signed-in caller; the email only for
  `MANAGE_USERS`.
- There is no rate limit on these routes.

## 10. Configuration

No new environment variable. TMDB uses `CASTRARIUM_TMDB_API_KEY`; when it is empty a temporary shared key is used and
a warning is logged. The four language and region settings are in the [configuration
reference](../reference/configuration.md#application-settings-built). Outbound hosts:
[outbound connections](../reference/configuration.md#outbound-connections).

## 11. Tests

`discover_api_test.go`, `requests_api_test.go`, `fixes_test.go` (issues in `mediaInfo`, invalid ids, the two view
permissions, language and region, partial availability, season scan) and `requests_manage_test.go` (list filters,
edit, retry). The flag proxy and the genre slider have no test of their own that was found. All of it was tested with
stubs, never against live TMDB, Rotten Tomatoes, IMDb, Plex or Jellyfin.

## 12. Known gaps in what is built

- A request is never sent to a downloader by approving it (automatic search is not built, #136); a grab is a person's choice in Interactive Search.
- The Series and Music pages still show dates in en-GB, whatever the caller's locale.
- TMDB's own lists repeat some series on later pages (60 rows, 54 distinct on discover/tv); like Seerr, Castrarium keeps each once (#405).
- A TMDB outage during a genre or language lookup shows as a TMDB error (502 or 503). This is deliberate: a 404 would wrongly say the genre does not exist.

## 13. Open questions

- Requests are never sent to Radarr or Sonarr (ADR 0004).
