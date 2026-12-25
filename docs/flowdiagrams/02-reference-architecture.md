# Reference architecture

![Reference architecture](assets/02-reference-architecture.svg)

This is not a description of Castrarium. It is the shape of the real ecosystem Castrarium
is rewriting — Seerr, Radarr, Sonarr, Prowlarr, Byparr (a FlareSolverr-compatible
Cloudflare solver), qBittorrent, and Gluetun — drawn as if it were one application made of
separate, cooperating services. Castrarium's CLAUDE.md requires replicating the source's
look and feel; this document extends that to replicating its *architectural* properties
where they matter, even though Castrarium implements them as one Go binary rather than
several containers.

## The components and their single responsibility

| Component | Owns |
|---|---|
| Seerr | Requests, discovery, user accounts. Talks to Radarr/Sonarr to add and monitor; does not itself decide what's "available." |
| Radarr / Sonarr | The movie/series library: root folders, quality profiles, monitoring, searching, grabbing, importing, and the single fact of "do we have this file." |
| Prowlarr | A shared indexer layer. Configure an indexer once; every consuming app gets it. Radarr/Sonarr search through Prowlarr's proxy rather than each holding its own indexer config. |
| Byparr | Cloudflare bypass for indexers that need it, called by Prowlarr, not by Radarr/Sonarr directly. |
| qBittorrent | The one download client, addressed only by Radarr/Sonarr, each through its own category and save path. |
| Gluetun | A VPN network namespace that qBittorrent runs inside. Pure network plumbing — no application-level integration with anything else. |
| Shared library storage | One filesystem. Downloads and the final library live on the same volume so import is a hardlink, not a copy. |
| Plex | Watches that same storage. It does not get its own "is this available" opinion — it just reflects what Radarr/Sonarr already decided and imported. |

## The design principle that matters most

**Radarr/Sonarr are the single source of truth for availability, and they are also the
component that performs the import.** Those are the same action, done by the same
component. Plex is a dumb watcher of the folder that action writes to.

This is the one property Castrarium's current architecture lacks (see
[#261](https://github.com/Fouchger/Castrarium/issues/261)), and it's the reason the
reference architecture doesn't have Castrarium's duplicate-source-of-truth problem in the
first place: there is structurally only one place that decides "we have it," so it can
never disagree with itself.

## Other properties worth preserving

- **Symmetry between movies and series.** Radarr and Sonarr are the same component
  mirrored for a different media type — whatever one does, the other does identically.
  PR [#258](https://github.com/Fouchger/Castrarium/pull/258) brought Castrarium's
  Movies/Series modules to this symmetry for search, grab, and completion detection.
- **A shared indexer layer**, configured once per indexer, not once per consuming module.
- **An explicit, idempotent import step** (hardlink, same volume) rather than an implicit
  assumption about the download client's own path configuration.
- **A duplicate-grab guard** built from the library manager's own grab/download history,
  checked before any release is accepted for download — not inferred after the fact.
- **A direct notification to the viewer** (Plex) right after import, rather than relying on
  that viewer's own periodic scan to notice.

See [tier details](03-tier-details.md) for how each of these maps onto a specific
Castrarium gap, and the [gap analysis](05-gap-analysis.md) for the tracking issues.
