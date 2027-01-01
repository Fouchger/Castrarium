# Castrarium fresh-install test pack

Repeat the whole install test in about 20 minutes. Reference app for the login, first-run wizard and user screens is **Seerr**.
Deliberately NOT replicated: Seerr's Radarr/Sonarr integration (wizard step 4, Radarr/Sonarr notification wording). Castrarium builds its own movies and series.
Last full run: 2027-01-02, release 0.0.4 on an Ubuntu 24.04 LXC (<host>). Detailed findings: `NOTES.md`.

## Files
| File | Use |
|---|---|
| `install-checks.sh` | On the host, after `install.sh`: files, 5 containers running, health, image tag, port, anonymous API. Read-only. |
| `recorder.js` | Paste in the browser pane first. Records clicks, screens, request method/path/status/time. |
| `users-sweep.js` | Paste after the recorder on a signed-in owner session. 46 checks U-18..U-32. Creates and deletes two throwaway users. |
| `wizard-checks.js` | Paste after the recorder on `/setup` of a FIRST-RUN install, before any sign-in. 18 read-only checks W-01..W-06 and Z-01 (3 steps and no step 4, Plex/Jellyfin/Emby sign-in screens and form fields, empty Sign In sends nothing). Types and saves nothing. Validated 2027-01-02 on a fresh 0.0.4 install: 18 of 18 pass. It needs a first-run install (after the wizard `/setup` redirects to Discover). |
| `discover-sweep.js` | Paste after the recorder on a signed-in owner session of an initialised install. 39 read-only checks D-/M-/S-/X-/P-: Discover rows, genres, studios, networks, Movies and Series filters/sorts, Upcoming, studio/network/language pages, Trending, detail pages, Request dialog (opened and CANCELLED), header search. Sends no write request (check Z-01). About 70 s. Six checks named `*-DIFF-*` encode Seerr behaviour that 0.0.4 lacks and fail until #403-#407 are fixed. |
| `settings-sweep.js` | Paste after the recorder on a signed-in owner session. 27 read-only checks G-/M-/F-/N-/Y-: admin General, Media Server (Retrieve Servers), Folders type list, Naming tabs and selects, System health and Check now. Opens every pulldown, picks each option and restores it; presses no Save/Reset/Generate/Remove/Sync/Scan. About 45 s (store in `window.__settingsResult`). Five `*-DIFF-*` checks fail until #412 (General pulldowns, label), #360-#362 (Logs/Jobs/Cache) and #363 (sidebar version badge) are fixed. Result 2027-01-02 on 0.0.4: 22 of 27 expected (not re-run after adding Y-DIFF-4). |
| `requests-sweep.js` | Paste after the recorder on a signed-in owner session of a DISPOSABLE test install. 16 checks R-: Requests page frame, movie request dialog, series request dialog (seasons), both cards, two-step Delete. NOT read only: it creates one movie and one series request and deletes both (safety net deletes leftovers); refuses to run if requests already exist. About 45 s (result in `window.__requestsResult`). Three `R-DIFF-*` checks fail until #414 (profile line, Request disabled with no season) and #94 (status wording) are fixed (Quality Profile line, Processing status wording, Request disabled with no season). Result 2027-01-02 on 0.0.4: 13 of 16 pass. |
| `scripts/test/setup/*` | The existing /setup suite (`api-anon.sh`, `ui-step1-2.js`, `ui-step3-plex.js`, README). Run `api-anon.sh` read-only against the new host BEFORE finishing the wizard (it expects the uninitialized first-run state). |

## Run order
1. **Install (host).** `ssh root@<host>`, then `sudo bash -c "$(curl -fsSL https://raw.githubusercontent.com/Fouchger/Castrarium/main/install.sh)"`. Note the version pulled. Then `bash install-checks.sh /root/castrarium http://127.0.0.1:6969`. Expect every line PASS (run 2027-01-02 on 0.0.4 after the wizard: 19 passed, 0 failed; `/setup` still answers 200 when initialised, it is the page shell, the app then redirects to Discover). Known noise: the LXC nesting warning is printed even when Docker works.
2. **Anonymous API (any machine, any time).** `bash scripts/test/setup/api-anon.sh http://<host>:6969` (read-only, 33 checks, exit code = number of failures). Expect `-- 33 checks, 0 failed`. Result 2027-01-02 on the 0.0.4 release install, run AFTER the wizard was finished: 33 of 33 pass. `A-07` (Jellyfin sign-in to a closed port) is an INFO line and returns 403 once setup is finished (it returns a 4xx/5xx JSON error before). `/setup` still loads after setup (A-01 passes); Seerr redirects away, so this is a parity question, not a failure. Run it before the wizard too when testing a first-run build.
3. **First-run wizard (browser, you drive).** Paste `recorder.js` on the tab at `http://<host>:6969/setup`, then walk it. Do not reload.
   - Step 1: title "Welcome to Castrarium", text "Get started by choosing your media server", buttons Jellyfin, Plex, Emby, 3 steps, footer TMDB notice + trademark text.
   - Step 2 (Plex): "Sign In" / "Enter your Plex details" / Login with Plex / Go back. Calls: `POST /api/v1/auth/plex/pin`, `POST /api/v1/auth/plex/pin/<id>/check` (polled), then step 3.
   - Step 3: server dropdown is empty until the Refresh button is pressed; about 6 s later the list loads (`GET /settings/plex/devices/servers`). Choose a server, Save Changes (`POST /settings/plex`, then `/settings/plex/library/sync`), library switches save on toggle (`PUT /settings/plex/library/<n>`), Start Scan / Cancel Scan (`POST /settings/plex/sync`), Finish Setup (`POST /settings/initialize`). Finish is not blocked mid-scan. Result: Discover home with the left menu.
   - Read the log: `JSON.stringify(window.__rec.log)` (the page reload on Finish clears the recorder; the log stays in `sessionStorage.__rec_log`).
   - Compare with the Seerr reference run below.
