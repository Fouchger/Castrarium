# Upstream analysis: Seerr requests page

| | |
|---|---|
| Status | Accepted |
| Owner | Fouchger |
| Verified against | Not applicable: this describes Seerr, read from its source. `UNSURE` marks what was not confirmed |
| Issues | [#2](https://github.com/Fouchger/Castrarium/issues/2) |
| Related | [Discover, title pages, requests, issues and watchlist](../features/discover-and-requests.md) |

This page describes **Seerr**, not Castrarium. It is the working reference the Requests page was ported from. What Castrarium built, and where it differs, is in the [feature design](../features/discover-and-requests.md); where the two disagree, the feature design is right. Styling classes quoted below are Seerr's own, for reference only.


Sources: src/components/RequestList/{index,RequestItem/index}.tsx, RequestCard, RequestModal/{Movie,Tv}RequestModal + AdvancedRequester, server/routes/request.ts, server/constants/media.ts, src/i18n/globalMessages.ts, en.json.
Marks: **[ARR]** = needs Radarr/Sonarr, skip/hide. **UNSURE** = not confirmed.

## 1. Enums
- MediaRequestStatus (request.status): PENDING=1, APPROVED=2, DECLINED=3, FAILED=4, COMPLETED=5
- MediaStatus (media.status / media.status4k): UNKNOWN=1, PENDING=2, PROCESSING=3, PARTIALLY_AVAILABLE=4, AVAILABLE=5, BLOCKLISTED=6, DELETED=7
- MediaType: 'movie' | 'tv'
- Permissions bits: ADMIN=2, MANAGE_REQUESTS=16, REQUEST=32, REQUEST_4K=1024, REQUEST_ADVANCED=8192, REQUEST_VIEW=16384, MANAGE_USERS (separate bit). ADMIN implies all.

## 2. Routes / pages
- `/requests`  and `/users/:userId/requests` (and `/profile/requests` variant) render the SAME RequestList component.
- `/users/:userId/requests` is route-guarded: needs MANAGE_REQUESTS **or** REQUEST_VIEW (else redirect).
- On the user page: `requestedBy=<userId>` is added to the API call (on /profile: current user id). Header shows subtext = link to `/users/<id>` (or `/profile`) with user displayName; page title = ["Requests", displayName].
- Query param `?filter=<value>` (must be a valid Filter) overrides stored filter on mount. `?page=N` (1-based) is the page; any filter/sort/mediaType/pageSize change navigates back (clears `page`, keeps `userId`) → page 1.
- **There is NO "Requested by" user filter select in this Seerr version** (RequestList has only media type, filter, sort+direction). UNSURE whether older/newer forks add one; the server supports `requestedBy` param (reachable only via the user pages). Do not build a select unless desired as extra.
- Persistence: localStorage key `rl-filter-settings` = JSON {currentFilter, currentMediaType, currentSort, currentSortDirection, currentPageSize}. On mount restore filter, sort, pageSize, sortDirection (mediaType is saved but NOT restored — quirk).
- Defaults: filter=`pending`, mediaType=`all`, sort=`added`, sortDirection=`desc`, pageSize=10.

## 3. Header + controls (top, right-aligned on lg; stacked on mobile)
Header: h1 "Requests" (+ user subtext link on user pages). Three input groups, each = dark icon addon (left, rounded-l, border gray-500, bg gray-800) + `<select>`:
1. Media type (CircleStack icon) `#mediaType`: options `all`="All", `movie`="Movies", `tv`="Series".
2. Filter (Funnel icon) `#filter`, option order & labels: `all`="All", `pending`="Pending", `approved`="Approved", `completed`="Completed", `processing`="Processing", `failed`="Failed", `available`="Available", `unavailable`="Unavailable", `deleted`="Deleted".
3. Sort (Bars3BottomLeft icon) `#sort`: `added`="Most Recent", `modified`="Last Modified"; followed by direction toggle button (tooltip "Toggle Sort Direction"): ArrowDown icon when desc, ArrowUp when asc.

Service-error banner (only if user has MANAGE_REQUESTS or REQUEST_ADVANCED, and response.serviceErrors.radarr/sonarr non-empty): warning triangle + "Unable to connect to {names joined ', '}. Some information may be unavailable." **[ARR]** — with no arr servers serviceErrors are empty arrays; omit.

## 4. List / pagination
- Fetch `GET /api/v1/request?take={pageSize}&skip={(page-1)*pageSize}&filter={f}&mediaType={m}&sort={s}&sortDirection={d}` (+ `&requestedBy={id}` on user pages). While loading: spinner. Rows spaced `py-2`.
- Empty (`results.length===0`): centered "No results." (text-2xl gray-400); if filter != all OR mediaType != 'all' (bug: compares mediaType to Filter.ALL='all'), show primary button "Show All Requests" → sets filter=all and mediaType=all.
- Footer nav (`aria-label=Pagination`), three columns:
  - Left (lg only): "Showing **{from}** to **{to}** of **{total}** results" (strong tags) only if results>0. from=pageIndex*size+1; to = results.length<size ? pageIndex*size+results.length : (pageIndex+1)*size; total=pageInfo.results.
  - Center: "Display {select} results per page" select options 5,10,25,50,100 (small, inline). Change → page 1, scrollTo top.
  - Right: buttons `‹ Previous` (disabled if pageIndex==0) and `Next ›` (disabled if pageInfo.pages <= pageIndex+1). Sets `?page=`.

## 5. Row layout (RequestItem) — card `rounded-xl bg-gray-800 ring-1 ring-gray-700 shadow`, height h-28 on xl (stacked h-auto below xl), 3 columns:
Row data comes from list item plus per-row TMDB details fetch `GET /api/v1/movie/{tmdbId}` or `/api/v1/tv/{tmdbId}` (lazy: only when row scrolls into view via IntersectionObserver, triggerOnce). Before loaded: pulsing gray skeleton (h-64 / xl:h-28). Row also SWR-refetches `/api/v1/request/{id}` every 15 s only while media.downloadStatus/downloadStatus4k non-empty (UNSURE if you need this; optional).
Backdrop: if title.backdropPath, absolutely positioned image `https://image.tmdb.org/t/p/w1920_and_h800_multi_faces/{backdropPath}` covering left 2/3 on xl with linear-gradient(90deg, rgba(31,41,55,.47)→rgba(31,41,55,1)).

**Col A (xl:w-7/12, 2xl:w-2/3):**
- Poster w-12 (2:3), link to `/movie/{tmdbId}` or `/tv/{tmdbId}`, hover scale-105; src `https://image.tmdb.org/t/p/w600_and_h900_bestv2{posterPath}` else placeholder image.
- Right of poster: year (first 4 chars of releaseDate / firstAirDate; xs white medium), title (link, bold, white, truncate, xl:text-xl, underline on hover), for TV with seasons.length>0: field label "Season"/"Seasons" (plural by count) + horizontal chip row of Badge (default gray): season number, or "Specials" for 0. (Seasons chips use `request.seasons`, not filtered by is4k.)
- NOTE there is no separate "media type" label in the row (movie/tv is implicit via link/seasons).

**Col B (xl:flex-1, text-sm, label/value "card-field" rows):**
1. "Status": badge (see §6).
2. If user has MANAGE_REQUESTS or REQUEST_VIEW: label "Requested", value "{relative date} by {avatar 20px + displayName (semibold, link /users/{requestedBy.id})}". Else label "Requested", value relative date only. Relative = Intl.RelativeTimeFormat numeric:'auto' of createdAt ("3 hours ago", "yesterday"), live-updating 1 s.
3. If `modifiedBy` set: label "Modified", "{relative updatedAt} by {avatar + modifiedBy.displayName link /users/{id}}".
4. If `profileName` set (**[ARR]**: only populated from Radarr/Sonarr quality profile lookup): label "Profile", value profileName.

**Col C (xl:w-96, right-aligned, buttons full width, space-y-2):** action buttons, §7.

Error variant (TMDB lookup failed / `title` missing): red-ringed card, h-64/xl:h-28: heading "{Movie|Series|Request} Not Found"; for MANAGE_REQUESTS: fields "TMDB ID" (media.tmdbId) and "TheTVDB ID" (if media.tvdbId); Status field (Declined/Failed danger badge, else StatusBadge with title "Unknown Title"); Requested/Modified fields as above; and for MANAGE_REQUESTS with media.id a red button "Delete Request" which calls `DELETE /api/v1/media/{media.id}` (removes the media record + its requests — different from request delete) then refreshes list.

## 6. Status badge logic (column B "Status")
Badge types: success(green), primary(indigo), warning(yellow), danger(red), default(gray).
Evaluate in order:
1. request.status==DECLINED → danger "Declined".
2. request.status==FAILED → danger "Failed" (link to `/{type}/{tmdbId}?manage=1`).
3. request.status==PENDING && media[is4k?'status4k':'status']==DELETED → warning "Pending" (link manage).
4. Else StatusBadge on media status (use status4k if request.is4k). Text = `"4K {label}"` if is4k else `"{label}"`:
   - AVAILABLE → success "Available"
   - PARTIALLY_AVAILABLE → success "Partially Available"
   - PROCESSING → primary "Requested" (note: label is "Requested", not "Processing")
   - PENDING → warning "Pending"
   - BLOCKLISTED → danger "Blocklisted"
   - DELETED → danger "Deleted"
   - UNKNOWN/other → UNSURE (falls to end of switch; read lines past 400 of StatusBadge if needed; presumably gray/empty).
   Badge is a link when allowed: user has REQUEST-type permission and plexUrl → "Play on Plex/Jellyfin/Emby"; else MANAGE_REQUESTS → `/{type}/{tmdbId}?manage=1` tooltip "Manage Movie|Series"; **[ARR]** else ADMIN with serviceUrl → "Open in Radarr|Sonarr".
   Download progress (**[ARR]-sourced**, via media.downloadStatus[4k]; filter to request's seasons for tv): when `inProgress` (items>0) for AVAILABLE/PARTIALLY/PROCESSING/DELETED, badge text becomes "{4K }Processing" + (tv: " S{n}" or " S{n}E{m}") + spinner, with a colored width% bar behind (percent = round((size-sizeLeft)/size*100) of item[0]; green for available, indigo for processing, red for deleted), tooltip lists DownloadBlock items. Without arr, never shown → implement as no-op.

## 7. Action buttons (Col C) — exact conditions
Let M = has MANAGE_REQUESTS, user=current, owner = request.requestedBy.id===user.id.
- **Retry** (primary, ArrowPath icon; label "Retry", while busy "Retrying…" + spinning icon, disabled): status==FAILED && M → `POST /api/v1/request/{id}/retry`; error toast "Something went wrong while retrying the request."
- status != PENDING && M:
  - **Delete Request** = ConfirmButton: first click changes text to "Are you sure?", second click executes `DELETE /api/v1/request/{id}` → refresh list + request count. (Trash icon)
  - **[ARR] "Remove from Radarr|Sonarr"** (ConfirmButton, only if item.canRemove): `DELETE /api/v1/media/{media.id}/file?is4k=..`; errors: "Something went wrong while removing the media." — NOT building (user said drop).
- status==PENDING && M: two side-by-side buttons: **Approve** (success, check icon) → `POST /request/{id}/approve`; **Decline** (danger, X icon) → `POST /request/{id}/decline`. Spinner replaces icon on the clicked one; both disabled while either in flight. Failure toast: "Something went wrong while modifying the request." On success refresh list + count.
- status==PENDING && (M || (owner && (type=='tv' || has REQUEST_ADVANCED))): **Edit Request** (primary, pencil) → opens edit modal (§8).
- status==PENDING && !M && owner: ConfirmButton **Cancel Request** (X icon; "Are you sure?" second step) → `DELETE /request/{id}`.
Toasts: autoDismiss, appearance error.

## 8. Edit Request modal
Movie (MovieRequestModal editRequest) — Modal title "Pending Movie Request" (4K: "Pending 4K Movie Request" ; en.json keys pendingrequest/pending4krequest — UNSURE exact text, take from en.json lines ~583-585), subtitle = movie title, backdrop image. Body text: owner → "Your request is pending approval."; else "{requestedBy.displayName}'s request is pending approval." Cancel button text "Close".
- Fields without arr servers: **none**. AdvancedRequester returns null unless (≥2 servers of is4k kind, or server has ≥2 profiles/folders/langs/tags) **or** (selectedUser exists and ≥2 users — "Request As" list, only for MANAGE_USERS). So with no arr: modal is just text + buttons. With MANAGE_USERS and >1 users, a "Request As" user listbox appears under "Advanced" heading (changing it sends `userId`). Advanced section requires REQUEST_ADVANCED or MANAGE_REQUESTS. Fields when arr exists **[ARR]**: Destination Server, Quality Profile, Root Folder, Language Profile (tv), Tags, "Bypass User Quota"(only when creating).
- Primary button (OK) by permission: M → "Approve Request" (success): PUT then POST approve; REQUEST_ADVANCED → "Edit Request" (primary): PUT only; otherwise → "Cancel Request" (danger): DELETE.
- Secondary button "Cancel Request" (danger) shown if owner && (REQUEST_ADVANCED||M): DELETE; success toast "Request for **{title}** canceled." (note: Movie's `requestCancel` key; Tv uses `requestcancelled` same text).
- PUT body (movie): {mediaType:'movie', serverId, profileId, rootFolder, userId, tags} (all undefined without arr/overrides).
- Success toasts (success, autoDismiss): edit → "Request for **{title}** edited successfully!"; approve → "Request for **{title}** approved!". Error toast: "Something went wrong while editing the request." Then `onComplete` closes modal + refreshes list.

TV (TvRequestModal editRequest) — same title "Pending Series Request"-ish (UNSURE), shows a **season table**: columns [toggle (only if partialRequestsEnabled setting), "Season", "# of Episodes", "Status"]; header toggle selects all. Rows from `/api/v1/tv/{tmdbId}` seasons (Specials row for 0 -> "Specials", else "Season {n}"). Toggles pre-set to the request's current seasons; seasons already requested by other requests (non-editing) or already in media are disabled/checked. Status badges per season: "Not Requested" (gray), "Pending" (warning), "Requested" (primary, approved/processing), "Partially Available"/"Available" (success), etc.
- OK button: selectedSeasons empty → "Cancel" label "Cancel Request" red (DELETEs request); M → "Approve Request" green; else "Edit Request". Close button "Close".
- PUT body: {mediaType:'tv', serverId, profileId, rootFolder, languageProfileId, userId, tags, seasons:[sorted numbers]}. Then if approving: POST approve. Empty selection → DELETE instead.
- Server returns **202** "No seasons available to request" (nothing changed) → info toast "All of the selected seasons are already requested or available." and modal stays.
- Quota widgets (QuotaDisplay) only if quota.limit>0. UNSURE whether Castrarium has quotas; can skip.

## 9. API: GET /api/v1/request
Query params: `take` (default 10), `skip` (default 0), `filter`, `mediaType` (`all|movie|tv`, default all), `sort` (`added`→request.createdAt, `modified`→request.updatedAt, anything else→request.id), `sortDirection` (`asc`→ASC else DESC; secondary order always request.id same dir), `requestedBy` (user id).
Filter → request.status IN … AND media status (status4k when request.is4k) IN …:
| filter | request statuses | media statuses |
|---|---|---|
| all / unknown | PENDING,APPROVED,DECLINED,FAILED,COMPLETED | UNKNOWN,PENDING,PROCESSING,PARTIALLY_AVAILABLE,AVAILABLE,DELETED (BLOCKLISTED excluded) |
| pending | PENDING | (all six above) |
| approved | APPROVED | (all six) |
| processing | APPROVED | UNKNOWN,PENDING,PROCESSING,PARTIALLY_AVAILABLE |
| unavailable | PENDING,APPROVED | UNKNOWN,PENDING,PROCESSING,PARTIALLY_AVAILABLE |
| available | COMPLETED | AVAILABLE |
| completed | COMPLETED | (all six) |
| deleted | COMPLETED | DELETED |
| failed | FAILED | (all six) |
Note: "declined" has no filter value; declined requests only show under "All".
Permission scoping: if caller lacks MANAGE_REQUESTS and REQUEST_VIEW: sees only own requests; asking `requestedBy` other id → 403 {status:403,message:"You do not have permission to view this user's requests."}. Else requestedBy optional filter.
Response 200:
```
{ pageInfo:{pages:ceil(total/take), pageSize:take, results:total, page:ceil(skip/take)+1},
  results:[ MediaRequest + {profileName?, canRemove?(M only, arr)} ],
  serviceErrors:{radarr:[{id,name}], sonarr:[{id,name}]} }
```
MediaRequest item: {id, status, type:'movie'|'tv', is4k, createdAt, updatedAt, serverId, profileId, rootFolder, languageProfileId, tags, isAutoRequest, media:{id, tmdbId, tvdbId, status, status4k, mediaType, serviceUrl/serviceUrl4k, downloadStatus[], downloadStatus4k[], mediaUrl…, serviceId…}, requestedBy:{id,displayName,avatar,…}, modifiedBy:{…}|null, seasons:[{id, seasonNumber, status}]}. Errors: `{status:500,message}` on exception.

## 10. Mutating endpoints (all under /api/v1/request)
- `GET /:id` — 403 "You do not have permission to view this request." (not owner and no M/REQUEST_VIEW); 404 "Request not found."
- `PUT /:id` — see §8. Allowed if M, or (owner AND (type==tv OR REQUEST_ADVANCED)). Errors: 404 "Request not found."; 403 "You do not have permission to modify this request."; 409 "Only pending requests can be modified."; 403 "You do not have permission to modify the request user." (userId change without MANAGE_USERS or M — note array check, UNSURE of semantic); 400 "Missing seasons. If you want to cancel a series request, use the DELETE method." (tv, empty seasons); 403 "Movie Quota exceeded." / "Series Quota exceeded."; 202 "No seasons available to request"; 500 {e.message}. Returns 200 + updated request. Tv edit: keeps seasons that are in body, adds new ones as PENDING (only seasons with episodes and not covered by other active requests/media), drops others; overrides (server/profile/rootFolder/language/tags) saved only if caller has M or REQUEST_ADVANCED (**[ARR]** values).
- `DELETE /:id` — M can delete any; otherwise only owner AND status==PENDING else 401 "You do not have permission to delete this request."; 204 no body; not found → 404 "Request not found."
- `POST /:id/retry` — M only; status must be FAILED else 409 "Only failed requests can be retried."; sets status=APPROVED, modifiedBy=caller; returns 200 request; missing → 404 "Request not found."
- `POST /:id/approve|decline` — M only; status must be PENDING else 409 "Only pending requests can be approved or declined."; sets APPROVED/DECLINED + modifiedBy=caller; 200 request; invalid segment 400 "Status must be approve or decline."; missing → 404.
- `GET /count` → {total, movie, tv, pending, approved, declined, processing, available, completed} (processing = APPROVED w/ media not AVAILABLE; available = APPROVED w/ media AVAILABLE). Used for sidebar badge; re-fetch after mutations.
- Unauthenticated/permission middleware errors: isAuthenticated(M) → 403 (UNSURE exact text).
- Side effects on approve (entity hook, **[ARR]**): sends to Radarr/Sonarr; without arr, request just becomes APPROVED and media status PROCESSING; failure to send sets request FAILED.

## 11. Global strings used
Available, Partially Available, Deleted, Processing, Unavailable, Requested, Failed, Pending, Declined, Approved, Completed, Movie, Movies, Series (tvshow & tvshows), Approve, Decline, Delete, Retry, "Retrying…", "Are you sure?", Next, Previous, Status, All, "No results.", Blocklisted, Specials, Close, Cancel, "Not Requested".
Row: "Edit Request", "Delete Request", "Cancel Request", "Requested", "Modified", "{date} by {user}", "{Movie|Series} Not Found", "TMDB ID", "TheTVDB ID", "Unknown Title", "Profile", "Remove from {arr}" **[ARR]**.
List: "Requests", "Show All Requests", "Most Recent", "Last Modified", "Toggle Sort Direction", "Unable to connect to {services}. Some information may be unavailable." **[ARR]**, "Showing <b>{from}</b> to <b>{to}</b> of <b>{total}</b> results", "Display {pageSize} results per page".

## 12. RequestCard (Discover "Recent Requests" slider) — related, not /requests
Compact poster card showing title, status badge, requester; MANAGE_REQUESTS gets icon buttons (Approve/Decline tooltips), pending owner gets edit/cancel icons. Same API calls and same status logic as §6/§7. Not needed for /requests page (UNSURE details; read RequestCard/index.tsx lines 380-620 if building it).

## 13. Implementation checklist (no arr)
Build: 3 selects + direction toggle, localStorage persistence, paged list from §9 (map filters server-side exactly per table), lazy TMDB details per row (movie/tv endpoint), badge logic §6 (skip download progress & serviceUrl), actions §7 minus "Remove from arr"/Profile/service-error banner, edit modal §8 (text + approve/edit/cancel; TV season table), pagination footer, empty state, error-card, user-page reuse with `requestedBy`.
