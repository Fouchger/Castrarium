# Feature: the Series library

| | |
|---|---|
| Status | Implemented (library, monitoring flags, Library Import; no downloading) |
| Owner | Fouchger |
| Verified against | `cfadd6b` (`dev`), `internal/server/library_series_{api,import,scan}.go`, migration `0012_series_library.sql`, `web/static/js/series.js`, `web/static/js/library.js` |
| Issues | [#2](https://github.com/Fouchger/Castrarium/issues/2) |
| Related | [Folders, External Folders and the Movies library](folders-and-movies.md) (root folders, the shared import and scan code), [HTTP API](../reference/api.md#the-series-library), [data model](../reference/data-model.md), [Discover and requests](discover-and-requests.md) |

## 1. Summary

Castrarium's own TV library, in the same shape as the [Movies library](folders-and-movies.md): series are rows in the
database, with seasons and episodes read from TMDB and the video files found in each series folder. A series gets in
from an approved or completed request, or by Library Import. The pages follow Sonarr's layout. Nothing is downloaded,
searched for or sent to Sonarr. Files are renamed only when an administrator asks, after a preview (section 5a). The user's wording is in [Series](../../wiki/Series.md).

Non-goals today: downloading, indexer search, quality profiles, renaming without a preview, history, custom filters, an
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

`seriesType` (standard, daily, anime) decides how files are numbered when they have no `S01E02` (see section 3). "Season folder" decides whether renamed files sit in season folders (section 5a) and has no other effect. `episodeOrder` chooses how seasons and episodes are numbered (section 4a). A scan or refresh never creates, moves or renames a file.
Tags are free text kept on the series (lower-cased, trimmed, 50 characters at most, de-duplicated, sorted).

## 4a. Episode order (#86)

A series is numbered in **aired order** by default. TMDB also keeps **episode groups** for some series (types: Original Air Date, Absolute, DVD, Digital, Story Arc, Production, TV), and a series can be switched to one of them. The choice is stored in `library_series.episode_order` as `aired` or `group:<TMDB group id>`; any other value is refused.

- **Listing.** `GET /library/series/{id}/episode-orders` returns the aired order and the series' TMDB groups (name, type, number of seasons and episodes), read from TMDB (cached as static data). Groups are sorted by type, and a name gets its type added when it does not already contain it. If TMDB cannot be reached, only the aired order is listed and the answer says `unavailable: true`.
- **Changing.** `PUT /library/series/{id}` with `episodeOrder` reads the chosen group from TMDB **first**; an order that cannot be read is not saved (502 "That episode order could not be read from TMDB.", the old order stays). It then renumbers the series: each group becomes a season by its order number (a group called Specials is season 0; two groups with one number keep the first), and the episodes are numbered 1 to n in the group's order, with their titles, overviews, air dates and runtimes from the group. Finale marks come from the group's episode types. The folder is then rescanned. Choosing the order already stored does nothing.
- **Files follow the order.** The scan matches files by the `S01E01` numbers in their names (section 3), so a series whose files are numbered in DVD order matches once DVD order is chosen, and a file named for another order stops matching. Nothing is renamed by the change. Preview Rename then names files with the chosen order's numbers and titles.
- **Monitoring.** An episode whose season and episode number stays the same keeps its monitored flag; an episode that moves is a new row, monitored like its season.
- **Refresh keeps the order.** A single refresh and Refresh All read the stored order.
- **Screens.** The Edit dialog's Episode Order select lists the orders (name, seasons and episodes) with a note that the episodes are renumbered and the files must follow the new order. The series page's Episode Order chip shows the group's name, or Custom Order until the name is read.
- **Limits.** Only TMDB groups are offered (Sonarr reads these orders from its own metadata service instead). If TMDB is unreachable while the dialog opens, only Aired Order shows. The dialog was checked for syntax only, not clicked in a browser (developer's PR note).
- **Licence.** The header of `library_series_order.go` names Sonarr's `Tv/SeasonType.cs`; the ledger has a row for it.

## 5. Library Import for TV

Admins only (the folder list is readable by any signed-in user). Same flow and page as [Movies](folders-and-movies.md#5-library-import),
for TV root folders.

- *Unmapped folder:* an immediate, non-hidden, non-system sub-folder of the root that is not a library series' path.
  Folders with no video in them still count.
- *Match* (up to five candidates): a TMDB id in the name, else an IMDb id, else `search/tv` on the cleaned title and year
  (retried without the year). Exact title and year within one year is preselected. The language is the `language`
  parameter (`en` if absent or not a code like `fr` or `de-DE`).
- *Import* takes up to 25 folders per call; the folder can be at any depth inside the root and need not contain video.
  **Metadata Language (#423)** offers 53 languages (it was 12), on the defaults bar, the row selector and the import dialog: the ISO 639-1 languages TMDB can answer in. **They were not compared with Sonarr's own list** (the developer could not), so the set is a best match for its 53 and is for the Tester to check. A matched row shows **Change match** and **View on TMDB** (MusicBrainz for artists). The import screen itself was not exercised against a live stack or a registered TV folder. Each is added with its own Monitor option, series type, season-folder flag and language (the language is set per series on the row; the page's language and Apply to Selected only set the default), then its episodes are
  stored, its folder scanned and monitoring applied. A series that was requested and has no folder is **given the folder**
  (it keeps source `request` and its episodes from pick-up). One that already has a folder is refused with its path.
- Import never moves, renames or copies files. Renaming is a separate action (section 5a).

## 5a. Renaming files (Preview Rename)

Castrarium writes to the disk here, and only here (besides the optional delete in section 6): on an explicit action, after a preview, with Sonarr's default names. Movies have the same action ([Folders and Movies](folders-and-movies.md)). It follows Sonarr's `RenameEpisodeFileService` and `EpisodeFileMovingService` (`internal/organize`, `library_series_rename.go`; see the ledger).

- **Subtitle files (#182, #333).** Each item also carries `extras: [{from, to, status}]`: the subtitle files beside the video, renamed with it by the same code as for movies (rules in [Folders and Movies](folders-and-movies.md#4-the-movies-library)); the answer adds `extrasRenamed` and `extrasNotRenamed`. `TestSeriesRenameExtras` covers preview, apply, a file already at the new name, and never overwriting.
- **Preview.** `GET /library/series/{id}/rename` (sign-in) lists the files whose name would change: `{items: [{fileId, seasonNumber, episodeNumbers, from, to, status}]}`, paths relative to the series folder. `status` is `rename`, `exists` (a file with the new name is already there), `conflict` (two files would get the same name) or `missing` (the file is not on disk). Errors: 404 `Series not found.`; 409 `This series has no folder yet.`, `The series folder is not there.` or `The series folder is not inside a root folder.`
- **Apply.** `POST /library/series/{id}/rename` (`MANAGE_SETTINGS`), body `{fileIds}` (1 to 5000, else 400). The names are worked out again, so a file that changed since the preview is skipped, not renamed to a stale name. The reply is `{renamed, results: [{fileId, status}]}` with `renamed`, `exists`, `conflict`, `missing`, `failed` or `unchanged` (ticked, but no longer a file that needs renaming). A renamed file's `relative_path` is updated; folders the move empties are removed, but never the series folder.
- **Names** come from the [Naming settings](naming-settings.md) (Settings > Naming); what follows is what the defaults give. Standard and anime: `{Series Title} - S{season:00}E{episode:00} - {Episode Title} {Quality Full}`. Daily series (when the episode has an air date): `{Series Title} - {Air-Date} - {Episode Title} {Quality Full}`. A file with several episodes uses `S01E02-E03` and joins the titles with ` + `. The quality is the one the scan read (left out when Unknown). Characters a file name cannot hold are replaced as Sonarr does (`: ` becomes ` - `, `?` becomes `!`, and so on), and the name is cut to fit 240 bytes with its extension. The file goes in `Season N` (`Specials` for season 0) when the series' **Season Folder** setting is on, otherwise straight in the series folder (so turning it off moves files up and removes the empty season folders).
- **Safety** (`internal/organize`). A move stays inside the series folder: paths must be relative with no `..`; only regular files are moved, links are not followed, the folder of the new name must resolve inside the series folder, and an existing file is never overwritten.
- **After a rename**, a refresh keeps the quality, codecs, languages and release group the old name said when the new name lacks them (the scan upsert no longer erases a tag).

**Quality profile (#426).** A library series has a quality profile of its own ([discover-and-requests](discover-and-requests.md) section 5): a new series takes the default of its kind, or the profile its request asked for, and series that existed when migration 0024 ran got the default. The series header shows it, Edit Series has a selector (None clears it), and Series Library Import has one in the defaults bar and on each row (**Apply to Selected**). On the Series page, *Show Quality*, the Quality sort and the table column are now **Quality Profile** and use the profile name; the best file quality chip stays in the series header. `qualityProfileId` is on the series editor API and both imports; the bulk *Edit Selected* dialog has no profile field yet (#430). A profile is a name only until the downloader (#281).

**Detail page changes (#422).** Dates show a two-digit day ("06 Apr 2025") everywhere on the Series pages (still the en-GB style, not the user's locale, #95). **Manage Episodes** has Sonarr's columns: Relative Path, Season, Episodes, Release Group, Quality, Languages and Size. The episode dialog adds Network, Media Info (resolution, video and audio codec), Languages and Release Group. The previous and next series links and the Runtime in the header were already there. Left as the issue says: Edit and Delete stay toolbar buttons (no More menu) unless Fouchger says otherwise, and the episode dialog's History and Search tabs, Search Monitored and History need the downloader (#137, #204, #281). Checked in a browser with a stubbed series only, not a live stack.

**Status Chip (#437).** The Options menu has **Status Chip**: tick Continuing, Upcoming and/or Ended and posters of series with that status get a small coloured chip in the top-left corner (default none, saved in the browser like the other options). Sonarr's **Deleted** is left out: a series has no such state here. Sort already has all 18 of Sonarr's entries (added in #436). RSS Sync, Upcoming Only (keep or remove) and Show Banners wait for Fouchger; Show Search needs the downloader. Browser-checked with three stubbed series only.

## 6. Deleting

`DELETE /library/series/{id}` removes the row and its seasons, episodes and file rows, and keeps requests and files. With
`deleteFiles=true` and a path it runs `RemoveAll` on the series folder, the only place the series code touches the disk,
and only if the folder is strictly inside a registered TV root after symlinks are resolved, is a directory, and holds no
other library series. A folder outside any TV root is refused and the series is **not** deleted. Bulk delete does the same
for each series and reports the failures.

Every delete also records the series in `library_series_dismissed`. A series that came from a request is then not picked
up again until a request for it with status approved or completed is **updated after** the delete.

### Manage Episodes: deleting episode files (#255, #318)

`POST /library/series/{id}/files/delete` (`MANAGE_SETTINGS`) with `{fileIds}`, 1 to **5000** (400 otherwise): removes the ticked episode files **from disk and from the library**. Only **regular files inside the series folder**, reached without following a link, are removed (a link is not followed and its target stays); anything else answers per file `unknown` or a reason, and nothing outside this series' folder is touched. The episode itself stays (monitored or not) and shows **Missing**; a later scan does not bring the file back because it is gone. 404 when the series is unknown, 409 when it has no folder, the folder is gone or is not inside a root folder; a viewer gets 403. The answer is `{results: [{fileId, status}], deleted}`.

## 7. Availability elsewhere

A library series **does not** change Discover, title pages or request statuses: `title_state.go` and `requests_manage.go`
read only the movie library. The Series page links to the title's Discover page. A TV root folder in use by series cannot
be deleted or have its kind changed.

## 8. Pages

- `#/series`: Posters (default), Table or Overview; sort (18 options), filter (All, Monitored Only, Unmonitored Only,
  Continuing Only, Upcoming Only, Ended Only, Missing Episodes), *Options* for posters, *Table Options* for columns, an A to Z bar when
  sorted by title. All series load at once (the route can page, the page does not use it). A series whose TMDB status is Planned, In Production or Pilot and has not aired shows as **Upcoming** (own label and tooltip); Continuing Only no longer includes it. Choices are kept in the browser (`castrarium.seriesView`).
  **Custom Filters (#420):** the Filter menu lists the saved filters and a *Custom Filters* entry that opens a dialog to add, edit and delete them. A filter is a label and one or more conditions, all of which must hold: Monitored, Status, Series Type, Title, Network, Original Language, Certification, Path, Genres, Tags, Year, Rating, Runtime, Seasons, Episode Files, Missing Episodes, Size on Disk, Added (days ago), each with the operators that fit. They are kept in the browser with the other Series page settings, not on the server. **Table columns:** 23 (eight added: Status, Series Type, Runtime, Certification, Episode Count, Latest Season, First Aired, Last Aired), each movable up or down in Table Options; the table keeps the order. **Search (#419, as Sonarr):** on this page and a series page the header box lists **EXISTING SERIES** (up to six library series matched loosely on the title and on `alternateTitles`, best first: exact, starts with, a word starts with, contains, then misspellings, so "braking bd" finds Breaking Bad; numbers count; "Also known as ..." shows when it matched by another name) and **ADD NEW SERIES** ("Search for <text>", which opens Search Results, see [Discover and requests](discover-and-requests.md)). Up and Down move, Enter opens the highlighted entry (a library match first, else add new), Escape and the clear button close the list. The list matches the library held in the browser (fetched when you type, kept 30 seconds). Other names come from TMDB's `alternative_titles` when a series is added or refreshed and are stored in `library_series.alt_titles` (migration 0021): **a series already in a library has none until it is refreshed** (Update All, or Refresh & Scan). The Movies page does not have this search yet. Only a browser check with a stubbed library of three or four series was done, not a live stack or real TMDB.
  With Manage Settings: Update All, Select Series (bulk Edit, Set Tags, Update Monitoring, Delete), and per-item Refresh
  and Edit.
- `#/series/{id}`: header, seasons (newest first, the latest expanded, Specials last) with episode tables, a monitor
  toggle per season and per episode, and with Manage Settings Refresh & Scan, Preview Rename, **Manage Episodes**, **Episode Monitoring** (it was called Series Monitoring; #422, as Sonarr), Edit and Delete. **Manage Episodes** (also on each season that has files) opens a dialog listing the series' episode files with a season filter, tick boxes, Quality and Size and a red **Delete** that is enabled only when something is ticked; each season header also has **Preview Rename**, which opens scoped to that season. The episode table has a **Table Options** gear (Path, Relative Path, Runtime, Quality, Size, Video Codec, Audio Codec, Languages, Release Group; kept in the browser) and a per-row **Episode details** button; an Unaired episode shows a clock icon and a Missing one a warning icon. The header shows chips for the **series type**, **tags**, the **next airing** and the **free space** of the root folder beside the path. A Links
  menu opens TheTVDB, IMDb, TMDB, Trakt and MDBList in a new tab.
- `#/series/import`, `#/series/import/{rootId}` or `all`: Library Import (Manage Settings), the same layout as the movie import. The intro tip on each import page names its own item type (movies, series or artists) (#366).
- `#/music` is the [Music library](music-library.md).

**Tested:** `TestSeriesDeleteFiles` (permissions, unknown id, a link is not followed and its target stays, unticked files stay, rows removed) and `TestRemove` (path escapes, links, folders, already gone). The page was checked in a browser on a throwaway stack (an 11-file series and a 23-season, 466-episode one that renders 542 rows in about 130 ms); **an actual Delete was not tried in the browser** (the test library was mounted read-only), only in the Go tests.

## 9. Data and API

[Data model](../reference/data-model.md): `library_series`, `library_seasons`, `library_episodes`, `library_episode_files`.
[API](../reference/api.md#the-series-library). Reading needs sign-in, writing `MANAGE_SETTINGS`.

## 10. Configuration and security

No new settings or outbound hosts: TMDB through the existing client (`/tv/{id}`, `/tv/{id}/season/{n}`, `search/tv`,
`find`). Writes need `MANAGE_SETTINGS`; the editor routes accept up to 2000 series (the ids have to fit the 16 KB body; the page splits a bigger selection into several requests). The only disk write is the guarded
delete above.

## 11. Tests

`TestParseEpisodes` and `TestSeriesLibraryImportEditDelete` (permissions, lists, lookup, import and its per-item errors,
every monitoring mode, edit and tag validation, refresh, root in use, delete with and without files, bulk delete). `TestSeriesRenameFiles` (preview, a taken name, apply, refresh keeps the codec, Season Folder off) and the `internal/organize` tests (names, and mover safety: no overwrite, no `..`, no absolute paths, pruning). Not
covered: request pick-up, adopting a requested series on import, the nested-series delete refusal, symlink escape and the
refresh routes.

## 11a. Specified, not built yet (from the test pack)

`scripts/test/install/series-sweep.js` compares the Series pages with Fouchger's live Sonarr 5.0.0.3250 (read only). Its `DIFF` checks that are **built** now are S-DIFF-2, 5 and 9, D-DIFF-1 and 4, and I-DIFF-1 to 3 (the quality profile, Quality Profile wording, header search, Episode Monitoring, the 53 languages and the import wording). Still **not built** (each a `DIFF` check that fails on purpose):

| Check | Expected | Status and issue |
|---|---|---|
| S-DIFF-1 | A toolbar **RSS Sync** button | Waits for Fouchger (#420) and the downloader |
| S-DIFF-3 | The Filter menu has Custom Filters (built) and **no "Upcoming Only"** | Custom Filters are built; removing Upcoming Only waits for Fouchger (#420) |
| S-DIFF-4 | Options has **Show Search** (Quality Profile and Status Chip are built) | Needs indexers and a downloader (v0.0.5) |
| S-DIFF-6 | Table Options has Show Banners, Show Search and about 30 columns (23 are built) | Banners: TMDB has none, Fouchger to decide (#420); columns that need the downloader are skipped |
| S-DIFF-7 | The select-mode footer also has **Rename Files** and **Delete Files** | Not built (#420, #430) |
| S-DIFF-8 | The bulk Edit dialog has **Language** and **Quality Profile** | Not built (#426, #430) |
| D-DIFF-3 | A **History** button on the series page (the previous and next links are built) | Needs the downloader (#137, #204, #281) |

The checks of the built parts (S-01 to S-15, D-01 to D-06, I-01 to I-03) are described in sections 8 and 5 and pass on 0.0.4.

## 12. Known gaps

- **Not done from #420:** Show Search (needs indexers and a downloader, v0.0.5), Status Chip and Show Banners (unclear what Sonarr's Status Chip shows; TMDB has no series banners), RSS Sync and the "Upcoming Only" filter (Fouchger's decisions), the 19th sort option (Castrarium has 18; the issue does not name it), and columns that need the downloader.
- Monitoring has no effect yet, and there is no downloading or search. Preview Rename does not rename the series folder yet, and only subtitle files (not other sidecar files such as `.nfo`) are renamed with the video (#333).
- Changing the root folder (bulk or single) does not move files or the path **unless Move Files is ticked** ([Move Files](folders-and-movies.md#4a-move-files-101)). Without it, changing only the root is refused (400) when the series' folder is not inside it; the bulk editor checks every series first and changes nothing if any does not fit. Send a path inside the new root too.
- Update Monitoring on several series sends one request per series (Music now has a single bulk route).
- The Series page loads the whole library at once (the route supports `limit` and `offset`, the page does not use them).
- A TV request is picked up by TMDB id only, and pending (status 1) or declined requests are not. Season choices only set the monitoring when the series is first added.
