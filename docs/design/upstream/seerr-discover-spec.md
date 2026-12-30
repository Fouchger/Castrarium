# Upstream analysis: Seerr Discover

| | |
|---|---|
| Status | Accepted |
| Owner | Fouchger |
| Verified against | Not applicable: this describes Seerr, read from its source. `UNSURE` marks what was not confirmed |
| Issues | [#2](https://github.com/Fouchger/Castrarium/issues/2) |
| Related | [Discover, title pages, requests, issues and watchlist](../features/discover-and-requests.md) |

This page describes **Seerr**, not Castrarium. It is the working reference the pages were ported from. What Castrarium built, and where it differs, is in the [feature design](../features/discover-and-requests.md); where the two disagree, the feature design is right. Styling classes quoted below are Seerr's own, for reference only.


Stack there: Next.js/React/Tailwind, SWR, TMDB behind `/api/v1`. All routes need auth (`isAuthenticated()`).
Tailwind gray-* = dark theme palette; accent = indigo/purple. Re-theme via CSS vars.

## 0. Routes (src/pages)
| URL | Component | Notes |
|---|---|---|
| `/` (also `/discover`) | Discover (components/Discover/index.tsx) | home sliders |
| `/discover/movies` | DiscoverMovies | filter+sort, query-string state |
| `/discover/tv` | DiscoverTv | same, TV |
| `/discover/trending` | Trending | `?mediaType=all|movie|tv&timeWindow=day|week` |
| `/discover/movies/upcoming` | UpcomingMovies | no filters |
| `/discover/tv/upcoming` | DiscoverTvUpcoming | no filters |
| `/discover/movies/genres` | MovieGenreList | grid of GenreCards |
| `/discover/tv/genres` | TvGenreList | grid |
| `/discover/movies/genre/:genreId` | DiscoverMovieGenre | |
| `/discover/tv/genre/:genreId` | DiscoverTvGenre | |
| `/discover/movies/studio/:studioId` | DiscoverStudio | |
| `/discover/tv/network/:networkId` | DiscoverNetwork | |
| `/discover/movies/language/:language`, `/discover/tv/language/:language` | *Language | iso_639_1 |
| `/discover/movies/keyword?keywords=ID[,ID]`, `/discover/tv/keyword?keywords=` | *Keyword | |
| `/discover/watchlist` | DiscoverWatchlist | Plex watchlist |
Sidebar (Layout/Sidebar): Discover href `/` activeRegExp `/^\/(discover\/?)?$/`; Movies `/discover/movies` (`/^\/discover\/movies$/`); Series `/discover/tv` (`/^\/discover\/tv$/`). Sidebar labels: `components.Layout.Sidebar.dashboard`="Discover", `.browsetv`="Series", movies label UNSURE (likely "Movies").
NOTE: slider "View More" targets and genre-slider card targets differ (see §1, §6).

## 1. Home Discover page (`/`)
- PageTitle "Discover". Loads `GET /api/v1/settings/discover` -> `DiscoverSlider[]` ordered by `order` ASC. Spinner while loading. Render each slider with `enabled=true` only (disabled ones render null; in edit mode all render inside edit wrappers).
- Each slider = `.slider-header` (relative mb-4 mt-6 flex) + title + horizontal Slider (§5).
- Slider title: `.slider-title` = inline-flex items-center text-xl font-bold leading-7 text-gray-300 sm:text-2xl sm:leading-9 truncate; if linked it's `<a>` with hover:text-white, transition 300ms, plus ArrowRightCircleIcon (outline, h-6 w-6, ml-2) after text. Title text wrapper `truncate`, link has `min-w-0 pr-16`.
- Date `upcomingDate` = local-date `YYYY-MM-DD` (now minus tz offset, ISO split T[0]).

### Default sliders (server/constants/discover.ts `defaultSliders`; all enabled:true, isBuiltIn:true), enum DiscoverSliderType value in parens
| order | type | Title (EN) | Title link (View More) | Data source |
|---|---|---|---|---|
| 0 | RECENTLY_ADDED (1) | "Recently Added" | none (plain div title) | `GET /api/v1/media?filter=allavailable&take=20&sort=mediaAdded` -> `{results:[{id,tmdbId,tvdbId,mediaType}]}`; each rendered via TmdbTitleCard (fetches `/api/v1/movie/:tmdbId` or `/tv/:tmdbId` lazily when scrolled into view). Hidden if results empty OR user lacks MANAGE_REQUESTS and RECENT_VIEW (OR). |
| 1 | RECENT_REQUESTS (2) | "Recent Requests" | `/requests?filter=all` | `GET /api/v1/request?filter=all&take=10&sort=added&skip=0`; RequestCard (not a TitleCard). Hidden if 0 results & no error. If `serviceErrors.radarr/sonarr` non-empty and user has MANAGE_REQUESTS or REQUEST_ADVANCED: yellow banner `.service-error-banner` (mb-2 flex gap-2 rounded-md border-yellow-500 bg-yellow-500/20 px-3 py-2 text-sm text-yellow-200) "Unable to connect to {services}. Some information may be unavailable." |
| 2 | PLEX_WATCHLIST (3) | "Your Watchlist" | `/discover/watchlist` | `GET /api/v1/discover/watchlist` -> `{page,totalPages,totalResults,results:[{id,ratingKey,title,mediaType:'movie'|'tv',tmdbId}]}`. Hidden if error, or (0 results AND user.settings.watchlistSyncMovies & watchlistSyncTv both falsy). Empty-with-sync message: "Media added to your <a href=https://support.plex.tv/articles/universal-watchlist/ target=_blank class="text-white hover:underline">Plex Watchlist</a> will appear here." Cards via TmdbTitleCard (isAddedToWatchlist). Server: non-Plex users get own local Watchlist table rows (20/page); Plex users get plex.tv watchlist; no plex token -> empty `{page:1,totalPages:1,totalResults:0,results:[]}`. |
| 3 | TRENDING (4) | "Trending" | `/discover/trending` | MediaSlider `GET /api/v1/discover/trending?page=N` (mediaType defaults all, timeWindow day) |
| 4 | POPULAR_MOVIES (5) | "Popular Movies" | `/discover/movies` | MediaSlider `/api/v1/discover/movies?page=N` |
| 5 | MOVIE_GENRES (6) | "Movie Genres" | `/discover/movies/genres` | `GET /api/v1/discover/genreslider/movie` -> `[{id,name,backdrops:string[]}]` sorted by name; GenreCard per genre; card image `https://image.tmdb.org/t/p/w1280_filter(duotone,${colorTones[0]},${colorTones[1]})${genre.backdrops[4]}` (duotone colours from genreColorMap[id] ?? genreColorMap[0], formatted `"HEX1,HEX2"`; hex w/o `#`); card URL `/discover/movies?genre=${id}` (NOT /genre/:id). Placeholder = GenreCard.Placeholder; emptyMessage "". |
| 6 | UPCOMING_MOVIES (7) | "Upcoming Movies" | `/discover/movies?primaryReleaseDateGte=${upcomingDate}` | MediaSlider url `/api/v1/discover/movies` extraParams `primaryReleaseDateGte=${upcomingDate}` |
| 7 | STUDIOS (8) | "Studios" | none | static CompanyCards (list below), no fetch |
| 8 | POPULAR_TV (9) | "Popular Series" | `/discover/tv` | MediaSlider `/api/v1/discover/tv` |
| 9 | TV_GENRES (10) | "Series Genres" | `/discover/tv/genres` | `GET /api/v1/discover/genreslider/tv`; card URL `/discover/tv?genre=${id}` |
| 10 | UPCOMING_TV (11) | "Upcoming Series" | `/discover/tv?firstAirDateGte=${upcomingDate}` | MediaSlider `/api/v1/discover/tv` extraParams `firstAirDateGte=${upcomingDate}` |
| 11 | NETWORKS (12) | "Networks" | none | static CompanyCards (list below) |
Custom slider types (13+, admin-created; row has `id,type,title,data,enabled,isBuiltIn,order`): TMDB_MOVIE_KEYWORD(13) `/api/v1/discover/movies?keywords=<enc data>` link `/discover/movies?keywords=data`; TMDB_MOVIE_GENRE(14) `genre=data`, link `/discover/movies?genre=`; TMDB_TV_KEYWORD(15); TMDB_TV_GENRE(16); TMDB_SEARCH(17) `/api/v1/search?query=data` link `/search?query=`; TMDB_STUDIO(18) `/api/v1/discover/movies/studio/data` link `/discover/movies/studio/data`; TMDB_NETWORK(19) `/api/v1/discover/tv/network/data`; TMDB_MOVIE_STREAMING_SERVICES(20)/TV(21): data="REGION,PROVIDERS" -> `watchRegion=..&watchProviders=..`, link `/discover/movies|tv?watchRegion=&watchProviders=`. (Customization is optional for Castrarium; skip unless needed.)
Type labels (sliderTitles): TMDB Movie Keyword, TMDB Series Keyword, TMDB Movie Genre, TMDB Series Genre, TMDB Network, TMDB Studio, TMDB Search, TMDB Movie Streaming Services, TMDB TV Streaming Services.

### Slider visibility rules (hidden by permissions/settings)
- Recently Added: needs MANAGE_REQUESTS or RECENT_VIEW; hidden when empty.
- Recent Requests: hidden when empty.
- Watchlist: hidden when empty & no sync, or on error.
- Global settings (`/api/v1/settings/public`): `hideAvailable`, `hideBlocklisted`, `hideRequested` (defaults all false; server/lib/settings main) filter titles in MediaSlider/useDiscover: hideAvailable drops movie/tv with mediaInfo.status AVAILABLE(5) or PARTIALLY_AVAILABLE(4); hideBlocklisted drops status BLOCKLISTED(6) (useDiscover: only when user has MANAGE_BLOCKLIST; MediaSlider unconditional); hideRequested drops `mediaInfo.hasActiveRequest`. Persons always kept. Additionally ListView/MediaSlider final render removes BLOCKLISTED items unless user has MANAGE_BLOCKLIST or VIEW_BLOCKLIST.
- Admin-only (Permission.ADMIN): floating pencil FAB (fixed right-6 bottom-8 z-50, h-12 w-12 rounded-full border-2 border-gray-600 bg-gray-700/90 text-gray-400) to enter edit mode; edit bar buttons "Stop Editing", "Reset to Default" (ConfirmButton "Are you sure?", tooltip "Reset all sliders to default. This will also delete any custom sliders!"), "Save Changes"; "Create New Slider" panel. Strings: customizediscover "Customize Discover", updatesuccess "Updated discover customization settings.", updatefailed "Something went wrong updating the discover customization settings.", resetsuccess "Sucessfully reset discover customization settings.", resetfailed "Something went wrong resetting the discover customization settings.". Endpoints: POST `/api/v1/settings/discover` (array), POST `/settings/discover/add`, GET `/settings/discover/reset`, PUT/DELETE `/settings/discover/:id`. Edit-wrapper i18n: "Toggle Visibility", "Remove", "Sucessfully deleted slider.", "Failed to delete slider.".

### MediaSlider behaviour (components/MediaSlider)
- Fetch SWR-infinite `${url}?page=N[&extraParams]`, initialSize 2; stops when page > totalPages. Auto-loads further pages (up to size 5) while filtered titles < 24 and totalResults > size*20.
- Shows first 20 filtered titles; if titles.length > 20 and linkUrl given, append ShowMoreCard (§6) with posters of titles[20..24).
- Card per item: movie -> TitleCard{id,image=posterPath,status=mediaInfo?.status,summary=overview,title=title,userScore=voteAverage,year=releaseDate,mediaType,inProgress=(mediaInfo.downloadStatus||[]).length>0,isAddedToWatchlist=(mediaInfo.watchlists||[]).length}; tv -> title=name, year=firstAirDate; person -> PersonCard{personId=id,name,profilePath}. `collection` type not rendered in sliders.
- `hideWhenEmpty` prop (unused by defaults).
- Slider shows 10 placeholders while loading (`!data && !error`).

### Static Studios (CompanyCard; image = `https://image.tmdb.org/t/p/w780_filter(duotone,ffffff,bababa)${logo}`; url `/discover/movies/studio/${id}`)
Disney 2 /wdrCwmRnLFJhEoH8GSfymY85KHT.png; 20th Century Studios 127928 /h0rjX5vjW5r8yEnUBStFarjcLT4.png; Sony Pictures 34 /GagSvqWlyPdkFHMfQ3pNq6ix9P.png; Warner Bros. Pictures 174 /ky0xOc5OrhzkZ1N6KyUxacfQsCk.png; Universal 33 /8lvHyhjr8oUKOOy2dKXoALWKdp0.png; Paramount 4 /fycMZt242LVjagMByZOLUGbCvv3.png; Pixar 3 /1TjvGVDMYsj6JBxOAkUHpPEwLf7.png; Dreamworks 521 /kP7t6RwGz2AvvTkvnI1uteEwHet.png; Marvel Studios 420 /hUzeosd33nzE5MCNsZxCGEKTXaQ.png; DC 9993 /2Tc1P3Ac8M479naPp1kYT3izLS5.png; A24 41077 /1ZXsGaFPgrgS6ZZGS37AqD5uU12.png
### Static Networks (url `/discover/tv/network/${id}`, same duotone logo pattern)
Netflix 213 /wwemzKWzjKYJFfCeiB57q3r4Bcm.png; Disney+ 2739 /gJ8VX6JSu3ciXHuC2dDGAo2lvwM.png; Prime Video 1024 /ifhbNuuVnlwYy5oXA5VIb2YR8AZ.png; Apple TV+ 2552 /4KAy34EHvRM25Ih8wb82AuGU7zJ.png; Hulu 453 /pqUTCleNUiTLAVlelGxUgWn1ELh.png; HBO 49 /tuomPhY2UtuPTqqFnKMVHvSb724.png; Discovery+ 4353 /1D1bS3Dyw4ScYnFWTlBOvJXC3nb.png; ABC 2 /ndAvF4JLsliGreX87jAc9GdjmJY.png; FOX 19 /1DSpHrWyOORkL9N2QHX7Adt31mQ.png; Cinemax 359 /6mSHSquNpfLgDdv6VnOOvC5Uz2h.png; AMC 174 /pmvRmATOCaDykE6JrVoeYxlFHw3.png; Showtime 67 /Allse9kbjiP6ExaQrnSpIhkurEi.png; Starz 318 /8GJjw3HHsAJYwIWKIPBPfqMxlEa.png; The CW 71 /ge9hzeaU7nMtQ4PjkFlc68dGAJ9.png; NBC 6 /o3OedEP0f9mfZr33jz2BfXOUK5.png (NOTE: exact filename in source `o3OedEP0f9mfZr33jz2BfXOUK5.png`; re-grep NetworkSlider if used); CBS 16 /nm8d7P7MJNiBLdgIzUK0gkuEA4r.png; Paramount+ 4330 /fi83B1oztoS47xxcemFdPMhIzK.png; BBC One 4 /mVn7xESaTNmjBUyUtGNvDQd3CT1.png; Cartoon Network 56 /c5OC6oVCg6QP4eqzW6XIq17CQjI.png; Adult Swim 80 /9AKyspxVzywuaMuZ1Bvilu8sXly.png; Nickelodeon 13 /ikZXxg6GnwpzqiZbRPhJGaZapqB.png; Peacock 3353 /gIAcGTjKKr0KOHL5s4O36roJ8p7.png
(Full source: src/components/Discover/StudioSlider/index.tsx, NetworkSlider/index.tsx — authoritative.)

### Genre colour map (constants.ts colorTones [bg-ish, fg-ish] hex, used as duotone `a,b`)
black 1F2937,D1D5DB; red 991B1B,FCA5A5; darkred 1F2937,F87171; blue 032541,01b4e4; lightblue 1F2937,60A5FA; darkblue 1F2937,2864d2; orange 92400E,FCD34D; lightgreen 065F46,6EE7B7; green 087d29,21cb51; purple 5B21B6,C4B5FD; yellow 777e0d,e4ed55; darkorange 552c01,d47c1d; pink 9D174D,F9A8D4; darkpurple 480c8b,a96bef.
genreId->tone: 0 black(default); 28 red; 12 darkpurple; 16 blue; 35 orange; 80 darkblue; 99 lightgreen; 18 pink; 10751 yellow; 14 lightblue; 36 orange; 27 black; 10402 blue; 9648 purple; 10749 pink; 878 lightblue; 10770 red; 53 black; 10752 darkred; 37 orange; 10759 darkpurple; 10762 blue; 10763 black; 10764 darkorange; 10765 lightblue; 10766 pink; 10767 lightgreen; 10768 darkred.
(Castrarium theme can recolour; keep the duotone mechanic or use CSS overlay.)

## 2. Movies / Series pages (`/discover/movies`, `/discover/tv`)
Layout: `<div class="mb-4 flex flex-col justify-between lg:flex-row lg:items-end">` containing `Header` + controls row (`mt-2 flex flex-grow flex-col sm:flex-row lg:flex-grow-0`).
- Header (Common/Header): wrapper `mt-8 md:flex md:items-center md:justify-between`; `<h2 class="mb-4 truncate text-2xl font-bold leading-7 text-gray-100 sm:overflow-visible sm:text-4xl sm:leading-9 md:mb-0">` containing `<span class="text-overseerr">` (gradient indigo-400 -> purple-400 text, bg-clip-text transparent). Optional `subtext` div mt-2 text-gray-400. Title text: Movies page "Movies"; Series page "Series". Sub-pages (genre/etc.) use wrapper `mb-5 mt-1`.
- PageTitle: `<title>{title} - {applicationTitle}</title>` (array joined with " - ").
- Controls:
  1. Sort select (input-group): left addon span (`inline-flex items-center rounded-l-md border border-r-0 border-gray-500 bg-gray-800 px-3 text-gray-100`) with BarsArrowDownIcon h-6 w-6, then `<select id=sortBy class="rounded-r-only">`. Default value `popularity.desc`. Changing sets `?sortBy=`.
     Movies options (label -> value) in order: "Popularity Descending" popularity.desc; "Popularity Ascending" popularity.asc; "Release Date Descending" release_date.desc; "Release Date Ascending" release_date.asc; "TMDB Rating Descending" vote_average.desc; "TMDB Rating Ascending" vote_average.asc; "Title (A-Z) Ascending" original_title.asc; "Title (Z-A) Descending" original_title.desc.
     Series options: same but "First Air Date Descending/Ascending" first_air_date.desc/asc, and titles use original_name.asc/desc.
  2. Filter button: Common Button (default), FunnelIcon + text `"{count, plural, one {# Active Filter} other {# Active Filters}}"` where count = countActiveFilters(). Click opens FilterSlideover. Button always shows (e.g. "0 Active Filters").
- Below: ListView (§7). Filter state = URL query string (router.query parsed through `prepareFilterValues`); every control updates query via `updateQueryParams(key,value|undefined)` (router.push/replace; undefined removes key); `batchUpdateQueryParams` for multi-key updates. Page re-fetches because endpoint params change.
- Active-filter count (`countActiveFilters`): groups count as ONE each: (voteAverageGte|Lte), (voteCountGte|Lte), (withRuntimeGte|Lte), (watchProviders [+watchRegion]), (certification|Gte|Lte|Country [certificationMode ignored]); every other remaining key counts 1 each, including sortBy (!) — UNSURE-ish: sortBy is part of FilterOptions so selecting a non-default sort adds 1. Dates: each of Gte/Lte counts 1.
- Query keys allowed (zod QueryFilterOptions): sortBy, primaryReleaseDateGte/Lte (movies), firstAirDateGte/Lte (tv), studio, genre, keywords, excludeKeywords, language, withRuntimeGte/Lte, voteAverageGte/Lte, voteCountGte/Lte, watchRegion, watchProviders, status, certification, certificationGte/Lte, certificationCountry, certificationMode('exact'|'range'; defaults exact if certification set, range if Gte/Lte set). Unknown keys are stripped (zod object strips).
- Error: if fetch errors with no titles -> ErrorPage 500.

### FilterSlideover (right drawer, SlideOver: fixed inset-0 z-50 bg-gray-800/70 backdrop; panel `max-w-md`, `rounded-lg bg-gray-800/80 shadow-xl ring-1 ring-gray-700 backdrop-blur`, header title + subtext + X close; body scrolls, hidden scrollbar)
Title "Filters"; subtext "{n} Active Filter(s)". Body `flex flex-col space-y-4`, section labels `text-lg font-semibold`. Fields in order:
1. Date range: label "Release Date" (movie) / "First Air Date" (tv); two datepickers "From" / "To" (single-date pickers; param primaryReleaseDateGte/Lte or firstAirDateGte/Lte; value is `YYYY-MM-DD`; clearing removes param).
2. (movie only) "Studio" — CompanySelector (async search; `GET /api/v1/search/company?query=` UNSURE exact path; stores `studio`=company id; single).
3. "Genres" — multi GenreSelector (options from `/api/v1/genres/movie` or `/genres/tv`, UNSURE exact; param `genre`= ids joined by `,`; placeholder "Select genres…").
4. (tv only) "Status" — multi StatusSelector; options id->label: 0 "Returning Series", 1 "Planned", 2 "In Production", 3 "Ended", 4 "Canceled", 5 "Pilot"; param `status` joined by `|`; placeholder "Select status...".
5. "Keywords" — multi KeywordSelector (async search `/api/v1/search/keyword?query=`; placeholder "Search keywords…"; param `keywords` joined `,`).
6. "Exclude Keywords" — same, param `excludeKeywords`.
7. "Original Language" — LanguageSelector (options from `/api/v1/languages`; includes "All Languages"; param `language`; value 'all' disables default originalLanguage filter server-side).
8. "Content Rating" — USCertificationSelector (country select + exact/ range min "Minimum rating"/max "Maximum rating", "Select a certification", "Select a country", "Failed to load certifications", "No options available"); params certification|certificationGte|certificationLte|certificationCountry|certificationMode via batch update. Data from `/api/v1/certifications/movie|tv` UNSURE path.
9. "Runtime" — MultiRangeSlider min 0 max 400; subtext "{min}-{max} minute runtime" (defaults 0..400); params withRuntimeGte / withRuntimeLte; a bound is stored only if not at its extreme (and other bound not at opposite extreme).
10. "TMDB User Score" — range 1..10; "Ratings between {min} and {max}"; voteAverageGte/Lte.
11. "TMDB User Vote Count" — range 0..1000; "Number of votes between {min} and {max}"; voteCountGte/Lte.
12. "Streaming Services" — WatchProviderSelector (region dropdown + provider icon grid `.provider-icons` grid minmax(3.5rem,1fr); "Show More"/"Show Less"; params watchRegion + watchProviders joined `|`; both removed when no providers selected). Data: `/api/v1/watchproviders/regions`, `/watchproviders/movies|tv?watchRegion=` UNSURE.
13. Footer button full-width "Clear Active Filters" (XCircleIcon), disabled if no query filters; clears all keys then closes drawer.

## 3. Other list pages (all: Header `mb-5 mt-1`, ListView)
- Trending: title "Trending"; two selects: (CircleStackIcon addon) `mediaType`: "All"/"Movies"/"Series" values all/movie/tv; (FunnelIcon addon) `timeWindow`: "Daily"(day)/"Weekly"(week). Endpoint `/api/v1/discover/trending?mediaType=&timeWindow=`.
- Upcoming Movies: "Upcoming Movies" -> `/api/v1/discover/movies/upcoming`; Upcoming Series ("Upcoming Series") -> `/discover/tv/upcoming` (server sets primaryReleaseDateGte/firstAirDateGte = today).
- Movie Genres / Series Genres: Header "Movie Genres" / "Series Genres"; `ul.cards-horizontal` (grid auto-fill minmax(16.5rem,1fr) gap-4) of GenreCard canExpand; data `/discover/genreslider/movie|tv`; card url `/discover/movies/genre/:id` | `/discover/tv/genre/:id`; spinner while loading; 404 page if error.
- Genre page: title "{genre} Movies" / "{genre} Series" (while loading "Loading…"); endpoint `/discover/movies/genre/:id` returns extra `genre:{id,name}`; 404 "Genre not found." if unknown.
- Studio: "{studio} Movies"; if `studio.logoPath` the Header shows logo `https://image.tmdb.org/t/p/w780_filter(duotone,ffffff,bababa)${logoPath}` (relative mb-6 flex h-24 sm:h-32 justify-center, object-contain) instead of text. Response extra: `studio: ProductionCompany`.
- Network: "{network} Series" (logo same pattern UNSURE, mirrors Studio); response extra `network` (mapNetwork).
- Language: "{language} Movies"/"{language} Series" with language via Intl.DisplayNames; 404 "Language not found.".
- Keyword: "{keywordTitle} Movies"/"Series"; keywordTitle = response.keywords names, first letter capitalised, joined ", "; uses `/discover/movies|tv?keywords=`.
- Watchlist: title "Your Watchlist" (or "Plex Watchlist" with user subtext); ListView plexItems -> TmdbTitleCard canExpand.
- Common: loading title "Loading…"; PageTitle same as header.

## 4. Data fetching (useDiscover hook, hooks/useDiscover.ts)
- SWR-infinite key: `${endpoint}?page=${n}&k=v...` params from options, each value `encodeURIExtraParams` (encodeURIComponent + also encode `( ) ! *` as %28 %29 %21 %2A). Pages dedupe by `id`.
- initialSize 3 pages (60 items) on first load; `revalidateFirstPage:false`, dedupe 30s, no revalidate on focus. `fetchMore()` = size+1. Stops when previous page `pageIndex+1 > totalPages`.
- `isLoadingInitialData = !data && !error`; `isLoadingMore` = initial or next page undefined & validating.
- `isEmpty = !loadingInitial && titles.length===0`.
- `isReachingEnd = isEmpty || lastPage.results.length < 20 || lastPage.totalResults <= size*20 || lastPage.totalResults < 41`.
- Error handling: if error and titles exist -> toast "Something went wrong" (globalMessages.error UNSURE text) and hide error; if error and no titles -> error page.
- usePageCountRestoration restores page count on back-navigation (UNSURE details; optional).
- Client-side filters hideAvailable/hideBlocklisted/hideRequested (see §1).

## 5. Slider component (components/Slider)
- Wrapper `relative`; arrows container `absolute right-0 -mt-10 flex text-gray-400` with two buttons (ChevronLeft/Right outline h-6 w-6); disabled arrow class `text-gray-800`, enabled `hover:text-white`. Placed in header row line (above cards, right aligned).
- Scroll container: `hide-scrollbar relative -my-2 -ml-4 -mr-4 overflow-y-auto overflow-x-scroll overscroll-x-contain whitespace-nowrap px-2 py-2`; each item `inline-block px-2 align-top`.
- Arrow slide: visibleItems = floor(containerWidth/cardWidth); left target = max(scrollLeft - (scrollLeft % cardW) - visible*cardW, 0); right target = min(scrollLeft - offset + visible*cardW, scrollWidth) — spring animated (friction 60 tension 500) -> in vanilla use `scrollTo({left, behavior:'smooth'})`.
- isStart/isEnd computed on scroll (50ms debounce, 5px margin), resize and items change; if no items or content fits -> both disabled.
- Loading: 10 `TitleCard.Placeholder` (or custom placeholder). `isEmpty` shows centered `mb-16 mt-16 text-center font-medium text-gray-400` with emptyMessage or "No results.".

## 6. Cards
### TitleCard (components/TitleCard/index.tsx)
- Outer: `data-testid=title-card`, width `w-36 sm:w-36 md:w-44` (9rem/11rem) in sliders; `w-full` when `canExpand` (grid lists).
- Inner: `relative rounded-xl bg-gray-800 overflow-hidden ring-1 transition duration-300 cursor-default`, aspect 2:3 (`padding-bottom:150%`). Default `scale-100 shadow ring-gray-700`; hover/focus-click state (`showDetail`) `scale-105 shadow-lg ring-gray-500`. Mouse enter sets showDetail (not on touch); mouse leave unsets; click/Enter sets it (touch devices: first tap opens overlay).
- Poster: `https://image.tmdb.org/t/p/w300_and_h450_face${posterPath}`; fallback (no posterPath): `/images/seerr_poster_not_found_logo_top.png` (and overlay is always shown when no image). object-fit cover, alt "". (cacheImages setting rewrites host to `/imageproxy/tmdb/`.)
- Top row overlay (`absolute left-0 right-0 flex items-center justify-between p-2`):
  - Left: type pill `rounded-full border shadow-md pointer-events-none z-40`; movie/collection: `border-blue-500 bg-blue-600/80`; tv: `border-purple-600 bg-purple-600/80`; inner `flex h-4 sm:h-5 items-center px-2 py-2 text-xs font-medium uppercase tracking-wider text-white`; text "Movie" / "Collection" / "Series".
  - Middle (only when showDetail & status != BLOCKLISTED): vertical stack of ghost small buttons: Watchlist add (StarIcon h-3 text-amber-300; shown unless user.userType==PLEX... source: `user?.userType !== UserType.PLEX` — POST `/api/v1/watchlist` {tmdbId,mediaType,title}) or remove (MinusCircleIcon; DELETE `/api/v1/watchlist/:id?mediaType=`); Hide/Blocklist (EyeSlashIcon, needs MANAGE_BLOCKLIST and status not PROCESSING/AVAILABLE/PARTIALLY_AVAILABLE/PENDING -> BlocklistModal -> POST `/api/v1/blocklist` {tmdbId,mediaType,title,user}). If status BLOCKLISTED and MANAGE_BLOCKLIST: EyeIcon "remove from blocklist" (DELETE `/api/v1/blocklist/:id?mediaType=`).
  - Right: StatusBadgeMini when currentStatus && != UNKNOWN(1): circular badge `w-4 sm:w-5 border` (shrink) with icon: PROCESSING(3) indigo ClockIcon (`bg-indigo-500/80 border-indigo-400 text-indigo-100`); AVAILABLE(5) green CheckCircle (`bg-green-500/80 border-green-400 text-green-100`); PENDING(2) yellow Bell (`bg-yellow-500/80 border-yellow-400 text-yellow-100`); BLOCKLISTED(6) red EyeSlash (`bg-red-500/80 border-white text-white`); PARTIALLY_AVAILABLE(4) green MinusSmall; DELETED(7) red Trash. `inProgress` (downloadStatus non-empty) replaces icon with spinner. MediaStatus enum: UNKNOWN 1, PENDING 2, PROCESSING 3, PARTIALLY_AVAILABLE 4, AVAILABLE 5, BLOCKLISTED 6, DELETED 7.
- Updating overlay: `absolute inset-0 z-40 bg-gray-800/75` + spinner while request/watchlist action in flight.
- Hover overlay (visible when `!image || showDetail || requestModalOpen`; opacity transition): `absolute inset-0 rounded-xl`; full-size `<a>` to `/movie/:id` | `/tv/:id` | `/collection/:id`, background `linear-gradient(180deg, rgba(45,55,72,0.4) 0%, rgba(45,55,72,0.9) 100%)`, content bottom-aligned `px-2 text-white` with `pb-11` when Request button visible else `pb-2`:
  - year (first 4 chars of releaseDate/firstAirDate) `text-sm font-medium` (omitted if empty)
  - title `<h1 class="text-xl font-bold leading-tight">` clamp 3 lines, break-word
  - summary (overview) `text-xs` clamp 3 lines (5 lines when no Request button).
  There is NO rating shown on the overlay (userScore prop is accepted but unused). 
  - Request button (bottom, `absolute bottom-0 left-0 right-0 px-2 py-2`): primary small `h-7 w-full` with ArrowDownTrayIcon + "Request"; shown only if user has REQUEST or REQUEST_MOVIE/REQUEST_TV (OR) AND status in (none, UNKNOWN, DELETED). Click opens RequestModal (preventDefault; no navigation).
- Placeholder: `relative animate-pulse rounded-xl bg-gray-700` width as card, inner 150% padding.
- ErrorCard (admin only, TmdbTitleCard when `/movie|tv/:id` fails): i18n "{mediaType} Not Found", "TMDB ID", "TheTVDB ID", "Clear Data".
- Toasts: "<strong>{title}</strong> added to watchlist  successfully!", "...Removed from watchlist  successfully!", "Something went wrong. Please try again.".

### PersonCard
`<a href="/person/:id">` card `w-36 sm:w-36 md:w-44` (or w-full), `rounded-xl shadow ring-1 transition duration-150`, hover `scale-105 bg-gray-700 ring-gray-500` else `bg-gray-800 ring-gray-700`; 2:3 box. Inside p-2 column centered: image circle `h-1/2 w-3/4 rounded-full ring-1 ring-gray-700 overflow-hidden mb-4 mt-2` src `https://image.tmdb.org/t/p/w600_and_h900_bestv2${profilePath}`, fallback UserCircleIcon (solid, h-full); name `font-bold text-center truncate`; optional subName `text-sm text-gray-300` 2-line clamp; bottom gradient `absolute bottom-0 h-12 rounded-b-xl bg-gradient-to-t from-gray-900` (from-gray-800 on hover).

### ShowMoreCard (end of slider when >20 items)
`<a href=linkUrl>` `w-36 md:w-44` card; `rounded-xl shadow-lg ring-1`, hover `scale-105 bg-gray-600 ring-gray-500` else `bg-gray-800 ring-gray-700`; 2x2 grid of 4 posters (`w300_and_h450_face`) at opacity-30 (`grid-cols-2 gap-2 p-2`, rounded-md); centered over it ArrowRightCircleIcon (solid, w-14) + bold "See More" (`font-extrabold mt-2`). Lazy (renders placeholder until in view).

### GenreCard
`<a href=url>` `relative flex h-32 sm:h-36 items-center justify-center overflow-hidden rounded-xl p-8 ring-1 shadow bg-cover`; width `w-56 sm:w-72` (w-full if canExpand); background image = duotone backdrop (object-cover); overlay `absolute inset-0 bg-gray-800/30` (hover `/10`); hover `scale-105 ring-gray-500 bg-gray-700` else `ring-gray-700 bg-gray-800/80`; transition 300ms; label `relative z-20 text-center text-2xl sm:text-3xl font-bold text-white`. Placeholder `h-32 sm:h-40 w-56 sm:w-72 animate-pulse rounded-xl bg-gray-700`.

### CompanyCard (studios/networks)
`<a>` `h-32 sm:h-36 w-56 sm:w-72 rounded-xl p-8 ring-1 shadow flex items-center justify-center`; hover `scale-105 bg-gray-700 ring-gray-500` else `bg-gray-800 ring-gray-700`; logo `object-contain` z-40 within p-8; bottom gradient `h-12 rounded-b-xl bg-gradient-to-t from-gray-900` (hover from-gray-800), z-0.

## 7. ListView (Common/ListView) — grid + infinite scroll
- `ul.cards-vertical` = CSS grid `grid-template-columns: repeat(auto-fill, minmax(9.375rem, 1fr)); gap: 1rem`. Each `li` holds card with `canExpand` (w-full).
- Item switch by `mediaType`: movie/tv -> TitleCard (same prop mapping as MediaSlider); collection -> TitleCard{id,image,summary,title,mediaType}; person -> PersonCard canExpand.
- Empty: `div.mt-64 w-full text-center text-2xl text-gray-400` "No results.".
- Loading: while `isLoading && !isReachingEnd` append 20 Placeholder(canExpand) `li`s. `isLoading` prop = initial load OR (loadingMore && titles>0).
- Infinite scroll (useVerticalScroll): enabled when `!isLoading && !isEmpty && !isReachingEnd`; on window scroll/resize (50ms debounce) and after every render, if `innerHeight + scrollTop >= documentElement.offsetHeight - 200px` call `fetchMore`. No "load more" button, no explicit "end" message.
- Blocklisted items filtered unless MANAGE_BLOCKLIST/VIEW_BLOCKLIST.

## 8. Buttons / misc UI tokens
- Button (Common/Button): `inline-flex items-center justify-center border leading-5 font-medium rounded-md transition 150ms cursor-pointer disabled:opacity-50 whitespace-nowrap`; sizes sm `px-2.5 py-1.5 text-xs`, md(default) `px-4 py-2 text-sm`, lg `px-6 py-3 text-base`; icons inside sized `.button-md svg` (~h-5 w-5 mr-2 UNSURE; check globals.css `.button-*`). Types: default `text-gray-200 bg-gray-800/80 border-gray-600 hover:text-white hover:bg-gray-700`; primary `text-white border-indigo-500 bg-indigo-600/80 hover:bg-indigo-600`; danger red; warning yellow; success green; ghost `bg-transparent border-gray-600 hover:border-gray-200`.
- Select inputs (global CSS): left addon span + `select.rounded-r-only`.
- Page container: content max width set by Layout (not in scope).

## 9. API shapes
List envelope (all discover list endpoints): `{ page, totalPages, totalResults, results: [...] }` (+ extras: `keywords:[{id,name}]` on /movies & /tv when `keywords` param used; `genre:{id,name}`; `studio:{id,name,logoPath,originCountry,homepage,description}` UNSURE exact fields (mapProductionCompany); `network:{id,name,logoPath,originCountry,...}`; `language:{iso_639_1,english_name,name}`).
MovieResult: `{id, mediaType:'movie', popularity, posterPath?, backdropPath?, voteCount, voteAverage, genreIds[], overview, originalLanguage, title, originalTitle, releaseDate, adult, video, mediaInfo?}`.
TvResult: `{id, mediaType:'tv', popularity, posterPath?, backdropPath?, voteCount, voteAverage, genreIds[], overview, originalLanguage, name, originalName, originCountry[], firstAirDate, mediaInfo?}`.
PersonResult: `{id, name, popularity, profilePath?, adult, mediaType:'person', knownFor:(MovieResult|TvResult)[]}`. CollectionResult: `{id, mediaType:'collection', title, originalTitle, adult, posterPath?, backdropPath?, overview, originalLanguage}`.
`mediaInfo` (Media entity, from `Media.getRelatedMedia(user, [{tmdbId,mediaType}], {includeActiveRequest:true})`): at least `{id, tmdbId, tvdbId?, mediaType, status (1..7), status4k, hasActiveRequest?, downloadStatus?:[], watchlists?:[...], requests?...}`.
GenreSliderItem `{id, name, backdrops:string[]}` (backdrop_path of first-page discover results for that genre; card uses index 4 — if fewer than 5 backdrops the URL will contain "undefined": guard in Castrarium).
WatchlistItem `{id, ratingKey, tmdbId, mediaType:'movie'|'tv', title}`.
Settings slider row `{id,type,title?,data?,enabled,isBuiltIn,order}`.
Region/lang: server picks `discoverRegion` and `originalLanguage` from user settings (`streamingRegion`, `originalLanguage`; 'all' => none) else main settings; `language` query param on movies/tv endpoints is the ORIGINAL-language filter (with_original_language), UI-locale comes from `req.locale`.

### Server endpoints + exact TMDB params (server/routes/discover.ts, api/themoviedb/index.ts)
Common request params validated (zod, all strings): page, primaryReleaseDateGte/Lte, firstAirDateGte/Lte, studio, genre, keywords, excludeKeywords, language, withRuntimeGte/Lte, voteAverageGte/Lte, voteCountGte/Lte, network, watchProviders, watchRegion, status, certification, certificationGte/Lte, certificationCountry, sortBy (enum, invalid -> undefined).
- `GET /discover/movies` -> TMDB `/discover/movie` params: sort_by (default popularity.desc), page (default 1), include_adult=false, include_video=true, language (=req.locale), region=discoverRegion||'', with_original_language (= query.language unless 'all'→omitted; else server originalLanguage), `primary_release_date.gte/.lte` (if only one given the other defaults to 1900-01-01 / now+1.5y; dates normalised via `new Date(x).toISOString().split('T')[0]`), with_genres=genre, with_companies=studio, with_keywords, without_keywords, with_runtime.gte/.lte, vote_average.gte/.lte, vote_count.gte/.lte, watch_region, with_watch_providers, certification, certification.gte/.lte, certification_country. Movie sort enum: popularity|vote_average|vote_count|release_date|revenue|primary_release_date|original_title (.asc|.desc).
- `GET /discover/tv` -> TMDB `/discover/tv`: sort_by, page, language, region, `first_air_date.gte/.lte` (same default-bound logic), with_original_language, include_null_first_air_dates=false, with_genres, with_networks (=network), with_keywords, without_keywords, runtime/vote ranges, with_watch_providers, watch_region, with_status (=status; `|`-separated OR ids), certification*(same). TV sort enum: popularity|vote_average|vote_count|first_air_date|original_name.
- `/discover/movies/upcoming` & `/discover/tv/upcoming`: discover with primaryReleaseDateGte/firstAirDateGte = today (local), default sort popularity.desc.
- `/discover/movies/language/:language`, `/tv/language/:language`: 404 {message:'Language not found.'} if not in TMDB `/configuration/languages`; else discover with `originalLanguage`.
- `/discover/movies/genre/:genreId`, `/tv/genre/:genreId`: validates against TMDB genre list; 404 'Genre not found.'
- `/discover/movies/studio/:studioId` (tmdb.getStudio) ; `/discover/tv/network/:networkId` (tmdb.getNetwork).
- `/discover/trending?mediaType=all|movie|tv&timeWindow=day|week&page=` -> TMDB `/trending/all|movie|tv/{day|week}` (params page, language, region for all); `all` maps person/collection/movie/tv.
- `/discover/keyword/:keywordId/movies` -> `getMoviesByKeyword` (legacy).
- `/discover/genreslider/movie|tv`: for every TMDB genre, first-page discover by genre; returns `[{id,name,backdrops[]}]` sorted by name (N+1 TMDB calls; cache it).
- `/discover/watchlist` (see §1). Page size 20 for watchlist.
- Errors: `{status:500,message:'Unable to retrieve popular movies.'}` etc.
Other endpoints referenced: `/api/v1/settings/public` (hideAvailable/Blocklisted/Requested, applicationTitle, cacheImages, originalLanguage), `/api/v1/movie/:id`, `/api/v1/tv/:id`, `/api/v1/search?query=`, `/api/v1/watchlist`, `/api/v1/blocklist`, `/api/v1/request`.

## 10. Exact English strings (en.json)
components.Discover: discover "Discover"; recentrequests "Recent Requests"; popularmovies "Popular Movies"; populartv "Popular Series"; upcomingtv "Upcoming Series"; recentlyAdded "Recently Added"; upcoming "Upcoming Movies"; upcomingmovies "Upcoming Movies"; trending "Trending"; plexwatchlist "Your Watchlist"; moviegenres "Movie Genres"; tvgenres "Series Genres"; studios "Studios"; networks "Networks"; timeWindowDay "Daily"; timeWindowWeek "Weekly"; emptywatchlist (see §1); customizediscover/stopediting "Stop Editing"/createnewslider "Create New Slider"/resettodefault "Reset to Default".
DiscoverMovies: discovermovies "Movies"; activefilters "{count, plural, one {# Active Filter} other {# Active Filters}}"; sort* as §2. DiscoverTv: discovertv "Series" (+ sortFirstAirDateAsc/Desc). 
DiscoverMovieGenre.genreMovies "{genre} Movies"; DiscoverTvGenre.genreSeries "{genre} Series"; DiscoverStudio.studioMovies "{studio} Movies"; DiscoverNetwork.networkSeries "{network} Series"; DiscoverMovieLanguage.languageMovies "{language} Movies"; DiscoverTvLanguage.languageSeries "{language} Series"; DiscoverMovieKeyword.keywordMovies "{keywordTitle} Movies"; DiscoverTvKeyword.keywordSeries "{keywordTitle} Series"; DiscoverWatchlist.discoverwatchlist "Your Watchlist", .watchlist "Plex Watchlist"; MovieGenreList.moviegenres "Movie Genres"; TvGenreList.seriesgenres "Series Genres"; DiscoverTvUpcoming.upcomingtv "Upcoming Series".
FilterSlideover: filters "Filters"; activefilters (plural above); releaseDate "Release Date"; firstAirDate "First Air Date"; from "From"; to "To"; studio "Studio"; genres "Genres"; keywords "Keywords"; excludeKeywords "Exclude Keywords"; originalLanguage "Original Language"; runtimeText "{minValue}-{maxValue} minute runtime"; ratingText "Ratings between {minValue} and {maxValue}"; clearfilters "Clear Active Filters"; tmdbuserscore "TMDB User Score"; tmdbuservotecount "TMDB User Vote Count"; runtime "Runtime"; streamingservices "Streaming Services"; voteCount "Number of votes between {minValue} and {maxValue}"; status "Status"; certification "Content Rating".
Selector: returningSeries "Returning Series", planned "Planned", inProduction "In Production", ended "Ended", canceled "Canceled", pilot "Pilot", searchGenres "Select genres…", searchKeywords "Search keywords…", searchStatus "Select status...", searchStudios "Search studios…", nooptions "No results.", starttyping "Starting typing to search.", showmore "Show More", showless "Show Less"; CertificationSelector: minRating "Minimum rating", maxRating "Maximum rating", selectCertification "Select a certification", selectCountry "Select a country", errorLoading "Failed to load certifications", noOptions "No options available".
MediaSlider.ShowMoreCard.seemore "See More". Global (common.*): request "Request", movie "Movie", movies "Movies", collection "Collection", tvshow "Series", tvshows "Series", all "All", loading "Loading…", noresults "No results.", areyousure "Are you sure?", save "Save Changes".
TitleCard: addToWatchList "Add to watchlist"; cleardata "Clear Data"; mediaerror "{mediaType} Not Found"; tmdbid "TMDB ID"; tvdbid "TheTVDB ID"; watchlistSuccess/Deleted/Error as §6.
Layout.SearchInput.searchPlaceholder "Search Movies & Series".

## 11. Implementation notes for Castrarium (vanilla JS)
- Query-string-driven filters: state = `location.search`; on change `history.replaceState`/push + refetch from page 1.
- Rate-limit TMDB: genreslider endpoint should be cached server-side (N+1 calls).
- Upcoming link semantics: homepage "Upcoming Movies" slider links to `/discover/movies?primaryReleaseDateGte=<today>` (Movies page w/ filter), whereas `/discover/movies/upcoming` is a separate page — both exist.
- Genre slider cards link to `/discover/movies?genre=ID` (filter page), genre LIST page cards link to `/discover/movies/genre/ID`.
- For the 3-page requirement (Discover main + Movies + Series subpages): home = §1; Movies = §2 w/ movie options; Series = §2 w/ tv options; all slider "View More" links resolve to these (plus trending/genres/studio/network/upcoming/watchlist pages in §3 if "all links must work").
- UNSURE items: exact paths of selector helper endpoints (search/company, search/keyword, genres, languages, certifications, watchproviders); Button inner svg sizing; sidebar Movies label; exact globalMessages.error text; mapProductionCompany/mapNetwork field list; NBC logo filename (verify in NetworkSlider source).
