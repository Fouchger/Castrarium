# Current state

![Current-state pipeline](assets/01-current-state.svg)

Eight stages make up the pipeline from "Plex already has something" through to "a new
request shows up back in Plex." As of PR [#258](https://github.com/Fouchger/Castrarium/pull/258),
movies and series are symmetric through the first six stages; the asymmetry that used to
exist between them (movies only had auto-search, grab, and completion detection) has been
closed. The remaining gaps are in the last two stages, and apply equally to both media
types.

## 1. Plex server

External system. Castrarium reads from it; it is never written to directly except via the
standard Plex API refresh/scan calls a client is expected to make.

## 2. Plex library sync

`internal/plexsync/scan.go`: `Start()` → `run()` → `processItem()` → `resolveTmdbID()` →
`db.MarkMediaAvailable()`. Writes only to the generic `media` table, matched by TMDB ID
resolved from Plex GUIDs. Triggered by a periodic job (`plexScanJobID`, 6h interval,
registered in `cmd/server/main.go`) and by the manual "Sync Libraries" button
(`internal/httpapi/setup_handlers.go`, `handleSyncPlexLibraries`). Does not write to
`movie_library`/`series_library` — see the [gap analysis](05-gap-analysis.md) for why that
split matters.

## 3. Discover and request

`internal/httpapi/discover_handlers.go` (`attachMediaInfo`) merges a TMDB result with the
`media` row and any existing `media_request`. Request creation
(`internal/httpapi/request_handlers.go`, `handleCreateRequest` → `db.CreateRequest`) has a
confirmed dedup check: it rejects a new request when the media is blocklisted or an active
(not Declined/Completed) request already exists (`ErrDuplicateRequest`, HTTP 409/403).

## 4. Auto-search (movies and series)

Movies: `internal/autosearch/autosearch.go`, a periodic job (`movieAutoSearchJobID`) that
calls `db.ListMissingMovies` → `autosearch.EnqueueMovie` onto the Redis job queue
(`internal/jobqueue`).

Series: `internal/autosearch/episode.go` and `select_episode.go`, added in PR #258. A
`TypeSearchEpisode` job type with `EnqueueEpisode`/`RegisterEpisodeHandler`, scoring either
an exact `SxxEyy` release or a season-pack release against the episode's series quality
cutoff. A periodic "Series Auto Search" job enqueues every monitored episode still missing
a file, mirroring the movie job.

## 5. Grab to qBittorrent

Movies: `GrabMovieRelease` (`internal/httpapi/grab_handlers.go`) calls
`qbittorrentClient(ctx)` then `client.AddTorrent(ctx, downloadURL, radarrDownloadCategory)`.

Series: `GrabEpisodeRelease`, added in PR #258, is the same shape against the
`sonarr-download`/`sonarr-complete` category pair (`internal/qbittorrent/categories.go`) —
those constants existed before #258 but were unused until this PR wired them up.

Both still share one real weakness: neither checks `download_history` or the current
qBittorrent queue before adding a torrent. See the [gap analysis](05-gap-analysis.md),
issue [#262](https://github.com/Fouchger/Castrarium/issues/262).

## 6. Download monitor

Movies: `CheckCompletedDownloads` (`internal/httpapi/download_monitor.go`,
`downloadMonitorJobID`, 2-minute interval) polls the `radarr-download` category and calls
`db.MarkMovieImported` on completion, with a `download_history` row
(`DownloadEventImported`).

Series: `CheckCompletedEpisodeDownloads`, added in PR #258, does the same for the
`sonarr-download` category. PR #258 also resolved a design question flagged in #251 by
giving `download_history` a nullable `episode_id` column (migration `0021`) rather than a
parallel table — one history/queue feed for both media types.

## 7. File lands in root folder

No explicit import/move/rename step exists anywhere in the codebase for either media type
(confirmed by grepping `internal/httpapi`, `internal/jobs`, `internal/plexsync`,
`internal/qbittorrent` for `os.Rename`/move/hardlink). The architecture relies entirely on
qBittorrent's own category/save-path configuration already pointing at the correct
root-folder location. `download_monitor.go`'s own comment states this explicitly. This
works, but it is an implicit assumption rather than a step Castrarium owns and can verify.

## 8. Plex refresh

Nothing in `download_monitor.go` calls into `internal/plexsync`/`internal/plexapi`. Plex
only learns about new files via the manual "Sync Libraries" button or the independent 6h
scan — neither is chained to a completed download.

A separate concern, not shown as its own pipeline stage: Discover's availability badge
(stage 3) reads the `media` table that stage 2 writes, while a completely separate manual
filesystem walk (Library Import, `internal/httpapi/library_import_handlers.go` and
`series_library_import_handlers.go`) writes `movie_library`/`series_library` independently.
These two never reconcile — see [#261](https://github.com/Fouchger/Castrarium/issues/261).
