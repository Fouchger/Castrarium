# Feature: the Series library

| | |
|---|---|
| Status | Implemented (library, monitoring flags, Library Import; no downloading) |
| Owner | Fouchger |
| Verified against | `98da309` (`dev`), `internal/server/library_series_{api,import,scan}.go`, migration `0012_series_library.sql`, `web/static/js/series.js`, `web/static/js/library.js` |
| Issues | [#2](https://github.com/Fouchger/Castrarium/issues/2) |
| Related | [Folders, External Folders and the Movies library](folders-and-movies.md) (root folders, the shared import and scan code), [HTTP API](../reference/api.md#the-series-library), [data model](../reference/data-model.md), [Discover and requests](discover-and-requests.md) |

## 1. Summary

Castrarium's own TV library, in the same shape as the [Movies library](folders-and-movies.md): series are rows in the
database, with seasons and episodes read from TMDB and the video files found in each series folder. A series gets in
from an approved or completed request, or by Library Import. The pages follow Sonarr's layout. Nothing is downloaded,
searched for, renamed or sent to Sonarr. The user's wording is in [Series](../../wiki/Series.md).

Non-goals today: downloading, indexer search, quality profiles, renaming, Manage Episodes, history, custom filters, an
"Add series" search.

## 2. How a series gets in

1. **Request pick-up.** A TV request with status 2 (approved) or 5 (completed) and no library row is added as source
   `request`, monitored, with no folder, in the **first TV root folder** (lowest id; none if there is none), with every
   season and episode read from TMDB (cached). Every season and episode is stored, but only the seasons named by the approved or completed requests for that series (all such requests together) are monitored; a request with no seasons asks for all. This is applied once, when the series is first added: a later request for more seasons does not change an existing series. Up to 8
   series per pass, 20 seconds. It runs at startup (30 seconds, needs the database and TMDB), on every `GET
   /library/series` and on `POST /library/series/refresh`. A TMDB failure skips that series until a later pass. A series that was deleted from the library is not added again until its request is updated later (section 6). Each pass also reads the episodes of up to 8 series that have none (a TMDB read that failed earlier). There is no timer.
2. **Library Import** (section 5). Source `import`.

## 3. Scanning

A series with a root folder and no path looks for `<root>/<Title (Year)>` (same name rules as movies) and adopts it if it
exists inside the root and no other series uses it. Only the database changes.

The folder is walked, symlinks not followed, for files ending `.mkv .mp4 .avi .m4v .mov .ts .wmv .m2ts .mpg .mpeg`. The
same extras, samples, trailers and dot-folders as movies are skipped. A file counts only if an episode number can be
read from its name:

1. `S01E02`, with several episodes (`S01E02E03`, `S01E02-E04`, `S01E02-03`; a range is expanded when the end is higher
   and less than 30 away). The season comes from the `S`.
2. `1x02`.
3. Inside a season folder (`Season 1`, `Series 1`, `S01`, or `Specials` for season 0, the file's *immediate* folder):
   `E05`, `Ep05` or `Episode 05`.

A name with an `S01E02` wins over the folder. For a series whose type is **daily**, a file the `S01E02` rules cannot read is matched by air date (`Show.2024.03.15.mkv`) against the series' episodes. For **anime**, it is matched by absolute number (`[Group] Show - 012 [1080p].mkv`, or a range `012-014`; also `E012`, `Ep012`, `Episode 012`): the absolute number counts regular seasons (not Specials) in aired order from 1, and a range does not cross seasons (`library_series_numbering.go`). Standard series are unchanged. Quality, codecs, languages and release group come from the file name as for movies.

A rescan upserts the files found and **deletes the file rows that are no longer there**; if the folder is missing or the
series has no path, all its file rows go. Episodes, seasons and monitoring are never touched. A missing (for example
unmounted) folder therefore empties the series' files at the next scan; an unreadable one returns an error and keeps
them. Scans run on import, on `PUT` with a root or path change, on Refresh & Scan and on Update All. Nothing runs on a
timer and new files in a folder are not noticed until one of those happens.

## 4. Monitoring

Monitoring is a flag on each episode, each season and the series. Nothing acts on it yet (there is no download), so it is
bookkeeping for the Sonarr-style pages. Choosing a **Monitor** option re-sets every episode of the series (except the two
specials options):

| Option | Episodes monitored afterwards |
|---|---|
| `all` | Every episode except specials (season 0) |
| `future` | Season 1 and up, not yet aired or with no air date |
| `missing` | Season 1 and up with no file |
| `existing` | Every episode that has a file (specials included) |
| `recent` | Season 1 and up, aired in the last 90 days, plus not yet aired |
| `pilot` | Only the first episode of the lowest season 1 and up |
| `firstSeason` | Every episode of the lowest season 1 and up |
| `lastSeason` | Every episode of the highest season (specials included in the choice of "highest") |
| `monitorSpecials` / `unmonitorSpecials` | Only the specials change; everything else is left as it is |
| `none` | Nothing; the series becomes unmonitored |
| `noChange` | Accepted by `PUT .../monitoring`, does nothing; refused by Library Import |

A season is monitored if any of its episodes is. Every option except `none` and the two specials options also sets the
series monitored. A **new season** found on refresh is monitored only if the series is monitored, the season is 1 or up,
and "Monitor New Seasons" is `all`; existing episodes keep their flags on refresh. Setting a series to unmonitored clears
every episode and season; setting it monitored again re-monitors every season and episode **except Specials**, whatever they were before. Only a real change of the series' monitored flag does this: saving the Edit window with the switch unchanged leaves episodes alone.

`seriesType` (standard, daily, anime) decides how files are numbered when they have no `S01E02` (see section 3). "Season folder" and `episodeOrder` (only `aired`) are stored and have no effect: Castrarium creates and moves no files.
Tags are free text kept on the series (lower-cased, trimmed, 50 characters at most, de-duplicated, sorted).

## 5. Library Import for TV

Admins only (the folder list is readable by any signed-in user). Same flow and page as [Movies](folders-and-movies.md#5-library-import),
for TV root folders.

- *Unmapped folder:* an immediate, non-hidden, non-system sub-folder of the root that is not a library series' path.
  Folders with no video in them still count.
- *Match* (up to five candidates): a TMDB id in the name, else an IMDb id, else `search/tv` on the cleaned title and year
  (retried without the year). Exact title and year within one year is preselected. The language is the `language`
  parameter (`en` if absent or not a code like `fr` or `de-DE`).
- *Import* takes up to 25 folders per call; the folder can be at any depth inside the root and need not contain video.
  Each is added with its own Monitor option, series type, season-folder flag and language (the language is set per series on the row; the page's language and Apply to Selected only set the default), then its episodes are
  stored, its folder scanned and monitoring applied. A series that was requested and has no folder is **given the folder**
  (it keeps source `request` and its episodes from pick-up). One that already has a folder is refused with its path.
- Files are never moved, renamed or copied.

## 6. Deleting

`DELETE /library/series/{id}` removes the row and its seasons, episodes and file rows, and keeps requests and files. With
`deleteFiles=true` and a path it runs `RemoveAll` on the series folder, the only place the series code touches the disk,
and only if the folder is strictly inside a registered TV root after symlinks are resolved, is a directory, and holds no
other library series. A folder outside any TV root is refused and the series is **not** deleted. Bulk delete does the same
for each series and reports the failures.

Every delete also records the series in `library_series_dismissed`. A series that came from a request is then not picked
up again until a request for it with status approved or completed is **updated after** the delete.

## 7. Availability elsewhere

A library series **does not** change Discover, title pages or request statuses: `title_state.go` and `requests_manage.go`
read only the movie library. The Series page links to the title's Discover page. A TV root folder in use by series cannot
be deleted or have its kind changed.

## 8. Pages

- `#/series`: Posters (default), Table or Overview; sort (18 options), filter (All, Monitored Only, Unmonitored Only,
  Continuing Only, Upcoming Only, Ended Only, Missing Episodes), *Options* for posters, *Table Options* for columns, an A to Z bar when
  sorted by title. All series load at once (the route can page, the page does not use it). A series whose TMDB status is Planned, In Production or Pilot and has not aired shows as **Upcoming** (own label and tooltip); Continuing Only no longer includes it. Choices are kept in the browser (`castrarium.seriesView`).
  With Manage Settings: Update All, Select Series (bulk Edit, Set Tags, Update Monitoring, Delete), and per-item Refresh
  and Edit.
- `#/series/{id}`: header, seasons (newest first, the latest expanded, Specials last) with episode tables, a monitor
  toggle per season and per episode, and with Manage Settings Refresh & Scan, Episode Monitoring, Edit and Delete. A Links
  menu opens TheTVDB, IMDb, TMDB, Trakt and MDBList in a new tab.
- `#/series/import`, `#/series/import/{rootId}` or `all`: Library Import (Manage Settings), the same layout as the movie import.
- `#/music` is the [Music library](music-library.md).

## 9. Data and API

[Data model](../reference/data-model.md): `library_series`, `library_seasons`, `library_episodes`, `library_episode_files`.
[API](../reference/api.md#the-series-library). Reading needs sign-in, writing `MANAGE_SETTINGS`.

## 10. Configuration and security

No new settings or outbound hosts: TMDB through the existing client (`/tv/{id}`, `/tv/{id}/season/{n}`, `search/tv`,
`find`). Writes need `MANAGE_SETTINGS`; the editor routes accept up to 2000 series (the ids have to fit the 16 KB body; the page splits a bigger selection into several requests). The only disk write is the guarded
delete above.

## 11. Tests

`TestParseEpisodes` and `TestSeriesLibraryImportEditDelete` (permissions, lists, lookup, import and its per-item errors,
every monitoring mode, edit and tag validation, refresh, root in use, delete with and without files, bulk delete). Not
covered: request pick-up, adopting a requested series on import, the nested-series delete refusal, symlink escape and the
refresh routes.

## 12. Known gaps

- Monitoring has no effect yet, and there is no downloading, search or rename. Season folder and episode
  order do nothing.
- Changing the root folder (bulk or single) never moves files or the path. Changing only the root is refused (400) when the series' folder is not inside it; the bulk editor checks every series first and changes nothing if any does not fit. Send a path inside the new root too.
- Update Monitoring on several series sends one request per series (Music now has a single bulk route). The page never polls the refresh status route.
- The Series page loads the whole library at once (the route supports `limit` and `offset`, the page does not use them).
- A TV request is picked up by TMDB id only, and pending (status 1) or declined requests are not. Season choices only set the monitoring when the series is first added.
