# Feature: The download pipeline (qBittorrent behind gluetun)

| | |
|---|---|
| Status | **Partly built.** Built: the setup page and containers, the downloads table and queue API, grabbing a release, the poller, Interactive Search, per-tracker categories. **Not built:** importing a finished download into the library ([#138](https://github.com/Fouchger/Castrarium/issues/138)), the Activity Queue, History and Blocklist pages ([#506](https://github.com/Fouchger/Castrarium/issues/506)), Processing follows the downloader ([#431](https://github.com/Fouchger/Castrarium/issues/431)), usenet, the other gaps of [#514](https://github.com/Fouchger/Castrarium/issues/514) |
| Owner | Fouchger |
| Verified against | `cfadd6b` (`dev`), `internal/server/downloaders_api.go`, `downloads_api.go`, `indexers_cache.go`, `indexers_api.go`, `internal/qbittorrent/`, `internal/dockerctl/downloaders.go`, `docker-compose.yml`, migrations `0030` and `0031`, `web/static/js/downloaders.js`, `isearch.js` |
| Issues | [#141](https://github.com/Fouchger/Castrarium/issues/141) (this design), [#135](https://github.com/Fouchger/Castrarium/issues/135) / PR #499, [#505](https://github.com/Fouchger/Castrarium/issues/505) / PR #513, [#204](https://github.com/Fouchger/Castrarium/issues/204) / PR #509, [#516](https://github.com/Fouchger/Castrarium/issues/516) / PR #517, [#500](https://github.com/Fouchger/Castrarium/issues/500) / PR #515 |
| Related | [ADR 0005](../adr/0005-downloads-qbittorrent-behind-gluetun.md), [Indexers](indexers.md), [Activity pages](activity-pages.md), [HTTP API](../reference/api.md#downloads), [data model](../reference/data-model.md), [user manual](../../wiki/Downloaders.md) |

## 1. Summary

Castrarium sends torrents to **qBittorrent**, which runs in a container **behind gluetun** (a VPN container), and keeps a
record of what it sent. An administrator sets the VPN and qBittorrent up on **Settings > Downloaders**; a person with the
**Manage Downloads** permission then grabs a release from **Interactive Search**. Castrarium touches only its own torrents.
**Torrents only** for now: usenet (SABnzbd, NZBGet) is logged for later. Tested only against stubs; see section 10.

## 2. Decisions (Fouchger, 2027-01-02)

1. qBittorrent behind gluetun; both images may be pulled for testing.
2. **Import mode: copy, not hardlink, not move.** The source stays in the downloads folder so it keeps seeding; the copy goes
   to the library, renamed with the Naming settings. (Import itself is not built: #138.)
3. A new permission, **Manage Downloads** (`536870912`), built once: the setup page and grabbing need it. Manage Settings does
   not give it.
4. The user enters their **own VPN details** on a setup page **before** the containers are started.
5. Torrents only for v0.0.5.
6. Categories follow the Sonarr, Radarr and Lidarr convention; the user can change them on the page.
7. The movie folder is `Title (Year) (imdbid)`; **Processing** will follow the downloader (#431, not built).

## 3. The containers

`docker-compose.yml` has two services in the opt-in **`downloaders`** profile, so a plain `docker compose up` never starts
them:

| Service | Image | Notes |
|---|---|---|
| `gluetun` (`castrarium-gluetun`) | `qmcgaw/gluetun:latest` | Needs `NET_ADMIN` and `/dev/net/tun`. Joins the `castrarium` network. Publishes the qBittorrent Web UI on `127.0.0.1:${CASTRARIUM_QBT_PORT:-8085}` only. Firewall input port 8080. Reads the VPN settings from `CASTRARIUM_VPN_*` variables (provider, type, OpenVPN user and password, WireGuard keys and addresses, endpoint, countries, firewall, time zone, log level) |
| `qbittorrent` (`castrarium-qbittorrent`) | `lscr.io/linuxserver/qbittorrent:latest` | `network_mode: service:gluetun`: **no network of its own, so when the VPN is down it has no route at all.** Runs as the app's user (`CASTRARIUM_PUID`/`PGID`, default 65532). Mounts `${CASTRARIUM_APPDATA}/qbittorrent` as `/config` and `./data/downloads` as `/data/downloads`. Starts only when gluetun is healthy |

The app container gets `CASTRARIUM_DOWNLOADERS_DIR` (default `/downloaders/qbittorrent`), the folder where Settings >
Downloaders writes `qBittorrent.conf` before qBittorrent starts. Castrarium reaches qBittorrent at `http://gluetun:8080`.

**The VPN secrets are not in `.env` or any file.** They are sealed in the database (the secret box, AES-256-GCM) and are
handed to `docker compose` in its **environment** when the app starts the containers through the socket proxy (ADR 0003).
`qBittorrent.conf` holds only a salted PBKDF2-SHA512 hash of the Web UI password.

## 4. Settings > Downloaders

Route `#/settings/downloaders`, permission **Manage Downloads**. Sections: **VPN (gluetun)** (provider, VPN Type OpenVPN or
WireGuard, the OpenVPN user name and password, the WireGuard private key, addresses, preshared key and server public key, server
address and port, server countries, Firewall, Time Zone, Log Level), **qBittorrent** (user name, Web UI password, Default Save
Path, Incomplete Downloads, Torrent Port), **Categories** (name and save path, Add Category, Remove, **Apply to qBittorrent**)
and **Containers** (status, **Test**, Start, Stop, Restart, **Pull Images**).

- `GET /api/v1/settings/downloaders` returns the settings **without secrets**: `openvpnPasswordSet`, `wgPrivateKeySet`,
  `wgPresharedKeySet` and `passwordSet` say only whether one is stored. An empty secret field on save keeps the stored value.
  `available` says whether this install can start containers at all (it needs the socket proxy and an absolute
  `CASTRARIUM_HOST_DIR`).
- `PUT` saves. `POST .../test` reads the containers and then asks qBittorrent, and **changes nothing**; its message says which
  part is down (gluetun missing, stopped or unhealthy; qBittorrent stopped or not answering; wrong user name or password).
  `POST .../categories` creates the missing categories in qBittorrent and corrects their save paths and touches nothing else.
  `POST .../{start|stop|restart|pull}` runs `docker compose ... --profile downloaders` for `gluetun` and `qbittorrent`
  (`up -d`, `up -d --force-recreate`, `stop`, `pull`), **one action at a time** (a second answers 409), as a background job
  whose state is in `GET .../status`. Start and Restart refuse until the provider, the VPN credentials for the chosen type
  and a qBittorrent password are set.
- Saved changes reach qBittorrent when the containers are restarted ("Restart the containers to apply them").
- **Defaults:** WireGuard, firewall on, time zone UTC, log level info; qBittorrent URL `http://gluetun:8080`, user
  `castrarium`, save path `/data/downloads/torrents/others/`, incomplete `/data/downloads/torrents/incomplete/`, port 6881;
  categories `radarr-download`, `radarr-complete`, `sonarr-download`, `sonarr-complete`, `lidarr-download`, `lidarr-complete`,
  each saved in `/data/downloads/<app>/download` or `.../complete`. These names are qBittorrent categories only: Castrarium
  never connects to Radarr, Sonarr or Lidarr ([ADR 0004](../adr/0004-never-connect-to-radarr-sonarr-seerr.md)).

## 5. The downloads table and the queue API

Migration `0031_downloads.sql` adds `downloads` (media type movie, tv or music; TMDB id; release title; indexer; `info_hash`;
category; `state`; progress; size; save path; error; who requested it; added and completed times), `download_history`
(`grabbed`, `completed`, `failed`, `removed`, `imported`) and `recent_releases` (section 6). States: `queued`, `downloading`,
`stalled`, `paused`, `completed`, `importing`, `imported`, `failed`, `removed`. One **live** download per torrent (a unique index
on `info_hash` where the state is not `failed` or `removed`); a failed or removed one may be grabbed again.

`GET /api/v1/download?type=movie|tv|music` (Manage Downloads) lists up to 500 downloads that are not `removed` or `imported`,
newest first, and `downloader`: `{reachable, error, since}`.

## 6. Grabbing

```mermaid
sequenceDiagram
    participant B as Browser (Interactive Search)
    participant A as Castrarium
    participant I as Indexer
    participant Q as qBittorrent (behind gluetun)
    B->>A: GET /indexers/search
    A->>I: search
    A->>A: remember each release (link sealed) in recent_releases
    A-->>B: results (no download link)
    B->>A: POST /download/grab {indexerId, guid, mediaType, tmdbId}
    A->>A: find the release, check it is a torrent, insert a downloads row
    A->>I: fetch the .torrent (or use the magnet)
    A->>Q: add, category radarr/sonarr/lidarr-download, tags castrarium and castrarium:<id>
    A-->>B: 201 {id, infoHash, category}
```

*Caption: the browser never holds an indexer's download link, because it carries the indexer's API key.*

- A search **remembers** what it returned in `recent_releases` for **two hours**: the release without its download link, and the
  link **sealed**. A grab names a release by `indexerId` and `guid` only. An older release answers 404 "not in a recent search
  any more. Search again".
- Errors: 400 without `indexerId`, `guid` and `mediaType`; 409 when the downloader is not set up, when there is no
  `<app>-download` category for the kind, when the release is not a torrent ("usenet is not supported yet"), when it has no usable
  link, or when that torrent is already downloading; 502 when the indexer's file is not a torrent or qBittorrent cannot be
  reached (the download row is then marked `failed` and a line is written to the history).
- **The category is the kind's `<app>-download` category.** Castrarium does **not** yet put a grab from TorrentLeech into that
  tracker's own category: see section 8.
- **Castrarium touches only its own torrents.** Every torrent it adds carries the tag `castrarium` and it lists and removes by that tag
  only.

## 7. The poller

`downloads_api.go` polls qBittorrent for the tag `castrarium` every **5 seconds while something is downloading** and every
**30 seconds when nothing is** (it does nothing when no download is `queued`, `downloading`, `stalled` or `paused`). It maps
qBittorrent's states (`downloading`, `metaDL`, `forcedDL` and others to `downloading`; `stalledDL` to `stalled`; `pausedDL` and
`stoppedDL` to `paused`; `queuedDL` to `queued`; `uploading`, `stalledUP`, `pausedUP`, `stoppedUP`, `queuedUP`, `forcedUP` and
`checkingUP` to `completed`, but only at 100%; `error` and `missingFiles` to `failed`). A torrent that has gone from qBittorrent
is marked `removed` ("It was removed in qBittorrent.") with a history line. A `completed` download stays `completed`: **nothing
imports it yet** (#138).

## 8. Per-tracker categories (#500)

A private tracker keeps its own ratio rules, so downloads from it are kept apart. When an **enabled Cardigann indexer** whose
definition has a known prefix is saved, its categories are added to the ones Castrarium manages (shown on the Downloaders page)
and created in qBittorrent if it can be reached. Today only **`torrentleech`** is known: `torrentleech_movies`,
`torrentleech_tv`, `torrentleech_music`, each in `/data/downloads/torrentleech/<kind>`. Nothing is created ahead of the indexer,
and **deleting the indexer removes nothing** (the folders may hold downloads). A failure is logged and never fails the indexer's
save; **Apply to qBittorrent** retries. **Not built:** a grab does not choose the tracker's category yet (section 6); the
categories exist for the import step.

## 9. Interactive Search (#204, #516)

A **Search** button opens a dialog that asks every enabled indexer for one title: the Movies list (an icon on each row), the
Series page (toolbar, and an icon on each season header; the dialog has Season and Episode boxes) and the album page. It sends
`GET /api/v1/indexers/search` with the TMDB, IMDb and TVDB ids and the text. It shows Title, Indexer, Size, Age, Seeders and
Peers, sortable, with a **category picker** (the standard Newznab and Torznab list for the kind, from
`GET /api/v1/indexers/categories`), failed indexers named with their error, and **Freeleech** marked.

- **Cache:** the same search within **10 minutes** is answered from Redis; the dialog says how old it is and offers **Search
  again** (`refresh=1`). A search in which an indexer failed is not cached.
- **Query Limit** (migration 0030): each indexer has searches per hour (0 is no limit; 0 to 100000). An indexer that has used its
  allowance is left out with a line saying so ("Query limit reached: N searches per hour"). Only searches that really reach the
  indexer count, not cached ones.
- **Grab button** (PR #517): a **Grab** column appears for people with **Manage Downloads**, on torrent results only. It
  shows Sending, then Sent with a toast; a failure shows the server's message.

## 10. Tested and not tested

Tests use stubs (a stub qBittorrent, a stubbed search API). **Not run against a real gluetun, a real VPN, a real qBittorrent or
a real indexer.** The Grab button's entry points and the dialog were not all clicked in a browser.

## 11. Not built

| What | Where |
|---|---|
| **Import:** copy a finished download into the library with the Naming settings, keep the source seeding, state `importing` then `imported` | [#138](https://github.com/Fouchger/Castrarium/issues/138) |
| The Activity **Queue, History and Blocklist** pages (the queue API exists) | [#506](https://github.com/Fouchger/Castrarium/issues/506), [Activity pages](activity-pages.md) |
| **Processing** follows the downloader | [#431](https://github.com/Fouchger/Castrarium/issues/431) |
| Usenet clients | logged for later |
| Choosing the tracker's own category on a grab; other gaps | [#514](https://github.com/Fouchger/Castrarium/issues/514) |
| Search Movie, History buttons on the movie page; Wanted, Search All, Manual Import | [#433](https://github.com/Fouchger/Castrarium/issues/433), [#428](https://github.com/Fouchger/Castrarium/issues/428) |
