# Feature: Settings pages as Sonarr and Radarr have them

| | |
|---|---|
| Status | **Mostly specified, not built yet** (epic #444, release v0.0.6). **Built:** the quality profile editor of Profiles (#481), Network, Downloaders and the General additions (see sections 3 and 9a). The existing Settings pages (General, Users, Media Server, Folders, Naming, Quality Profiles, Notifications > Email) are described in their own pages |
| Owner | Fouchger |
| Verified against | `cfadd6b` (`dev`), `scripts/test/install/settings-parity-sweep.js`. Nothing marked "not built" here exists |
| Issues | Epic [#444](https://github.com/Fouchger/Castrarium/issues/444): [#445](https://github.com/Fouchger/Castrarium/issues/445) Media Management, [#446](https://github.com/Fouchger/Castrarium/issues/446) Profiles, [#447](https://github.com/Fouchger/Castrarium/issues/447) Custom Formats, [#448](https://github.com/Fouchger/Castrarium/issues/448) Import Lists, [#449](https://github.com/Fouchger/Castrarium/issues/449) Media Server, [#450](https://github.com/Fouchger/Castrarium/issues/450) Metadata, [#359](https://github.com/Fouchger/Castrarium/issues/359) Metadata Source, [#451](https://github.com/Fouchger/Castrarium/issues/451) Tags, [#452](https://github.com/Fouchger/Castrarium/issues/452) UI, [#123](https://github.com/Fouchger/Castrarium/issues/123) Notifications |
| Based on | `scripts/test/install/settings-parity-sweep.js`: P-01, P-DIFF-1, MM-DIFF-1 to 4, PR-DIFF-1 to 3, CF-DIFF-1, IL-DIFF-1 to 3, MD-DIFF-1 and 2, MS-DIFF-1, TG-DIFF-1 and 2, UI-DIFF-1 to 3, MS2-01, MS2-DIFF-1 and 2, NT-DIFF-1, Z-01; and `settings-sweep.js` Y-DIFF-3. Defaults: the bodies of #445 to #452 |
| Related | [Upstream map](../reference/upstream-map.md), [Test pack](../reference/test-pack.md), [Naming settings](naming-settings.md), [Folders](folders-and-movies.md), [Quality profiles](discover-and-requests.md) |

## 1. Summary

The Settings pages that Sonarr 5 and Radarr have and Castrarium does not. The script `settings-parity-sweep.js` is the
master; the screens were read from Fouchger's live Sonarr 5 and Radarr (read only, nothing saved), with his decisions of
2027-01-02.

**Rules (Fouchger):**

1. **Settings are one universal page unless movies and series must differ.** Where they differ the page has a Series and a
   Movies section (or two pages, for Profiles).
2. **Defaults follow his production settings.**
3. **Castrarium never connects to Radarr, Sonarr or Seerr**, and none of them is a source, a target or a setting anywhere
   ([ADR 0004](../adr/0004-never-connect-to-radarr-sonarr-seerr.md)). Sonarr and Radarr's "Connect" page is not a new page:
   it is covered by Media Server and Notifications.
4. Replicate Sonarr and Radarr near 100%; a gap is Fouchger's decision.

The sweep finds each page by the text of its link in the Settings part of the sidebar, so the routes can still be chosen
by the developers. On 0.0.4 the checks for the pages that exist pass (**P-01**, **MS2-01**) and every `DIFF` check fails
until its page is built. The sidebar must list (**P-DIFF-1**): Media Management, Profiles (or Movie Profiles and Series
Profiles), Custom Formats, Import Lists, Metadata, Metadata Source, Tags and UI.

## 2. Media Management (#445)

One page with **Series** and **Movies** sections (**MM-DIFF-1**).

- **Importing (MM-DIFF-2):** Use Hardlinks instead of Copy, Minimum Free Space, Import Extra Files, Import Using Script.
  Series also has: episode title required, skip free-space checks, rejected extensions, season pack upgrades.
- **File management (MM-DIFF-3):** Unmonitor Deleted, Propers and Repacks, Analyse video files, Recycling Bin. Series also
  has: rescan after refresh, change file date, recycle bin cleanup days.
- **Permissions (MM-DIFF-4):** Set Permissions, chmod Folder, chown Group.
- **Not duplicated here:** episode and movie naming is [Settings > Naming](naming-settings.md), and root folders are
  Settings > Folders.
- **Defaults (production).** Series: rename on, replace illegal characters on, colon replacement Space Dash Space,
  standard episode `{Series Title} - S{season:00}E{episode:00} - {Episode Title} {Quality Full}`, daily
  `{Series Title} - {Air-Date} - {Episode Title} {Quality Full}`, anime the same as standard, series folder
  `{Series Title} ({Series Year}) ({ImdbId})` (the `{Series Year}` token is not built yet), season folder `Season {season}`,
  specials `Specials`, multi-episode Prefixed Range, create and delete empty folders off, episode title required Always, skip
  free-space checks off, minimum free space 100 MB, hardlinks on, import script off, extra files off, season pack upgrades
  All, unmonitor deleted off, propers and repacks Prefer and Upgrade, analyse video on, rescan after refresh Always, change
  file date None, recycle bin off (cleanup 7 days), set permissions off (chmod 755, umask 0022). Movies: rename on, illegal
  characters on, colon Space Dash Space, standard `{Movie Title} ({Release Year}) {Quality Full}`, unmonitor deleted off,
  folder `{Movie Title} ({Release Year}) ({ImdbId})` (built, #434), and the rest the same as Series (Radarr's advanced values were read, #445), except that Radarr has no Episode Title
  Required, no Additional Rejected File Extensions and no Allow Season Pack Upgrades, and has a single Skip Free Space
  Check switch.

## 3. Profiles (#446)

**Two pages, Movies and Series** (**PR-DIFF-1**); the same profile name can differ per type.

- **Series (PR-DIFF-2):** Quality Profiles, Delay Profiles, Release Profiles. Stock profiles: Any (upgrades off), HD -
  720p/1080p (upgrades on, cutoff Bluray-1080p), HD-720p, HD-1080p, SD, Ultra-HD. Sonarr's qualities include WEBRip,
  Raw-HD and Bluray-1080p Remux, and it has a Quality page (size definitions per quality).
- **Movies (PR-DIFF-3):** the movie qualities: WORKPRINT, CAM, TELESYNC, TELECINE, REGIONAL, DVDSCR, Remux-1080p and
  Remux-2160p, BR-DISK. A different page from Series.
- A delay profile **Prefer Usenet with no delay** is the production setting; Castrarium has torrents first, so the wording
  is for Fouchger to confirm. No release profiles by default.
- **Built since 0.0.4 (#481, PR #482, the first slice of #446):** **Settings > Profiles** has a Movies and a Series switch, profile cards (Edit, Clone, Make Default, Delete, Add Profile) and Radarr's and Sonarr's quality profile editor: Name, Upgrades Allowed, Upgrade Until, the qualities highest first with up and down buttons, Edit Groups (Create Group, Ungroup). The quality lists differ per side; the stock profiles (Any, SD, HD-720p, HD-1080p, Ultra-HD, HD - 720p/1080p with upgrades on and cutoff Bluray-1080p) exist on a fresh install and **Any is each kind's default**. Rules on save are in the [API](../reference/api.md#settings). Migration 0026. **Still not built (stays #446):** delay profiles, release profiles, the quality sizes page, custom format scores, and what a profile does to a download. The PR checked the Movies side and stock profiles in a browser and the Series side only through the API; no drag and drop.
- **Before that** the profiles were names only ([Settings > Quality Profiles](../../wiki/Settings.md#profiles), #415, #425,
  #426). What a profile asks of a download (qualities, cutoff, upgrades, sizes) needs the downloader (#281).

## 4. Custom Formats (#447)

**CF-DIFF-1:** one **shared** list of named scoring rules on release attributes, with an **Add Custom Format** action.
Profiles give each format a score plus a minimum and an upgrade-until score. It matters only once the downloader exists and
after Profiles. Production has none, so there are none by default.

## 5. Import Lists and Exclusions (#448)

One page (**IL-DIFF-1**) with Options (Clean Library Level, default Disabled) and **Import List Exclusions** (keyed by TMDb
id and TVDB id, shared for movies and series). Each list targets **Movies or Series** (**IL-DIFF-2**).

- **Sources (IL-DIFF-3):** TMDb (Account, Discover presets, List, Person, Company, Keyword, Popular, User), Trakt (List,
  Popular List, Smart List, User), Plex Watchlist and Watchlist RSS, Simkl User Watchlist, IMDb Lists (custom and presets),
  Custom Lists, RSS List, AniList, MDBList, MyAnimeList, StevenLu. **Radarr and Sonarr are never a source.** CouchPotato is
  left out (legacy; Fouchger agreed).
- Defaults: none, except that production has one Plex Watchlist list (automatic add, refresh every 6 hours).
- Related: #75 and #133 (watchlist).

## 6. Media Server additions (#449)

Settings > Media Server today exists and shows the Plex settings (**MS2-01**, built). To build:

- **MS2-DIFF-1:** more than one media server, and Emby, Jellyfin, Kodi and Trakt as targets. Synology Indexer is not wanted.
- **MS2-DIFF-2:** per-connection triggers: On File Import, upgrade, import complete, On Rename, series or movie add, series
  or movie delete, file delete, file delete for upgrade (production has two Plex servers with every trigger on).

## 7. Metadata (#450) and Metadata Source (#359)

- **MD-DIFF-1:** a Metadata page with **Series** and **Movies** groups. Series: Kodi (XBMC) and Emby, Plex, Roksbox, WDTV.
  Movies: Kodi (XBMC) and Emby, Emby (Legacy), Roksbox, WDTV. Defaults: Series Kodi and Emby on, Plex on, Roksbox and WDTV
  off; Movies Kodi and Emby on, the rest off. Related: #349 (extra files).
- **MD-DIFF-2:** the Movies group has **Certification Country** (production: United States).
- **MS-DIFF-1 (#359):** **Metadata Source** has a **Preferred Metadata Language** for series and for movies. Seerr's
  metadata-provider page is blocked by #106 and #110.

## 8. Tags (#451)

**TG-DIFF-1:** one **shared** tag list, with **Auto Tagging** rules (genre, network and year conditions; a rule has a
type). **TG-DIFF-2:** usage is counted per type (movies, series, indexers). A tag has no type of its own. No tags by
default. Confirmed by Fouchger on 2027-01-02 (one shared list). Blocklisted tags (#351) are separate.

## 9. UI (#452)

- **UI-DIFF-1:** First Day of Week, Short Date Format, Long Date Format, Time Format, Show Relative Dates, Theme, UI
  Language (#117).
- **UI-DIFF-2 (confirmed by Fouchger):** the week starts on **Monday**, short date **25 Mar 2014**, long date
  **Tuesday, 25 March 2014**, **24-hour** time (17:00 and 17:30).
- **UI-DIFF-3:** Runtime Format (`1h 15m`) and Movie Info Language (English), which are Radarr's.
- Also: Week Column Header, Time Zone (default system), Show Relative Dates on, Theme Auto, Header Color Full Color,
  Color-Impaired Mode off, UI Language English.
- The date settings drive the Series and Movies pages (#95) and the Calendar.

## 9a. Built since 0.0.4

**Settings > Network (#358)** is built as Seerr's page, and **Settings > Downloaders (#135)** is built: see [Settings > Network](../../wiki/Settings.md#network) and [the download pipeline](downloads.md). Neither was part of the test pack's parity sweep.

## 10. Notifications (#123, #132)

**NT-DIFF-1:** a Notifications page with Seerr's ten services (Discord, Telegram, Slack, Pushover, Webhook, ntfy, and the
rest). Only the **Email** agent exists today ([Settings > Notifications > Email](../../wiki/Settings.md#notifications--email));
nothing else is delivered.

## 10a. System: Logs, Jobs and Cache (#360 to #362)

**Y-DIFF-3:** System has **Logs**, **Jobs** and **Cache** sections, as Seerr's Settings does. Not built. (The sidebar version badge, Y-DIFF-4, is built: see the release process.)

## 11. Checks that guard the rules

**Z-01:** the sweep sends no write request. A check that names "Radarr" or "Sonarr" as a source (**IL-DIFF-3**) fails when
the page offers one.
