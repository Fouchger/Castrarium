# Fresh install test: notes for repeatable scripts

Tester observes; Fouchger drives. Target: Ubuntu 24.04 LXC `castrarium` (<host>), root, Docker 29.10.2, Compose 5.8.1.
Each block ends with a candidate check for a script (I = install shell script, A = anonymous API/curl, U = UI JS in the browser pane).

## Scope and reference (from Fouchger)
- Reference app for the login, first-run wizard and user screens is **Seerr**: test for parity with it there.
- Deliberately NOT replicated: Seerr's Radarr/Sonarr integration, because Castrarium builds its own movies and series. A missing Radarr/Sonarr step or setting is correct, not a gap.
- Earlier note: a custom port being overwritten by the SSL toggle (old check S2-13) is Seerr behaviour too, so it is not a defect.

## 1. Install (`install.sh` from main)

Command: `sudo bash -c "$(curl -fsSL https://raw.githubusercontent.com/Fouchger/Castrarium/main/install.sh)"`

Observed:
- Detects LXC; prints nesting=1/keyctl=1 warning even though Docker already works (noise, not a failure).
- Docker and the Compose plugin already present: "ok" lines.
- Pulled 5 images: castrarium:0.0.4, castrarium-solver:0.0.4, postgres:19-alpine, redis:8-alpine, docker-socket-proxy (digest).
- Installer says "Pulling the latest images" and `.env` has image tag `latest`, but the image pulled is `0.0.4` (latest resolves to 0.0.4).
- Containers: castrarium-redis, castrarium-socket-proxy, castrarium-postgres (Healthy), castrarium-solver, castrarium (Started). Waited for healthy, then "Castrarium is running" and "Locksmith is running".
- Install folder /root/castrarium: `.env` (dotfile), appdata, data, docker-compose.yml, scripts/, upgrade.sh.
- Warns to finish the Setup wizard before the port is reachable from untrusted networks.

Candidate checks:
- I-01 exit code 0; I-02 all 5 containers running and the app and postgres healthy (`docker compose ps`).
- I-03 files exist: docker-compose.yml, .env, upgrade.sh (executable), scripts/setup-shared-drive.sh.
- I-04 image tags are the expected release (no `dev`), app `/api` version matches.
- I-05 re-running the installer on an existing install is safe (idempotent, keeps .env and data). NOT YET TESTED.
- I-06 app port 6969 answers from another machine.

## 2. First run: /setup (http://<host>:6969/setup)

Observed:
- Step 1 of 3 shown: Choose Server Type, Sign In, Configure Media Server. No step 4.
- Options: Configure Jellyfin, Configure Plex, Configure Emby.
- TMDB notice and trademark disclaimer in footer; no errors on the page.

Candidate checks:
- U-01 three steps with those names, no "Configure Services".
- U-02 three server-type buttons.
- U-03 footer has TMDB notice and disclaimer.
- A-01 DONE 2027-01-02: `scripts/test/setup/api-anon.sh http://<host>:6969` against the 0.0.4 release install after setup: 33 checks, 0 failed. Anonymous requests to settings, sync, initialize and library endpoints are all refused; assets and four security headers present; malformed JSON gets 400. Open question: `/setup` still serves after setup (Seerr redirects); not a defect of the suite.

## 3. Side by side with Seerr (http://127.0.0.1:6983/setup, test Seerr, fresh)

Step 1 comparison:
- Seerr: 4 steps (Choose Server Type, Sign In, Configure Media Server, **Configure Services**); "Welcome to Seerr / Get started by choosing your media server"; same three buttons Jellyfin, Plex, Emby in that order. Desktop layout shows the steps in one row with a movie backdrop.
- Castrarium: same 3 steps minus Configure Services (expected, Radarr/Sonarr integration not replicated); same heading pattern and the same three buttons in the same order.
- Candidate check U-04: wording "Get started by choosing your media server" and button labels equal to Seerr's.
- Seerr page has no TMDB footer text in the page text (Castrarium adds it; fine).

