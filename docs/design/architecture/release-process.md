# Release process

| | |
|---|---|
| Status | Implemented |
| Owner | Fouchger |
| Verified against | `7fe65a8` (`dev`), `.github/workflows/release.yml`, `release/`, `docker-compose.test.yml` |
| Issues | [#2](https://github.com/Fouchger/Castrarium/issues/2) |
| Related | [Production deployment](../../wiki/Production-Deployment.md) (what the installer does), [architecture overview](overview.md) |

## 1. Summary

Development happens on `dev`. A release is one run of a workflow by hand (`propose`), which opens a pull request; merging that pull request is the
administrator's approval, and the release is then published by the same workflow on a schedule (#190).
`main` holds only the published package: no source and no workflow files, so a merge into `main` cannot start anything by itself; that is why publishing is a schedule (plus every push to `dev`) and not a reaction to the merge.

## 2. How a release is made

```mermaid
sequenceDiagram
    actor Admin as Administrator
    participant Dev as dev branch
    participant CI as dev-merge workflow
    participant Rel as release workflow
    participant Main as main branch
    participant GHCR as ghcr.io images

    Dev->>CI: merge to dev
    CI->>GHCR: build and push castrarium:sha-DEVSHA
    Admin->>Rel: run step=propose, version=X.Y.Z
    Rel->>GHCR: image for the dev commit must exist
    Rel->>Rel: branch release/vX.Y.Z from main, replace its files with the package
    Rel->>Main: open the pull request release/vX.Y.Z into main (with the commits since the last release)
    Admin->>Main: merge the pull request (the approval)
    Rel->>Main: on a schedule and after every push to dev: read RELEASE (version and source commit); no GitHub release for it yet?
    Rel->>GHCR: re-tag sha-SOURCE as X.Y.Z and latest, no rebuild
    Rel->>Main: create the GitHub release vX.Y.Z on main
```

*Caption: the administrator runs `propose` and merges the pull request; the publish that follows is the scheduled run of the same workflow. Each arrow from the administrator is a human action.*

1. **Merge to `dev` and wait** for the `dev-merge` workflow to push `ghcr.io/fouchger/castrarium:sha-<commit>` for the
   tip of `dev`.
2. **Run the `release` workflow** from the Actions tab (it is only ever started by hand, `workflow_dispatch`) with
   `step=propose` and `version=X.Y.Z`. The version must be three plain numbers (no `v`, no pre-release).
   It first checks that the licence reports are current (see section 4). It stops if the app image or the solver image for the `dev` tip does not exist yet (`dev-merge` tags both with `sha-<commit>` on every merge) or the tag `vX.Y.Z` already exists. Otherwise it cuts
   `release/vX.Y.Z` from `main`, deletes everything in it and copies in the package, sets the compose default image
   version to `X.Y.Z`, pins the same version in the package's `.env.example` (the comment and `CASTRARIUM_VERSION=`; the run fails if those lines are not found), writes a `RELEASE` file (`version=` and `source=<dev commit>`), and pushes the branch. It then **opens the pull
   request into `main`**, assigned to the repository owner, with the commits since the last release (from `main`'s `RELEASE` source) in its description.
   If the pull request cannot be opened the run still succeeds: it warns and prints the compare link to open it by hand. Opening it needs the repository setting "Allow GitHub Actions to create and approve pull requests"; it is **off** (checked through the API) and is meant to stay off, because switching it on would also let workflows approve pull requests. So in practice `propose` warns and prints the link, the administrator opens the pull request from it, and the merge is the one approval.
3. **Open (from the printed link, while the setting is off) and merge that pull request** into `main`. This is the approval: nothing is published before it.
4. **The release is published by itself.** The same workflow runs **on a schedule (minutes 7, 27 and 47 of every hour) and after every push to `dev`** (#387, PR #498; it was every 10 minutes, but GitHub started that cron only rarely, 4 runs in 18 hours; the three-a-hour schedule did no better on 2027-01-01 and 02, see section 4). A dev merge happens many times a day and the job does nothing when `RELEASE` already has a GitHub release. It reads the version in `main`'s `RELEASE` file; if `vX.Y.Z` has no GitHub release yet, it publishes it, and if one exists it logs "already published; nothing to do". Publishing first checks that the latest commit on `main` comes from the merged `release/vX.Y.Z` pull request, reads `RELEASE` (the version must match and the source must be a full commit hash), re-tags the already-built `castrarium:sha-<source>` image as
   `X.Y.Z` and `latest`, re-tags the solver image of the same commit (`castrarium-solver:sha-<source>`), and creates the GitHub release `vX.Y.Z` with generated notes on the
   current commit of `main`. A failed check (images missing, or `main`'s latest commit is not the merged release pull request) makes the run fail red and nothing is published. **Fallback:** run the workflow by hand with `step=publish` and the version; it is the same job with the same checks. A `concurrency` group stops two publish runs overlapping.

## 3. What is in the package

`docker-compose.yml`, `.env.example` (its version comment and line pinned to the release), `README.md`, `install.sh` and `upgrade.sh` from `release/` (`upgrade.sh` is marked executable), `LICENSE`, `scripts/setup-shared-drive.sh`
and `RELEASE`. `release/docker-compose.yml` has to be kept in step with the root `docker-compose.yml` by hand (the root one
builds from source). The installer and what it does on a host are in
[Production deployment](../../wiki/Production-Deployment.md).

Image tags on `ghcr.io/fouchger/castrarium`: `dev`, `sha-<commit>`, `X.Y.Z` and `latest`. `latest` and `X.Y.Z` exist only
after a release. Releases `v0.0.1` to `v0.0.5` have been published (v0.0.5 on 2027-01-02 09:30 UTC, `main` at `ba251b9`, built from `dev` at `7fe65a8`; images `0.0.5` and `latest`, solver `0.0.5`).

## 4. Things to know

- The solver image is re-tagged from its **current** `dev` tag, not from the source commit, so a solver pushed to `dev`
  after the proposal goes out in the release.
- **First release by this flow: v0.0.5 (2027-01-02). The proposal, the pull request (#561), the image re-tag and `gh release create` worked, but the publish did not start by itself.** The scheduled trigger fired only four times in about 18 hours (03:41, 23:31, 18:03 and 09:55 UTC on 2027-01-01 and 02), so it did not pick up the merged release pull request within the half hour it was meant to; the release was published by hand with `step=publish`, which worked. **The trigger after every push to `dev` (#498) also starts the publish**, because the publish job reads `RELEASE` on `main`: any push or merge into `dev` after the release pull request is merged publishes the release. But **merging the release pull request itself changes only `main` and starts nothing**, so the publish waits for the next scheduled run or for the next push to `dev`. On 2027-01-02 nothing was pushed to `dev` in that window and the schedule did not fire, so the release was published by hand. Both triggers stay; the fix is tracked in [#564](https://github.com/Fouchger/Castrarium/issues/564). Until it lands, run `step=publish` by hand if the release does not appear soon after the release pull request is merged.
- **Earlier note, from before the first release.** The schedule and the pull request step were tested by their developer with stubbed commands and `actionlint`; the re-tag, `gh release create` and `gh pr create` have not yet run on GitHub in this flow. The first release made this way is the proof. **The trigger after every push to `dev` (#498) was checked only with `actionlint`**: it was not the cause of, and did not prevent, the manual publish of v0.0.5 (see above).
- **60 days idle.** GitHub disables scheduled workflows of a public repository after 60 days without repository activity (it emails first). Any commit or merge counts, so only an idle repository is affected; scheduled runs themselves do not count. If it happens, enable the workflow again in the Actions tab (release, Enable workflow); the manual `step=publish` publishes in the meantime.
- The workflow's own header says it lives on `dev`, the default branch. The Actions tab only offers "Run workflow" for
  workflow files on the default branch.
- No version number is kept in a file on `dev`: it lives in the compose default and in `RELEASE` on `main`.
- The `dev-merge` workflow builds each image with `VERSION=dev-<first 7 characters of the commit>` (it becomes the app's `server.Version` and the `User-Agent` sent to MusicBrainz). A release only re-tags that image, so the image itself still says `dev-<commit>`. The release compose file passes `CASTRARIUM_VERSION` (the pinned release number) into the container, and `internal/server/version.go` uses it instead when the build name starts with `dev` and the value is a plain `X.Y.Z`; so a published release reports `X.Y.Z`. A value such as `latest` is ignored.
- **The licence reports must be current.** The `propose` step runs `.github/scripts/check-licence-reports.sh` on the `dev` checkout before it builds the package (#178). It regenerates `THIRD_PARTY_LICENSES/go-modules.md` with `scripts/licence-report.sh` (Docker, go-licenses) and fails when the result differs from the committed file. The checksums of `go.mod` and `go.sum` in that file ignore carriage returns (#187), so a Windows checkout and Linux CI give the same value; before that fix the first attempt at `v0.0.3` failed here only because the committed checksums had been made from CRLF files. `container-images.md` is written by hand, so it cannot be regenerated: the script checks that every `image:` in `docker-compose.yml` and `release/docker-compose.yml` is named in it. It commits nothing. On a failure the run names the file and the fix: regenerate (or add the image and its licence), merge a pull request into `dev`, wait for `dev-merge`, and run `propose` again. The check runs before the image and tag checks, so even a version that is already released fails here first if the reports are stale.
- Running `publish` by hand again for a version that is already released re-tags the images again and does nothing else; the GitHub release is created once. The scheduled run does nothing at all for a released version.

## 4a. Upgrading an install (`release/upgrade.sh`, #241)

`upgrade.sh` is in the package and `install.sh` downloads it into the install folder (if that download fails the installer only warns; Castrarium does not need the script to run). It is run as `sudo ./upgrade.sh` from the install folder. Options: `--check` (says which version runs and which is newest, and **exits 10 when an upgrade is available**), `--version X.Y.Z` (go to or back to a version), `--restore FILE` (put a backup made by the script back) and `--yes` (no confirmation). In order, stopping at the first thing that is wrong:

1. **Versions.** The running version is the tag of the `castrarium` container's image; the newest is GitHub's **latest release**, which exists only once the images are published (`RELEASE` on `main` can be ahead of it). The target image must exist before anything changes.
2. **Backup.** `pg_dump -Fc` into `backups/`, after checking free space, then checked by reading it back. A failed or empty backup stops the upgrade. **Backups are never deleted.**
3. **Compose file.** The release's `docker-compose.yml` is downloaded, pinned to the checked version and validated; the old one is kept as `docker-compose.yml.previous`. `.env` is not rewritten except that **an existing `CASTRARIUM_VERSION` line is updated**; `docker-compose.override.yml` is untouched.
4. **Pull and start.** `docker compose pull` (the app and the solver image), then `up -d`, which recreates only the containers that changed. Postgres and Redis keep running.
5. **Health.** It waits up to 3 minutes (`CASTRARIUM_WAIT`) for the app to report healthy; migrations run when the app starts, so a failing migration shows up here.
6. **Rollback.** If the app is not healthy, or the pull or start failed, the previous compose file and version line are put back, the previous version is started, and the script prints the last log lines, the backup path and the restore command, and exits 1. **The database is left alone on a rollback** (migrations only add, each in its own transaction); if the old version will not run against the upgraded database, `./upgrade.sh --restore FILE` stops the app, runs `pg_restore --clean --if-exists` and starts it again. A restore replaces the database: anything saved since the backup is lost, so it asks first.

**The solver (#305).** It reads the release's compose file first; if that has a `solver` service it requires the solver image of the same version (`docker manifest inspect`), checks the disk for it (4 GB), pulls it and recreates it with the rest, waits for the **app** (not the solver) to be healthy and reports the solver's state at the end. A rollback puts the previous compose file back, which brings the previous solver tag back (a v0.0.3 file has no solver: the solver container is then left running, not removed). It also needs Docker Compose 2.20 or newer.

Environment settings: `CASTRARIUM_REPO_RAW` (where the compose file is fetched), `CASTRARIUM_LATEST_URL` (where the newest release is read), `CASTRARIUM_NO_PULL=1` (skip the pull, for images loaded with `docker load`) and `CASTRARIUM_WAIT`.

**Tested by the developer, in an isolated Docker daemon** with the package's real compose file, images tagged 0.0.1 to 0.0.4 and a fake `main`: `--check` (exit 10); an upgrade (backup made, only the app recreated, data and custom `.env` lines kept); an upgrade that updates an existing `CASTRARIUM_VERSION` line; an upgrade to an image that never becomes healthy (rolled back, data intact, backup kept, exit 1); `--restore`, a non-backup file refused; a missing image and an unreachable release lookup stopping before any change. **Not tested:** a real pull from `ghcr.io` (no published release was available to pull), and `install.sh` end to end (only the new download block, checked with shellcheck). The script reaches an install through the release package, so it is in the first release built after #260.

**How it is tested (`upgrade-checks.sh` on the host and `upgrade-sweep.js` in the browser, #397).** `upgrade-checks.sh` is read-only by default. U-01: `upgrade.sh` exists and is executable, `--help` prints usage and exits 0, the running version is `x.y.z`, **`--check` exits 0 (up to date) or 10 (upgrade available)** and names the running version, and changes nothing. U-02: an unknown option, a malformed version, `--version` with no value and `--restore` of a missing file are all refused and change nothing. U-03: an unreachable release source is never reported as "upgrade available". U-04: `GET /api/v1/system/update` and `POST /api/v1/system/upgrade` refuse an anonymous caller. U-05: the newest backup is not empty and `pg_restore` can read it. Two opt-in modes change the install (a **disposable** install only, and a release newer than the running one): `UPGRADE_RUN=1 UPGRADE_TO=x.y.z` runs `./upgrade.sh --yes` and checks U-10: exits 0, runs the new version and is healthy, a new backup was written and reads back, `docker-compose.yml.previous` was kept, `.env` keys other than the version and `docker-compose.override.yml` are untouched, Postgres and Redis were not recreated, no table lost rows, `settings/public` answers 200, Locksmith is running, and a second `--check` says up to date. `UPGRADE_ROLLBACK=1 UPGRADE_BACK_TO=x.y.z` goes back with `--version` and checks U-20 (exits 0, old version, healthy, 200). `upgrade-sweep.js` (read-only; it never presses Upgrade or Check now) reads `GET /system/update` (`current`, `latest`, `enabled`, `checkedAt`) and `GET /system/upgrade` (`current`, `supported`), checks that both agree on the version, that it is `x.y.z` and not a dev build (UP-01 to UP-04), and that System > About shows Version, Newest version, Last checked, the daily-check text with its privacy wording and a Check now button (UP-05 to UP-08). Up to date (UP-09, UP-10): About says "you are up to date" and there is no Upgrade button. Upgrade available (UP-09 to UP-12): About names the newer version, an Upgrade button shows when the install supports it, a notice shows, and the sidebar badge is yellow. An unsupported host says so instead of offering the button (UP-13). **The upgrade-available half and the real upgrade and rollback have not been run yet**: they wait for a release newer than 0.0.4; the in-app Upgrade button is tested by hand (README step 13).

## 4b. The "Upgrade available" notice (#271)

The notice says a newer version exists; the upgrade is `./upgrade.sh` (section 4a) or the **Upgrade button** (section 4c).

- **What it reads.** The `version=X.Y.Z` line of the `RELEASE` file on `main` (`https://raw.githubusercontent.com/Fouchger/Castrarium/main/RELEASE`), first at start of use, then when someone opens System or at most once a day. One GET with `User-Agent: Castrarium/<version>` and no personal data; the body is cut at 4 KB. At most one request every **5 minutes** whoever asks; the answer is cached in memory (a restart asks again).
- **What it accepts.** Only a plain `X.Y.Z` (each part at most six digits). The text is shown as text and never used to build a command, an address to fetch or an image tag; the release notes link is built from the same checked version. `0.0.10` counts as newer than `0.0.9`. A dev build (a version that is not `X.Y.Z`) is never compared and never asks.
- **Who sees it.** Only people who may manage settings (`GET` and `PUT /system/update`, see the [API](../reference/api.md)). They get a banner under the header: "Castrarium X is available (you run Y)", the words `./upgrade.sh`, a link to the release notes, and a dismiss that is remembered **in that browser** (`localStorage`) for that version only, so the next release shows it again. System also has an **About** part, as Seerr's Settings > About (#363): the version with an **Out of Date**, **Up to Date** or **Version Check Disabled** badge (a link to the releases page), Total Media, Total Requests, Data Directory (the `/config` volume) and Time Zone (`GET /api/v1/settings/about`, `MANAGE_SETTINGS`), then the newest version, last checked, a checkbox to stop looking (settings group `updates`, on by default) and **Check now**, and two link lists, Getting Support (Documentation, which is the wiki, GitHub Discussions, Report a Problem, which is the issues page) and Support Castrarium (Make a Contribution). Seerr's Discord row is left out (Castrarium has none).
- **The sidebar version badge (#363).** As Seerr's `VersionStatus`: an icon, bold "Castrarium Stable" or "Castrarium Develop", then the version or "Out of Date". It is grey when up to date, and yellow with white text and an arrow-up-circle icon when the check above finds a newer release; it links to System, is shown only to people who may manage settings, and refreshes every 60 seconds. Seerr also shows "N commits behind" for develop builds; Castrarium has release versions only, so it shows the version or "Out of Date". Checked in a browser with the API stubbed, not against a live stack.
- **When nothing is shown and nothing breaks.** A dev build, the setting off, `CASTRARIUM_UPDATE_CHECK=false` (the setting cannot override it), GitHub unreachable or a bad answer (logged as a warning; About says the check failed). `CASTRARIUM_UPDATE_URL` (not in the manual; for tests and a faked newer version) points the check at another `RELEASE` file.
- **Timing to know about.** `RELEASE` on `main` changes when the release pull request merges, and the images and the GitHub release appear a few minutes later (the schedule and the push trigger, within about 30 minutes), while `upgrade.sh` reads the GitHub latest release. In that window the banner can name a version that `upgrade.sh` does not offer yet. That follows from the two sources; the developer did not mention it.
- **Tested** with unit tests (version parsing and comparison, permission: a member gets 403 and GitHub is not asked, cache, setting on and off, dev build, environment off, GitHub down) and in a browser on a throwaway stack at version 0.0.1 with a faked `RELEASE` naming 0.0.9. **Not tested:** a real answer from GitHub.

## 4c. The in-app Upgrade button (#276, #293)

The banner of section 4b has an **Upgrade** button for people who may manage settings. `./upgrade.sh` stays the fallback, and the page says so.

- **Confirm step.** It says what will happen: backup first (and where), the new image, Castrarium restarts (only Castrarium), automatic rollback, and how to restore.
- **How it runs.** `POST /api/v1/system/upgrade` starts a **helper container**, a second copy of the app image started through the socket proxy (the way Settings > Folders does), and answers at once. The helper runs `castrarium upgrade-helper` (`internal/upgrade`), so replacing the app does not stop it. Progress and outcome are written to **`backups/upgrade-status.json`** in the install folder; the page polls it, keeps retrying while the app restarts, then shows the result. `GET /api/v1/system/upgrade` reads it. A lock file (`upgrade.lock`, naming the helper container; a stale one is taken over) allows one upgrade at a time.
- **The request names nothing.** The helper itself reads `main`'s `RELEASE` (only a plain `X.Y.Z`) and `main`'s `docker-compose.yml`; the version and image tag come from there only. A test sends a body with a version and an image and checks that neither reaches any command.
- **Same steps as the script:** backup first and read back, the old compose file kept as `docker-compose.yml.previous`, the `.env` pin changed only when the line exists, **only the app is recreated** (`up -d --no-deps castrarium`), wait for healthy, automatic rollback (old compose file, old pin, old image).
- **One difference from the script:** the script backs up with `docker compose exec postgres pg_dump`, which would need `EXEC=1` on the socket proxy. The helper instead runs `pg_dump` and `pg_restore -l` in a short-lived container of the Postgres image already in use, so the proxy allow-list did not change.
- **Refused before anything changes, with instructions:** the running version is not older than `main`'s (or a dev build); the Postgres major version of the new compose file differs; too little free space for the backup; another upgrade running; the socket proxy does not allow what is needed (the message names the setting); or the install is not set up for it (no `CASTRARIUM_HOST_DIR` or no proxy), which gets the `./upgrade.sh` instruction.
- **Locksmith (#305).** The button checks that the solver image of the new version exists, says it is about 3.5 GB and warns when space is low (only a warning: the page sees the install folder's disk, not necessarily the disk Docker uses, while `upgrade.sh` checks Docker's own), pulls the app and the solver together (a failed pull rolls back as before), **starts the solver first** so its browser warms up during the migrations, and **never rolls back for a solver that will not start** (the step says the app works without it). The rollback names the solver only when the old compose file has that service. Going from v0.0.3, which has no solver service, adds it.
- **Audit.** A log line when the button is pressed or refused, and one when the outcome is known (written by whichever app instance first sees the finished status, because the one that started it has been replaced): who, from which version to which, the result. No password is in the status file.
- **Tested** by unit tests for the helper (order of steps, rollbacks, nine refusals that each change nothing, the lock) and the server (a non-admin gets 403 and no helper starts; a second start is refused; a body's version is ignored; the proxy forbidding the helper releases the lock), and **shown on a throwaway Docker-in-Docker stack** with the release compose file, a fake release server and a locally built newer image: a successful upgrade, a forced failure rolled back, and three refusals. **Not tested:** pulling the real published images from GHCR and `main`'s real files (the test used local images), that the pinned socket proxy of the release behaves like the `latest` one used in the test, and the solver steps against a live 3.5 GB pull (they use a fake runner).

## 5. Reference containers for development

`docker-compose.test.yml` (project `castrarium-test`, on the existing `castrarium` network) starts throw-away Jellyfin
(6981), Emby (6982), Seerr (6983), Radarr (6984) and Sonarr (6985), bound to `127.0.0.1`, as references to compare
Castrarium's pages against. Radarr and Sonarr rename and move files:
give them sandbox media, never the real library. It is not part of the product or the release package.

`scripts/rebuild-test-app.sh [FOLDER]` (#260, for developers, not in the package) rebuilds **only the Castrarium app** of the shared test stack from a checkout or worktree, with `CASTRARIUM_HOST_DIR=FOLDER docker compose -p castrarium up -d --build --no-deps castrarium`, so Postgres, Redis and all data keep running. It prints the folder the running app was built from and the folder it is built from now, and says when they differ; refuses a folder without `docker-compose.yml` and a `Dockerfile`; keeps `CASTRARIUM_APPDATA`, the port and similar settings from the running container; has `--dry-run`; and never runs `down` or removes anything. It exists because the shared stack was once rebuilt from the wrong folder. Tested by the developer on a separate Docker daemon and on Windows with `--dry-run`.

## 6. Pull request checks and merging

The rules are in `CONTRIBUTING.md` and `CLAUDE.md` at the top of the repository; this is what the workflows do.

- **Branches.** Work goes on a branch of this repository cut from `dev`, never on `dev` or `main`. `main` accepts only `release/vX.Y.Z` branches made by the release workflow. The `enforce-branch-policy` check fails otherwise.
- **Linked issue.** Every pull request into `dev` must name an issue in its description (for example `Closes #123`), made with the Task form. The `require-linked-issue` check fails otherwise. Documentation pull requests are no exception.
- **Tests.** The `test` check runs `go vet` and `go test` on a pull request into `dev`; it does not run for a pull request into `main` or when only the description was edited. It is also skipped when the change touches only documentation: `docs/`, `THIRD_PARTY_LICENSES/`, `release/`, issue templates, `.github/CODEOWNERS` and the pull request template, top-level `.md` files and `LICENSE`. Anything else counts as code, including the workflows and scripts under `.github/`, so a change to the CI itself runs the tests. `.github/scripts/code-changed.sh` gives the answer; the workflow runs it with `bash`, fails the job unless it prints exactly `true` or `false`, and logs `code changed: true` or `false`, so a script error can no longer make the tests silently not run (this happened before #152).
- **Reviews.** `dev` and `main` require one approval and a code-owner review (`.github/CODEOWNERS` names Fouchger for everything); the administrator may bypass both. `CONTRIBUTING.md` states this; the branch protection itself is a repository setting that this page does not check.
- **After the merge.** `dev-merge` no longer repeats the tests. It builds the images once per merge, except that a docs-only merge re-tags the previous commit's image as `sha-<commit>` and `dev` instead of building (it builds if that image is missing). "Docs-only" is decided by the same `code-changed.sh` rule and the same exact `true`/`false` check, so a script error fails the run instead of skipping the build. So an image from a docs-only merge still carries the `VERSION` (`dev-<commit>`) of the earlier build.
- **Docs.** Code pull requests do not change `docs/`; documentation is its own pull request, written from merged code. When one merges into `dev`, the `docs` workflow checks the links and publishes the wiki (see [ADR 0002](../adr/0002-single-source-documentation.md)); the `wiki-drift` workflow opens an issue when someone edits the generated wiki by hand on github.com.
