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
| `scripts/test/setup/*` | The existing /setup suite (`api-anon.sh`, `ui-step1-2.js`, `ui-step3-plex.js`, README). Run `api-anon.sh` read-only against the new host BEFORE finishing the wizard (it expects the uninitialized first-run state). |

## Run order
1. **Install (host).** `ssh root@<host>`, then `sudo bash -c "$(curl -fsSL https://raw.githubusercontent.com/Fouchger/Castrarium/main/install.sh)"`. Note the version pulled. Then `bash install-checks.sh /root/castrarium http://127.0.0.1:6969`. Expect every line PASS. Known noise: the LXC nesting warning is printed even when Docker works.
2. **Anonymous API (any machine, any time).** `bash scripts/test/setup/api-anon.sh http://<host>:6969` (read-only, 33 checks, exit code = number of failures). Expect `-- 33 checks, 0 failed`. Result 2027-01-02 on the 0.0.4 release install, run AFTER the wizard was finished: 33 of 33 pass. `A-07` (Jellyfin sign-in to a closed port) is an INFO line and returns 403 once setup is finished (it returns a 4xx/5xx JSON error before). `/setup` still loads after setup (A-01 passes); Seerr redirects away, so this is a parity question, not a failure. Run it before the wizard too when testing a first-run build.
3. **First-run wizard (browser, you drive).** Paste `recorder.js` on the tab at `http://<host>:6969/setup`, then walk it. Do not reload.
   - Step 1: title "Welcome to Castrarium", text "Get started by choosing your media server", buttons Jellyfin, Plex, Emby, 3 steps, footer TMDB notice + trademark text.
   - Step 2 (Plex): "Sign In" / "Enter your Plex details" / Login with Plex / Go back. Calls: `POST /api/v1/auth/plex/pin`, `POST /api/v1/auth/plex/pin/<id>/check` (polled), then step 3.
   - Step 3: server dropdown is empty until the Refresh button is pressed; about 6 s later the list loads (`GET /settings/plex/devices/servers`). Choose a server, Save Changes (`POST /settings/plex`, then `/settings/plex/library/sync`), library switches save on toggle (`PUT /settings/plex/library/<n>`), Start Scan / Cancel Scan (`POST /settings/plex/sync`), Finish Setup (`POST /settings/initialize`). Finish is not blocked mid-scan. Result: Discover home with the left menu.
   - Read the log: `JSON.stringify(window.__rec.log)` (the page reload on Finish clears the recorder; the log stays in `sessionStorage.__rec_log`).
   - Compare with the Seerr reference run below.
4. **Discover home.** Note the slowest API call (0.0.4: about 1.8 s for `genreslider/movie`; Seerr about 1 s). Candidate check A-04: home under 3 s.
5. **Users sweep.** On the signed-in owner tab: paste `recorder.js` (if the page was reloaded), then `users-sweep.js`. It takes about 80 seconds, longer than the tool's 45 s limit: if the tool reports a timeout, use the `wait` action until it ends and read the returned JSON. Expect 44 PASS and 2 FAIL (the two `U-DIFF` checks) until the issues are fixed; when they are, the DIFF checks turn PASS.
6. **Clean up.** The sweep deletes its users and restores Settings. Confirm the Users list shows only the owner and `Settings > General` shows Application Title "Castrarium" with all three sign-in switches on.

## Seerr reference run (for the wizard, 2027-01-02, take 2)
Step 1 to 2 (Configure Plex) to Sign In; Login with Plex (plex.tv pin polled about every 1.2 s from the browser) then `POST /auth/plex`; step 3 Plex Settings: Refresh button loads servers in about 5.7 s, Save Changes saves and auto-syncs libraries, library switches `PUT` on toggle, Start Scan polls every 2 s; Continue goes to step 4 (skipped in Castrarium); Finish Setup `POST /settings/initialize` + `POST /settings/main`, landing on Discover. Seerr's Users tests: see the notes section "Seerr user screens" and "Seerr save / create / delete sweep".

## Issue numbers (logged by the Project Manager, parent #388 under #134)
#389 request limits (may duplicate #357/#121), #390 Notifications tab, #391 Password tab, #392 Import Plex Users dialog/Sync, #393 Create Local User dialog, #394 blank Display Name (Seerr does the same: email shown; parity, suggest close), #395 tab title ignores Application Title (Seerr updates it: confirmed gap). Item 6 (empty search) is "keep, no issue". Item 8's missing tabs are #350-#363 and #389.

## Known differences (issues handed to the Project Manager 2027-01-02)
1. Request limits missing (user General tab and admin global limits). 2. Notifications tab differs (10 types, Telegram, Discord field, client validation, token not required). 3. Password tab keeps Save enabled with messages. 4. Import Plex Users dialog lacks the Sync sentence. 5. Create dialog button order and unnamed inputs. 6. Empty search shows "No results." (Castrarium better). 7. Blank Display Name shows the email in the list (Seerr fallback unchecked). 8. Admin General page lacks global limits and other tabs; tab title ignores Application Title.
When an issue is fixed, update the matching expectation in `users-sweep.js` (for 3, 4, 5 update the text checks; the script currently encodes today's Castrarium behaviour for those and Seerr's for 1 and 8).

## Not covered yet (next run)
ON HOLD by Fouchger (2027-01-02): the Jellyfin and Emby wizards and local sign-in as a non-owner (ends the owner's Plex session: do it in a private window). Also not covered: a real Plex import, editing the owner, Telegram/Pushover saves, Settings > Media Server/Folders/Naming, the re-run of `install.sh` on an existing install (I-05), the upgrade path (postponed to v0.0.5 by Fouchger).

## Rules for the tester
Never read or type the owner's Plex password, cookies or tokens; the owner signs in. Use only made-up test users and passwords on a test host. Castrarium never connects to Radarr, Sonarr or Seerr. Live Radarr/Sonarr are view-only.
