# Feature: The download pipeline (qBittorrent behind gluetun)

| | |
|---|---|
| Status | **Built, with gaps.** Built: the setup page and containers, the downloads table and queue API, grabbing a release (magnet or `.torrent`), grabbing again after a download is over, the poller, Interactive Search (also on the movie page), per-tracker categories that grabs use, the Activity Queue, History and Blocklist pages, the import of finished movie and series downloads, and Processing on request cards. **Not built:** music import, usenet, the Formats column (Custom Formats, #447), automatic search ([#136](https://github.com/Fouchger/Castrarium/issues/136)), music retag ([#139](https://github.com/Fouchger/Castrarium/issues/139)), upgrades ([#140](https://github.com/Fouchger/Castrarium/issues/140)); the open bug [#530](https://github.com/Fouchger/Castrarium/issues/530) (import recreating a missing folder), release v0.0.6. Fixed on `dev` after v0.0.5: the downloader's reachable flag while idle ([#535](https://github.com/Fouchger/Castrarium/issues/535), PR #553: one sign-in to qBittorrent tells whether it can be reached when nothing is downloading, and `downloader.reachable` is `null`, unknown, until the first look) |
| Owner | Fouchger |
| Verified against | `4030694` (`dev`), `internal/server/activity_api.go`, `download_status.go`, `requests_sweep.go`, `web/static/js/activity.js`, migration `0032`, `internal/server/downloaders_api.go`, `downloads_api.go`, `indexers_cache.go`, `indexers_api.go`, `internal/qbittorrent/`, `internal/dockerctl/downloaders.go`, `docker-compose.yml`, migrations `0030` and `0031`, `web/static/js/downloaders.js`, `isearch.js` |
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
   to the library, renamed with the Naming settings. (Built: section 7a.)
3. A new permission, **Manage Downloads** (`536870912`), built once: the setup page and grabbing need it. Manage Settings does
   not give it.
4. The user enters their **own VPN details** on a setup page **before** the containers are started.
5. Torrents only for v0.0.5.
6. Categories follow the Sonarr, Radarr and Lidarr convention; the user can change them on the page.
7. The movie folder is `Title (Year) (imdbid)`; **Processing** follows the downloader (#431, built: section 7b).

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
on `info_hash` where the state is `queued`, `downloading`, `stalled` or `paused`, migration 0034, #541): a torrent can be grabbed again once it is `completed`, `imported`, `failed` or `removed`. Migration 0033 adds `eta` (seconds, -1 when unknown) and `speed` to `downloads`.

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
  link, or when that torrent is still queued, downloading, stalled or paused; 502 when the indexer's file is not a torrent or qBittorrent cannot be
  reached (the download row is then marked `failed` and a line is written to the history).
- **The category** is the kind's `<app>-download` category (`radarr-download` for a movie, `sonarr-download` for a series, `lidarr-download` for music), **or the tracker's own** `<tracker>_<app>-download` (for example `torrentleech_radarr-download`) when the release came from a tracker that has categories of its own and the Downloaders page lists it (`categoryFor`, #519). An indexer that is gone or has none uses the plain one.
- **A `.torrent` link is fetched through the indexer client and added as a file, a magnet link is added as it is** (#529; an earlier build refused `.torrent` grabs with "indexer downloads are not available").
- **Castrarium touches only its own torrents.** Every torrent it adds carries the tag `castrarium` and it lists and removes by that tag
  only.

## 7. The poller

`downloads_api.go` polls qBittorrent for the tag `castrarium` every **5 seconds while something is downloading** and every
**30 seconds when nothing is** (it does nothing when no download is `queued`, `downloading`, `stalled` or `paused`). It maps
qBittorrent's states (`downloading`, `metaDL`, `forcedDL` and others to `downloading`; `stalledDL` to `stalled`; `pausedDL` and
`stoppedDL` to `paused`; `queuedDL` to `queued`; `uploading`, `stalledUP`, `pausedUP`, `stoppedUP`, `queuedUP`, `forcedUP` and
`checkingUP` to `completed`, but only at 100%; `error` and `missingFiles` to `failed`). A torrent that has gone from qBittorrent
is marked `removed` ("It was removed in qBittorrent.") with a history line. A `completed` download is then picked up by the importer (section 7a).

## 7a. Import (#138, PR #522)

A download in state `completed` is **copied** into the library and registered by the normal scan. **Copy, not move and not hardlink**: the source stays in `/data/downloads` and keeps seeding; an import never reads outside that folder. The importer (`downloads_import.go`, `library_import_downloads.go`) looks every **15 seconds**, takes the oldest completed **movie or series** download (`FOR UPDATE SKIP LOCKED`), sets it `importing`, and at start resets an interrupted `importing` row to `completed` (the copy never overwrites, so repeating is safe).

- **It needs the download to be linked to a title** (the grab's `tmdbId`) that is **in the library**; otherwise the download is marked `failed` ("The download is not linked to a title." or "The title is not in the library.").
- **Movies:** the **biggest video file** is copied into the movie's folder (extras, samples and trailers are left out as a scan does). A new folder follows the movie folder format and goes in the movie's root folder, else the first movie root. **Series:** each episode file goes into its season folder, named by the Naming settings (season folder, multi-episode style, daily and anime formats). Episodes the series does not have, and targets that already exist, are **skipped and never overwritten**. Subtitles travel with the video. **Rename Movies and Rename Episodes off keep the downloaded name.**
- **Failures** mark the download `failed` with a history line: the torrent is gone from qBittorrent, the title is not in the library, no video file belongs to the title, no file matches an episode, or the copy failed. **qBittorrent unreachable leaves it `completed` to try again.** Success sets `imported` and writes a history line ("N file(s) copied into the library, M left alone").
- **Music is not imported**: the importer takes movies and series only.
- **Import Selected** on the Queue page sends a finished download back to `completed` so the importer takes it again.
- **Not tested against a real qBittorrent or a real download**; the PR ran the Go tests.

## 8. Per-tracker categories (#500, #519)

A private tracker keeps its own ratio rules, so downloads from it are kept apart. The layout follows Castrarium V1: for each of Radarr, Sonarr and Lidarr a **`-download`** category, where the torrent is fetched and seeds, and a **`-complete`** one, where the finished files go for import. When an **enabled Cardigann indexer** whose definition has a known prefix is saved, its six categories are added to the ones Castrarium manages (shown on the Downloaders page) and created in qBittorrent if it can be reached. Today only **`torrentleech`** is known: `torrentleech_radarr-download`, `torrentleech_sonarr-download`, `torrentleech_lidarr-download` (all saved in `/data/downloads/torrentleech/download`) and `torrentleech_radarr-complete`, `torrentleech_sonarr-complete`, `torrentleech_lidarr-complete` (in `/data/downloads/torrentleech/complete-movie`, `complete-tv` and `complete-music`). **A grab from that indexer uses the matching `-download` category** (section 6). Nothing is created ahead of the indexer, and **deleting the indexer removes nothing** (the folders may hold downloads). A failure is logged and never fails the indexer's save; **Apply to qBittorrent** retries. The category move from `-download` to `-complete` after the download is not built.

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

## 9c. Processing on request cards (#431, PR #527)

`media.downloadStatus` (on the request list, the request detail and a title's `mediaInfo`) is read from the downloads table: the downloads of the title in state `queued`, `downloading`, `stalled`, `paused`, `completed` or `importing` (failed, removed and imported ones are left out). Each entry has `title`, `status`, `size`, `sizeLeft`, `progress`, `estimatedCompletionTime`, `timeLeft` (from the ETA) and, for a series, `episode` read from the release name (`S02E05`, or a season pack `S02`). An approved request's badge reads **Processing** with the percentage over all its downloads, a tooltip line per download, and chips `S1E3` (the first five, then `+N`; `S1` for a season pack). **With nothing downloading it still reads Requested.** The Discover request card uses the same badge.

## 9a. Activity: Queue, History and Blocklist (#506, #514)

Three pages, each with a **Movies / Series / All** type filter, for people with **Manage Downloads** (others are sent to Discover). Routes `#/activity/queue`, `#/activity/history`, `#/activity/blocklist`; they are also sub-items of Activity in the sidebar. Details of what was specified: [Activity pages](activity-pages.md).

- **Queue:** toolbar Refresh, **Grab Selected**, **Remove Selected**, **Import Selected**, Options and the type filter. Columns: Status, Title, **Languages** (movies; read from the release name, **Unknown** when it names none), Quality (read from the release title), **Formats** (**empty**: it waits for Custom Formats, #447, release v0.0.6), **Time Left** (qBittorrent's ETA as `h:mm:ss`, a dash when unknown; migration 0033) and Progress; Type, Indexer, Output Path and Added are off by default. **Grab Selected** (`POST /activity/queue/grab {ids}`) is a **force start**: the selected downloads that are queued, paused, stalled or downloading start now, whatever qBittorrent's queue limits say (409 when none qualifies; 502 when qBittorrent cannot be reached). Nothing waits to be grabbed, because a release is sent as soon as it is chosen. **Remove Selected** asks first; the torrent is removed from qBittorrent by its own tag, a finished one keeps its files, the row is kept as `removed` with a history line, and an option blocklists the release. **Import Selected** sets a finished download back to `completed` so the importer takes it again.
- **History:** `GET /api/v1/activity/history?type=&event=&tmdbId=&page=&pageSize=` (default 20, at most 200; `tmdbId` narrows it to one title, which the movie page uses) reads `download_history`; events are Grabbed, Downloaded, Imported, Failed, Deleted and Blocklisted; a row opens a History Details dialog. Columns include Title (the library title when the item is in the library, else the release), Languages, Quality, Date, and optional Event Type, Indexer, Source Title and Details.
- **Blocklist:** the list of **releases** that must not be grabbed again (migration `0032_release_blocklist`: unique `info_hash`, title, type, TMDB id, indexer, reason). A release is blocked when it is removed from the queue with the blocklist option, or by `POST /activity/blocklist {downloadId, reason}` (409 when it is already there). **A grab of a blocked release is refused** (409 "This release was blocked. Remove it from the Blocklist to grab it."). Remove deletes an entry, **Clear** removes every entry of the type filter, and an empty list says "No blocklist items". **This is not the Discover blocklist of titles** (`media_blocklist`).
- Routes (all need `MANAGE_DOWNLOADS`): `GET /activity/history`, `GET`, `POST /activity/blocklist`, `POST /activity/blocklist/clear`, `DELETE /activity/blocklist/{id}`, `POST /activity/queue/remove {ids, blocklist}` (1 to 500 ids), `POST /activity/queue/import {ids}` (409 unless the downloads have finished) and `POST /activity/queue/grab {ids}`.

## 9b. The movie page and the menu

The movie page has an **Interactive Search** button (the same dialog, with Grab) and, for people with **Manage Downloads**, a **History** section of what was grabbed, completed, failed, imported or removed for this movie (#526; it shows only when there is history). Not built: the automatic **Search Movie** button, which waits for automatic search ([#443](https://github.com/Fouchger/Castrarium/issues/443), [#136](https://github.com/Fouchger/Castrarium/issues/136)). The main menu no longer has a **Downloaders** placeholder (#534); the real page is Settings > Downloaders, and an old `#/downloaders` link redirects to `#/settings/downloaders`.

## 10. Tested and not tested

Tests use stubs (a stub qBittorrent, a stubbed search API). **Not run against a real gluetun, a real VPN, a real qBittorrent or
a real indexer.** The Grab button's entry points and the dialog were not all clicked in a browser.

The test pack has an end-to-end run with **no real account** (`downloads-sweep.js` with `downloads-checks.sh`, checks DL-01 to DL-10): a stub Torznab indexer and a stub qBittorrent, a magnet and a `.torrent` grab, the queue, Processing on the request card, a second grab refused while the first runs, and the import of a movie and a series episode with the Naming names. `torrentleech-sweep.js` (TL-01 to TL-09, with `torrentleech-checks.sh` T-01 to T-05) checks the six TorrentLeech categories against a stub qBittorrent. **Not run, needs a real TorrentLeech account:** a search on that indexer, a real `.torrent` grab from it, and the category that grab uses (covered by the developer's Go tests of `categoryFor`). Fouchger accepted verified private trackers as passing for v0.0.5 (2027-01-02). See [Test pack](../reference/test-pack.md).

## 11. Not built

| What | Where |
|---|---|
| **Music import** (the importer takes movies and series only) | not filed |
| **Formats** column of the Queue and History (needs Custom Formats) | [#447](https://github.com/Fouchger/Castrarium/issues/447), release v0.0.6 |
| Usenet clients | logged for later |
| Automatic search, Search Movie, Wanted, Search All, Manual Import | [#136](https://github.com/Fouchger/Castrarium/issues/136), [#443](https://github.com/Fouchger/Castrarium/issues/443), [#428](https://github.com/Fouchger/Castrarium/issues/428) |
| Music retag, upgrades, 4K | [#139](https://github.com/Fouchger/Castrarium/issues/139), [#140](https://github.com/Fouchger/Castrarium/issues/140), [#124](https://github.com/Fouchger/Castrarium/issues/124) (v0.0.6) |
| The import does not recreate a missing library folder | [#530](https://github.com/Fouchger/Castrarium/issues/530) (v0.0.6) |
