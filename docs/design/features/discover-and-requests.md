# Feature: Discover, title pages, requests, issues and watchlist

| | |
|---|---|
| Status | Implemented (Discover, title pages, requests, issues, watchlist and blocklist; see section 3 for what is not built) |
| Owner | Fouchger |
| Verified against | `e9388c9` (`dev`), `internal/server/{discover,title,requests,issues,media,watchlist,ratings}_api.go`, `title_state.go`, `flags.go`, `internal/tmdb/get.go`, `web/static/js/{discover,title,request}.js` |
| Issues | [#2](https://github.com/Fouchger/Castrarium/issues/2) |
| Related | [HTTP API](../reference/api.md), [data model](../reference/data-model.md), [permissions](../reference/permissions.md), [configuration](../reference/configuration.md), upstream analysis: [Discover](../upstream/seerr-discover-spec.md) and [title pages](../upstream/seerr-title-spec.md) |

## 1. Summary

Signed-in users browse TMDB (the movie database) from the Discover home and the Movies and Series pages, open a title,
person or collection page, and ask for a title to be added. They can also report a problem with a title in the
library, keep a personal watchlist, and (with the right permission) manage requests, mark a title available by hand,
clear its data, or blocklist it. It is a port of Seerr's Discover and title pages. The user's wording is in the
[user manual](../../wiki/Discover.md) and [Requests, issues and watchlist](../../wiki/Requests.md).

## 2. Goals and non-goals

Goals: Seerr's browsing and title pages, with its status numbers, so stored data and API clients stay compatible;
no browser ever talks to TMDB (the server fetches, caches and reshapes).

Non-goals today: sending requests to Radarr or Sonarr, 4K requests, quotas, notifications, and the Requests and
Issues list pages. See section 3.

## 3. Where Castrarium differs from Seerr, and what is not built

| Area | Seerr | Castrarium today |
|---|---|---|
| Fulfilling a request | Sends it to Radarr or Sonarr | **Nothing is sent anywhere.** A request is a row; approving it only changes its status |
| "Partially available" (`mediaInfo.status` 4) | Computed from seasons | **Never produced.** A show with any scanned or hand-marked season is status 5. The browser still has labels and a "Request More" button for 4 that cannot be reached |
| 4K | Separate requests and servers | `is4k: true` is refused (400). The `is_4k` column exists and is always false |
| Quotas | Per user | None |
| TMDB language and region | From the user's settings | Always `en` for text and `US` for certifications and streaming services. The `language` query on discover lists means *original language* |
| Library state | Radarr and Sonarr availability | Titles found by the [library scan](auth-and-first-run.md) (`media_items`) or marked by hand (`media_overrides`) |
| Recent Requests and Your Watchlist sliders | On the Discover home | Not built. The watchlist list page exists at `#/discover/watchlist` but nothing links to it |
| Slider editor, hide-available and hide-requested settings, header search | Yes | Not built |
| Requests, Issues and Blocklist list pages, issue thread | Yes | Not built. The API exists for all of them |
| `RECENT_VIEW`, `WATCHLIST_VIEW` | Hide the slider or the star | Not enforced |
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
similar). Anything else is refused and surfaces as a 502.

### 4.2 The status shown on a title (`mediaInfo.status`)

```mermaid
flowchart TD
    a{"Row in the library<br/>(media_items) or a hand-marked<br/>row (media_overrides)?"} -->|yes| s5["5 Available"]
    a -->|no| b{"On the blocklist?"}
    b -->|yes| s6["6 Blocklisted"]
    b -->|no| c{"Any approved request?"}
    c -->|yes| s3["3 Processing"]
    c -->|no| d{"Any pending request?"}
    d -->|yes| s2["2 Pending"]
    d -->|no| s0["no mediaInfo"]
```

*Caption: the order of the checks. Available beats blocklisted. Status 4 is not on the chart because nothing produces it.*

`mediaInfo` is attached to every movie and tv card and to the title page when the status is not 0. Each request
inside it carries its own status on a different scale (section 5).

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
    P-->>A: blocklisted? already in library? seasons already requested?
    alt blocklisted
        A-->>B: 412 This title is blocklisted
    else in library
        A-->>B: 409 This title is already available
    else nothing new to request
        A-->>B: 409 Request for this media already exists
    else
        A->>P: insert, status 2 if the user auto-approves, else 1
        A-->>B: 201 the request
    end
