# Feature: folders, External Folders and the Movies library

| | |
|---|---|
| Status | Implemented (Movies; the Series library is in [its own page](series-library.md), the Music library is in [its own page](music-library.md)) |
| Owner | Fouchger |
| Verified against | `538db6f` (`dev`), `internal/server/{folders_api,host_browse,library_movies_*}.go`, `internal/dockerctl`, `internal/store/folders.go`, `docker-compose.yml`, `Dockerfile`, `web/static/js/{folders,library}.js` |
| Issues | [#2](https://github.com/Fouchger/Castrarium/issues/2) |
| Related | [ADR 0003: Docker access](../adr/0003-docker-access-for-external-folders.md), [HTTP API](../reference/api.md), [data model](../reference/data-model.md), [configuration](../reference/configuration.md), [Discover and requests](discover-and-requests.md) |

## 1. Summary

An administrator registers **root folders**: places under `/data` that hold one kind of media. A host folder (a local
disk path, or a NAS share mounted on the host) is first made visible to the app as an **External Folder**. The Movies
page lists a **library** of movies kept in the database: approved movie requests appear in it as *Requested*, and
**Library Import** adds movies already sitting in a root folder. A video file found in a movie's folder makes the
title *Available* everywhere in the app. The user's wording is in [Folders](../../wiki/Folders.md) and
[Movies](../../wiki/Movies.md).

## 2. Goals and non-goals

Goals: a library that works without Radarr and without a media server's own scan; folders chosen in Settings instead
of by editing compose files.

Non-goals today: downloading, searching indexers,
moving files between folders, renaming without a preview, watching folders for new files, scheduled scans.

## 3. Folders

```mermaid
flowchart LR
    host["Host folder<br/>/mnt/nas/movies"] -->|"External Folder:<br/>bind mount, app restarts"| data["/data/movies<br/>in the app"]
    data -->|"Root Folder (holds Movies)"| lib["Movies library"]
    data2["/data (the data folder itself)"] -.->|"not allowed as a root"| lib
```

*Caption: a host folder must be mapped in before it can be a root folder. A root folder must be inside `/data` and
not be `/data` itself.*

**Root folder** (`root_folders`): a path, a kind (`movie`, `tv`, `music` or `other`) and a label. Rules on adding:
absolute, inside `/data`, not `/data` itself, exists as a folder, still inside `/data` after symlinks are resolved,
unique, and **not nested in or containing another root of any type**. Writability is not checked. Free and total space
come from the file system on every read (zero on Windows). A root cannot be deleted, or have its kind changed, while
library movies use it. `movie`, `tv` and `music` roots are used by the three libraries; `other` roots by nothing.

**External Folder** (`external_mounts`): a name (`a-z`, `0-9`, `-`, `_`, up to 63) and an absolute **host path**. It
appears in the app as `/data/<name>`, and a root folder is created there. Adding, changing the host path and removing
one each rewrite `docker-compose.override.yml` in the project folder and restart the app (a few seconds). Changing only
the kind does not restart. Nothing on the host is touched, and the host path's existence is not checked (Docker normally creates a missing bind source as an empty folder). If the restart fails the mapping stays saved and the page says to run
`docker compose up -d` on the host. External Folders are unavailable, with the reason shown, unless the Docker access
in [ADR 0003](../adr/0003-docker-access-for-external-folders.md) is configured (`DOCKER_HOST`, `CASTRARIUM_HOST_DIR`, the
project folder mounted and the proxy reachable). All of this needs `MANAGE_SETTINGS`, and every change is logged with
the user's id.

**Browsing.** Two pickers list folder names only (never files): inside the app, below `/data`; and on the host, only
below `/mnt` and `/srv`, through read-only mounts at `/hostfs/mnt` and `/hostfs/srv` that exist only when
`CASTRARIUM_HOSTFS_MNT` and `CASTRARIUM_HOSTFS_SRV` are set. Dot-folders are hidden and symlinks that lead outside are
refused. On Windows and macOS there is nothing to browse: the host path is typed (`D:/media/movies`). A typed host
path is **not** limited to `/mnt` and `/srv`.

**Mounting a NAS.** `scripts/setup-shared-drive.sh` is an optional script for a Linux host. As root it installs
`cifs-utils`, asks for the NAS address, shares, and a user name and password, writes the credentials to
`/etc/samba/credentials-<host>` (mode 600), adds `cifs` lines to `/etc/fstab` and runs `mount -a`. It is SMB only, does
not touch Docker, is not run by the installer, and has not been tested against a real NAS. A Windows version is not
written (see `TODO.md`).

## 4. The Movies library

Tables: `library_movies` (one row per movie, keyed by TMDB id) and `library_movie_files` (one row per video file found).

**How a movie gets in.**

1. *A movie request is approved* (by auto-approve, by Approve, or by Retry), or already was: the movie is added with
   source `request`, monitored, in the first movie root (lowest id) or none, with metadata from TMDB. This also runs when
   the Movies list is opened, on Update All, and once at startup. Each pass looks up at most 25 titles (20 seconds); a
   backlog clears over several passes, and when TMDB fails the row is a placeholder `Movie <id>` that a later pass fills in.
2. *Library Import* (section 5).
3. Nothing else. There is no scan for new movies in the folders, no file watcher and no schedule. **Update All** and
   **Refresh & Scan** only look again at movies already in the library.

**Finding files.** For a movie with a folder, the folder is walked (symlinks are not followed) for files ending in
`.mkv .mp4 .avi .m4v .mov .ts .wmv .m2ts .mpg .mpeg`. Extras, samples, trailers and similar folders and names are
skipped (`extras`, `featurettes`, `sample`, `trailers`, `deleted scenes`, dot-folders, `@eaDir` and so on). A movie
without a folder, whose root is known, adopts the folder `<root>/<Title (Year)>` if it exists and no other movie uses it;
nothing is ever created on disk. Quality, resolution, source, codecs, languages and release group are read from the
file name (falling back to the folder name), not from the file. After a scan, file rows for files that are gone are
deleted; if the whole folder is gone, all of them are. The movie stays.

**Status.** `downloaded` (at least one file), else `requested` (the movie came from a request, or has an approved or
completed request), else `missing`. The list also offers monitored and unmonitored filters. "Requested by" (the count, the names and the per-movie requests) counts only approved and completed requests, the same rule as the Requested status; pending requests are not counted. The names show
only to callers who can view all requests.

**Availability elsewhere.** A library movie with at least one file is **Available** (status 5) on Discover, title
pages and the request filters, and a new request for it is refused as already available. This does not depend on the
media-server scan (`media_items`); either one is enough. An approved request whose movie has no file stays Processing
(3) on title pages and Requested in the library; once the file exists the request becomes Completed by itself ([#94](discover-and-requests.md)).

**Deleting.** `DELETE /library/movies/{id}` removes the row (and its file rows) and leaves requests and files alone.
With `deleteFiles=true` and a path set, it **deletes the movie's whole folder from disk** (`RemoveAll`), but only if the
folder resolves, symlinks included, to somewhere strictly inside a registered movie root and no other library movie
lives in it. This is the only place the library deletes files.

**Subtitle files go with the video (#182, #333).** A file in the video's folder whose name starts with the video's name plus a dot and ends in a subtitle extension (`.aqt .ass .idx .jss .psb .rt .smi .srt .ssa .sub .sup .txt .utf .utf8 .utf-8 .vtt`, the list Radarr and Sonarr use) is renamed with it, and what sits between is kept: `Movie.en.srt` becomes `New Name.en.srt`, `Movie.de.forced.srt` becomes `New Name.de.forced.srt`. A file that also starts with a longer video's name (`Movie.Extended.mkv` beside `Movie.mkv`) goes with the longer video. Other files (`notes.txt`, `.nfo`) stay. The preview lists them per video as `extras: [{from, to, status}]` (`rename`, or `exists` when a file is already at the new name, which stays put); the answer adds `extrasRenamed` and `extrasNotRenamed` (the names that kept their old name). The video is still renamed when a subtitle file cannot be; nothing is overwritten and links or folders that lead outside the library are not followed. The code is `internal/organize/extras.go`, from Radarr's `Extras/Subtitles` files (ledger rows added to the Radarr and Sonarr notices). Tested by `TestFindExtras`, `TestMoveExtrasReportsWhatWasNotDone`, `TestMovieRenameFiles` and `TestSeriesRenameExtras`, and checked in a browser for a movie and a series on a throwaway stack.

**Preview Rename (#165).** The other place the library writes to the disk, on an explicit action after a preview, with Radarr's default names (`internal/organize`, `library_movies_rename.go`; it follows Radarr's `RenameMovieFileService` and `MovieFileMovingService`, see the ledger). It works like the series one ([Series library, section 5a](series-library.md#5a-renaming-files-preview-rename)) and adds the movie folder.

- **Preview.** `GET /library/movies/{id}/rename` (sign-in): `{items: [{fileId, from, to, status}], folder}`. `items` are the files whose name would change, paths relative to the movie folder, `status` `rename`, `exists`, `conflict` or `missing`. `folder` is `null` or `{from, to, status}` (`rename` or `exists`) when the folder's name would change. Errors: 404 `Movie not found.`; 409 `This movie has no folder yet.`, `The movie folder is not there.`, `The movie folder is not inside a root folder.`, `The root folder is not there.` or `The movie folder is the root folder itself.`
- **Apply.** `POST /library/movies/{id}/rename` (`MANAGE_SETTINGS`), body `{fileIds, renameFolder}`. 400 `Choose the files or the folder to rename.` when nothing is chosen or more than 500 files. The plan is worked out again, so a file that changed since the preview is skipped. Reply `{renamed, folder, results: [{fileId, status}]}`: `folder` is `""` (not asked), `renamed`, `exists`, `failed` or the folder status; a file result is `renamed`, `exists`, `conflict`, `missing`, `failed` or `unchanged`. Files are renamed first, then the folder; the movie's stored `path` follows the folder, and the file rows keep their paths relative to it.
- **Names** come from the [Naming settings](naming-settings.md); the defaults give: file `{Movie Title} ({Release Year}) {Quality Full}`, for example `Heat (1995) Bluray-1080p.mkv`; folder `{Movie Title} ({Release Year}) ({ImdbId})` (#434). A movie with no year drops the empty `()`, and an unknown quality is left out. Characters a name cannot hold are replaced as Radarr does. Files stay inside the movie folder; the new name is a plain file name, so a file found in a sub-folder moves up into the movie folder.
- **Safety.** Files use the same mover as series. The folder is renamed with `organize.MoveDir`: never over an existing folder, never outside the root folder, never into itself, and the parent of the new name must resolve inside the root. The movie folder must not be the root folder itself.
- **After a rename**, a refresh keeps the quality, codecs, languages and release group the old name said when the new name lacks them. Nothing is renamed by a scan or a refresh.

## 4a. Move Files (#101)

The edit dialogs of a **series**, a **movie** and an **artist**, and the bulk editors of series and artists (movies have none), have a **Move Files** checkbox next to Root Folder and Path (Sonarr asks "would you like to move the files?"). It is **opt-in**. Unchecked, nothing changes from before: only the saved location changes, and a root that does not contain the item's folder is still refused. The code is `internal/server/library_move.go`.

- **What it does.** With `moveFiles: true` in `PUT /library/series|movies|artists/{id}` (and the two editor routes, with `rootFolderId`), the folder moves to the new root folder **keeping its folder name**, or to the new `path`; then the saved path (and root) is updated and the item is rescanned. Files keep their relative paths, so nothing else in the database changes. If the new path is the same as the old one, nothing moves. With Move Files a root that does not contain the current folder is allowed, because the folder is going there.
- **The dialogs.** Moving is sent only when something changed: the movie dialog sends `moveFiles` when the root changed (and leaves the path out if it was not edited, so the folder keeps its name) or the path changed. The series and artist dialogs send it when a root or path is given; the bulk dialogs when a root folder is chosen (a bulk edit never changes paths, so each folder keeps its name).
- **One file system only.** The folder is renamed, **not copied and deleted**. A move to another drive or file system answers 409 "The new root folder is on another drive or file system. Castrarium moves folders only within one file system: move the folder yourself, then save the new path without Move Files." Copy-and-delete (Sonarr's disk transfer) is not built, so that Castrarium never deletes a library copy.
- **Refusals, all leaving the folder where it was.** The folder to move must be inside a root folder (real path; 409, and 409 "The folder to move is not there. Save the new path without Move Files." if it is missing); the target must be inside a root folder of the same kind (400 "The new path must be inside a root folder."); never into itself (400); never onto something that exists (409 "Something is already at the new path."); never through a link or a file (409); another item already using the path (409 "Another series|movie|artist already uses this path.", checked before anything moves). Folders missing on the way to the new path are made, one by one, each checked to be a plain folder. If the database update fails after the move, the folder is put back.
- **Bulk edits are not all-or-nothing.** The bulk editors check the request first, but each folder is then moved in turn: a refusal part-way stops the request with its message, and folders already moved **stay moved** (their paths are saved).
- **Tests:** `TestSeriesMoveFiles` (a new root refused without Move Files, permission, a path outside a root, move by root keeps the name, move by path makes the folders on the way, a taken place is refused and the folder stays, the bulk editor), `TestMovieMoveFiles`, `TestArtistMoveFiles`. The dialogs were only syntax-checked, not clicked in a browser, and no test moves between two file systems.
- **Licence.** The header names Sonarr's `Tv/MoveSeriesService.cs`; the ledger has a row for it.

**Minimum Availability and tags (#433, PR #502).** `library_movies` has a minimum availability (`announced` the default, `inCinemas`, `released`; a value Radarr lacks is 400) and tags (lower-case, sorted, no duplicates), both in the Edit dialog, in Library Import and in Select Movies > Edit ("No Change" until chosen) with **Set Tags** (Add, Remove, Replace, result shown first). **Manage Files (#512):** a dialog of the movie's files (Relative Path, Release Group, Quality, Languages, Size) with **Delete**: `POST /library/movies/{id}/files/delete` removes the chosen files of that movie from its folder (never outside it) and from the library; another movie's file is 404 and a viewer 403. Editing quality, languages or release group is not built because a scan derives them from the file name. The page shows cast (20) and main crew from TMDB. Nothing uses minimum availability yet (no search or download decision).

**Quality profile (#426).** A library movie has a quality profile of its own, one of Castrarium's profiles from Settings > Quality Profiles ([discover-and-requests](discover-and-requests.md) section 5). A new movie takes its kind's default profile, or the one its request asked for; existing movies got the default when migration 0024 ran. The movie header shows it, Edit Movie has a selector (None clears it), and the Movies Library Import page has one in the defaults bar and on each row (**Apply to Selected** copies the default onto the selected rows). The API has `qualityProfileId` and `qualityProfileName` on each movie and `qualityProfileId` on edit and import. The movie bulk edit has no profile field yet (#430). A profile is a name only until the downloader (#281).

## 5. Library Import

Admins only (the folder list is readable by any signed-in user, the rest needs `MANAGE_SETTINGS`).

1. The start page lists the movie root folders with free space and the number of *unmapped* folders (immediate,
   non-hidden, non-system sub-folders that are not a library movie's path). Root folders are added and removed only in **Settings > Folders** (the old File Browser, Choose Another Folder and remove buttons are gone from this page; the routes `/filesystem`, `POST /rootfolder` and `DELETE /rootfolder/{id}` still exist). **Import All Folders** (shown only when at least one folder exists; with none, the page says "No folder is set for your movies yet" and links to Settings > Folders, `#/settings/folders`, and the Series and Music import pages say the same for TV shows and music) opens `#/movies/import/all`: one list of the sub-folders of every movie root folder together, each row keeping its own root for the lookup. If any one root cannot be read, the whole list fails with "Could not read this folder.".
2. Opening a root lists **every** unmapped folder at once (`lookup=false`: no paging, no file scan, no TMDB call). Each
   row starts *pending*. **Find Movie** on a row, or **Search N Folders** for all pending rows (4 at a time, with a Stop
   button), asks for that folder's quality, size, file count and TMDB matches. A TMDB id in the name (`tmdb-603`,
   `{tmdb-603}`) or an IMDb id (`tt0133093`) gives that movie; otherwise a search on the cleaned title and year (retried
   without the year), up to five candidates. A candidate is preselected only if its title matches the folder's exactly
   (letters and digits only) and the year is within one year, and the row is then ticked. A row with no exact match has a
   search box (title and year, an IMDb id, or `tmdb:<id>`), and matches already in the library are marked "requested or
   in library".
   **Row layout (all three imports, `library.js`):** a tick box, a poster (a dashed "?" until the folder is matched), the folder name and path. A matched row adds the title with the search and TMDB icons, a line "folder · network · quality · size · files · seasons or albums", and on the right the settings with their labels above: Monitor, and for series Series Type, Episode Order (Aired Order only), Metadata Language and Season Folder (movies and music show only Monitor). The Monitor choices of a movie are Radarr's three (see below). An unmatched row shows "Pending" and the Find button. Compact rows hides the posters; narrow windows put the settings under the name. Sonarr's Quality Profile is not copied (there are no quality profiles).
3. The page's metadata language (English, French, German, Spanish, Italian, Portuguese, Dutch, Swedish, Russian,
   Japanese, Korean or Chinese, remembered in the browser as `castrarium.importLang`) is sent as `language`. It sets the
   language of searches and IMDb look-ups; a folder named with a TMDB id (`{tmdb-603}`) is now returned in the chosen language too (titles and overviews); every other TMDB read in the import is still in English.
4. The admin ticks rows (only rows that have a match can be ticked) and presses **Import N Movies**, sent 100 at a time.
   Each folder is added as source `import`, with the chosen Monitor choice, and scanned for files. **Monitor for movies (#223)** is Radarr's `MonitorTypes` (`MonitoringOptions.cs`): **Movie Only** (the default), **Movie and Collection** and **None**, in each row, in the defaults bar and in Apply to Selected. The import sends `monitor` (`movieOnly`, `movieAndCollection` or `none`; any other value is refused with 400 "That is not a monitoring option." before anything is added); the older `monitored` true or false still works (false is None), and `monitor` wins when both are sent. **None** imports the movie unmonitored. **Movie and Collection** monitors the movie like Movie Only, and for a movie that belongs to a TMDB collection it also **stores** `library_movies.collection_monitored` (migration `0018_movie_collection_monitored.sql`); **nothing reads that flag yet**: Castrarium has no collection handling, so the other movies of the collection are **not** added (Radarr adds them on refresh). A movie with no collection stores false. The shared scan-page hint and the tip now say that importing never moves or renames files, and that Preview Rename does that later after showing the new names. The icon of an empty state is a 40 px icon above the message. **If the
   movie is already in the library without a folder** (it was requested), import does not add a second row: it gives that
   movie the folder and keeps its source `request`. If the movie already has a folder, that row is refused (409, with the
   path).

Import **reads and writes only the database**. It never moves, renames, copies or deletes a file. The server takes up to
200 folders in one call and answers with a status for each. Rows that failed stay on the page with the reason under
each, and the page reports how many were imported and how many were not.

## 6. Pages

- `#/settings/folders` (and `#/settings/folders/external`, which opens the same page): one page with an Add Folder form (name, host path, type) and one table of every folder, built-in and external, with an inline type drop-down, free space, a status (Accessible, Not Accessible, Applying…) and a confirm-to-delete button. A second button registers a folder already under `/data`. Needs `MANAGE_SETTINGS`; others go to Discover. After adding or removing an External Folder the page shows a notice, waits for the app to restart. The add, change and remove replies and `GET /settings/externalmounts/status` carry a `bootId`, random for each start of the process. The page remembers the `bootId` from before the change, polls `GET /settings/externalmounts/status` (first after 3 seconds, then every 2) and counts the change as live only once the `bootId` has changed **and** the folder is accessible (or gone, for a removal). That is needed because Docker leaves the mount point behind when a mapping is removed, so a name used before already looks Accessible in the old process, and a removed mapping leaves the list at once. Then it reports it and refreshes; it gives up after 90 seconds with an error. If the save worked but the restart did not (`applied: false`), the message is shown at once instead of waiting. There is no screen for changing a host path, though the API allows it; the type drop-down uses `PATCH` (or `PUT` for a built-in root).
- `#/movies` (`web/static/js/movies.js`, #432; built like the Series page, with Radarr as the reference): toolbar with Update All, Select Movies, Options, View (Table, Posters, Overview), Sort and Filter. The Library Import button is not on the page any more (it is in the sidebar, as on Series). **Posters:** a bar under the poster (green downloaded, red missing, blue requested, grey unmonitored; text with Detailed Progress Bar), a Monitored line, refresh and edit on hover, and an A to Z jump bar instead of *Load more*. **Poster Options:** Poster Size, Detailed Progress Bar, Show Title, Show Monitored, Show Cinema, Digital and Physical Release, Show TMDb Rating, Show Quality Profile (#426). **Table:** default columns Studio, Quality Profile and Status; 19 selectable columns, each movable up or down in Table Options. **Sort:** 16 (Monitored/Status, Title, Studio, Added, Year, In Cinemas, Digital Release, Physical Release, Release Date, TMDb Rating, Popularity, Path, Size on Disk, Certification, Original Title, Original Language, plus Quality Profile), click again to reverse. **Filter:** All, Monitored Only, Unmonitored Only, Missing, Wanted (monitored, no file; Missing is any movie without a file), Downloaded, Requested, and **Custom Filters**. **Custom Filters** are shared with the Series page (`filters.js`: same dialogs, saved in the browser, not on the server). **Select Movies:** Monitor, Unmonitor and Delete for the selected movies (the one-movie calls, one after another). **Search (#419, as Series):** EXISTING MOVIES (title and original title, matched loosely) and ADD NEW MOVIE, which opens Search Results. All movies are fetched (200 a page) and filtered in the browser; choices are kept in the browser (`castrarium.moviesList`). **Not there yet:** IMDb, Rotten Tomatoes and Trakt ratings (no data), Tags (movies have none), Cutoff Unmet, and Show Search, RSS Sync, Search All and Manual Import (they need the downloader, #281); the sort list has 16 of Radarr's 21 for those reasons. Requested and Downloaded filters are kept pending Fouchger's answer. Checked in a browser with a stubbed library of four movies (the three views, sort and filter lists, Wanted, Select Movies then Unmonitor, search by original title), not against a live stack.
- `#/movies/{id}`: details, files, requesters, and (with `MANAGE_SETTINGS`) Refresh & Scan, Edit (monitored, root folder,
  path), Preview Rename and Delete, which offers "Delete the movie folder on disk", unticked.
- `#/movies/import` and `#/movies/import/{rootId}` (or `all`): Library Import (`MANAGE_SETTINGS`): a start page of root folders, then one page listing every unmapped folder with Find Movie, Search N Folders, a per-row search box and an import bar (defaults, language, Metadata Settings, compact rows).
- `#/series` is the [Series library](series-library.md) and `#/music` the [Music library](music-library.md).

## 7. Data

[Data model](../reference/data-model.md): `root_folders`, `external_mounts`, `library_movies`, `library_movie_files`.
`library_movies` also has `digital_release`, `physical_release`, `rating`, `popularity` and `original_title` (migration 0023, filled from TMDB when a movie is added or refreshed: **a movie already in a library has the last three only after a refresh**) and `profile_id` (migration 0024, see below). `library_movies.root_folder_id` restricts deletion of a root folder; deleting a movie deletes its file rows.

## 8. API

[HTTP API reference](../reference/api.md#folders-and-the-movies-library).

## 9. Security

The Docker access that External Folders needs, and what it exposes, is in
[ADR 0003](../adr/0003-docker-access-for-external-folders.md); read it before enabling this on a shared or
internet-facing host.

- Every folder, mount and library write route needs `MANAGE_SETTINGS`. Reading the movie list, a movie and the import folder
  list needs only a signed-in user.
- Folder paths are checked against traversal, shape and symlink escape (tests cover `..`, NUL, `:`, quotes, symlinks that
  point outside `/data`, and `/mnt/../etc`). The Docker command line is built by the app from fixed parts; the host path
  reaches Docker only as text in the override file, with `$` doubled.
- The host path has no allow-list and no read-only option: an admin can mount almost any host folder read-write.
- Library responses hide requester names from users who cannot view all requests.

## 10. Configuration

Environment variables for External Folders and the host-folder pickers are in the
[configuration reference](../reference/configuration.md#external-folders-and-docker-access).

## 11. Tests

`folders_api_test.go`, `library_movies_test.go` (name parsing, quality parsing, request pickup, import, scan, delete, and Preview Rename: `TestMovieRenameFiles`), the `internal/organize` tests (`TestMovieNames`, `TestMoveDir`) and
`dockerctl_test.go`. Tested with a fake Docker runner and stub TMDB; never against a real NAS, a real Docker host or live
TMDB.

## 11a. Specified, not built yet (from the test pack)

`scripts/test/install/movies-sweep.js` compares the Movies pages with Fouchger's live Radarr (read only). Built since 0.0.4 (so their `DIFF` checks now pass): M-DIFF-1, 2 and 6 (Select Movies, Options, card buttons, Overview), most of M-DIFF-3 and M-DIFF-4 (the sort list, Wanted and Custom Filters), V-DIFF-1 (the folder keeps the IMDb id, #434), the Quality Profile part of V-DIFF-2, L-DIFF-1 (wording). Still **not built**:

| Check | Expected | Status and issue |
|---|---|---|
| M-DIFF-3 | A sort list of about 21 options including **Tags** (16 are built) | Tags need #451; IMDb, Rotten Tomatoes and Trakt rating sorts need a data source (Fouchger decides; #441) |
| M-DIFF-4 | The Filter has **Cutoff Unmet** | Needs the profile rules and the downloader (#446, #281) |
| M-DIFF-5 | Table Options has **Show Search** and about 30 columns (19 are built) | Show Search needs the downloader |
| V-DIFF-2 | Edit Movie has **Minimum Availability** and **Tags** | **Built** (#502, migration 0028); the Tags *page* is #451 |
| V-DIFF-3 | The detail page says Status **Downloaded** and Original Language **English**, not the quality and "EN" | **Built** (#502) |
| V-DIFF-4 | Ratings (TMDb, IMDb, Rotten Tomatoes), the cast and a **Formats** column on the detail page | **Cast and crew built** (#512: 20 cast and the main crew from TMDB) and the TMDb rating (#502). **Not built:** IMDb and Rotten Tomatoes (no source) and Formats ([#510](https://github.com/Fouchger/Castrarium/issues/510)) |
| V-DIFF-5 | **Manage Files** and **History** buttons | **Manage Files built** (#512); **History** not built (#433, #137) |
| L-DIFF-2 | The import defaults bar has **Minimum Availability** | **Built** (#502: a default and a choice per row) |
| K-DIFF-1 to 6 | The Collections page | Specified in [Movie collections](movie-collections.md) |

The checks of the built parts (M-01 to M-06, V-01 to V-05, L-01 to L-03) are described in sections 4 to 6 and pass on 0.0.4.

## 12. Known gaps

- Scheduled or automatic scans, and any download step, are not built. Castrarium does not use Radarr or Sonarr at all ([ADR 0004](../adr/0004-never-connect-to-radarr-sonarr-seerr.md)). The Series and Music libraries are described in [their own pages](series-library.md) ([music](music-library.md)).
- **One-time refresh after a start (#441).** Movies added before migration 0023 had no original title, TMDb rating or popularity until refreshed. Two minutes after the server starts, if any movie still has no original title, **all movies are refreshed once in the background** (the same refresh as Update All, 4 at a time, visible on `GET /api/v1/library/movies/refresh/status`). Nothing happens when every movie is filled in, or while a refresh is already running. A movie TMDB cannot answer for is tried again at the next start only. Tested with `TestMovieBackfillFillsNewerDetails`; not run against a live stack. The rest of #441 has no data or needs the downloader: IMDb, Rotten Tomatoes and Trakt ratings and Tags (Fouchger decides a source), Cutoff Unmet, Show Search, RSS Sync, Search All and Manual Import.
- **Update All** shows progress: it starts the refresh, then reads `.../refresh/status` every 2 seconds and shows "Updating 12 of 40". The button is disabled while the job runs, resumes watching when the page is opened while a refresh is already running, and when it ends the list reloads and a toast reports the result (with the number that failed). Progress is held in memory, so a restart loses it. The same button (`kit.updateAll` in `library.js`) is used by Movies, Series and Music.
- `GET /libraryimport/folders` returns a free space of `-1` when unknown. The Folders page shows an unknown or zero size as a dash; the Library Import list was not checked.
- "Accessible" on the Folders page only means Docker mounted the path and the app can read it. A folder that opens but holds no entries (`empty: true` in the API) shows "Accessible, but empty" in the warning colour with a tooltip, because a host path Docker cannot see (for example a mapped network drive in Docker Desktop on Windows) is mounted as an empty folder. It is only a hint: a new folder that really is empty gets the same warning, and a path Docker cannot see is not detected if the folder has contents.
- Movie Preview Rename renames subtitle files with the video (#333) but not other sidecar files such as `.nfo`, which Radarr may also handle (not compared; Fouchger decides).?
- The Windows version of the shared-drive script is not written.

## 13. Open questions

- No open questions about Docker access: the proxy and the project-folder mount are always on, by the owner's decision (opt-in was tried in #41, rolled back in #43; see the ADR).
