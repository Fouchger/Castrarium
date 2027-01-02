# Reference: the fresh-install and UI test pack

| | |
|---|---|
| Status | Implemented (the scripts exist; only some have been run on a real release) |
| Owner | Fouchger |
| Verified against | `f3ae757` (`dev`), `scripts/test/install/`, `scripts/test/setup/` |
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
| Pages Castrarium has not built (Calendar, Wanted, Statistics, Queue, History, Blocklist) | `sonarr-pages-sweep.js` | In the browser. Only navigates and reads text |
| The update and upgrade API, System > About, the version badge | `upgrade-sweep.js`, `upgrade-checks.sh` | Browser and host. Read-only by default; an opt-in mode runs a real upgrade and rollback on a **disposable** install |
| The anonymous API before and after setup | `scripts/test/setup/api-anon.sh` | Any machine. Read-only |

Every browser script is pasted into the browser pane after `recorder.js`, which records clicks, screens and each request's
method, path, status and time. Each script answers JSON `{passed, failed, failures}`.

## 3. How to read a result

- **`*-DIFF-*` checks** are the acceptance list. Each encodes a behaviour of a reference app (Seerr, Sonarr or Radarr) that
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
