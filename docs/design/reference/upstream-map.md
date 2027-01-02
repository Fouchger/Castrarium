# Reference: upstream map

| | |
|---|---|
| Status | Implemented (a map of what exists today) |
| Owner | Fouchger |
| Verified against | `4c935a8` (`dev`), `web/static/js/app.js` (the sidebar), the design pages named in each row |
| Issues | [#364](https://github.com/Fouchger/Castrarium/issues/364) |
| Related | [Architecture overview](../architecture/overview.md), [ADR 0004](../adr/0004-never-connect-to-radarr-sonarr-seerr.md), [licence ledger](../../../THIRD_PARTY_LICENSES/README.md) |

Castrarium is **not a copy of Radarr, Sonarr, Lidarr or Seerr**. It takes certain pages and functions from them and
combines them in one application. This page says, for every page and action, **(1) which upstream app and page it is
taken from, (2) what is left out or different, and (3) where the reference lives**, so that parity is tested against
the right thing and never against a whole upstream app.

Two rules hold for every row:

- **Castrarium never connects to Radarr, Sonarr or Seerr** ([ADR 0004](../adr/0004-never-connect-to-radarr-sonarr-seerr.md)).
  It does their work itself. Anything in an upstream app whose job is to talk to another upstream app is not ported.
- **Decided by Fouchger (2027-01-01): the three libraries follow Sonarr, Radarr and Lidarr, including downloading,
  release search, quality profiles and the queue.** Downloading, release search and the queue are **built** (v0.0.5; automatic search, upgrades and Custom Formats are not), so the tables below give two things for a library: what exists **today**, and the **target** it is measured
  against. Test what exists today against the target's pages, and file the missing parts as gaps only once they are
  scheduled.

## Where the references are

| Reference | Where | Notes |
|---|---|---|
| Seerr screens, in detail | [`upstream/seerr-*.md`](../README.md) (four analyses: users area, Discover, title pages, requests page) | Written from Seerr's source. The best reference to compare a Seerr-derived page against |
| Seerr first run, sign-in and the list of everything Seerr contains | [auth-and-first-run.md](../features/auth-and-first-run.md), sections 1.1 and 2 | Also records what is not ported |
| Radarr, Sonarr, Lidarr, Prowlarr | The design page named in the row (it cites the upstream files it follows, for example Radarr's `RenameMovieFileService`) | **There is no separate analysis document for these four.** The upstream source is read locally from `.upstream_apps/` (not in the repository). Where a row says "layout not recorded", the design page does not say which upstream screen the layout copies |
| Licence notes for anything ported | `THIRD_PARTY_LICENSES/<project>/NOTICE.md` | One folder per upstream project |

## The map

"Taken" is what was followed. "Left out or different" includes what is deliberately not there.

### Setup, sign-in and people

| Castrarium page or action | Taken from | Left out or different | Reference |
|---|---|---|---|
| Setup wizard (`/setup`) | Seerr, first-run setup: choose server type, sign in, configure media server | **Three steps, not four**: Seerr's "Configure Services" (connect Radarr and Sonarr) does not exist. The owner is created only through a media server (Plex, Jellyfin or Emby); a command-line emergency path exists. The Plex PIN is created on the server, not in the browser | [auth-and-first-run](../features/auth-and-first-run.md) sections 2 to 4, and [seerr-users-area](../upstream/seerr-users-area.md) |
| Sign-in (`/login`), local sign-in, password reset | Seerr login and reset-password pages | Argon2id instead of bcrypt; sessions in Redis; Plex and media-server sign-in as in Seerr | [auth-and-first-run](../features/auth-and-first-run.md) |
| Users list, a user's page, profile, user settings, permissions | Seerr Users area and Profile | The permission values are Seerr's, so stored data stays compatible | [seerr-users-area](../upstream/seerr-users-area.md), [permissions](permissions.md) |
| User import from Plex, Jellyfin or Emby; Create Local User; Settings > Users; the Password and Notifications tabs | Seerr user import, Create Local User, Settings > Users and the user settings tabs | As in Seerr. Plex Sync refreshes every Plex friend. Notifications show only Discord, Pushbullet and Pushover (Seerr shows Email, Web Push and Telegram only when the server owner enables them, and Castrarium has no server agents); nothing is delivered (#123). Only the server side of Plex import was tested | [seerr-users-area](../upstream/seerr-users-area.md) |

### Discovering, requesting and reporting

| Castrarium page or action | Taken from | Left out or different | Reference |
|---|---|---|---|
| Discover home, Discover Movies, Discover Series | Seerr Discover (sliders, filters) | Some Seerr sliders and settings pages are not built (see the design page's gap list) | [seerr-discover-spec](../upstream/seerr-discover-spec.md), [discover-and-requests](../features/discover-and-requests.md) |
| Title, person and collection pages | Seerr title pages | Ratings come from the services the design page lists; **the request button records a request and nothing is sent anywhere** | [seerr-title-spec](../upstream/seerr-title-spec.md) |
| Requests page, approve, decline, edit, retry | Seerr Requests | **Not ported: sending a request to Radarr or Sonarr** (ADR 0004). Approving a request changes its status and adds the title to the Movies or Series library as Requested. No 4K requests and no notifications yet. Request limits, the season dialog, the edit dialog and the Quality Profile picker are built (profiles are Castrarium's own; what they ask of a download follows the downloader, #281) | [seerr-requests-spec](../upstream/seerr-requests-spec.md), [discover-and-requests](../features/discover-and-requests.md) |
| Issues, watchlist, blocklist, "mark available", "clear data" | Seerr issues, watchlist and media actions | Issues list page and user watchlist pages are placeholders | [discover-and-requests](../features/discover-and-requests.md) |

### The libraries

| Castrarium page or action | Taken from | Left out or different | Reference |
|---|---|---|---|
| Series library, series page, seasons and episodes | **Sonarr**: series index and series details (the design page says the pages follow Sonarr's layout) | **Today:** data from TMDB, not from Sonarr's metadata service; episode orders are TMDB groups only; Manage Episodes, season actions, table options (23 reorderable columns), Custom Filters and a header search (existing series, add new) exist (see the design page; Show Search, Status Chip, Show Banners, RSS Sync are not built); **no downloading, release search, quality profiles or queue yet**. **Target (decided):** downloading, release search, quality profiles and the queue, all as Sonarr has them, except anything that connects to another app | [series-library](../features/series-library.md) |
| Movies library, movie page | **Radarr**: movie index and movie details (**decided: built like the Series library, adjusted for movies**). Monitor choices (`MonitorTypes`), naming defaults and rename already behave as Radarr's | **Today:** as for Series, no downloading, release search, quality profiles or queue; a movie appears as Requested when a request is approved. **Target (decided):** the same full set as Series, with Radarr's movie behaviour (collections, release dates, minimum availability) | [folders-and-movies](../features/folders-and-movies.md) |
| Music library, artist and album pages | **Lidarr**: artist index, artist and album pages, cover folder behaviour (**decided: the same as Lidarr**) | **Today:** artists come **only from Library Import** (there is no add-artist search yet); metadata from MusicBrainz, covers from the Cover Art Archive; no downloading, release search, quality profiles, queue or retagging. **Target (decided):** as Lidarr, including adding an artist by search | [music-library](../features/music-library.md) |
| Library Import (Movies, Series, Music) | **Radarr, Sonarr and Lidarr** "Library Import": pick a root folder, match each folder, choose Monitor, import. **Music must work like Lidarr's (decided)** | **Today:** Music also reads file tags, can import now and match later, and marks folders that are not artists, which are Castrarium's additions on top of Lidarr's flow; nothing is moved or renamed by an import. **Not yet checked against Lidarr's import screen line by line**, so expect gaps the Tester should file | [folders-and-movies](../features/folders-and-movies.md) section 5, [music-library](../features/music-library.md) section 6 |
| Preview Rename and Move Files | **Movies work like Radarr, Series like Sonarr, Music like Lidarr (decided)**: Radarr `RenameMovieFileService`, Sonarr `MoveSeriesService` and rename, Lidarr rename | The action always shows a preview first and changes nothing until confirmed; a move stays on one file system. Whether Move Files exists for Movies and Music as it does in Radarr and Lidarr is **not recorded** in the design pages | [series-library](../features/series-library.md) sections 4a and 5a, [folders-and-movies](../features/folders-and-movies.md) |

### Settings and system

| Castrarium page or action | Taken from | Left out or different | Reference |
|---|---|---|---|
| Settings > Folders (root folders) | Radarr, Sonarr and Lidarr **Root Folders** | **External Folders is Castrarium's own**: it maps a host or NAS folder into the container through a Docker socket proxy ([ADR 0003](../adr/0003-docker-access-for-external-folders.md)). No upstream page matches it | [folders-and-movies](../features/folders-and-movies.md) sections 1 to 3 |
| Settings > Naming | The Media Management naming settings of Sonarr (series), Radarr (movies) and Lidarr (music) | One set of settings for each of the three; defaults are the upstream defaults; nothing is renamed by saving | [naming-settings](../features/naming-settings.md) |
| Indexers | **Prowlarr**'s look (**decided**): its indexer list and Add Indexer flow, with Test and a combined search. Torznab and Newznab are public protocols; site definitions use the Cardigann format that Jackett and Prowlarr also read (the engine is from the MIT Cardigann project, and 576 of the shipped definitions were ported from Jackett) | **Today:** the page was not built from Prowlarr's screens (the design page records no layout), so **expect gaps against Prowlarr's look**. No grabbing or downloading. Castrarium talks to the indexers itself; it does not use Prowlarr or Jackett programs. Prowlarr's apps, sync and download-client pages are not ported | [indexers](../features/indexers.md) |
| Solver (Locksmith), Solve in browser | **Castrarium's own**, speaking the FlareSolverr `/v1` protocol; the reference apps are FlareSolverr and Byparr (ledger entries exist) | Not an upstream page. Part of the stack since v0.0.4 | [locksmith](../features/locksmith.md) |
| System, About | **Seerr**'s Settings > About (**decided**: the same as Seerr): version, update notice, and the system details it shows | **Today:** built from Seerr's source (#363): version with Out of Date / Up to Date / Version Check Disabled, Total Media, Total Requests, Data Directory, Time Zone, Getting Support and Support Castrarium lists, plus Castrarium's own update check and Upgrade button, and a sidebar version badge. Seerr's "N commits behind" and Discord row are left out. **Not compared live with a running Seerr.** Status, tasks, logs and backups pages of the other upstream apps are **not ported** as such; the page is partly a placeholder | [release-process](../architecture/release-process.md) sections 4b and 4c |
| Settings > Quality Profiles | **Castrarium's own**: Seerr's Quality Profile picker (AdvancedRequester) reads profiles from Radarr and Sonarr, which Castrarium never connects to | Profiles are names only for now; qualities, sizes and cut-offs follow the downloader (v0.0.5). Radarr and Sonarr's quality-profile editors are the **target** for that work and are not built | [discover-and-requests](../features/discover-and-requests.md) section 5, [Settings](../../wiki/Settings.md#profiles) |
| Header search, Search Results | **Seerr**'s search box and Search Results page | Built (#406): movies, series and people, with Seerr's four providers. Look not compared live; tested with a TMDB stub | [discover-and-requests](../features/discover-and-requests.md) section 6 |
| Settings > General, Settings > Users, Settings > Media Server | **Seerr**'s Settings > General and Settings > Plex, Jellyfin and Emby (the fields are Seerr's names) | **Today:** built (#369, #357, #412): title and URL, regions and languages as drop-down lists, API key; Settings > Users holds the sign-in methods, request limits and default permissions; media-server address, libraries and scan, Jellyfin External/Forgot Password URLs, Sign In Again, and Tautulli (stored, unused). **Not built:** changing the media server type (#322, awaiting Fouchger) and the other Seerr settings pages (#350 to #363). Nothing for Radarr, Sonarr or Seerr | [auth-and-first-run](../features/auth-and-first-run.md) section 15, [Settings](../../wiki/Settings.md) |
| Calendar, Wanted, Statistics, Queue, History, Blocklist | **Sonarr** (and Radarr where it has the page), read from Fouchger's live apps | **Queue, History and Blocklist built** (#506; gaps #514); **Calendar, Wanted and Statistics specified, not built yet.** One page each with a Movies / Series / All type filter (Fouchger, 2027-01-02); Statistics covers both | [activity-pages](../features/activity-pages.md) |
| Movies > Collections | **Radarr**'s Collections page | **Specified, not built yet.** A subpage of Movies; Radarr's own Discover page is not built | [movie-collections](../features/movie-collections.md) |
| Settings > Media Management, Profiles, Custom Formats, Import Lists, Metadata, Tags, UI, more Media Server and Notifications | **Sonarr 5** and **Radarr** Settings (one universal page unless movies and series must differ) | **Specified, not built yet** (epic #444). Radarr and Sonarr are never an import source; Connect is covered by Media Server and Notifications | [settings-pages](../features/settings-pages.md) |
| Settings > Downloaders, download queue, grab | **Castrarium's own** (no single reference: qBittorrent with gluetun; the Sonarr and Radarr download-client and queue behaviour for Activity) | **Partly built:** setup, grab, Queue, History and Blocklist; import of movies and series built (#138, copies); music import and usenet not built. Import **copies** (Fouchger) | [downloads](../features/downloads.md) |
| Settings > Network | **Seerr** Settings > Network | Built (#358) | [auth-and-first-run](../features/auth-and-first-run.md) section 7a |
| Sidebar placeholders: Activity, Downloaders, Subtitles, Automation | Only a one-line description each. By their wording the apparent models are Sonarr, Radarr and Lidarr (Activity), Bazarr (Subtitles) and autobrr and cross-seed (Automation); **the design pages do not say so** | **Not built.** Each shows its description and nothing else. Do not test them for parity (Calendar and Wanted are specified in the row above, and Activity gains Queue, History and Blocklist) | [overview](../architecture/overview.md) |

## Where this map is not known

The design pages do not record the upstream screen for these, and I have not guessed:

- Exactly which Seerr **settings pages** are ported beyond the users area (only the analyses above exist).
- Whether the Series page's newer pieces (Manage Episodes, season actions, table options, header chips) follow specific
  Sonarr screens; the design page names them but cites no upstream file.

Fouchger decides these. Until then, test them for working behaviour, not for parity.

## How this page is kept

Whoever changes what a page is taken from (a new page, a dropped feature, a decision such as ADR 0004) tells Docs & Wiki,
who edit the row here. This page does not repeat what a feature does; it points to the feature's design page.
