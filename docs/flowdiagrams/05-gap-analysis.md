# Gap analysis

Each row is a difference between [current state](01-current-state.md) and the
[reference architecture](02-reference-architecture.md), with its tracking issue and current
status.

| Gap | Current state | Reference state | Issue | Status |
|---|---|---|---|---|
| Series auto-search, grab, completion | Movies-only auto-search job; no series grab wiring; no series completion detection | Symmetric automation for both media types | [#259](https://github.com/Fouchger/Castrarium/issues/259) | **Closed** — resolved by PR [#258](https://github.com/Fouchger/Castrarium/pull/258) |
| Explicit import step | Implicit reliance on qBittorrent's save-path configuration; no code ever moves/renames a file | Explicit, idempotent hardlink + rename into the root folder, owned by the library manager | [#260](https://github.com/Fouchger/Castrarium/issues/260) | **Resolved** — `internal/mediaimport` hardlinks (or copies, cross-filesystem) a completed download into its root folder before the library marks it imported |
| Single source of truth for availability | Two independent, non-reconciling answers: Plex-synced `media` table vs. filesystem-driven `movie_library`/`series_library` | One owner of "do we have it" — the library manager, same component that performs the import | [#261](https://github.com/Fouchger/Castrarium/issues/261) | **Resolved** — `MarkMovieImported`/`MarkEpisodeImported` now write `media.status` directly on import, rather than waiting on Plex's scan |
| Duplicate-grab check | `GrabMovieRelease`/`GrabEpisodeRelease` call `AddTorrent` with no check against `download_history` or the current queue | A grab/download-history check before any release is accepted for download | [#262](https://github.com/Fouchger/Castrarium/issues/262) | **Resolved** — blocks a second grab while the last one is still in flight (checked against `download_history` and qBittorrent's live queue); VPN-health gating split out as [#275](https://github.com/Fouchger/Castrarium/issues/275) |
| VPN-health gating on grabs | Gluetun's healthcheck only gates qBittorrent's container *startup* (`depends_on`); nothing re-checks tunnel health once both containers are already running | A release is never sent to qBittorrent while the VPN tunnel is confirmed down | [#275](https://github.com/Fouchger/Castrarium/issues/275) | **Resolved** — `GrabMovieRelease`/`GrabEpisodeRelease` check Gluetun's live healthcheck status (via `internal/dockerctl`) before every grab |
| Automatic quality upgrades | `ListCutoffUnmetMovies` is tracked and exposed in the UI but never triggers a re-search; `autosearch`'s own gate skips any item that already has a file | Cutoff-unmet items are eligible for automatic re-search and replacement | [#263](https://github.com/Fouchger/Castrarium/issues/263) | **Partial** — the hourly job still only enqueues missing items ([#289](https://github.com/Fouchger/Castrarium/issues/289)). `autosearch`'s eligibility gate now admits a cutoff-unmet item alongside a missing one, and `internal/mediaimport` replaces the old file (any extension) on a successful upgrade import |
| Automatic Plex refresh | Plex only learns about new files via a manual button or the independent 6h scan | A direct, scoped refresh call to Plex right after import | [#264](https://github.com/Fouchger/Castrarium/issues/264) | **Resolved, unverified against a real Plex** ([#289](https://github.com/Fouchger/Castrarium/issues/289)) — the import step now asks Plex to rescan just the affected path right away, via `internal/plexsync.RefreshPath` |
| Release quality parsing | `ParseQuality` only matched source immediately followed by resolution, so most release names came back `Unknown`: auto-search rejected them and imports recorded no quality | Source and resolution are read independently of their order and of the tags between them | [#288](https://github.com/Fouchger/Castrarium/issues/288) | **Resolved** — `models.ParseQuality` detects each separately; a name that lacks one (e.g. `BluRay` with no resolution) is still `Unknown`, and `SDTV`/`DVD` need none |
| This documentation | Findings existed only as chat-session diagrams | Durable reference under `docs/flowdiagrams/` | [#265](https://github.com/Fouchger/Castrarium/issues/265) | In progress (this change) |

## Open gaps from the December 2026 review

| Area | Issue |
|---|---|
| Search, grab and import pipeline | [#289](https://github.com/Fouchger/Castrarium/issues/289) |
| Request and media status lifecycle (fixed; series known only to Plex have no season detail) | [#290](https://github.com/Fouchger/Castrarium/issues/290) |
| Deployment and CI | [#291](https://github.com/Fouchger/Castrarium/issues/291) |
| Frontend and URL parity (fixed; web push is still not implemented, and proxied images are not cached on disk) | [#292](https://github.com/Fouchger/Castrarium/issues/292) |
| Timeouts and error handling | [#293](https://github.com/Fouchger/Castrarium/issues/293) |

The sections below record what each change intended at the time. Where they
disagree with the table above, the table is current.

## What PR #258 changed about this analysis

The original pass (before #258 merged) found series missing auto-search, grab wiring, and
completion detection entirely — the largest single gap in the pipeline. PR #258 closed all
three in one change, including resolving a design question from #251 by adding a nullable
`episode_id` column to `download_history` rather than a parallel table. That is reflected
throughout this documentation: the current-state diagram, the search/grab and
import/availability tier diagrams, and the indexer/download infrastructure diagram were all
updated to show series as teal (confirmed) rather than red/amber where PR #258 applies.

What #258 did **not** change: the duplicate-grab check, the explicit import step, the
single source of truth, the automatic Plex refresh, and the quality-upgrade loop were still
open gaps, and apply identically to both movies and series now that the two are symmetric.

## What resolving #261 changed about this analysis

`MarkMovieImported` and `MarkEpisodeImported` (`internal/db/movie_library.go`,
`internal/db/episode.go`) now write `media.status = AVAILABLE` directly — for a movie, the
moment its file is marked imported; for a series, once every monitored episode has a file
(mirroring Plex sync's own whole-show granularity, not partial/per-season). Plex's scan
remains the only source for titles never tracked in `movie_library`/`series_library` at all
(e.g. a pre-existing library added outside Castrarium), but for anything Castrarium itself
imports, Discover's badge no longer waits on — or can disagree with — the next Plex scan.

## What resolving #260 changed about this analysis

A new `internal/mediaimport` package hardlinks a completed download's file (qBittorrent's
reported `content_path`) into the movie or series' root folder, using the
`Title (Year)/Title (Year).ext` and `Series (Year)/Season NN/Series (Year) - SxxEyy.ext`
conventions documented in [storage structure](03-tier-details.md). `download_monitor.go`'s
two completion jobs now call this before marking a title imported — if the import fails
(including the known, unchanged limitation of a season-pack's multi-file `content_path`),
the torrent is left in its `-download` category and retried next run rather than marked
imported on a file that was never actually placed. It falls back to a full copy when the
download and library root aren't on the same filesystem, since a hardlink can't span one.

Library Import (`library_import_handlers.go`/`series_library_import_handlers.go`) is
unaffected — it registers files already sitting in the root folder, so there's nothing to
import there.

## What resolving #262 changed about this analysis

`GrabMovieRelease`/`GrabEpisodeRelease` (`internal/httpapi/grab_handlers.go`) now check
`download_history` for the library item's most recent event before calling `AddTorrent`: if
it's "grabbed" (not yet "imported") and that release is still present in qBittorrent's live
`-download` queue -- matched by torrent hash, or by exact release title when the hash is
unknown -- the grab is rejected with `ErrDuplicateGrab` (HTTP 409) instead of starting a
second, redundant download. A release absent from the live queue is never treated as a
duplicate, so a torrent removed outside the app doesn't permanently block re-grabbing that
title, and a movie/episode whose latest event is "imported" is never blocked either, leaving
room for a deliberate re-grab (#263's quality upgrade). Gating grabs on Gluetun's VPN tunnel
health was split out as [#275](https://github.com/Fouchger/Castrarium/issues/275), since it's
an unrelated check (tunnel state, not grab history) at the same call site.

## What resolving #263 changed about this analysis

`autosearch`'s eligibility gate (`internal/autosearch/autosearch.go` and `episode.go`)
previously skipped any movie/episode with `HasFile == true`, full stop. It now admits a
cutoff-unmet item too: `models.IsCutoffUnmet(fileQuality, cutoff)` (the same comparison
`ListCutoffUnmetMovies`/`ListCutoffUnmetEpisodes` already used for reporting) decides
whether an already-downloaded item is still worth an automatic re-search.
`selectBestRelease`/`selectBestEpisodeRelease` needed no change -- they already reject any
candidate below the quality profile's cutoff, which is exactly the bar an upgrade needs to
clear too.

The replace side of the loop reuses #260's own import step: `internal/mediaimport`'s
destination path is a pure function of title/year/season/episode, so importing an upgrade
naturally overwrites the lower-quality file already there. The one gap that needed fixing
was a release carrying a *different container extension* than the file it replaces (a
common real case for a quality upgrade) -- `Movie`/`Episode` now clear any existing file at
that destination by name, any extension, before linking the new one in, so the old file
never survives as an orphan alongside it.

## What resolving #264 changed about this analysis

`CheckCompletedDownloads`/`CheckCompletedEpisodeDownloads`
(`internal/httpapi/download_monitor.go`) now call the new
`internal/plexsync.RefreshPath(ctx, pool, mediaType, path)` right after `mediaimport.Movie`/
`Episode` succeeds, passing the exact destination path the import just wrote. `RefreshPath`
loads the Plex token from user id 1 — the same "primary admin" convention
`cmd/server/main.go`'s existing periodic Plex-scan job already uses, since this runs from a
background job context with no signed-in user — then calls the new
`internal/plexapi.ServerClient.RefreshPath(sectionKey, path)` (`GET
/library/sections/{key}/refresh?path=...`) against every enabled library whose `Type`
("movie"/"show") matches. There is no stored mapping from a root folder to a specific
library section — `settingsapi.PlexSettings.Library` carries no path field at all — so this
refreshes every enabled library of the right media type rather than a single section;
Plex itself no-ops a request whose path doesn't apply to a given section, so this is a
correctness no-op, not a correctness risk, on any Plex server with more than one movie or
show library configured. A failure here (no owner Plex account linked, no enabled library of
the matching type, the server unreachable) is logged and swallowed, never surfaced to the
caller: this is a latency improvement over the existing periodic/manual scan, which still
runs regardless and remains the fallback if this call doesn't land.

## What resolving #275 changed about this analysis

`GrabMovieRelease`/`GrabEpisodeRelease` (`internal/httpapi/grab_handlers.go`) now call a new
`vpnTunnelHealthy(ctx)` right after confirming the movie/episode exists, before even
obtaining a qBittorrent client: it reads Gluetun's container status via
`internal/dockerctl.GetStatus` (the same Docker API path Settings > Docker already uses, over
socket-proxy — no new port, control-server auth or env var needed) and requires
`Running && Health == "healthy"`, the real-connectivity healthcheck Gluetun's own image
defines, not just "container exists". Any uncertainty (the inspect call itself failing, no
healthcheck status recorded yet, `starting`/`unhealthy`) is treated conservatively as "not
confirmed up" and blocks the grab with the new `ErrVPNTunnelDown` (HTTP 502 Bad Gateway),
the same way `ErrQbittorrentUnreachable` is already surfaced — rather than letting a release
through while Gluetun's `depends_on` startup gate has already passed but the tunnel itself
has since dropped. The decision logic (`gluetunHealthy`) is split out as a pure function for
unit testing, since the Docker inspect call itself isn't mockable without a real daemon.

## Suggested order

1. ~~[#261](https://github.com/Fouchger/Castrarium/issues/261) (single source of truth)~~ —
   **done**. It was a schema/read-path decision the import step and the upgrade loop both
   build on, so it went first.
2. ~~[#260](https://github.com/Fouchger/Castrarium/issues/260) (explicit import)~~ — **done**.
3. ~~[#262](https://github.com/Fouchger/Castrarium/issues/262) (dedup-before-grab)~~ — **done**.
4. ~~[#263](https://github.com/Fouchger/Castrarium/issues/263) (quality upgrades)~~ — **done**.
5. ~~[#264](https://github.com/Fouchger/Castrarium/issues/264) (Plex refresh)~~ — **done**.
6. ~~[#275](https://github.com/Fouchger/Castrarium/issues/275) (VPN-health gating)~~ — **done**.

This ordering is a suggestion for discussion, not a commitment — each issue should still be
scoped and sequenced at the time it's picked up.
