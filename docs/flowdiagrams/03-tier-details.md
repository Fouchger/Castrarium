# Tier details

Five granular views, each zooming into one part of the pipeline from
[current state](01-current-state.md) and the [reference architecture](02-reference-architecture.md).
Colour is status, not category: teal is confirmed and working, amber is partial or
unconfirmed, red is missing outright.

## Discover and request

![Discover and request detail](assets/03-tier-discover-request.svg)

Browsing, request creation (with its dedup check), and auto-approve are all solid. The one
required change is the availability badge: today it reads the Plex-synced `media` table
(current-state stage 2); the reference architecture says it should read directly from the
library manager's own `has_file` status instead, so there's only one place deciding
availability. Tracked as [#261](https://github.com/Fouchger/Castrarium/issues/261).

## Search and grab loop

![Search and grab detail](assets/04-tier-search-grab.svg)

As of PR [#258](https://github.com/Fouchger/Castrarium/pull/258), the auto-search loop and
the grab-to-qBittorrent step are both confirmed symmetric across movies and episodes. Two
things remain:

- The generic Indexers → Search page (`web/src/components/Indexers/Search.tsx`) still has
  no Grab button — it renders each release's `downloadUrl` as a plain link. The only
  working Grab/Interactive-Search actions live on the Movie and Episode Wanted pages. This
  is a real but secondary gap: the automated and Wanted-page-driven flows both work; only
  ad-hoc browsing from the generic search page is a dead end.
- No duplicate-grab check exists before `AddTorrent` is called, for either media type.
  Tracked as [#262](https://github.com/Fouchger/Castrarium/issues/262).

## Import and availability loop

![Import and availability detail](assets/05-tier-import-availability.svg)

Completion detection is now confirmed for both movies and episodes (PR #258). Everything
after that is still missing:

- No explicit hardlink-and-rename import step — [#260](https://github.com/Fouchger/Castrarium/issues/260).
- No single source of truth for "available" — [#261](https://github.com/Fouchger/Castrarium/issues/261).
- No automatic Plex refresh after import — [#264](https://github.com/Fouchger/Castrarium/issues/264).
- Cutoff-unmet quality is tracked (`ListCutoffUnmetMovies`) but never triggers a re-search —
  [#263](https://github.com/Fouchger/Castrarium/issues/263).

## Indexer and download infrastructure

![Indexer and download infrastructure detail](assets/06-tier-indexer-download-infra.svg)

The shared indexer catalog (Torznab + Cardigann, see PR #254) and Cloudflare routing
through cfsolver both work and are already shared across movies and series through one
`/api/v1/indexer/search` endpoint. Per-module qBittorrent categories are now confirmed for
both media types (PR #258). Two items remain open, both infrastructure hardening rather
than correctness gaps: caching indexer search results to avoid refetching on every poll,
and gating grabs on Gluetun's VPN tunnel health specifically (today the healthcheck only
gates qBittorrent's container startup, not an in-flight grab if the tunnel drops
mid-session). Folded into [#262](https://github.com/Fouchger/Castrarium/issues/262) as a
related consideration rather than filed separately.

## Storage structure

![Storage structure detail](assets/07-tier-storage-structure.svg)

Unaffected by PR #258. This is the structural counterpart to the import step in
[#260](https://github.com/Fouchger/Castrarium/issues/260): one filesystem, downloads and
both library roots on the same volume so a hardlink import is possible, with a defined
naming convention per root, and Plex watching both roots directly rather than being told
about them piecemeal.