```

*Caption: the checks run in this order, inside one transaction, so two people asking at once cannot both win.*

## 5. Rules

**Requests.** Status values: 1 pending, 2 approved, 3 declined, 4 failed, 5 completed.

- A user may request if they hold `REQUEST`, or `REQUEST_MOVIE` for a movie, or `REQUEST_TV` for a series. A user
  with `AUTO_APPROVE` (or the movie or tv form) has the request approved at once.
- A series request names seasons (`"all"` or a list). Season 0 (specials) is never requested. Seasons already
  covered by a pending, approved or completed request, or marked available by hand, are dropped; if none are left
  the answer is 409. Declined and failed requests do not block a new one.
- "Already available" means any library row for that title (any season, for a series), or a hand-marked row for a movie.
- Approve and decline need `MANAGE_REQUESTS`. They do not check the current status, so a request can be approved,
  declined, or flipped again at any time. Status 4 is never set.
- A request is removed by `MANAGE_REQUESTS`, or by its requester while it is still pending.
- A request is seen by its owner, or by `MANAGE_REQUESTS` or `REQUEST_VIEW`. Others see only their own in lists.

**Issues.** Types: 1 video, 2 audio, 3 subtitles, 4 other. Status: 1 open, 2 resolved.

- Create needs `CREATE_ISSUES` or `MANAGE_ISSUES`; the first message becomes the first comment (1 to 4000
  characters). A series issue may name a season (0 to 999) and episode (0 to 9999); 0 means all.
- The title is checked against TMDB, not against the library, so an issue can be raised for a title that is not
  in the library.
- Read: the creator, or `MANAGE_ISSUES` or `VIEW_ISSUES`. Comment, resolve, reopen and delete: the creator or
  `MANAGE_ISSUES` (`VIEW_ISSUES` alone cannot comment).

**Watchlist.** Per user, unique per title. Any signed-in user may use it. The title text is sent by the browser and
stored as given (300 characters at most); TMDB is not asked.

**Blocklist.** `MANAGE_BLOCKLIST` adds and removes; `MANAGE_BLOCKLIST` or `VIEW_BLOCKLIST` lists. Blocklisting stops
new requests (412) and shows status 6 unless the title is available. Existing requests, issues and watchlist rows are
left alone.

**Manage actions** (both need `MANAGE_REQUESTS`):

- *Mark as available* writes a `media_overrides` row (series: the seasons given, or every season above 0), and sets
  pending and approved requests it covers to completed. Because any override makes the title status 5, marking one
  season of a series makes the whole series Available.
- *Clear data* deletes, for that title, its requests, issues (with comments), **library rows** and override. It
  keeps the blocklist and watchlist rows. A title still on the media server returns at the next scan.

**Play link.** `mediaInfo.mediaUrl` is built only when a library row exists and the server settings are complete:
Plex needs `machineId` (the link uses `webAppUrl` or `app.plex.tv`); Jellyfin needs host and `serverId` and uses the
stored address, which may be an internal one a user's device cannot reach. Emby never gets a link.

**Ratings.** Movie pages show Rotten Tomatoes critics and audience and IMDb; series show Rotten Tomatoes only. Both are
best effort: the whole lookup stops after 5 seconds, a failure shows no score, never an error page, and a result is
cached 24 hours (a failed movie lookup is not cached). The Algolia key used for Rotten Tomatoes is public and
compiled into the program.

## 6. Data

Tables and keys are in the [data model](../reference/data-model.md): `media_requests`, `issues`, `issue_comments`,
`user_watchlist_items`, `media_blocklist`, `media_overrides`. Titles are keyed by (type, TMDB id); there is no
separate media table. The library rows come from the [library scan](auth-and-first-run.md).

## 7. API

The routes, permissions and error codes are in the [HTTP API reference](../reference/api.md#discover-and-metadata).

## 8. Security

- No browser request reaches TMDB or the rating sites. TMDB paths must match the allow-list, ids are digits only,
  and keyword, company and genre-slider values are validated before they reach a query or a cache key.
- Flag images: size must be `16x12`, `32x24` or `48x36` and the file two lower-case letters and `.png`; redirects are
  not followed; only JPEG, PNG and WebP are accepted. The flag route needs no sign-in, like the TMDB image route.
- Requester names and avatars appear in `mediaInfo.requests` for every signed-in caller; the email only for
  `MANAGE_USERS`. Open issues are loaded only for callers with `MANAGE_ISSUES` or `VIEW_ISSUES`.
- There is no rate limit on these routes.

## 9. Configuration

No new setting. TMDB uses `CASTRARIUM_TMDB_API_KEY`; when it is empty a temporary shared key is used and a warning
is logged. See [configuration](../reference/configuration.md#outbound-connections).

## 10. Tests

`discover_api_test.go` (`TestDiscoverHandlers`, `TestDiscoverParams`) and `requests_api_test.go` (`TestParseSeasons`,
`TestTitleStatus`, `TestMediaLink`, `TestRequestsLifecycle`, `TestIssuesWatchlistBlocklist`, `TestManageMedia`,
`TestRatingMatching`, `TestRatingsEndpoints`). The flag proxy and the genre slider have no test of their own that was
found. All of it was tested with stubs, never against live TMDB, Rotten Tomatoes or IMDb.

## 11. Known gaps in what is built

Found while documenting; each is a code change, not a documentation question.

- The Manage panel's issue list shows no message, and lists open issues only, because `mediaInfo.issues` has neither.
- The Report issue button needs `CREATE_ISSUES`, but the API also accepts `MANAGE_ISSUES`.
- `/discover/movies/studio/abc` (non-numeric) answers 502, not 404.
- `RECENT_VIEW` and `WATCHLIST_VIEW` are defined but never checked.
- The dead status 4 and 7 paths in the browser (above).
- The user's language and region settings are ignored.

## 12. Open questions

- When requests are sent to Radarr and Sonarr, will "Processing" (3) end when the file arrives, and who sets "Failed" (4)?
- Should partial availability (4) be computed from scanned seasons?
