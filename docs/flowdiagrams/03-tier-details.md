# Tier details

Five granular views, each zooming into one part of the pipeline from
[current state](01-current-state.md) and the [reference architecture](02-reference-architecture.md).
Colour is status, not category: teal is confirmed and working, amber is partial or
unconfirmed, red is missing outright.

## Discover and request

![Discover and request detail](assets/03-tier-discover-request.svg)

Browsing, request creation (with its dedup check), and auto-approve are all solid. The
availability badge still reads the same `media` table it always has (current-state stage
2) -- but as of [#261](https://github.com/Fouchger/Castrarium/issues/261), that table is no
longer written only by Plex's scan: the library manager's own import step writes it too,
immediately, so the two can no longer disagree. The read path didn't need to change; the
write path did.

## Search and grab loop

![Search and grab detail](assets/04-tier-search-grab.svg)

As of PR [#258](https://github.com/Fouchger/Castrarium/pull/258), the auto-search loop and
the grab-to-qBittorrent step are both confirmed symmetric across movies and episodes. A
duplicate-grab check — [#262](https://github.com/Fouchger/Castrarium/issues/262) — is now in
place before `AddTorrent` is called, for both media types, shared by the manual grab
endpoints and the `autosearch` job. One thing remains:

- The generic Indexers → Search page (`web/src/components/Indexers/Search.tsx`) still has
  no Grab button — it renders each release's `downloadUrl` as a plain link. The only
  working Grab/Interactive-Search actions live on the Movie and Episode Wanted pages. This
  is a real but secondary gap: the automated and Wanted-page-driven flows both work; only
  ad-hoc browsing from the generic search page is a dead end.

## Import and availability loop

![Import and availability detail](assets/05-tier-import-availability.svg)

Completion detection is now confirmed for both movies and episodes (PR #258). All four of
the steps have code in place; the defects are listed in the [gap analysis](05-gap-analysis.md):

- Explicit hardlink-and-rename import step — **done**, [#260](https://github.com/Fouchger/Castrarium/issues/260): `internal/mediaimport` hardlinks the completed file into its root folder before the library marks it imported, falling back to a copy across filesystems.
- Single source of truth for "available" — **done**, [#261](https://github.com/Fouchger/Castrarium/issues/261): the import step now writes `media.status` directly.
- Automatic quality upgrades — **partial** (never triggered by the hourly job, [#289](https://github.com/Fouchger/Castrarium/issues/289)), [#263](https://github.com/Fouchger/Castrarium/issues/263): `autosearch`'s gate now admits a cutoff-unmet item (not just a missing one), and the import step replaces the old file -- any extension -- on a successful upgrade.
- Automatic Plex refresh after import — **done**, [#264](https://github.com/Fouchger/Castrarium/issues/264): `download_monitor.go` asks Plex to rescan the exact path it just imported, right after the hardlink step, instead of waiting on the periodic or manual full-library scan.

## Indexer and download infrastructure

![Indexer and download infrastructure detail](assets/06-tier-indexer-download-infra.svg)

The shared indexer catalog (Torznab + Cardigann, see PR #254) and Cloudflare routing
through cfsolver both work and are already shared across movies and series through one
`/api/v1/indexer/search` endpoint. Per-module qBittorrent categories are now confirmed for
both media types (PR #258). Gating grabs on Gluetun's VPN tunnel health specifically is
now resolved — **done**, [#275](https://github.com/Fouchger/Castrarium/issues/275):
`GrabMovieRelease`/`GrabEpisodeRelease` confirm Gluetun's own healthcheck reports healthy
before sending anything to qBittorrent, not just that its container is running, so a
tunnel that drops mid-session blocks the next grab instead of silently sending it outside
the VPN. One item remains open, infrastructure hardening rather than a correctness gap:
caching indexer search results to avoid refetching on every poll.

## Storage structure

![Storage structure detail](assets/07-tier-storage-structure.svg)

Unaffected by PR #258. This is the structural counterpart to the import step in
[#260](https://github.com/Fouchger/Castrarium/issues/260): one filesystem, downloads and
both library roots on the same volume so a hardlink import is possible, with a defined
naming convention per root, and Plex watching both roots directly rather than being told
about them piecemeal.
