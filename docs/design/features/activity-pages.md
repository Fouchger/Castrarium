# Feature: Calendar, Wanted, Statistics, Queue, History and Blocklist

| | |
|---|---|
| Status | **Queue, History and Blocklist are built** (#506, PR #520, #514, PR #538, verified against `538db6f`: see [the download pipeline](downloads.md#9a-activity-queue-history-and-blocklist-506-514)); **Calendar, Wanted and Statistics are specified, not built yet** (the sidebar entries are stubs, and Statistics falls back to Discover) |
| Owner | Fouchger |
| Verified against | `538db6f` (`dev`), `scripts/test/install/sonarr-pages-sweep.js` (the checks named below). Nothing on this page is implemented |
| Issues | [#427](https://github.com/Fouchger/Castrarium/issues/427) Calendar, [#428](https://github.com/Fouchger/Castrarium/issues/428) Wanted, [#429](https://github.com/Fouchger/Castrarium/issues/429) Statistics, [#137](https://github.com/Fouchger/Castrarium/issues/137) Queue, History and Blocklist |
| Based on | `scripts/test/install/sonarr-pages-sweep.js`: N-01, N-DIFF-1, A-01, C-01, C-DIFF-1 to 3, W-01, W-DIFF-1 to 3, T-DIFF-1 to 3, Q-DIFF-1 to 3, H-DIFF-1 to 3, B-DIFF-1 to 3, X-DIFF-1 to 6, Z-01 |
| Related | [Upstream map](../reference/upstream-map.md), [Test pack](../reference/test-pack.md), [Series library](series-library.md), [Movies library](folders-and-movies.md), [ADR 0004](../adr/0004-never-connect-to-radarr-sonarr-seerr.md) |

## 1. Summary

Six pages that Sonarr and Radarr have and Castrarium does not. **This page is the specification**: the Tester's script
`sonarr-pages-sweep.js` is the master, and each check below is one line of it. Every check of these pages is a `DIFF`
check: it fails on purpose until the page is built, and turns PASS when it is. The screens were read from Fouchger's own
live Sonarr 5.0.0.3250 and Radarr (read only).

**Decision (Fouchger, 2027-01-02): one page for each area, with a Movies / Series / All type filter, default All.** There
is no separate Sonarr-style and Radarr-style page. Statistics covers both. Castrarium never connects to Radarr, Sonarr or
Seerr ([ADR 0004](../adr/0004-never-connect-to-radarr-sonarr-seerr.md)): these pages show Castrarium's own data.

## 2. What exists today

| Check | Expected and today |
|---|---|
| N-01 | The sidebar has **Calendar**, **Activity** and **Wanted**. Built (stubs) |
| A-01 | `#/activity` shows its own page. Built (the overview page) |
| C-01, W-01 | `#/calendar` and `#/wanted` show their own page (a stub that says "not built yet") |

## 3. Specified, not built yet

### 3.1 Sidebar (N-DIFF-1)

The sidebar also has **Statistics**, **Queue**, **History** and **Blocklist** (#429, #137). Routes: `#/statistics`,
`#/activity/queue`, `#/activity/history`, `#/activity/blocklist`.

### 3.2 Calendar, `#/calendar` (#427)

- **C-DIFF-1 toolbar:** iCal Link, Search for Missing, Options, Filter.
- **C-DIFF-2 views:** Month, Week, Forecast, Day, Agenda, and a TODAY button.
- **C-DIFF-3 legend:** Unaired, Unmonitored, Premiere, Finale, Missing, Downloading, Downloaded.
- **X-DIFF-1:** a Movies / Series / All type filter. Radarr's calendar has the same toolbar with movie releases.
- The date format and the first day of the week come from [Settings > UI](settings-pages.md#9-ui-452).
- *Search for Missing* needs the downloader and indexer search (#281, #204, #136).

### 3.3 Wanted, `#/wanted` (#428)

- **W-DIFF-1 tabs:** Missing and Cutoff Unmet.
- **W-DIFF-2 toolbar:** Search All, Unmonitor Selected, Manual Import, Options, Filter.
- **W-DIFF-3 columns (Series):** Series Title, Episode, Episode Title, Air Date, Status.
- **X-DIFF-2:** a type filter. With **Movies** the columns are Movie Title, Year and Status.
- *Search All*, *Manual Import* and *Cutoff Unmet* need the downloader and the profile rules of
  [Settings > Profiles](settings-pages.md#3-profiles-446).

### 3.4 Statistics, `#/statistics` (#429)

- **T-DIFF-1:** the route shows its own page, not Discover.
- **T-DIFF-2 tiles:** Series, Monitored, Seasons, Total Episodes, Episode Files, Downloaded, Missing Episodes, Size on
  disk, Average Size per Episode.
- **T-DIFF-3 charts:** Series by Status, Series Type, Episodes, Quality Profiles, Episode Qualities, Series Tags.
- **X-DIFF-3:** it covers movies as well as series, or says it is series only. **Decided: it covers both** (Radarr has no
  Statistics page of its own).

### 3.5 Queue, `#/activity/queue` (#137) **(built, with gaps)**

Built in #506; the list below is the specification the Tester's `DIFF` checks encode. **Gaps:** the Formats column is empty until Custom Formats exist (#447, v0.0.6). Time Left, Languages and a working Grab Selected are built (#514, PR #538). The items below that are built are the page, the toolbar and the type filter.


- **Q-DIFF-1:** its own page.
- **Q-DIFF-2 toolbar:** Refresh, Grab Selected, Remove Selected, Import Selected, Options, Filter.
- **Q-DIFF-3 columns (Series):** Series, Episode(s), Episode Title(s), Quality, Formats, Time Left, Progress.
- **X-DIFF-4:** a type filter and a Movie column. Radarr's columns are Movie, Year, Languages, Quality, Formats, Time Left
  and Progress, and it has no Import Selected.
- Everything in the queue comes from the downloader. **The data exists since 0.0.4**: `GET /api/v1/download` lists Castrarium's downloads with their state and progress, and `download_history` records grabbed, completed, failed and removed ([the download pipeline](downloads.md)). **The page is not built** ([#506](https://github.com/Fouchger/Castrarium/issues/506)), and neither are Grab Selected, Import Selected or the type filter.

### 3.6 History, `#/activity/history` (#137) **(built)**


- **H-DIFF-1:** its own page. **H-DIFF-2 toolbar:** Refresh, Options, Filter.
- **H-DIFF-3 columns (Series):** Series, Episode, Episode Title, Quality, Formats, Date.
- **X-DIFF-5:** a type filter and a Movie column (Radarr: Movie, Languages, Quality, Formats, Date).

### 3.7 Blocklist, `#/activity/blocklist` (#137) **(built)**


- **B-DIFF-1:** its own page. **B-DIFF-2 toolbar:** Remove Selected, Clear, Options, Filter.
- **B-DIFF-3:** an empty list says "No blocklist items". **X-DIFF-6:** a type filter.
- This is the list of **releases** that were blocked after a failed download. It is not the Discover blocklist of titles
  (`MANAGE_BLOCKLIST`), which stays as it is.

## 4. Rules for all six

- A read-only page sends no write request (Z-01 of the sweep).
- Not built does not mean undecided: the type filter, the page list and the toolbars above are decisions. Where a check and
  this page disagree, ask Fouchger before changing either.
- No button may connect to, import from or link to Radarr, Sonarr or Seerr.
