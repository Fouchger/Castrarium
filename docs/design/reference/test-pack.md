# Reference: the fresh-install and UI test pack

| | |
|---|---|
| Status | Implemented (the scripts exist; only some have been run on a real release) |
| Owner | Fouchger |
| Verified against | `538db6f` (`dev`), `scripts/test/install/`, `scripts/test/setup/` |
| Issues | [#396](https://github.com/Fouchger/Castrarium/issues/396), PR [#397](https://github.com/Fouchger/Castrarium/pull/397) |
| Related | [Upstream map](upstream-map.md), [Release process](../architecture/release-process.md), [Production deployment](../../wiki/Production-Deployment.md) |

## 1. What it is

A repeatable way to test a **fresh install** of a release, end to end, in about 20 minutes: install on a clean host, walk
the setup wizard, then run read-only (and a few disposable-install) checks over the screens, comparing them with the
reference apps. It is kept in the repository, in `scripts/test/install/`, and re-run on each release. It is the Tester's
tool, not part of the product or of the Go test suite.

**The README in that folder is the only copy of the run order, the paste-and-run steps and the results of each run**
(`scripts/test/install/README.md`, with detailed findings in `NOTES.md` beside it). This page does not repeat them; it
says what the pack is for and how to read it, so the two cannot disagree.

## 2. What it covers

| Area | Script | How it runs |
|---|---|---|
| The host after `install.sh`: files, five containers running, health, image tag, port, anonymous API | `install-checks.sh` | On the host. Read-only |
| The first-run wizard (three steps and no fourth, sign-in screens for Plex, Jellyfin and Emby) | `wizard-checks.js` | In the browser, on `/setup` of a first-run install |
| Users area (list, Create Local User, Import, profile tabs) | `users-sweep.js` | In the browser, as the owner. Creates and deletes two throwaway users |
| Discover, Movies and Series discovery, title pages, request dialog (cancelled), header search | `discover-sweep.js` | In the browser, as the owner. Read-only |
| Settings pages (General, Media Server, Folders, Naming, System) | `settings-sweep.js` | In the browser, as the owner. Opens every drop-down and restores it |
| Requests page and dialogs | `requests-sweep.js` | In the browser, on a **disposable** install only: it creates and deletes two requests |
| Series page, series detail, Library Import, compared with Sonarr | `series-sweep.js` | In the browser, on an install that already has series. Read-only |
| Movies page, detail, Library Import, compared with Radarr; also the Collections checks (`K-DIFF-1` to `K-DIFF-6`, #231, a subpage of Movies) | `movies-sweep.js` | In the browser, on an install that already has movies. Read-only |
| The Sonarr and Radarr Settings pages that are not built yet (Media Management #445, Profiles #446, Custom Formats #447, Import Lists #448, Media Server additions #449, Metadata #450 and #359, Tags #451, UI #452, Notifications #123; epic #444) | `settings-parity-sweep.js` | In the browser, as the owner. 26 read-only checks; the three for pages that exist pass, the `DIFF` checks fail until each page is built (tested on 0.0.4) |
| Pages Castrarium has not built (Calendar, Wanted, Statistics, Queue, History, Blocklist), one page each with a Movies / Series / All type filter | `sonarr-pages-sweep.js` | In the browser. Only navigates and reads text. **Spec: [Calendar, Wanted, Statistics, Queue, History and Blocklist](../features/activity-pages.md)** |
| Settings > Notifications > Email, Send Test, Forgot Password, Automatically Generate Password (E-01 to E-20, M-01 to M-16) | `email-sweep.js` (browser), `email-checks.sh` (host) | On a **disposable** install (0.0.5 or later) that reaches a test mail server (Mailpit, SMTP 1025). **Changes settings**: it saves the Email settings and the Application URL, creates two local users and requests a reset; `await window.__emailCleanup()` undoes it. Order: the sweep, then `email-checks.sh`, then the cleanup. Spec: [auth and first run](../features/auth-and-first-run.md) |
| Auto-Request: the watchlist-sync switches, permissions and the request marking (AR-01 to AR-06; N-1 to N-6 are **not run, need a real Plex account**) | `autorequest-sweep.js` | Browser, on a **disposable** install as the owner. Creates and deletes one made-up user |
| The download pipeline with **no real account** (DL-01 to DL-10): stub indexer and qBittorrent, grab (magnet and .torrent), queue, Processing, import, history | `downloads-sweep.js`, `downloads-checks.sh` | Browser and host, **disposable** install only (needs `stubs/downloader-stub.js`) |
| The six TorrentLeech categories (TL-01 to TL-09, T-01 to T-05); a live search and grab need a real TorrentLeech account and are **not run** | `torrentleech-sweep.js`, `torrentleech-checks.sh` | Browser and host, **disposable** install (needs `stubs/qbt-stub.js`) |
| The update and upgrade API, System > About, the version badge | `upgrade-sweep.js`, `upgrade-checks.sh` | Browser and host. Read-only by default; an opt-in mode runs a real upgrade and rollback on a **disposable** install |
| The anonymous API before and after setup | `scripts/test/setup/api-anon.sh` | Any machine. Read-only |

Every browser script is pasted into the browser pane after `recorder.js`, which records clicks, screens and each request's
method, path, status and time. Each script leaves a result object in `window.__<name>Result` (its shape differs per script; see the README).

### Where each script's expected behaviour is written down

| Script | Design page |
|---|---|
| `wizard-checks.js`, `api-anon.sh` | [First run and sign-in](../features/auth-and-first-run.md) (no Radarr or Sonarr step) |
| `users-sweep.js` | [First run, sign-in, sessions and users](../features/auth-and-first-run.md) section 7 |
| `discover-sweep.js`, `requests-sweep.js` | [Discover, requests](../features/discover-and-requests.md) |
| `settings-sweep.js` | [Auth and first run](../features/auth-and-first-run.md) and the [release process](../architecture/release-process.md) (About, version badge) |
| `series-sweep.js` | [Series library](../features/series-library.md), including section 11a (not built) |
| `movies-sweep.js` | [Movies library](../features/folders-and-movies.md) (section 11a) and [Movie collections](../features/movie-collections.md) |
| `sonarr-pages-sweep.js` | [Calendar, Wanted, Statistics, Queue, History and Blocklist](../features/activity-pages.md) |
| `settings-parity-sweep.js` | [Settings pages as Sonarr and Radarr have them](../features/settings-pages.md) |
| `email-sweep.js`, `email-checks.sh` | [Auth and first run](../features/auth-and-first-run.md) (the SMTP mailer) |
| `autorequest-sweep.js` | [Auth and first run](../features/auth-and-first-run.md) (Auto-Request) |
| `downloads-sweep.js`, `downloads-checks.sh`, `torrentleech-sweep.js`, `torrentleech-checks.sh` | [The download pipeline](../features/downloads.md) section 10 |
| `upgrade-sweep.js`, `upgrade-checks.sh` | [Release process](../architecture/release-process.md) section 4 |

**The scripts are the master.** A check named `*-DIFF-*`, and every check of a page that does not exist yet, describes behaviour that is **not built**: the design page says "Specified, not built yet" and gives the issue. Everything else is built and verified. If a check and a page disagree and it is unclear which is right, Fouchger decides; the Tester fixes the script if it is wrong.

**Known gap in a built page (script right, page wrong):**

- **X-DIFF-02** expects 60 cards on the first load and 80 after a scroll. Live Seerr 3.3.0 shows 60 cards on the first load, 80 after one scroll and 100 after two; Castrarium shows 54, so this is a **real gap** (#405).

Two checks were wrong and were fixed in PR #477 (merged): the global request limits belong on Settings > Users (now **U-33**), and an approved request with nothing downloading reads **Requested**, as in Seerr 3.3.0 (now **R-08**). The Requests page and the Users page were right.


## 3. How to read a result

- **`*-DIFF-*` checks** are the acceptance list (and the specification of what is not built). Each encodes a behaviour of a reference app (Seerr, Sonarr or Radarr) that
  Castrarium lacked when it was written, and **fails on purpose** until the linked issue is fixed. A failing `DIFF` check
  is a known gap, not a new fault; when the page is built the check turns PASS, and its expected text may then need
  updating in the script (the README says which ones). Because many of these gaps were closed after v0.0.4 (see
  [Release notes](../../wiki/Release-Notes.md)), expect fewer `DIFF` failures on the next release.
- **Other failures** are new faults: file an issue.
- The counts in the README are from the **0.0.4 run on 2027-01-02** (for example the Movies sweep passed 15 of 28, the
  Series sweep 26 of 42). They are not targets to match and are not re-stated here.

## 4. What has and has not been proven

- The scripts were validated on a fresh 0.0.4 install. The reference apps were Fouchger's own Seerr, Sonarr and Radarr,
  used strictly read-only.
- **The real upgrade is not proven.** `upgrade-checks.sh` and the "upgrade available" half of `upgrade-sweep.js` are
  only syntax-checked: the first real run needs a release newer than 0.0.4.
- Not covered yet: signing in as a non-owner, a real Plex import, editing the owner, Telegram and Pushover saves, Settings
  > Media Server, Folders and Naming in depth, and running `install.sh` again on an existing install.

## 5. Rules for whoever runs it

- Use only made-up test users and passwords on a test host. Never read or type the owner's Plex password, cookies or tokens.
- Use the write-capable scripts (`requests-sweep.js`, `users-sweep.js`, the opt-in upgrade modes) only on a disposable
  install.
- Castrarium never connects to Radarr, Sonarr or Seerr ([ADR 0004](../adr/0004-never-connect-to-radarr-sonarr-seerr.md)):
  the live copies are only ever looked at, in a browser, read-only, to compare screens.
