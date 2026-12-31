# Upstream analysis: Seerr title pages

| | |
|---|---|
| Status | Accepted |
| Owner | Fouchger |
| Verified against | Not applicable: this describes Seerr, read from its source. `UNSURE` marks what was not confirmed |
| Issues | [#2](https://github.com/Fouchger/Castrarium/issues/2) |
| Related | [Discover, title pages, requests, issues and watchlist](../features/discover-and-requests.md) |

This page describes **Seerr**, not Castrarium. It is the working reference the pages were ported from. What Castrarium built, and where it differs, is in the [feature design](../features/discover-and-requests.md); where the two disagree, the feature design is right. Styling classes quoted below are Seerr's own, for reference only.


Source: .upstream_apps/seerr (src/components/{MovieDetails,TvDetails,PersonDetails,CollectionDetails,...}, server/{routes,models,api/themoviedb}).
Strings are exact en.json values. `{x}` = ICU placeholder. Tailwind classes summarised, not copied. UNSURE marks anything not confirmed in code.

## 0. Conventions shared by all pages
- Dates: `Intl.DateTimeFormat(locale,{year:'numeric',month:'long',day:'numeric',timeZone:'UTC'})` → "March 5, 2021". Always timeZone UTC.
- Lists joined with `globalMessages.delimitedlist` = `"{a}, {b}"` (plain ", ").
- Attribute row (`.media-attributes`): items joined with a literal `<span>|</span>` separator, flex-wrap, centred (xl: left aligned), text-xs/sm/base responsive, gray-300; links hover:white+underline.
- Images (TMDB base `https://image.tmdb.org/t/p/`): backdrop `w1920_and_h800_multi_faces/{backdropPath}` (path includes leading "/", so URL has a double slash — harmless), poster `w600_and_h900_bestv2{posterPath}` (fallback `/images/seerr_poster_not_found.png`), profile `w600_and_h900_bestv2{profilePath}`, collection banner `w1440_and_h320_multi_faces/{collection.backdropPath}`, provider logo `w45/{logoPath}` (32x32, rounded-md), season episode still: server already rewrites to `https://image.tmdb.org/t/p/original/{still_path}` → client uses stillPath as full URL.
- CachedImage: only rewrites `https://image.tmdb.org/` → `/imageproxy/tmdb/` when "cacheImages" setting on; otherwise raw URL. (Castrarium: use its own image proxy/blob cache.)
- Page title (`<title>`): `"{pageTitle} - {applicationTitle}"`; arrays joined by " - " (e.g. "Full Cast - Fight Club - Seerr").
- Loading: whole page shows LoadingSpinner until data; if fetch fails (no data) → ErrorPage 404 ("not found" page). Sliders show 10 placeholder cards while loading.
- Route data fetch: Next getServerSideProps fetches `/api/v1/movie/:id` (or tv) server-side and passes as `fallbackData`; client then SWR-revalidates same URL. For vanilla JS just fetch client-side.
- SWR auto-refresh (movie/tv): refreshInterval 15000 ms only while media has download in progress (Radarr/Sonarr feature → omit).
- Tooltips on hover for rating chips, release icons, watchlist button, provider logos (title attribute is enough).

## 1. Movie page — `/movie/:movieId`   (component MovieDetails/index.tsx)
Data: `GET /api/v1/movie/:id` (+ `GET /api/v1/movie/:id/ratingscombined` for RT/IMDb), sliders: `/movie/:id/recommendations`, `/movie/:id/similar`.

Wrapper `.media-page`: relative, negative top margin = header height (-4rem) so backdrop sits under the nav; fixed `height:493px` inline style (backdrop zone), `padding-top:4rem`.

### 1.1 Section order (top → bottom)
1. **Backdrop** (only if `backdropPath`): absolute full-size `<img>` object-cover, z -10, + overlay `linear-gradient(180deg, rgba(17,24,39,.47) 0%, rgba(17,24,39,1) 100%)`.
2. **Header row** `.media-header` (flex-col centred; xl: row, items-end):
   - `.media-poster`: w-32 (md w-44, xl w-52), rounded, shadow, 2:3 (600x900) image; xl margin-right 1rem.
   - `.media-title` (flex-1, centred; xl left): 
     a. `.media-status` row of StatusBadge(s) (see §8 — omit if no mediaInfo; with `status` undefined/UNKNOWN renders nothing).
     b. `<h1>` = `{title} <span class="media-year">({releaseDate.slice(0,4)})</span>` (year span only if releaseDate; h1 text-2xl, xl text-4xl bold, white; year text-2xl).
     c. `.media-attributes` list, in this order, each only if present:
        1. **Certification** — bordered pill `<span class="rounded-md border p-0.5 py-0">`; value = first release_dates entry with non-empty `certification` in region's release list (`releases.results.find(iso_3166_1===discoverRegion).release_dates.find(r=>r.certification).certification`). discoverRegion = user setting → global setting → `'US'`.
        2. **Runtime** — `"{minutes} minutes"` (message `components.MovieDetails.runtime`), if `runtime` truthy.
        3. **Genres** — each `<a href="/discover/movies?genre={id}" class=hover:underline>{name}</a>`, joined ", ".
   - `.media-actions` (right side; wraps on mobile): see §8 (all optional features). Only non-request items: Watch Trailer / Play button (PlayButton), watchlist star, blocklist eye. Castrarium minimal: **Watch Trailer** button.
3. **Overview block** `.media-overview` (flex-col, lg: row; py: pt-8 pb-4). Two columns:
   **Left (`.media-overview-left`, flex-1, lg:mr-8):**
   - Tagline (if `tagline`): `.tagline` italic text-xl (lg:2xl) gray-400, mb-4.
   - `<h2>` "Overview" (`components.MovieDetails.overview`), text-xl/2xl bold gray-300.
   - `<p>` = `overview` or "Overview unavailable." (text-sm/base gray-400, pt-2).
   - **Crew block** (if sortedCrew.length>0): `<ul class="media-crew">` 2-col grid (sm: 3 cols), gap-6, mt-6. First **6** of `sortCrewPriority(credits.crew)`; each `<li>`: bold gray-300 `<span>{job}</span>` above a link `<a class="crew-name" href="/person/{id}">{name}</a>` (normal weight gray-400, hover:gray-100+underline).
     Then right-aligned link below (mt-4): `<a href="/movie/{id}/crew">View Full Crew ⮕(ArrowRightCircle icon, 20px, ml-1.5)</a>` gray-400, hover:gray-100.
   - **Keywords** (if any): mt-6, each `<a href="/discover/movies?keywords={id}"><Tag>{name}</Tag></a>` inline-flex, mb-2 mr-2. Tag = small rounded gray pill (UNSURE exact colors; see Common/Tag).
   **Right (`.media-overview-right`, w-full, lg:w-80, mt-8 lg:mt-0):**
   - **Collection banner** (if `collection`): `<a href="/collection/{collection.id}">` card mb-6: rounded-lg, bg-gray-800, ring-1 ring-gray-700, shadow; hover scale-105 ring-gray-500; background = collection backdrop (w1440_and_h320) object-cover with overlay `linear-gradient(180deg, rgba(31,41,55,.47) 0%, rgba(31,41,55,.80) 100%)`; content p-4 flex justify-between: left `{collection.name}`, right small Button "View" (globalMessages.view). NB: if `collection.backdropPath` null, URL becomes `.../undefined` (broken image on gray-800) — Castrarium should fall back to plain bg.
   - **Facts panel** `.media-facts` (rounded-lg, border gray-700, bg-gray-900, text-sm bold gray-300). Rows `.media-fact` = flex justify-between, px-4 py-2, border-b gray-700 (last none); label left (bold gray-300), value `.media-fact-value` right-aligned, ml-2, font-normal gray-400 text-sm (links hover:gray-100 underline). Rows in order:
     0. **Ratings strip** `.media-ratings` (flex centred, space-x-5, border-b; shown if voteCount>0 OR RT/IMDb data). Chips in order (each `<a target=_blank rel=noreferrer class="media-rating">` icon w-6 + score):
        - RT critics: if `rt.criticsRating && typeof rt.criticsScore==='number'` → icon RTRotten if criticsRating==='Rotten' else RTFresh; text `{criticsScore}%`; href `rt.url`; tooltip "Rotten Tomatoes Tomatometer".
        - RT audience: if `rt.audienceRating && audienceScore` → icon RTAudRotten if 'Spilled' else RTAudFresh; `{audienceScore}%`; href `rt.url`; tooltip "Rotten Tomatoes Audience Score".
        - IMDb: if `imdb.criticsScore` → IMDb logo + number as-is (e.g. 8.8); href `imdb.url`; tooltip "IMDB User Score – votes: {formattedCount}" where count = compact notation, max 1 fraction digit (e.g. "2.1M").
        - TMDB: if `voteCount` → TMDB logo + `Math.round(voteAverage*10)%`; href `https://www.themoviedb.org/movie/{id}?language={locale}`; tooltip "TMDB User Score".
        (For Castrarium without RT/IMDb source: only the TMDB chip. UNSURE whether Castrarium wants to keep RT/IMDb.)
     1. **Original Title** — only if `originalTitle && originalLanguage !== locale.slice(0,2)`; label "Original Title"; value `originalTitle`.
     2. **Status** — label "Status" (i18n.status); value raw TMDB `status` string ("Released", "Post Production", ...).
     3. **Release Date(s)** — label `{releaseCount, plural, one {Release Date} other {Release Dates}}`. Computed: region's release_dates filtered to `type>2 && type<6` (3 Theatrical, 4 Digital, 5 Physical), uniqBy type (keeps first of each type, TMDB order). If any: one line per release, right-aligned, icon (h-4 w-4; type 3 TicketIcon tooltip "Theatrical Release"; 4 CloudIcon "Digital Release"; 5 disc svg "Physical Release") + ml-1.5 date (`release_date` formatted as above, UTC). Else fallback to `data.releaseDate` single row (count 1) w/o icon. Hidden if neither.
     4. **Revenue** — if `revenue>0`: `Intl.NumberFormat(locale,{style:'currency',currency:'USD'})` e.g. "$1,000,000" — hmm, default fraction digits for USD =2 → "$100,853,753.00". (Seerr passes no maximumFractionDigits → shows ".00").
     5. **Budget** — if `budget>0`: same formatting.
     6. **Original Language** — if originalLanguage: link `/discover/movies/language/{iso}`; text = `Intl.DisplayNames(locale,{type:'language'}).of(iso)` else `spokenLanguages.find(iso_639_1===originalLanguage).name`.
     7. **Production Country/Countries** — label `Production {countryCount, plural, one {Country} other {Countries}}`; per country line right-aligned: flag (`country-flag-icons` 3x2 sprite, only if code in list) mr-1.5 + `Intl.DisplayNames(region)` fallback `c.name`. Not links.
     8. **Studio/Studios** — label `{studioCount, plural, one {Studio} other {Studios}}`; each studio `<a class=block href="/discover/movies/studio/{id}">{name}</a>`. Collapsing: `minStudios=3`; if `productionCompanies.length <= 4` show all; else show first 3 + button "Show More" (⇩ double chevron) / "Show Less" (⇧) toggle.
     9. **Currently Streaming On** — only if `watchProviders` has entry for streamingRegion (user → global → 'US') with non-empty `flatrate`; stacked layout (flex-col): label then row of 32x32 logos (`w45`), opacity-50 hover:100, tooltip=name, gap-5, wrap. (Not links.)
     10. **External links row** — `ExternalLinkBlock` (see §7), centred icons.
4. **Cast slider** (only if `credits.cast.length>0`): `.slider-header` with link `<a class="slider-title" href="/movie/{id}/cast"><span>Cast</span> ⮕(ArrowRightCircle h-6 w-6 ml-2)</a>` (text-xl/2xl bold gray-300, hover white). Then Slider of first **20** cast as PersonCard: `personId, name, subName=character, profilePath` (default width w-36 / md:w-44).
5. **Recommendations** MediaSlider (hideWhenEmpty): title "Recommendations", header link → `/movie/{id}/recommendations`; fetches `/api/v1/movie/{id}/recommendations?page=N`.
6. **Similar Titles** MediaSlider (hideWhenEmpty): title "Similar Titles", link `/movie/{id}/similar`.
7. Bottom spacer `.extra-bottom-space`.

### 1.2 sortCrewPriority (utils/creditHelpers.ts) — used by Movie AND TV
```
priorityJobs = ['Director','Creator','Screenplay','Writer','Composer','Editor','Producer','Co-Producer','Executive Producer','Animation']
filter(person => priorityJobs.includes(person.job))        // exact job match
sort by findIndex(job => job.includes(a.job))              // stable sort by priority index; note `job.includes(a.job)` is substring-of-priority-name, e.g. 'Producer' matches 'Producer' index 5 first (before 'Co-Producer'); 'Executive Producer' contains 'Producer' → but includes() checks priorityJob.includes(person.job) so 'Producer' person.job matches first priorityJob containing 'Producer' = 'Producer'(5). OK.
```
Result: all Directors first, then Screenplay, Writer, ... (order within same job = TMDB order). Duplicate (same person, multiple jobs) stays as separate li (key job+id). Show first 6.

### 1.3 Slider (Slider/index.tsx) — horizontal card strip
- Container `relative`; header chevron buttons absolutely at right (`right-0 -mt-10`, ChevronLeft/Right 24px, gray-400; disabled → gray-800).
- Scroller: `overflow-x-scroll` hidden scrollbar, `whitespace-nowrap`, `-my-2 -ml-4 -mr-4 px-2 py-2`; each item `inline-block px-2 align-top`.
- Arrow click: scrolls by `floor(containerWidth/cardWidth)` cards from card-aligned position, animated (react-spring, ~300ms); clamps 0..scrollWidth. Disabled state computed on scroll (debounced 50ms, margin 5px): isStart if scrollLeft<=5; isEnd if scrollLeft>=scrollWidth-clientWidth-5; both disabled if content fits.
- Empty: centred "No results." (i18n.noresults) mt-16 mb-16 (only when isEmpty true; MediaSlider passes isEmpty=false and hides itself via hideWhenEmpty instead).

### 1.4 MediaSlider (recommendations / similar)
- useSWRInfinite, `initialSize:2` pages: loads `?page=1` and `?page=2`; while shown titles<24 and size<5 and `totalResults > size*20` keeps loading next page (max 5 pages).
- `hideWhenEmpty` → returns null if page-1 results empty.
- Client filters (settings hideAvailable/hideBlocklisted/hideRequested — request-feature, omit).
- Shows first **20** as TitleCard; if linkUrl && titles.length>20 appends **ShowMoreCard** (w-36 md:w-44, 2x2 grid of next four posters (positions 20-23) at 30% opacity, centred ArrowRightCircle w-14 + bold text "See More") linking to linkUrl.
- TitleCard props: id, image=posterPath, summary=overview, title (movie.title|tv.name), userScore=voteAverage, year=releaseDate|firstAirDate, mediaType, status (mediaInfo), isAddedToWatchlist. Card (shared with Discover): poster 2:3 rounded-xl ring-1, top-left type badge (Movie/Series), top-right status badge/score; on hover overlay shows year, title, 3-line summary, request button. Click → `/movie/{id}` or `/tv/{id}`. (See existing discover spec for details; UNSURE of exact overlay markup.)

## 2. Series page — `/tv/:tvId`   (TvDetails/index.tsx)
Data: `GET /api/v1/tv/:id`; ratings `GET /api/v1/tv/:id/ratings` (RT only, shape = flat RTRating); seasons lazy: `GET /api/v1/tv/:id/season/:n`; sliders `/tv/:id/recommendations`, `/tv/:id/similar`.
Identical shell to Movie (backdrop, header, overview two-col, cast slider, 2 MediaSliders) with these differences:

### 2.1 Header
- h1 = `{name} (firstAirDate.slice(0,4))`.
- Attributes order: (1) **content rating** pill = `contentRatings.results.find(iso_3166_1===discoverRegion).rating`; (2) **Seasons count** `"{seasonCount, plural, one {# Season} other {# Seasons}}"` where seasonCount = seasons filter `seasonNumber!==0 && episodeCount!==0` (Specials excluded) — hidden if 0; (3) genres → `/discover/tv?genre={id}` joined ", ". (No runtime in attributes.)
- Actions: Watch Trailer etc. same logic.

### 2.2 Left column
- Tagline, "Overview" h2 (`components.TvDetails.overview`), overview / "Overview unavailable."
- **Crew block**: list = `createdBy.map(p=>({id,job:'Creator',name}))` (only if createdBy non-empty) **prepended** to `sortCrewPriority(credits.crew)`; first **6**; same markup; block only rendered when `sortedCrew.length>0` (note: if sortedCrew empty but createdBy non-empty → block hidden!). "View Full Crew" → `/tv/{id}/crew`.
  NB crew data for TV = `credits.crew` (plain /credits), cast = `aggregate_credits.cast`.
- Keywords → `/discover/tv?keywords={id}`.
- **Seasons** (`<h2 class="py-4">Seasons</h2>` = `seasonstitle`): vertical list (`space-y-2`) of accordion rows, **reversed** order (latest season first). Skips seasonNumber 0 unless setting `enableSpecialEpisodes` (Castrarium: UNSURE; default off→ hide Specials), skips `episodeCount===0`.
  - Row header (button, bg-gray-800, border gray-700, rounded-md; px-4 py-2; text-gray-200): left: text-lg `"Season {seasonNumber}"` (season 0 → "Specials") + dark Badge `"{episodeCount, plural, one {# Episode} other {# Episodes}}"`; right: availability badge(s) (request/Plex-dependent → omit) + chevron-down (h-6 w-6 gray-500, rotates 180° when open).
  - Availability badges (omit when no media server): Requested(primary)/Pending(warning)/Partially Available(success)/Available(success)/Deleted(danger); on <md replaced by StatusBadgeMini icon; 4K variants "4K {status}".
  - Panel (open): `rounded-b-md border border-t-0 border-gray-700 px-4 pb-2`, fade transition 100ms. Lazy fetches `/api/v1/tv/{id}/season/{n}` on first open (spinner while loading; error text "Something went wrong while retrieving season data."; empty → "Episode list unavailable.").
  - Episode list: `divide-y divide-gray-700`, **episodes reversed** (latest first). Each: flex-col (xl row) py-4; left flex-1: `<h3 class=text-lg>{episodeNumber} - {name}</h3>` + AirDateBadge (if `airDate`); then `<p>{overview}</p>` if overview; right: still image (`aspect-video`, xl:h-32, rounded-lg object-contain) if `stillPath`.
  - AirDateBadge: light Badge with formatted date (UTC long). Plus second light Badge when |airDate − todayUTC| ≤ 8 days: `"Aired {relativeTime}"` if airDate < today (diff<0) else `"Airing {relativeTime}"`; relativeTime = `Intl.RelativeTimeFormat(locale,{numeric:'auto'}).format(diffDays,'day')` ("yesterday", "tomorrow", "in 3 days", "today" for 0 → "Airing today").

### 2.3 Right column facts panel (no collection banner). Rows in order:
 0. Ratings strip: RT critics (if `criticsRating && !!criticsScore`), RT audience (if `audienceRating && !!audienceScore`), TMDB (`https://www.themoviedb.org/tv/{id}?language={locale}`). No IMDb chip for TV. RT href = `ratingData.url`.
 1. **Original Title** (`originalName`) if `originalName && originalLanguage !== locale.slice(0,2)`.
 2. **Series Type** → value "Anime" — only if keywords contain id **210024** (ANIME_KEYWORD_ID).
 3. **Status** = raw `status` ("Returning Series", "Ended", "Canceled", ...).
 4. **First Air Date** (`firstAirDate`) if present.
 5. **Next Air Date** — if `nextEpisodeToAir?.airDate && airDate !== firstAirDate`.
 6. **Episode Runtime** = `"{runtime} minutes"` of `episodeRunTime[0]`, if array non-empty.
 7. **Original Language** → link `/discover/tv/language/{iso}`.
 8. **Production Country/Countries** (flag + name).
 9. **Network/Networks** `{networkCount, plural, one {Network} other {Networks}}` — each `<a href="/discover/tv/network/{id}">{name}</a>` joined ", " (inline, NOT block).
 10. **Currently Streaming On** (flatrate in streamingRegion).
 11. External links row (tmdb, tvdb, imdb, RT, trakt, simkl; no letterboxd).
 NOT shown on the page (despite being in API): lastAirDate, numberOfSeasons/Episodes, inProduction, productionCompanies (studios), spoken languages, tagline-less. There is no "Seasons" or "Last Air Date" fact row.

### 2.4 Cast: "Cast" → `/tv/{id}/cast`; first 20 aggregate cast; PersonCard subName = `character` (= first role's character). Recommendations "Recommendations" → `/tv/{id}/recommendations`; Similar title **"Similar Series"** → `/tv/{id}/similar`.

## 3. Person page — `/person/:personId`  (PersonDetails/index.tsx)
Data: `GET /api/v1/person/:id`, `GET /api/v1/person/:id/combined_credits` (loaded separately; spinner shown below header while pending).
Layout (no `.media-page`; plain page):
1. **Faded backdrop**: absolute top-0 inset-x-0 h-96 z-0 ImageFader(isDarker) of up to **6** backdrops (`w1920_and_h800_multi_faces/{backdropPath}`) taken from `[...sortedCast, ...sortedCrew].filter(backdropPath)`; crossfade (opacity 300ms) cycling every DEFAULT_ROTATION_SPEED (UNSURE value, likely 6000ms); gradient `linear-gradient(180deg, rgba(17,24,39,.47) 0%, rgba(17,24,39,1) 100%)`.
2. **Header** (`relative z-10 mb-8 mt-4 flex flex-col items-center lg:flex-row`, lg:items-start when biography):
   - Profile photo (if `profilePath`): circle 9rem (lg 11rem), ring-1 gray-700, object-cover, mb-6 lg:mr-6.
   - Right block (text-center lg:text-left, gray-300):
     - Row: `<h1>` name (text-3xl lg:4xl white) ; on lg right side the media-type `<select>` (desktop) — on <lg the picker is rendered below attributes.
     - ExternalLinkBlock(mediaType="person", tmdbId=id, imdbId) (mt-3 mb-3; icons: TMDB `https://www.themoviedb.org/person/{id}?language={locale}`, IMDb `https://www.imdb.com/name/{imdbId}`).
     - Attributes line `.join(' | ')`: (a) if `birthday`: if `deathday` → `"{birthdate} – {deathdate}"` (en dash; both long UTC dates) else `"Born {birthdate}"`; (b) `placeOfBirth` if present. Then (if `alsoKnownAs.length`) next line `"Also Known As: {names}"` with names joined ", ".
     - **Media type picker**: icon (CircleStack) + `<select>` options `all`="All", `movie`="Movies", `tv`="Series" (i18n.all/movies/tvshows). Filters both lists client-side by `mediaType`.
     - **Biography** (if `biography`): `<p>` text-sm lg:text-base pt-2, clamped to **6 lines** with an "…" ellipsis icon (opacity .7→1 on hover); clicking anywhere on it toggles expand (200 lines) / collapse. No "show more" text label — click anywhere toggles. Left-aligned.
3. **Lists order**: if `knownForDepartment === 'Acting'` → [Appearances, Crew] else [Crew, Appearances]. (There is NO "Known For" slider on this page in Seerr; only the two grids.) Each section hidden if empty.
   - Section header `.slider-header > .slider-title` text: **"Appearances"** (`appearsin`) / **"Crew"** (`crewmember`). Not links.
   - Grid `ul.cards-vertical` (CSS grid, `repeat(auto-fill, minmax(9.375rem,1fr))`, gap 1rem) of `<li>` each with TitleCard (canExpand → fills cell; fields: id, title= movie? title : name, userScore=voteAverage, year= movie? releaseDate : firstAirDate, image=posterPath, summary=overview, mediaType, status) and below the card, centred truncate text-xs gray-300 line: cast → `"as {character}"` (if character); crew → `{job}`.
   - **Dedup/sort**: filter by media type; `groupBy(id)`; merge: cast → `character = all characters joined ", "`; crew → `job = all jobs joined ", "` (first entry's other fields). Sort descending by `voteCount` (null→0) (comparator returns -1 else 1 — i.e. unstable for ties).
   - No pagination (all credits rendered).
4. Loading spinner shown after header while combined credits loading.

## 4. Collection page — `/collection/:collectionId`  (CollectionDetails/index.tsx)
Data: `GET /api/v1/collection/:id`; genres `GET /api/v1/genres/movie` (for genre names). Same `.media-page` shell (backdrop `w1920_and_h800_multi_faces/{backdropPath}` + dark gradient, height 493).
- Header: poster (w600_and_h900_bestv2, fallback not-found png), `.media-title`: StatusBadge (aggregate; request feature → omit), `<h1>{name}</h1>` (no year), attributes: (1) `"{count} Movies"` (`numberofmovies`, count=parts.length), (2) union of unique `genreIds` across parts (order of first appearance) → links `/discover/movies/genre/{genreId}` (NB: different path form than movie page's `?genre=`; UNSURE if that route exists in Castrarium) joined ", " — only if genres list loaded and any part has genres. Attributes joined with `|`.
- Actions: Request Collection / blocklist (omit).
- Overview block (only if `overview`): `<h2>Overview</h2><p>{overview}</p>` (single column).
- `.slider-header > .slider-title` **"Movies"** (i18n.movies) — not a link; Slider (key "collection-movies") of TitleCards of `parts` (already sorted by release_date ascending server-side; `sortBy` of undefined/empty dates → lodash places undefined last). Empty → "No results.". Blocklisted parts hidden without permission.
- No cast/crew/recommendations sections.

## 5. Full-list pages
All: `<PageTitle [heading, title]>`; `<div class="mb-5 mt-1"><Header subtext={<a href=detail class="hover:underline">{title}</a>}>{heading}</Header></div>`. Header = `mt-8`, h2 `text-2xl sm:text-4xl bold gray-100` (class text-overseerr = brand colour) + subtext `mt-2 gray-400`. Loading → spinner; missing → 404.
| Route | Heading string | Subtext link | Data |
|---|---|---|---|
| `/movie/:id/cast` | "Full Cast" | `/movie/{id}` {title} | `credits.cast` all, PersonCard subName=character |
| `/movie/:id/crew` | "Full Crew" | same | `credits.crew` all (unsorted TMDB order, incl. duplicates per job), subName=job |
| `/tv/:id/cast` | "Full Series Cast" | `/tv/{id}` {name} | aggregate cast, subName=character |
| `/tv/:id/crew` | "Full Series Crew" | same | `credits.crew`, subName=job |
Grid `ul.cards-vertical` (auto-fill minmax 150px), `<li><PersonCard canExpand/></li>`; canExpand → card full cell width.
PersonCard: link `/person/{id}`; 2:3 card, rounded-xl, bg-gray-800 ring-1 gray-700, hover → scale-105 bg-gray-700 ring-gray-500; inside: circular photo (h-1/2, w-3/4, ring-1; `w600_and_h900_bestv2`), fallback UserCircle icon (gray); name bold truncate centred; subName (2-line clamp, text-sm gray-300); bottom gradient fade h-12 (`from-gray-900`, hover from-gray-800).
| `/movie/:id/recommendations` | "Recommendations" | movie link | `GET /api/v1/movie/:id/recommendations?page=N` infinite scroll |
| `/movie/:id/similar` | **"Similar Titles"** | movie link | `/movie/:id/similar` |
| `/tv/:id/recommendations` | "Recommendations" | tv link | `/tv/:id/recommendations` |
| `/tv/:id/similar` | **"Similar Series"** | tv link | `/tv/:id/similar` |
List pages use `useDiscover` + `ListView`: `ul.cards-vertical` of TitleCard(canExpand); infinite scroll (fetch next page when scrolled near bottom, 20 placeholder cards while loading); empty → centred "No results." (mt-64 text-2xl gray-400); fetch error → 500 error page. Blocklisted hidden w/o permission. (If `TitleCard`'s `isReachingEnd` = page>=totalPages.)

## 6. Link target table (all internal hrefs)
- Card (any TitleCard): `/movie/{id}` | `/tv/{id}`; PersonCard: `/person/{id}`.
- Movie genre `/discover/movies?genre={id}`; TV genre `/discover/tv?genre={id}`; Collection genres `/discover/movies/genre/{id}`.
- Keywords `/discover/movies?keywords={id}` | `/discover/tv?keywords={id}`.
- Language `/discover/movies/language/{iso}` | `/discover/tv/language/{iso}`; Studio `/discover/movies/studio/{id}`; Network `/discover/tv/network/{id}`.
- Crew name → `/person/{id}`; View Full Crew → `/movie|tv/{id}/crew`; Cast title → `/movie|tv/{id}/cast`; slider titles → `/movie|tv/{id}/recommendations|similar`.
- Collection banner → `/collection/{id}`.
- Full-list page subtext → `/movie|tv/{id}`.
- StatusBadge (admin) → `/{type}/{tmdbId}?manage=1`.

## 7. External links (ExternalLinkBlock) — row of grey logos `opacity-50 hover:opacity-100`, centred, gap 0.5rem (sm: 1.25rem), all `target=_blank rel=noreferrer`. In order (each conditional):
1. Media-server logo (w-12) → `mediaInfo.mediaUrl ?? mediaUrl4k` (Plex/Jellyfin/Emby; only when item is in library) — omit unless Castrarium has deep link.
2. **TMDB** (w-8) if tmdbId → `https://www.themoviedb.org/{movie|tv|person}/{tmdbId}?language={locale}`.
3. **TheTVDB** (w-9) if tvdbId && tv → `http://www.thetvdb.com/?tab=series&id={tvdbId}`.
4. **IMDb** (w-8) if imdbId → `https://www.imdb.com/title/{imdbId}` (person: `/name/{imdbId}`).
5. **Rotten Tomatoes** (w-14) if rtUrl → rtUrl (`https://www.rottentomatoes.com/m/{vanity}` | `/tv/{vanity}`).
6. **Trakt** (w-8) if imdbId (not person) → `https://trakt.tv/{movies|shows}/{imdbId}`.
7. **Simkl** (w-8) if imdbId → `https://api.simkl.com/redirect?to=Simkl&imdb={encodeURIComponent(imdbId)}`.
8. **Letterboxd** (w-8) if tmdbId && movie → `https://letterboxd.com/tmdb/{tmdbId}`.
IDs come from `externalIds.imdbId/tvdbId` (TMDB `external_ids`); person imdbId = `imdb_id` of person details.

## 8. Request/issue/Plex-dependent parts → what to do when absent
- **StatusBadge** (header, `.media-status`): reads `mediaInfo.status` (MediaStatus: 1 UNKNOWN, 2 PENDING, 3 PROCESSING, 4 PARTIALLY_AVAILABLE, 5 AVAILABLE, 6 BLOCKLISTED, 7 DELETED — UNSURE numbering, check server/constants/media.ts). Labels (`{status}` or `4K {status}`): Available (success green), Partially Available (success), Requested [for PROCESSING] (primary indigo) / "Processing" when download in progress, Pending (warning yellow), Blocklisted (danger red), Deleted (danger). `undefined`/UNKNOWN → renders nothing. Badge = pill `px-2 text-xs font-semibold rounded-full`, optional link (Play on Plex / Manage). If Castrarium has a library match it could show **Available** only; otherwise omit entirely (the `.media-status` div is empty).
- **RequestButton**, ManageSlideOver (cog), IssueModal ("Report an Issue" warning button), BlocklistModal (eye-slash "Add to Blocklist"), Watchlist star ("Add To Watchlist"/"Remove From Watchlist", hidden for Plex-type users) → all need request/user DB; omit.
- **PlayButton** (ButtonWithDropdown, as `<a target=_blank>`): list of links; first is the main button text (play icon/film icon + label), extra links in dropdown. Links: "Play on {Plex|Jellyfin|Emby}" (needs mediaUrl; omit), "Play 4K on …" (omit), **"Watch Trailer"** (FilmIcon). Trailer selection: `relatedVideos.filter(type==='Trailer').sort(by size asc).pop()` = highest-resolution Trailer; url = `https://www.youtube.com/watch?v={key}` (or settings.youtubeUrl+key). Button is `ghost` style. Absent → no PlayButton rendered (links empty → null). **Castrarium can keep Watch Trailer only.**
- Season availability badges/Requested/Pending (omit). 4K badges (omit).
- MediaSlider cards: `mediaInfo` status badge and "isAddedToWatchlist" on TitleCard (omit; `mediaInfo` absent → card shows no status).
- Collection: Request Collection buttons, partial blocklist (omit); StatusBadge aggregate (omit).
- Person: cards' `status` (omit).
- Ratings RT & IMDb: external proxies (RT via Algolia search; IMDb via Radarr proxy `api.radarr.video`); optional → absent ⇒ only TMDB chip (and strip hidden if voteCount==0 too).
- Auto-refresh of media while downloading (omit).
With all of the above absent the page = backdrop, poster, title/year, attributes, [trailer], overview, crew, keywords, [collection], facts, cast, recommendations, similar.

## 9. Server — exact TMDB calls (base `https://api.themoviedb.org/3`, query `api_key=…`, `language={req.query.language ?? user locale}`; TTL cache 43200s for details)
- **Movie** `GET /movie/{id}?language={l}&append_to_response=credits,external_ids,videos,keywords,release_dates,watch/providers&include_video_language={l}`. If language not 'en*' and no 'Trailer' in videos → 2nd call `GET /movie/{id}?language={l}&append_to_response=videos&include_video_language=en` and append English-only Trailers not already present (by key). Route also: if mapped `overview` empty → refetch with default (English) language and use its overview.
- **TV** `GET /tv/{id}?language={l}&append_to_response=aggregate_credits,credits,external_ids,keywords,videos,content_ratings,watch/providers&include_video_language={l}`; same English trailer fallback (append `videos` only). (Seerr strips `aggregate_credits.crew` and `credits.cast` from cache — unused.) Same English-overview fallback. (A TVDB metadata provider can replace this when configured; ignore.)
- **Season** `GET /tv/{id}/season/{n}?language={l}&append_to_response=external_ids`; each episode `still_path` → `https://image.tmdb.org/t/p/original/{still_path}` (note: concatenation yields double slash since TMDB path starts with "/").
- **Person** `GET /person/{id}?language={l}`; **Combined credits** `GET /person/{id}/combined_credits?language={l}`.
- **Collection** `GET /collection/{id}?language={l}`.
- **Recommendations** `GET /movie/{id}/recommendations?page={p}&language={l}` | `/tv/{id}/recommendations`; **Similar** `GET /movie/{id}/similar?page={p}&language={l}` | `/tv/{id}/similar`. (page defaults 1; route passes `Number(req.query.page)` — NaN if missing → falls to default? UNSURE; client always passes ?page=.)
- Genres `GET /genre/movie/list?language={l}` (Seerr route `/api/v1/genres/movie` returns `[{id,name}]`).
- Errors: any failure → HTTP 500 `{status:500,message:"Unable to retrieve movie."|"…series."|"…person."|"…combined credits."|"…collection."|"…movie recommendations."|"…similar movies."|"…series recommendations."|"…season."}`; client treats as not found.

## 10. Response JSON shapes (camelCase, as client uses; `?` optional/undefined omitted in JSON)
Helper types:
- `Genre {id,name}`; `Keyword {id,name}`.
- `Cast {id, castId, character, creditId, gender?, name, order, profilePath?}` (TV: aggregated — `character`=roles[0].character, creditId=roles[0].credit_id, `castId` likely undefined for aggregate).
- `Crew {id, creditId, department, gender?, job, name, profilePath?}`.
- `ProductionCompany {id, logoPath?, originCountry, name, description?, headquarters?, homepage?}` (TV maps only id,name,originCountry,logoPath).
- `TvNetwork {id, logoPath?, originCountry?, name, headquarters?, homepage?}`.
- `ExternalIds {imdbId?, freebaseMid?, freebaseId?, tvdbId?, tvrageId?, facebookId?, instagramId?, twitterId?}`.
- `WatchProviders {iso_3166_1, link?, buy?:[WatchProviderDetails], flatrate?:[WatchProviderDetails]}`; `WatchProviderDetails {displayPriority?, logoPath?, id, name}` (id=provider_id, name=provider_name).
- `Video {url?, site:'YouTube', key, name, size, type:'Trailer'|'Teaser'|'Clip'|'Featurette'|'Opening Credits'|'Behind the Scenes'|'Bloopers'}` (url = `https://www.youtube.com/watch?v={key}`).
- NOTE snake_case leaks that remain snake_case in JSON: `productionCountries[].iso_3166_1/name`, `spokenLanguages[].iso_639_1/name` (+`englishName` for TV), `releases.results[].iso_3166_1 / release_dates[].{certification,iso_639_1,note,release_date,type}`, `contentRatings.results[].{iso_3166_1,rating}`, `watchProviders[].iso_3166_1`, `createdBy[]` (raw TMDB: `{id, credit_id, name, gender, profile_path}` — mapped as `createdBy: show.created_by` unchanged! so field is `profile_path`, NOT profilePath).

### GET /api/v1/movie/:id → MovieDetails
`{id, adult, budget, genres[Genre], relatedVideos?[Video], originalLanguage, originalTitle, popularity, productionCompanies[], productionCountries[], releaseDate("YYYY-MM-DD"), releases:{results:[{iso_3166_1,release_dates:[{certification,iso_639_1?,note?,release_date(ISO datetime),type(1-6)}]}]}, revenue, spokenLanguages[], status, title, video, voteAverage, voteCount, backdropPath?, homepage?, imdbId?, overview?, posterPath?, runtime?, tagline?, credits:{cast[Cast],crew[Crew]}, collection?:{id,name,posterPath?,backdropPath?}, externalIds:ExternalIds, mediaInfo? (Seerr Media entity; absent in Castrarium), watchProviders?[], keywords[Keyword], onUserWatchlist?}`.

### GET /api/v1/tv/:id → TvDetails
`{createdBy[{id,credit_id,name,gender,profile_path?}], episodeRunTime:number[], firstAirDate?, genres[], relatedVideos?[], homepage, id, inProduction, languages:string[], name, networks[TvNetwork], numberOfEpisodes, numberOfSeasons, originCountry:string[], originalLanguage, originalName, tagline?, overview, popularity, productionCompanies[], productionCountries[], contentRatings:{results:[{iso_3166_1,rating}]}, spokenLanguages[{englishName,iso_639_1,name}], seasons[{airDate,episodeCount,id,name,overview,seasonNumber,posterPath?}], status, type("Scripted"…), voteAverage, voteCount, backdropPath?, lastAirDate, lastEpisodeToAir?:Episode, nextEpisodeToAir?:Episode, posterPath?, credits:{cast[Cast](from aggregate_credits), crew[Crew](from credits.crew)}, externalIds, keywords[], mediaInfo?, watchProviders?[], onUserWatchlist?}`
`Episode {id, name, airDate:string|null, episodeNumber, overview, productionCode, seasonNumber, showId, stillPath?, voteAverage, voteCount}`.
(Quirk: keywords for TV come from `keywords.results`; movie from `keywords.keywords`.)

### GET /api/v1/tv/:id/season/:n → SeasonWithEpisodes
`{airDate, episodes:[Episode] (stillPath is full URL `https://image.tmdb.org/t/p/original//xxx.jpg`), externalIds:ExternalIds, id, name, overview, seasonNumber, posterPath?}`.

### GET /api/v1/person/:id → PersonDetails
`{id, name, birthday("YYYY-MM-DD" or null), deathday(null if alive), knownForDepartment, alsoKnownAs?:string[], gender, biography, popularity, placeOfBirth?, profilePath?, adult, imdbId?, homepage?}`.

### GET /api/v1/person/:id/combined_credits
`{id, cast:[PersonCreditCast], crew:[PersonCreditCrew]}` — server drops `adult` items, and cast with `character==='Thanks'`, crew with `job==='Thanks'`.
`PersonCredit {id, originalLanguage, episodeCount, overview, originCountry:string[], originalName, voteCount, name, mediaType?('movie'|'tv'), popularity, creditId, backdropPath?, firstAirDate, voteAverage, genreIds?, posterPath?, originalTitle, video?, title, adult, releaseDate, mediaInfo?}`; Cast adds `character`; Crew adds `department, job`. (Movie credits populate title/releaseDate/originalTitle; TV credits populate name/firstAirDate/originalName/episodeCount.)

### GET /api/v1/collection/:id → Collection
`{id, name, overview?, posterPath?, backdropPath?, parts:[MovieResult…] sorted by TMDB release_date asc}`.
`MovieResult {id, mediaType:'movie', adult, genreIds:number[], originalLanguage, originalTitle, overview, popularity, releaseDate, title, video, voteAverage, voteCount, backdropPath?, posterPath?, mediaInfo?}`.

### GET /api/v1/{movie|tv}/:id/{recommendations|similar}?page=N
`{page, totalPages, totalResults, results:[MovieResult|TvResult]}`; `TvResult {id, mediaType:'tv', firstAirDate, genreIds, name, originCountry:string[], originalLanguage, originalName, overview, popularity, voteAverage, voteCount, backdropPath?, posterPath?, mediaInfo?}`. Movie results force `mediaType:'movie'`; TV result's mediaType = `media_type || 'tv'`.

### Ratings
- `GET /api/v1/movie/:id/ratingscombined` → `{rt?:RTRating, imdb?:IMDBRating}` (404 `{message:'No ratings found.'}` if neither). `GET /api/v1/movie/:id/ratings` → RTRating (404 if none). `GET /api/v1/tv/:id/ratings` → RTRating flat.
- `RTRating {title, year, criticsRating:'Certified Fresh'|'Fresh'|'Rotten', criticsScore, audienceRating?:'Upright'|'Spilled', audienceScore?, url}`. Audience rating = 'Upright' if audienceScore>=60 else 'Spilled'. RT lookup = Algolia search by title+year, jaro-distance scoring (MINIMUM_SCORE 0.175) — Castrarium can drop it.
- `IMDBRating {title, url:'https://www.imdb.com/title/{imdbId}', criticsScore, criticsScoreCount}` (from Radarr proxy `/movie/imdb/{imdbId}` MovieRatings.Imdb).

## 11. Client behaviours checklist (vanilla JS port)
1. Route → fetch details → render page skeleton (spinner) → render. 404/500 → "not found" page.
2. Movie: derive `releases` for region (default 'US'; Castrarium: make region a setting or use browser locale region), certification, filtered release types, collection banner.
3. TV: derive seasons list reversed; accordion with lazy season fetch; Specials hidden by default.
4. Sliders: horizontal scroller with chevron paging; cast 20 max; rec/similar 20 + "See More" tile (needs ≥21 loaded titles; loads up to 5 pages to try to get ≥24).
5. Person: filter select, dedupe+sort credits, bio clamp toggle, ImageFader of up to 6 backdrops.
6. Full-list pages: simple grids; rec/similar with infinite scroll.
7. Differences from the Seerr to watch for in Castrarium's existing tiles: clicking a tile must route to `/movie/{id}` or `/tv/{id}` using TMDB id; list tiles (recommendations/discover) and detail data both use TMDB ids and `mediaType`.

## UNSURE list
- Tag pill exact colours; ImageFader DEFAULT_ROTATION_SPEED; MediaStatus enum numbering; `/discover/movies/genre/{id}` route (collection page) vs `?genre=`; `page` NaN handling in recommendations route; exact TitleCard overlay markup (see discover spec); RT/IMDb semantic when Castrarium lacks those providers; whether Specials toggle (`enableSpecialEpisodes`) default is false (assumed).