### Seerr step 3 Plex Settings (seen before the reset; recorder started 17:31)
- Screen: intro text, Server dropdown ("Press the button to load available servers") + refresh button, Hostname* (prefix http://), Port* (32400 default), Use SSL, Web App URL (Advanced), Save Changes; Plex Libraries with Sync Libraries; Manual Library Scan ("Not running", Start Scan); Continue.
- Background calls while idle on that screen: `GET /api/v1/settings/plex/sync` about every 10 s, plus `/api/v1/status`, `/status/appdata`, `/settings/public`, `/settings/plex`. The server list is NOT fetched until the button is pressed (Castrarium fetches it automatically).
- Candidate checks: U-05 Seerr-style field set on step 3 (hostname, port, SSL, web app URL); A-02 list the API calls the wizard makes and compare with Castrarium's.

**Fouchger's decision: take 2 below is the reference run ("a perfect start, that is what we need"). Step 4 is skipped by design because Castrarium does not use external Radarr or Sonarr. Castrarium's first run is judged against steps 1 to 3 and the landing page of this run.**

### Seerr first-run walkthrough, take 2 (recorded 17:39:40 to 17:41:50, Plex, fresh Seerr)
1. 17:39:56 Step 1 -> click "Configure Plex" -> step 2 "Sign In": "Enter your Plex details", button "Login with [Plex logo]", "Go back".
2. Click Login with -> `POST plex.tv/api/v2/pins?strong=true` (201) -> poll `GET plex.tv/api/v2/pins/<id>` about every 1.2 s -> `POST /api/v1/auth/plex` 200 (1.5 s) -> `GET /auth/me` 200 -> step 3. (The Login button was clicked twice, so a second pin was created and polled four more times after sign-in; harmless but visible.)
3. Step 3 "Plex Settings": server dropdown empty ("Press the button to load available servers"); refresh button -> "Retrieving servers..." -> `GET /settings/plex/devices/servers` 200, 5.7 s -> list: Manual configuration + plex01 entries (local secure, local IP, remote secure, remote IP; unreachable ones carry "(timeout of 5000ms exceeded)" and stay selectable).
4. Pick a server (fills hostname, https prefix) -> "Save Changes" -> `POST /settings/plex` 200 (0.1 s) -> `POST /settings/plex/library/sync` (automatic) -> `GET /settings/plex`.
5. Library switches save on toggle: `PUT /settings/plex/library/<n>` 200, one per switch (one took 0.8 s).
6. "Start Scan" -> `POST /settings/plex/sync`; pressed twice (second press at 17:41:14).
7. "Continue" (17:41:44) -> step 4 "Configure Services": loads `/settings/radarr`, `/settings/sonarr`, `/overrideRule`, `/genres/movie`, `/languages`. Page has "Radarr Settings" (Add Radarr Server) and "Sonarr Settings" (Add Sonarr Server); nothing needs to be added to finish.
8. "Finish Setup" (17:41:47) -> `POST /settings/initialize` 200 (36 ms) -> `POST /settings/main` 200 -> lands on `/` "Discover - Seerr", about 35 calls in 2 s (discover movies/tv/trending/watchlist, genre sliders, request and issue counts, per-title lookups), slowest about 1 s.
9. Discover home sections, in order: Recently Added, Your Watchlist, Trending, Popular Movies, Movie Genres, Upcoming Movies, Studios, Popular Series, Series Genres, Upcoming Series, Networks.
- Seerr's wizard lets you Continue and Finish with no scan finished and no services added.

Candidate checks from take 2 (to compare against Castrarium):
- U-11 Finish lands on the signed-in home page with no extra step; compare Castrarium's landing page after Finish Setup.
- U-12 Finish is not blocked when a scan is mid-run or services are absent (Castrarium has no step 4; check Continue/Finish rules on step 3 only).
- A-03 `POST /settings/initialize` then home: Castrarium's initialize was earlier found to accept an incomplete setup (#311, closed not planned); Seerr's also takes no body checks from the wizard, so likely parity.

### Castrarium first-run walkthrough (recorded 17:45:16 to 17:45:52, Plex, fresh 0.0.4 install) vs Seerr take 2
| Step | Seerr (reference) | Castrarium |
|---|---|---|
| 1 to 2 | Configure Plex -> Sign In ("Enter your Plex details", Login with, Go back) | Same screen and wording |
| Sign-in calls | browser calls plex.tv direct: `POST /api/v2/pins`, polls pin, then `POST /api/v1/auth/plex` + `GET /auth/me` | server-side: `POST /api/v1/auth/plex/pin` (0.7 s), then `POST /api/v1/auth/plex/pin/<id>/check` x3 (0.6 to 1.3 s), then `GET /settings/plex`; browser never calls plex.tv |
| Step 3 text | "Seerr scans your Plex libraries..." | Same text with "Castrarium"; extra heading "Configure Media Server" |
| Server list | refresh button, 5.7 s, 5 entries | refresh button ("Refresh"), 5.7 s, same list (`GET /settings/plex/devices/servers`) |
| Pick server, Save | `POST /settings/plex` 0.1 s, then `/library/sync`, then `GET /settings/plex` | `POST /settings/plex` 0.7 s, then `/library/sync` (no re-GET) |
| Library switches | `PUT /settings/plex/library/<n>` per toggle | Same, 21 ms, switches named Movies and TV Shows |
| Start Scan | `POST /settings/plex/sync` | Same |
| Finish | Continue -> step 4 -> Finish Setup (`POST /settings/initialize` + `/settings/main`) | "Finish Setup" directly on step 3 (`POST /settings/initialize` only, 22 ms); step 4 absent by design |
| Landing | Discover (Recently Added, Trending, Popular Movies/Series, genres, studios, networks...) | Discover with a left nav: Discover, Requests, Series, Movies, Music (each with Library Import), Calendar, Activity, Wanted, Indexers, Downloaders, Subtitles, Automation, Users, Settings (Media Server, Folders, Naming, System, Solver) |

Observations:
- Wizard flow, wording and the server-list behaviour match Seerr; the earlier difference "Castrarium loads the server list automatically" did NOT occur: both need the refresh button (U-06 closed, parity).
- Finish Setup was clicked 8 s into a running scan and was not blocked (same as Seerr).
- Recorder was lost on Finish (full page load of `/`).
- Discover home on Castrarium: about 19 API calls; slowest `genreslider/movie` 1.8 s, `genreslider/tv` 1.7 s, `request/count` 1.3 s, `tv?page=1` 1.3 s; `GET /system/update` 1.1 s on the home page. Seerr's slowest on its home was about 1.0 s. Both depend on TMDB; Castrarium is somewhat slower. Candidate performance check A-04 (Discover home under 3 s).
- Tab title is "Discover · Castrarium" (Seerr: "Discover - Seerr").

Candidate checks from this run:
- U-13 step 2 to 3 without leaving the wizard; U-14 Finish Setup enabled on step 3; U-15 after Finish the URL is `/` and the title starts with "Discover".
- A-05 sign-in proxy: `POST /auth/plex/pin` returns a pin; `/pin/<id>/check` returns 200 while pending (content unchecked; check what it returns when pending vs done).
- I-07 after Finish, `GET /api/v1/settings/public` reports initialized.

### Seerr user screens (recorded 17:48:30 to 17:51:14; no emails or passwords recorded here)
Routes and what each screen shows:
1. `/users` "User List": buttons Create Local User, Import Plex Users; columns User, Requests, Type, Role, Joined; per-row Edit and Delete; "Showing 1 to N of N results"; results per page 5/10/25/50/100; Previous/Next. "Bulk Edit" appears once there are 2 or more users.
2. Click a user name -> `/users/1` profile: name (email), "Joined <date> | User ID: 1", Edit Settings; stats Total Requests, Movie Requests (Unlimited), Series Requests (Unlimited); Plex Watchlist. Calls: `/user/1`, `/user/1/quota`, `/user/1/requests`, `/user/1/watchlist`, `/request/count`. Two Seerr quirks: `GET /user/undefined/watchlist` 400 and `GET /user/1/watch_data` 404 on the way in (upstream warts, Castrarium need not copy them).
3. Edit Settings -> `/profile/settings` with tabs: View Profile, General, Password, Linked Accounts, Notifications, Permissions.
   - General: Account Type (Plex User), Role (Owner), Display Name, Email, Display Language (about 35 languages, default English), Discover Region, and more below.
   - Password (`/profile/settings/password`): "This password is used for signing in with the Seerr local login form. It is separate from your media server password. Your account currently does not have a password set..." New Password, Confirm Password, Save Changes.
   - Linked Accounts: "These external accounts are linked to your Seerr account." Plex <name>.
   - Notifications: opens on Pushbullet (`/notifications/pushbullet`); sub-tabs Discord, Pushbullet, Pushover. Pushbullet: Access Token*, Notification Types (Request Pending Approval, Request Automatically Approved, Request Processing Failed "...added to Radarr or Sonarr", Issue Reported ...) as checkboxes. Discord: "The server owner has not enabled Discord notifications." User IDs with Add User ID and Save Changes (`POST /user/1/settings/notifications` 200).
   - Permissions: Admin, Manage Users, Manage Requests, Advanced Requests, View Requests ... each with a description.
4. `/users` Edit button -> `/users/1/settings` (same tabs as the profile settings, under the users path).
5. Create Local User (dialog): Username, Email, Password (with show/hide button), validation "Password is too short; should be a minimum of 8 characters"; Create -> `POST /user` 201 -> list refreshes; the new row is Type "Local User", Role "User".
6. `/settings` (admin): tabs General, Users, Plex, Services, Network, Metadata Providers, Notifications, Logs, Jobs & Cache, About. General: API Key, Application Title, Application URL, Enable Image Caching (Experimental), Display Language... `/settings/users`: Login Methods: Enable Local Sign-In, Enable Plex Sign-In, Enable New Plex Sign-In; Global Movie Request Limit (Unlimited, 1 to 47+) and more; Save Changes -> `POST /settings/main` 200.

Candidate checks for Castrarium (after its Users page is walked):
- U-16 user list columns and actions match (Castrarium adds or drops none without a decision).
- U-17 create local user: validation message for short passwords, 201, row appears with Local User/User.
- U-18 profile page: name, joined date, User ID, request quota lines, Edit Settings.
- U-19 settings tabs present: General, Password, Linked Accounts, Notifications, Permissions.
- U-20 Users settings: the three Login Methods switches.
- A-06 `POST /user` with a short password is refused with a message; `POST /user` without auth is 401/403.

### Seerr user screens: full option sweep by the Tester (Seerr Stable 3.5.2, 17:52 onwards; nothing saved, nothing deleted)
User List (`/users`):
- Controls: Create Local User, Import Plex Users, search box ("Search..."), sort field select (Username, Requests, Type, Role, Joined), "Toggle sort direction" button (tooltip "Click again to sort ascending/descending"), column headers sortable ("Sort by username / number of requests / account type / user role / join date"), per-page 5/10/25/50/100, Previous/Next, select-all checkbox, Bulk Edit.
- Sort works for all five fields; URL becomes `/users?page=1`. Search filters as you type ("afou" shows only Afouche). A search with no match shows an empty table with NO "no results" message.
- Row checkboxes: the owner row has none; other users do. Bulk Edit is disabled until a row is ticked; it opens "Edit User Permissions" with 27 switches and Save Changes / Cancel. Turning Admin on disables the other 26 switches (21 show as ticked); turning it off restores the previous state. Cancel closes it.
- Delete: owner's Delete button is disabled. For another user the dialog reads "Delete User <name>: Are you sure you want to delete this user? All of their request data will be permanently removed." with Delete / Cancel (cancelled, nothing deleted).
- Import Plex Users: "There are no Plex users to import. You can still click Sync to refresh existing Plex users, such as updated email or username details." with Import / Cancel.
- Create Local User dialog: Username*, Email Address*, "Automatically Generate Password" (switch, disabled with the message "Configure an application URL and enable email notifications to allow automatic password generation."), Password* (with show/hide button), Create / Cancel. Validation: empty submit -> "You must provide an username", "email is a required field"; invalid email + short password -> "Email required" (odd wording for an invalid address) and "Password is too short; should be a minimum of 8 characters"; no request is sent until valid. Create button is never disabled.
User page and settings (`/users/<id>`, `/users/<id>/settings/...`):
- Profile: name (email), Joined date, User ID, Edit Settings, Total Requests (links to `/users/<id>/requests?filter=all`), Movie/Series Requests quota text.
- Tabs: General, Password, Linked Accounts, Notifications, Permissions (on a narrow screen they become a "Select a Tab" dropdown).
- General: Display Name, Email, Display Language (38), Discover Region, Discover Language, Streaming Region, Movie Request Limit and Series Request Limit (override switch + 101-value selects, disabled until the switch is on), Account Type and Role shown as text, Save Changes. An invalid or empty email sends no request on Save.
- Password: New Password and Confirm Password (show/hide each). Save Changes stays DISABLED while empty or mismatched; no message shown, no request sent. A user without a password sees an extra line "Your account currently does not have a password set. Configure a password below to enable sign-in as a local user using your email address."
- Linked Accounts: "You do not have any external accounts linked to your account." for a local user; Plex name for a Plex user; no buttons.
- Notifications: sub-tabs Discord (User IDs with Add User ID, shows "The server owner has not enabled Discord notifications."), Pushbullet (Access Token*, types Request Approved / Declined / Available), Pushover (Application API Token*, User or Group Key, Notification Sound, same three types). Non-owner users see only the three "your requests" types; the owner also sees the admin types (Pending Approval, Automatically Approved, Processing Failed, Issue Reported...).
- Permissions: 27 switches for a user (Admin, Manage Users, Manage Requests, Advanced Requests, View Requests, View Recently Added, View Plex Watchlists, Request / Movies / Series, Auto-Approve x3, Auto-Request x3, Request 4K x3, Auto-Approve 4K x3, Manage Issues, Report Issues, View Issues, Manage Blocklist, View blocklisted media). A new local user starts with only Request, Request Movies, Request Series ticked.
Admin Settings > Users (`/settings/users`): Enable Local Sign-In, Enable Plex Sign-In, Enable New Plex Sign-In (all on by default); Global Movie and Series Request Limit (limit + period selects, default Unlimited / 7 days); the same 27 permission switches as the DEFAULT permissions for new users; Save Changes.
Other observations: two console errors "An unknown error occurred when fetching the script." on loading `/users` (service worker); the nav also has Blocklist and Issues links.

Candidate checks for Castrarium's Users screens (from the sweep):
- U-21 list controls: search, sort field (5), direction toggle, page size (5/10/25/50/100), paging.
- U-22 Bulk Edit disabled until a row is ticked; owner has no tick box and no enabled Delete.
- U-23 Delete dialog wording and Cancel leaves the user.
- U-24 Create dialog: required-field messages, password minimum 8, no request sent while invalid; decide whether "Email required" for a malformed address is parity or a fix.
- U-25 Password tab: Save disabled while empty/mismatch.
- U-26 27 permission switches with the same names and descriptions; Admin disables the rest; new users get only the three request permissions.
- U-27 Admin Users settings: 3 login switches, global limits, default permissions.
- N/A for Castrarium: Radarr/Sonarr wording in the admin notification types.
#### Seerr save / create / delete sweep (approved by Fouchger; test user Afouche plus two throwaway users, all reverted or deleted)
| Action | Seerr result |
|---|---|
| Create valid local user | `POST /user` 201, toast "User created successfully!", dialog closes, row appears (Local User / User) |
| Duplicate email (same case or different case) | 409, toast "The provided email address is already in use by another user.", dialog stays open |
| Duplicate username, different email | ACCEPTED (201): two users can share a username |
| General: change Display Name, Save | `POST /user/<id>/settings/main` 200; persisted after switching tabs; reverted the same way |
| Movie Request Limit override (switch, then value 5) | 200; profile then shows "Movie Requests (past 7 days) 5 of 5 remaining"; switch off restores Unlimited |
| Permissions: tick View Requests, Save | `POST /user/<id>/settings/permissions` 200, toast "Permissions saved successfully!", persisted |
| Notifications, Pushbullet Save with empty token and no types | 200 (saved; token is not enforced when no type is ticked) |
| Discord User ID: letters | no request sent (client validation); digits (18) -> 200, persisted; there is no remove button: clear the field and Save removes it |
| Password: 7 characters | Save disabled; 8 or more and matching -> `POST /user/<id>/settings/password` 204, fields clear |
| Bulk Edit (header checkbox selects all non-owner rows; owner never selectable) | `PUT /user` 200, permission persisted on the user |
| Admin Settings > Users: toggle New Plex Sign-In, global movie limit 5, Save | `POST /settings/main` 200, persisted, restored afterwards |
| Delete (dialog Delete) | `DELETE /user/<id>` 200, row removed, other users untouched |
Not tested: signing in as a local user (would end the owner's Plex session), Import with real Plex friends (none exist), editing or deleting the owner, Email/Telegram/Web Push notification agents (not enabled on this Seerr).
New candidate checks: U-28 duplicate email refused with that wording; U-29 duplicate username decision (Seerr allows it; decide parity); U-30 save + persist + revert round-trip for General, Permissions, Limits; U-31 password length boundary 7 vs 8; A-07 `DELETE /user/<id>` removes only that user; A-08 `PUT /user` bulk permissions.

### Castrarium Users sweep (0.0.4 fresh install, <host>; same cases as Seerr; two throwaway users created then deleted, owner untouched)
MATCHES Seerr:
- User List controls (search, 5 sort fields, direction toggle, page size 5-100, Previous/Next), columns, Edit/Delete per row, owner Delete disabled, owner has no tick box, Bulk Edit disabled until a row is ticked, header checkbox selects all non-owner rows.
- Bulk Edit dialog: 27 switches, Admin on disables 26, Cancel/Save; `PUT /user` 200 and the permission persisted.
- Delete dialog wording identical; `DELETE /user/<id>` 200 removes only that user.
- Create Local User: same fields, same disabled "Automatically Generate Password" message, same messages ("You must provide an username", "email is a required field", "Email required" for a malformed address, "Password is too short; should be a minimum of 8 characters"), nothing sent while invalid, 201 on success with "User created successfully!", duplicate email (any case) 409 "The provided email address is already in use by another user.", duplicate username with a new email ACCEPTED (same as Seerr).
- Profile page, tabs (General, Password, Linked Accounts, Notifications, Permissions), Linked Accounts text, 27 permission switches with the same names and descriptions, new local user starts with only the three request permissions, save/persist/revert works for General, Permissions, Notifications, Password.
DIFFERENCES to decide on (Castrarium vs Seerr):
1. Import Plex Users dialog: Castrarium "There are no Plex users to import." only; Seerr adds "You can still click Sync to refresh existing Plex users, such as updated email or username details."
2. Create dialog button order: Castrarium Cancel, Create; Seerr Create, Cancel (Castrarium also shows a close icon). Inputs have no name attributes (ids only).
3. Empty search: Castrarium shows "No results."; Seerr shows an empty table. (Castrarium better.)
4. General tab: Castrarium has NO Movie/Series Request Limit override; Seerr has both. Label "Original Language" (Castrarium) vs "Discover Language" (Seerr); Castrarium has a bad-email message "Valid email required" (Seerr showed none). Region lists 140 (Seerr similar).
5. Password tab: Castrarium keeps Save enabled and shows messages on click ("You must confirm the new password", "Passwords must match"); a 7 character password is refused with no request; Seerr disables Save. Success: Castrarium `POST .../password` 200 with toast "Password saved successfully!" (Seerr 204, no toast seen).
6. Notifications: Castrarium adds a Telegram tab and the banner "Notification delivery is not available yet. Details saved here are stored for when it is."; every agent lists 10 notification types to a normal user (Seerr shows 3). Discord is one comma-separated "Discord User ID" field (Seerr: Add User ID list). Discord letters: Castrarium sends it and the server refuses it (400, toast "invalid Discord user ID"); Seerr blocks on the client. Pushbullet token has no required asterisk; saving with no token, or a type ticked and no token, succeeds (200) in Castrarium.
7. Blanking Display Name on a local user makes the user list show the email instead of the username. Not tested on Seerr; check what Seerr falls back to.
8. Admin Settings: Castrarium `#/settings` is now a real "General" page (0.0.4) that merges Seerr's General and Users tabs: Application Title, Application URL, Enable Local/Plex/New Plex Sign-In, Display Language, Discover Region, Streaming Region, Original Language, Default Permissions, Generate a Key. Round trip worked (`POST /settings/main` 200, toast "General settings saved successfully!", persisted, restored). Missing vs Seerr: Global Movie/Series Request Limit, image caching, and separate Users/Plex/Services/Network/Metadata/Notifications/Logs/Jobs/About tabs (later phases).
9. The page/tab title did not follow the changed Application Title (stayed "General · Castrarium"); check Seerr.
Not tested in Castrarium: local sign-in, real Plex import, editing/deleting the owner, Telegram/Pushover saves.

## Recorder (how the walk-throughs are captured)
A passive JS recorder is injected in the pane tab: clicks, keys, changed fields (names, never values), screen text changes, request method/path/status/time, JS errors. Log lives in `window.__rec.log` and `sessionStorage.__rec_log`; re-inject after a full reload or a reset.

## Open items
- (add findings here as they appear)

## Jellyfin wizard (2027-01-02; Castrarium 0.0.4 on the LXC vs Seerr 3.5.2 reset to first run; Jellyfin 12.4.0 test server, no media)
Setup: the test Jellyfin had to be configured first (Startup API: language, admin user, remote access, complete), plus a passwordless user `wizblank`. The wizard sign-in form is identical in both apps: Jellyfin URL, Port, Use SSL, URL Base, Email Address, Username, Password, Sign In, Go back.
| Check | Seerr | Castrarium |
|---|---|---|
| Unreachable server (wrong address, LXC could not reach a PC-only address) | not run | `POST /auth/jellyfin` 502 after 5.1 s, message "Unable to connect to Jellyfin server." |
| Sign in with a NON-admin user, empty password | accepted (first Jellyfin sign-in becomes the owner) | refused: 403, "You must use an admin account to sign in." (DIFFERENCE to decide) |
| Sign in with an admin user, empty password | accepted, `POST /auth/jellyfin` 200 0.5 s | accepted, 200 0.1 s, then `GET /settings/jellyfin`, `/sync`, `POST /library/sync` |
| Step 3 content | Libraries + Manual Library Scan + Settings (API key, External URL, Forgot Password URL) + Continue | Jellyfin Libraries + Manual Library Scan + Jellyfin Settings (Hostname, Port, Use SSL, URL Base) + Finish Setup. No API key / External URL / Forgot Password URL (tracked by #112) |
| Server with no libraries, Start Scan | "0 of 0", "Libraries Remaining: 0", Cancel Scan | finished at once, shows "Not running" again |
| Continue / Finish with no library enabled | Continue disabled | not checked (Finish Setup not pressed) |
Candidate checks: J-01 unreachable address message; J-02 non-admin refused vs accepted (decide parity); J-03 step 3 fields; J-04 empty-library scan.
Not done: Emby wizard (no reachable Emby yet), real libraries, Finish Setup.
Resume (J-05): after a page reload in the middle of the wizard, both apps come back at step 3 for the server type already chosen (Jellyfin); the type cannot be switched without a reset. Same in Seerr and Castrarium (parity).
Emby server http://<host>:8096 (Emby 4.10.3.0) was configured through its Startup API (user `emby`, no password, admin). Emby wizard waits for a reset of both apps.

## Emby wizard (Castrarium 0.0.4 on the LXC vs Seerr 3.5.2, both reset; Emby 4.10.3.0 test server, passwordless admin `emby`, no media)
- Step 2: same form as Jellyfin in both apps ("Enter your Emby details": Emby URL, Port, Use SSL, URL Base, Email Address, Username, Password).
- Admin with empty password: accepted by both; both land on step 3.
- Step 3 Castrarium: Emby Libraries, Manual Library Scan, Emby Settings (Hostname, Port, Use SSL, URL Base), Save Changes, Finish Setup. Seerr: Libraries, scan, Settings (API key, External URL, Forgot Password URL), Continue disabled until a library is enabled; Seerr's Emby step 3 text still says "Jellyfin API key" (Seerr wording slip, not ours).
- Empty server, Start Scan: both finish at once (no libraries). Finish Setup / Continue not pressed.
- Not tested: non-admin Emby user, wrong address/password messages, real libraries. Candidate checks: E-01..E-03 same as J-01..J-03.

Decision (Fouchger, 2027-01-02): J-02 non-admin Jellyfin user refused at first-run sign-in ("You must use an admin account to sign in.") is INTENDED; keep as is. Not a defect. The check should expect a 403 for a non-admin user.

Finish step (2027-01-02): with an Emby server that has no library, both apps keep the last button disabled (Castrarium "Finish Setup", Seerr "Continue"). Adding an empty library (WizMovies on /media) to the Emby server, then Sync Libraries and switching one library on, enables it in both. Finish/Continue was not pressed; testing stopped at the user's request with both apps at step 3. Castrarium and the test Seerr were left mid-wizard. Check J-04/E-04: Finish disabled until one library is on.

## Discover, Movies, Series (2027-01-02; Castrarium 0.0.4 with Plex, vs production Seerr 3.3.0 at <production Seerr>, read only, no requests made)
MATCH: Discover row order (Recently Added, Recent Requests, Your Watchlist, Trending, Popular Movies, Movie Genres with same 19 genres, Upcoming Movies, Studios = same 11 ids, Popular Series, Series Genres with same 16 genres, Upcoming Series, Networks = same 22 ids); See More links; Movies and Series pages: same heading, same 8 sort options (Series uses First Air Date), "0 Active Filters" button, Filters panel fields and order (Movies: Release Date, Studio, Genres, Keywords, Exclude Keywords, Original Language, Content Rating NR..NC-17, Runtime, TMDB User Score, TMDB User Vote Count, Streaming Services by region; Series: First Air Date, Genres, Status, Keywords, Exclude Keywords, Original Language, Content Rating NR, TV-Y..TV-MA, Runtime, Score, Votes, Streaming Services); `?genre=28` gives "1 Active Filter"; sort from the URL sets the dropdown; infinite scroll adds more cards.
DIFFERENCES:
1. Castrarium Discover has no visible "Recent Requests" or "Your Watchlist" rows (links exist; Seerr shows both with my user's data; Castrarium has no requests yet, and the Plex watchlist was not checked).
2. The Filters panel stays open when navigating from Movies to Series and then shows the Movies fields (Studio) until closed and reopened.
3. Date fields are native browser date inputs (dd/mm/yyyy) vs Seerr text "YYYY-MM-DD" with calendar buttons.
4. Page size: Series first load 54 cards vs Seerr 60; after scrolling 68 vs 80 (Seerr 20 per page; Castrarium shows fewer, maybe hiding duplicates or items). Movies first load 60 vs 60.
5. Castrarium left nav carries the extra Library sections (by design); no Blocklist or Issues items in the nav (Seerr has both).
6. Versions differ: reference is Seerr 3.3.0, the test Seerr is 3.5.2.
Candidate checks: D-01 row order; D-02 studios/networks ids; M-01 sort options; M-02 filter panel fields; M-03 genre filter URL; S-01 Status filter; S-02 content ratings TV-*; X-01 panel closes on navigation; X-02 page size 20.
Not done: card detail pages, request buttons, search, Upcoming pages, Studio/Network landing pages, light/dark theme.

## Detail pages, request, search, Upcoming, studio/network (2027-01-02; Castrarium .102 vs production Seerr 3.3.0, read only on Seerr)
MATCH: movie detail (title, certification, runtime, genres, Watch Trailer, tagline, Overview, crew, keywords, collection, ratings 39% / 79% / 6.7 / 65%, facts, studios, cast, Recommendations, Similar Titles); series detail facts (Status, First Air Date, Next Air Date, Network, Currently Streaming On, Cast); Upcoming Movies/Series (1 active filter, 60 cards); studio page (Marvel Studios logo + movies), network page, language page ("English Series"), keyword link (`?keywords=388`), Trending (All/Movies/Series and Daily/Weekly selects on both).
DIFFERENCES:
1. Search does nothing: the header box accepts text, Enter does not navigate, `#/search?query=dune` shows "Nothing here yet. This section is part of the plan and not built yet." Seerr returns Movies, Series and People results.
2. Tab titles on studio/network/language pages are generic ("Studio · Castrarium") vs Seerr "Marvel Studios Movies - Seerr".
3. Series detail: Castrarium status "Available" with no "Partially Available" and season rows with Request buttons shown open; Seerr "Partially Available" with a collapsed season "Expand". (Library state may differ; check with same library.)
4. Request button: Castrarium opens a small confirm dialog ("Request Movie Avengers: Doomsday / Request Avengers: Doomsday?" Cancel, Request). Cancelled, nothing submitted. Seerr's request dialog was NOT opened (production, read only); the title I opened there was already Requested.
5. Castrarium detail page has a visible "Information courtesy of IMDb" attribution line; Seerr does not.
6. Movie page Request badge: Seerr "Requested" badge at top; Castrarium "Request" button there (state differs because nothing is requested in Castrarium).
Candidate checks: P-01 movie detail sections; P-02 series detail facts; P-03 trending selects; P-04 studio page logo + cards; P-05 network/language pages; P-06 search returns results (fails today); P-07 request dialog opens and Cancel submits nothing.
Not done: submitting a request, Report an Issue, Add To Watchlist, person pages, collection page, season episode lists, Seerr's request dialog.