4. **Discover home.** Note the slowest API call (0.0.4: about 1.8 s for `genreslider/movie`; Seerr about 1 s). Candidate check A-04: home under 3 s.
5. **Users sweep.** On the signed-in owner tab: paste `recorder.js` (if the page was reloaded), then `users-sweep.js`. It takes about 80 seconds, longer than the tool's 45 s limit: if the tool reports a timeout, use the `wait` action until it ends and read the returned JSON. Expect 44 PASS and 2 FAIL (the two `U-DIFF` checks) until the issues are fixed; when they are, the DIFF checks turn PASS.
6. **Discover, Movies, Series, detail, search.** Paste `recorder.js`, then `discover-sweep.js` on the owner tab. Reference: Fouchger's production Seerr (read only; do not request, save or change anything there). Result 2027-01-02 on 0.0.4: 32 of 39 pass, 6 fail as expected (`D-DIFF-1` #403, `X-DIFF-01` #404, `X-DIFF-02` #405, `P-DIFF-08a/b` #407, `P-DIFF-06` #406); the 7th failure seen in the first run was a script bug (panel close) that is fixed.
7. **Settings.** Paste `recorder.js`, then `settings-sweep.js`. Reference: Fouchger walked production Seerr Settings (read only). Decisions: Notifications offers the same ten services as Seerr (#123); Services (Radarr/Sonarr) is never built. New issue #412 (General pulldowns).
7. **Clean up.** The sweep deletes its users and restores Settings. Confirm the Users list shows only the owner and `Settings > General` shows Application Title "Castrarium" with all three sign-in switches on.

## Seerr reference run (for the wizard, 2027-01-02, take 2)
Step 1 to 2 (Configure Plex) to Sign In; Login with Plex (plex.tv pin polled about every 1.2 s from the browser) then `POST /auth/plex`; step 3 Plex Settings: Refresh button loads servers in about 5.7 s, Save Changes saves and auto-syncs libraries, library switches `PUT` on toggle, Start Scan polls every 2 s; Continue goes to step 4 (skipped in Castrarium); Finish Setup `POST /settings/initialize` + `POST /settings/main`, landing on Discover. Seerr's Users tests: see the notes section "Seerr user screens" and "Seerr save / create / delete sweep".

## Issue numbers (logged by the Project Manager, parent #388 under #134)
#389 request limits (may duplicate #357/#121), #390 Notifications tab, #391 Password tab, #392 Import Plex Users dialog/Sync, #393 Create Local User dialog, #394 blank Display Name (Seerr does the same: email shown; parity, suggest close), #395 tab title ignores Application Title (Seerr updates it: confirmed gap). Item 6 (empty search) is "keep, no issue". Item 8's missing tabs are #350-#363 and #389.

## Known differences (issues handed to the Project Manager 2027-01-02)
1. Request limits missing (user General tab and admin global limits). 2. Notifications tab differs (10 types, Telegram, Discord field, client validation, token not required). 3. Password tab keeps Save enabled with messages. 4. Import Plex Users dialog lacks the Sync sentence. 5. Create dialog button order and unnamed inputs. 6. Empty search shows "No results." (Castrarium better). 7. Blank Display Name shows the email in the list (Seerr fallback unchecked). 8. Admin General page lacks global limits and other tabs; tab title ignores Application Title.
When an issue is fixed, update the matching expectation in `users-sweep.js` (for 3, 4, 5 update the text checks; the script currently encodes today's Castrarium behaviour for those and Seerr's for 1 and 8).

## Discover round, issue numbers (logged by the Project Manager, 2027-01-02)
#403 Discover lacks Recent Requests / Your Watchlist rows, #404 Filters panel stays open with the Movies fields, #405 Series loads 54/68 vs Seerr 60/80, #406 header search does nothing (overlaps #75), #407 tab titles on studio/network/language pages are generic. Not logged: browser date picker vs Seerr's text date, no Blocklist/Issues nav, series "Available" vs "Partially Available" (library state), IMDb credit line.

## Jellyfin and Emby wizards (walked by hand 2027-01-02, see NOTES.md)
Not scripted: they need a real Jellyfin/Emby server. Setup: finish the test server's own first-run (user, language), make an ADMIN user (a non-admin Jellyfin user is refused by design: "You must use an admin account to sign in.", Fouchger decided to keep it), then fill the form. Step 3 shows Libraries, scan and Settings; the last button (Finish Setup / Continue) stays disabled until at least one library is switched on (add an empty library to the server first). Both apps resume at step 3 after a reload; reset to change server type.

## Not covered yet (next run)
Local sign-in as a non-owner (ends the owner's Plex session: do it in a private window). Also not covered: a real Plex import, editing the owner, Telegram/Pushover saves, Settings > Media Server/Folders/Naming, the re-run of `install.sh` on an existing install (I-05), the upgrade path (postponed to v0.0.5 by Fouchger).

## Rules for the tester
Never read or type the owner's Plex password, cookies or tokens; the owner signs in. Use only made-up test users and passwords on a test host. Castrarium never connects to Radarr, Sonarr or Seerr. Live Radarr/Sonarr are view-only.
