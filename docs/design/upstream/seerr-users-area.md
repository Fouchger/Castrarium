# Upstream analysis: Seerr's Users area

| | |
|---|---|
| Status | Accepted |
| Owner | Fouchger |
| Verified against | `224795d` (`dev`), read from Seerr 3.5.x source and a Seerr 3.3.0 walkthrough |
| Issues | [#2](https://github.com/Fouchger/Castrarium/issues/2) |
| Related | [First run, sign-in, sessions and users](../features/auth-and-first-run.md) |


Source: Seerr 3.5.x (MIT), `.upstream_apps/seerr`. Everything below is read from source; `UNSURE` marks things I could not confirm.
English strings are copied from the `defineMessages` blocks (these generate `en.json`). `{x}` = interpolated value.
"current" = the signed-in user; "target" = the user being viewed/edited. "Owner" = user with `id == 1`.
`hasPermission(p, bits)` is true if `bits & ADMIN` OR `bits & p` (array form: `and` default = every, `or` = some; ADMIN always passes). `hasPermission(0, …)` is always true.

---------------------------------------------------------------------------------------------------

## 1. Routes (front end)

All pages need a signed-in user (the whole `/api/v1/user` router is behind `isAuthenticated()`; unauthenticated → app redirects to login, out of scope). "Guard" = `useRouteGuard`: once the current user has loaded, if they lack the permission → `router.push('/')` (client redirect to Discover). Guards are client-side only; the API enforces its own rules (section 3).

| URL | Page | Guard / permission | Notes |
|---|---|---|---|
| `/users` | User List | `MANAGE_USERS` | Sidebar + mobile menu link "Users" (`/users`, icon UsersIcon, shown only if `MANAGE_USERS`; active when path matches `^/users`). Query `?page=N` (1-based). |
| `/users/:userId` | User Profile | none (any signed-in user) | 404 error page if `GET /user/:id` fails. Data shown is limited when not own profile/admin (see §2.3). |
| `/users/:userId/requests` | RequestList filtered by `requestedBy=:userId` | `MANAGE_REQUESTS` or `REQUEST_VIEW` (or) | Query `?filter=all` etc. Reuse of Request list (see §6). |
| `/users/:userId/watchlist` | Watchlist page for that user | `MANAGE_REQUESTS` or `WATCHLIST_VIEW` (or) | Header subtext links back to `/users/:userId`. Title key: "Watchlist". |
| `/users/:userId/settings` and `/users/:userId/settings/main` | User Settings → General | `MANAGE_USERS` | tab regex `/settings(/main)?$` |
| `/users/:userId/settings/password` | → Password | `MANAGE_USERS` | |
| `/users/:userId/settings/linked-accounts` | → Linked Accounts | `MANAGE_USERS` | |
| `/users/:userId/settings/notifications/{email,webpush,discord,pushbullet,pushover,telegram}` | → Notifications sub-tab | `MANAGE_USERS` | There is **no** `/settings/notifications` index page (404); the tab link points at the first available sub-tab (see §2.4). |
| `/users/:userId/settings/permissions` | → Permissions | `MANAGE_USERS` | |
| `/profile` | Own profile (same `UserProfile` component; `userId` query absent ⇒ `useUser({id: NaN})` falls back to `/auth/me`) | none | User dropdown "Profile". |
| `/profile/settings` (+`/main`, `/password`, `/linked-accounts`, `/notifications/*`, `/permissions`) | Same settings components for current user | **no guard** | Tab links are prefixed `/profile` when the current URL contains `/profile`, else `/users/:id`. |
| `/profile/watchlist` | Own watchlist | none | |
| `/profile/requests`: no page file exists. Dropdown "Requests" goes to `/users/{me}/requests?filter=all` if current has `MANAGE_REQUESTS`/`REQUEST_VIEW`, else `/requests`. |

Redirect/visibility rules inside settings (not URL redirects, they render alerts/hide tabs): see §2.4.
`GET /` on `/users` inside list: row links go to `/users/:id`, `/users/:id/requests`, `/users/:id/settings` (even for own row).

User dropdown (header avatar menu, `components.Layout.UserDropdown`): header block = avatar, displayName (+ email if displayName.toLowerCase() ≠ email), then Mini Quota (see below); items in order: **Profile** (`/profile`), **Requests** (rule above), **Settings** (`/profile/settings`), **Sign Out** (`POST /api/v1/auth/logout`, also best-effort web-push cleanup; out of scope).
Mini quota (`GET /user/:me/quota`): hidden entirely on error, or if both limits are 0/undefined. Else two columns "Movie Requests" / "Series Requests"; each shows heat progress circle + `{remaining} / {limit}` if limit>0, else infinity icon + "Unlimited". Heat colour from `round(remaining/limit*100)`: >50 green, ≤50 yellow, ≤10 red.

---------------------------------------------------------------------------------------------------

## 2. Pages and modals

Common widgets: Toast (`addToast(msg,{appearance:'success'|'error'|'info'|'warning', autoDismiss})`), Modal (title, optional subTitle, OK/Cancel buttons; default cancel text "Cancel", ok text "Ok" unless given), Alert (types `info`,`warning`,`error`), Badge (types `default`,`warning`(yellow),`success`(green)), ConfirmButton (red "danger" button; first click swaps content to confirm text "Are you sure?", second click runs action; click outside resets), SensitiveInput (text/textarea with show/hide toggle), form rows (`label` left, input right, `label-required` red `*`, `label-tip` gray help text under label). Global strings: Cancel, Delete, Deleting…, Save Changes, Saving…, Import, Importing…, Sync, Syncing…, Edit, Previous, Next, "Are you sure?", "User Settings", "Showing **{from}** to **{to}** of **{total}** results", "Display {pageSize} results per page".

### 2.1 User List (`/users`)

Page title "Users" (document title). Heading (h1) "User List". While `data` missing and no error: loading spinner.

**Toolbar** (right of heading, wraps on small screens):
1. Button primary, UserPlus icon: **"Create Local User"** → opens Create modal.
2. Button primary, InboxArrowDown icon: **"Import {mediaServerName} Users"** (`Plex` / `Jellyfin` / `Emby` by configured media server type; default Jellyfin) → opens Plex or Jellyfin/Emby import modal.
3. Search box: magnifier addon + text input, placeholder/aria-label **"Search…"**, debounced 300 ms → `q`. When query changes while page>1, page resets to 1. Input keeps focus across reloads.
4. Sort direction toggle button (aria-label "Toggle sort direction"; title "ascending"/"descending" = the direction you would switch to… shows BarsArrowUp icon when current is asc) + sort `<select id=sort>` with options: **Username** (`displayname`), **Requests** (`requests`), **Type** (`usertype`), **Role** (`role`), **Joined** (`created`). Default sort = `created`, direction `asc`. Changing the field resets direction to that field's default (`requests`,`updated` → desc; others asc); choosing the same field flips direction; both reset page to 1.
State persistence: localStorage key `ul-filter-settings` = `{currentSort, currentPageSize, sortDirection}`, restored on mount. Page size options 5/10/25/50/100, default 10; changing it navigates to `/users` (page 1).

**Table** columns (header cells are sortable except checkbox/actions; click toggles per above, shows chevron up/down on the active column; header tooltips: active column "Click again to sort {descending|ascending}"; inactive: "Sort by username", "Sort by number of requests", "Sort by account type", "Sort by user role", "Sort by join date"):
| Col | Header | Cell |
|---|---|---|
| 1 | (select-all checkbox, only rendered when page has >1 result) | row checkbox, rendered only for rows where `id ≠ 1` and `id ≠ current.id` |
| 2 | **User** (`displayname`) | 40px round avatar (link `/users/:id`) + bold name link `/users/:id` = `username || jellyfinUsername || plexUsername || email`; below it gray `email` unless that name (lower-cased) equals the email |
| 3 | **Requests** (`requests`) | `requestCount`; rendered as link to `/users/:id/requests` if row is current user or current has `MANAGE_REQUESTS`/`REQUEST_VIEW`(or); else plain number |
| 4 | **Type** (`usertype`) | Badge: Plex(1) → warning "Plex User"; Local(2) → default "Local User"; Emby(4) → success "Emby User"; Jellyfin(3) → default "Jellyfin User" (format "{mediaServerName} User") |
| 5 | **Role** (`role`) | `id==1` → "Owner"; else has ADMIN bit → "Admin"; else "User" |
| 6 | **Joined** (`created`) | `createdAt` formatted long date, e.g. "January 5, 2025" |
| 7 | header: warning button, Pencil icon **"Bulk Edit"** (only if page has >1 result; disabled when 0 selected) | two buttons: **Edit** (warning; disabled if `row.id==1 && current.id!=1`; → `/users/:id/settings`) and **Delete** (danger; disabled if `row.id==1` or (`current.id!=1` and row has ADMIN)) |

Select-all semantics: checked iff `selected.length == (#rows on page that are not current user)` (note: owner row is not excluded from that count — upstream quirk). Toggling: if `selected.length < rows.length-1` select all editable rows (not owner, not self) else clear. Selection is not cleared on page change (UNSURE—state kept in component).

**Footer row**: left (lg only) "Showing **{from}** to **{to}** of **{total}** results" (hidden if page empty); centre "Display [5|10|25|50|100] results per page"; right **Previous** (ChevronLeft) / **Next** (ChevronRight) buttons, disabled at ends (`hasPrev = page>1`, `hasNext = pageInfo.pages > page`). Navigating updates `?page=`.

**Delete modal**: title "Delete User", subtitle = `user.username`, body "Are you sure you want to delete this user? All of their request data will be permanently removed.", OK danger "Delete" ("Deleting…" while busy, disabled), Cancel. On OK: `DELETE /api/v1/user/:id`; success toast "User deleted successfully!" and modal closes; failure toast "Something went wrong while deleting the user." (modal stays open? on failure it is not closed); list always revalidated.

**Create Local User modal** (title "Create Local User", OK primary "Create" / "Creating…", disabled while submitting or form invalid, Cancel):
- If public setting `localLogin` is false: warning Alert "The **Enable Local Sign-In** setting is currently disabled." (bold part).
- If current has ADMIN and password generation is not possible (`!(applicationUrl && emailEnabled)`): info Alert "Configure an application URL and enable email notifications to allow automatic password generation."
- Fields (initial values `username:'', email:'', password:'', genpassword:false`):
  1. **Username** `*` text. Error "You must provide an username" (required).
  2. **Email Address** `*` text (`inputMode=email`, autocomplete off). Validation: required (empty ⇒ Yup default text "email is a required field"), format via `validator.isEmail(v,{require_tld:false})` failing ⇒ "Email required".
  3. Checkbox **Automatically Generate Password** — tip "Email a server-generated password to the user". Disabled (row 50% opacity) unless `applicationUrl && emailEnabled`. Clicking clears the password field.
  4. **Password** `*` (asterisk hidden when genpassword) — SensitiveInput, autocomplete `new-password`, disabled when genpassword. Validation only if non-empty: min 8 → "Password is too short; should be a minimum of 8 characters". (Empty password is NOT client-validated even though starred.)
- Submit: `POST /api/v1/user` body `{username, email, password: genpassword ? null : password}`. Success: toast "User created successfully!", close, reload list. Error: if `response.data.errors` includes `USER_EXISTS` → toast "The provided email address is already in use by another user."; else "Something went wrong while creating the user." Both error toasts keep modal open.

**Bulk Edit modal** ("Edit User Permissions"; OK "Save Changes", disabled while saving; Cancel): renders the PermissionEdit tree (§4) with `actingUser = current`, no `currentUser`. Initial permission value: reduces selected users' permissions → if all equal (users with ADMIN bit keep the accumulator) use that value, else 0. OK → `PUT /api/v1/user` body `{ids:number[], permissions:number}`. Success toast "User permissions saved successfully!", close, reload; failure toast "Something went wrong while saving user permissions."

**Plex Import modal** (`mediaServerType == PLEX`): title "Import Plex Users"; `GET /api/v1/settings/plex/users` (spinner via Modal `loading` until loaded).
- If list non-empty: if public `newPlexLogin` → info Alert "The **Enable New Plex Sign-In** setting is currently enabled. Plex users with library access do not need to be imported in order to sign in."; table with header toggle-switch (select all) and column "User"; each row toggle switch + 40px avatar (`thumb`) + bold `username` + gray `email` if differs from username. OK button "Import" ("Importing…") disabled while importing or none selected.
- If list empty: info Alert "There are no Plex users to import." with body "You can still click Sync to refresh existing Plex users, such as updated email or username details."; OK button becomes "Sync"/"Syncing…" and is enabled.
- `POST /api/v1/user/import-from-plex` `{plexIds: string[]}` → `{createdUsers, refreshedUsers}`. Toasts: sync-only: refreshed>0 ⇒ success "Plex users synced successfully. Existing users were refreshed." else info "Plex import completed. No users were created or refreshed."; otherwise created>0 ⇒ success "**{n}** Plex user(s) imported successfully!" plus a persistent (no autoDismiss) warning toast "Imported users do not have a {applicationTitle} password set. If you disable Plex sign-in, they will need to set a password from their profile or via a password reset link."; else refreshed>0 ⇒ synced toast; else no-changes toast. Error: "Something went wrong while importing Plex users." Then close + reload.

**Jellyfin/Emby Import modal** (any non-Plex type): title "Import {mediaServerName} Users"; `GET /api/v1/settings/jellyfin/users` → `[{username,id,thumb,email(=username)}]`; client hides users whose `id` equals some existing user's `jellyfinUserId` (from `GET /user?take={totalUserCount}`). Alert when `newPlexLogin` (sic—same flag) "The **Enable New {mediaServerName} Sign-In** setting is currently enabled. {mediaServerName} users with library access do not need to be imported in order to sign in." Empty: info Alert "There are no {mediaServerName} users to import." Same select-all/row toggle table (row shows only bold `username`). OK "Import"/"Importing…" disabled if none selected. `POST /api/v1/user/import-from-jellyfin` `{jellyfinUserIds: string[]}` → array of created users; if empty array ⇒ treated as error. Success toast "**{n}** {mediaServerName} user(s) imported successfully!" + persistent warning "Imported users do not have a {applicationTitle} password set. If you disable {mediaServerName} sign-in, they will need to set a password from their profile or via a password reset link." Error: "Something went wrong while importing {mediaServerName} users."

### 2.2 Profile header (used on profile + settings pages)

Avatar 96px round; `h1`: displayName as link (`/profile` if target is current user else `/users/:id`), then gray "(email)" if email present and ≠ displayName (lower-cased). Sub line items joined by " | ": "Joined {date long}" and, if **current** has `MANAGE_REQUESTS`, "User ID: {id}". Right-side button:
- not on settings page, and (`current.id == target.id` or (`target.id != 1` and current has `MANAGE_USERS`)): cog button **"Edit Settings"** → `/profile/settings` (own) or `/users/:id/settings`;
- on settings page: user button **"View Profile"** → `/profile` (own) or `/users/:id`.

### 2.3 User Profile (`/users/:id`, `/profile`)

Document title = displayName. Loading spinner until user or error; error ⇒ 404 page. Layout top→bottom:
1. (Backdrop image fader from request titles — TMDB; skip.)
2. ProfileHeader.
3. **Stat cards** (3-col grid, 1-col mobile) — only if quota loaded and (own profile or current has `MANAGE_USERS` AND `MANAGE_REQUESTS`):
   - **"Total Requests"**: `formatNumber(user.requestCount)`, link → `/users/:id/requests?filter=all` if current has `MANAGE_REQUESTS|REQUEST_VIEW`, else `/requests`.
   - **Movie card**: title "Movie Requests" or, when `quota.movie.limit` truthy, "Movie Requests (past {days} days)" (format `{type} (past {days} days)`). Body: if limit: heat progress circle (`round(remaining/limit*100)`) + `{remaining} of {limit}` (large) + " remaining" (format `{limit} remaining`); else large "Unlimited". If `quota.movie.restricted`: card red gradient + red ring, title/body red.
   - **Series card**: same with "Series Requests" / `quota.tv`.
4. **"Recent Requests"** slider (heading is a link with arrow, same target as Total Requests) — rendered only if (own or current has `MANAGE_REQUESTS|REQUEST_VIEW`) and (still loading or non-empty) and no error. Data `GET /user/:id/requests?take=10&skip=0`; items are RequestCard (needs media/TMDB — stub).
5. **Watchlist slider** — title "Plex Watchlist" if target is Plex type else "{username}'s Watchlist" (username = displayName); heading link → `/profile/watchlist` (own) or `/users/:id/watchlist`. Shown if (own or current has `MANAGE_REQUESTS|WATCHLIST_VIEW`) and (loading or has items or (own and (watchlistSyncMovies||watchlistSyncTv))) and no error. Empty state: "Media added to your Plex Watchlist will appear here." (link to Plex support article). Data `GET /user/:id/watchlist`.
6. **"Recently Watched"** slider — only if target is Plex type and (own or current ADMIN) and (loading or non-empty) and no error; `GET /user/:id/watch_data` (Tautulli; 404 "Tautulli API not configured." hides it).

### 2.4 User Settings shell (`UserSettings`)

Document title: ["User Settings", displayName]. Spinner until user loads; user fetch error ⇒ 500 error page. If `current.id != 1` and `target.id == 1`: header + error Alert "You do not have permission to modify this user's settings." and nothing else.
Else ProfileHeader (settings mode) + tab bar (desktop underlined tabs; <640px a `<select>`): tabs, in order:
1. **General** → `/settings/main`
2. **Password** → `/settings/password` — hidden if (`!localLogin` public setting and current lacks ADMIN) or (`current.id != 1` and `current.id != target.id` and target has ADMIN)
3. **Linked Accounts** → `/settings/linked-accounts`
4. **Notifications** → first of: `/settings/notifications/email` if `emailEnabled`; else `/webpush` if `webPushEnabled`; else `/discord` if `discordEnabled`; else `/pushbullet` (values from `GET /user/:id/settings/notifications`; active when path matches `/settings/notifications`)
5. **Permissions** → `/settings/permissions` — requires current has `MANAGE_USERS`; hidden if `current.id != 1` and `current.id == target.id`.
Below tabs: content area.

#### 2.4.1 General tab
Document title ["General","User Settings"]. Heading "General Settings". `GET /user/:id/settings/main` (spinner; error ⇒ 500 page). Form rows:
1. **Account Type** (read-only badge, same mapping as list: "Plex User"/"Local User"/"Emby User"/"Jellyfin User").
2. **Role** (read-only text): "Owner" (id 1) / "Admin" (target has ADMIN) / "User".
3. **Display Name** — text; placeholder = `jellyfinUsername || plexUsername || email`. Initial value = `username` unless it equals email (then ''). Sent as `username`.
4. **Email** — text, placeholder `example@domain.com`; initial = `email` if it contains "@" else ''; disabled when target has `plexUsername`. Red `*` and red border if current user's `warnings` contains `userEmailRequired` (set by `/auth/me` when email agent option `userEmailRequired` and email not valid). Validation: format ("Valid email required", via isEmail require_tld false); required ("Email required") for everyone except non-owner Jellyfin/Emby users.
5. **Display Language** (`locale`) — select; first option "Default ({language})" value `''` (language = server default's display name), then fixed list: bg Bulgarian, ca Català, cs Čeština, da Dansk, de Deutsch, en English, es Español, es-MX Español (Latinoamérica), et Eesti, fi Finnish, fr Français, he Hebrew, hi Hindi, hr Hrvatski, it Italiano, lb Lëtzebuergesch, lt Lietuvių, hu Magyar, nl Nederlands, nb-NO Norsk Bokmål, pl Polski, pt-BR Português (Brasil), pt-PT Português (Portugal), sq Shqip, sv Svenska, el Ελληνικά, ro Romanian, ru pусский, sr српски језик, tr Türkçe, ar العربية, ja 日本語, ko 한국어, uk українська мова, vi Tiếng Việt, zh-TW 繁體中文, zh-CN 简体中文. Saving for own user also switches the live UI locale (`''` → server default).
6. **Discover Region** — tip "Filter content by regional availability". Dropdown with flags: first "Default ({region})" (value null→`''`; `{region}` = server-wide discoverRegion name or "All Regions"), then "All Regions" (value `all`), then regions from `GET /api/v1/regions` (TMDB, `[{iso_3166_1, english_name}]`, sorted by localized name).
7. **Discover Language** (`originalLanguage`) — tip "Filter content by original language". Multi-select (react-select): fixed chips "Default ({language})" (value ''), "All Languages" (value `all`), else languages from `GET /api/v1/languages` (TMDB `iso_639_1`); multiple joined by `|` in the stored string; selecting Default ⇒ `''`; selecting All ⇒ `all`.
8. **Streaming Region** — tip "Show streaming sites by regional availability". Same region dropdown with `disableAll` (no "All Regions" option), options: "Default ({region})" + regions.
9. *(Only if current has `MANAGE_USERS` AND target does NOT have `MANAGE_USERS`)* **Movie Request Limit** and **Series Request Limit** rows: checkbox "Override Global Limit" (checked initially iff both limit and days are non-null) + QuotaSelector: sentence `{limit▼} movies|seasons per {days▼} days` where both selects offer "Unlimited"(0) then 1–100; the "movies per N days" words are hidden when limit is 0 ("Unlimited"). Defaults when override first enabled: limit 0, days 7. When override is unchecked the selects are disabled (50% opacity) and display the global defaults (`globalMovieQuotaLimit/Days`, `globalTvQuotaLimit/Days`). Plural words: "movie(s)", "season(s)", "day(s)".
10. **Auto-Request Movies** checkbox — shown only if target is Plex type and has `AUTO_REQUEST` or `AUTO_REQUEST_MOVIE`; tip "Automatically request movies on your Plex Watchlist" (link). **Auto-Request Series** checkbox likewise for `AUTO_REQUEST`/`AUTO_REQUEST_TV`; tip "Automatically request series on your Plex Watchlist".
Button primary with disk icon **"Save Changes"** / "Saving…", disabled while submitting or invalid.
Submit `POST /user/:id/settings/main` with `{username(displayName), email: email || jellyfinUsername || plexUsername, locale, discoverRegion, streamingRegion, originalLanguage, movieQuotaLimit/Days & tvQuotaLimit/Days (null if override off), watchlistSyncMovies, watchlistSyncTv}`. Success toast "Settings saved successfully!". Errors: response `message == "INVALID_EMAIL"` ⇒ toast "This email is already taken!" if the form email non-empty, else "Another user already has this username. You must set an email"; any other ⇒ "Something went wrong while saving settings." After: reload settings + user.

#### 2.4.2 Password tab
Title ["Password","User Settings",name]. Heading "Password", description "This password is used for signing in with the {applicationTitle} local login form. It is separate from your media server password." `GET /user/:id/settings/password` → `{hasPassword}`. If current ≠ target and target has ADMIN and current.id ≠ 1: heading + error Alert "You do not have permission to modify this user's password." (no form). Form:
- If `!hasPassword`: warning Alert — own: `Your account currently does not have a password set. Configure a password below to enable sign-in as a "local user" using your email address.`; other: `This user account currently does not have a password set. Configure a password below to enable this account to sign in as a "local user."`
- **Current Password** — only when `hasPassword` and editing own account; required: "You must provide your current password".
- **New Password** — required "You must provide a new password"; min 8 "Password is too short; should be a minimum of 8 characters".
- **Confirm Password** — required "You must confirm the new password"; must equal new: "Passwords must match".
- **Save Changes**/"Saving…". Submit `POST /user/:id/settings/password` `{currentPassword,newPassword,confirmPassword}`; success toast "Password saved successfully!"; failure toast: own account with existing password ⇒ "Something went wrong while saving the password. Was your current password entered correctly?", else "Something went wrong while saving the password." Form resets afterward either way; `hasPassword` reloaded.

#### 2.4.3 Linked Accounts tab
Title ["Linked Accounts",…]. If current≠target, target has ADMIN, current.id≠1 ⇒ heading "Linked Accounts" + error Alert "You do not have permission to modify this user's linked accounts." Else: heading "Linked Accounts", subheading "These external accounts are linked to your {applicationName} account." Right side (only if own account and at least one linkable provider): ghost dropdown **"Link Account"** with items **Plex** / **Jellyfin** / **Emby** (only the configured media-server type, and only if not already linked). Error Alert shown above list when set. List of linked accounts (card: provider logo, bold gray provider name, large username; derived from target `userType`+`plexUsername`/`jellyfinUsername`): if none: centred "You do not have any external accounts linked to your account." A red ConfirmButton (trash icon, "Delete", confirm text "Are you sure?") appears on each card only when `target.id != 1` and `hasPassword`; calls `DELETE /user/:id/settings/linked-accounts/{plex|jellyfin}`; failure sets error "Unable to delete linked account."; list refreshes.
- Plex link: Plex OAuth popup → `POST /user/:id/settings/linked-accounts/plex {authToken}`; errors by status: 401 "Unable to connect to Plex using your credentials", 422 "This account is already linked to a Plex user", other "An unknown error occurred".
- **Link Jellyfin/Emby modal**: title "Link {mediaServerName} Account"; text "Enter your {mediaServerName} credentials to link your account with {applicationName}."; **Username** (placeholder "Username", required "You must provide a username"), **Password** (placeholder "Password", required "You must provide a password"); Jellyfin only: ghost button with QR icon **"Use Quick Connect"** (switches modal). OK "Link" / "Adding…" (disabled while invalid/submitting), Cancel. `POST /user/{currentUserId}/settings/linked-accounts/jellyfin {username,password}`. Inline error Alert: 401 "Unable to connect to {mediaServerName} using your credentials", 422 "This account is already linked to a {applicationName} user", else "An unknown error occurred".
- **Quick Connect modal** (Jellyfin only): title "Link {mediaServerName} Account", subtitle "Quick Connect", cancel button text **"Use Password Instead"** (switches back), body text "Enter this code in your {mediaServerName} app", big code box, spinner + "Waiting for authorization...". Flow: `POST /auth/jellyfin/quickconnect/initiate` → `{code,secret}`; poll `GET /auth/jellyfin/quickconnect/check?secret=` every 2 s → `{authenticated}`; when true `POST /user/{me}/settings/linked-accounts/jellyfin/quickconnect {secret}` (204). Poll 404 ⇒ expired state: yellow "Code Expired" / "This Quick Connect code has expired. Please try again." with OK button "Try Again"; ≥5 consecutive poll errors or authenticate failure ⇒ red "Error" + message (server `message` or "Failed to initiate Quick Connect. Please try again.") with "Try Again"; inline error Alert in this modal.

#### 2.4.4 Notifications tab
Title ["Notifications","User Settings",name]. Heading "Notification Settings". Loads `GET /user/:id/settings/notifications` (spinner; error ⇒ 500 page). Button-style sub-tabs with icons: **Email** (hidden unless `emailEnabled`), **Web Push** (hidden unless `webPushEnabled`), **Discord**, **Pushbullet**, **Pushover** (always visible), **Telegram** (hidden unless `telegramEnabled && telegramBotUsername`). Every sub-form sends the whole bundle `{pgpKey, discordIds, pushbulletAccessToken, pushoverApplicationToken, pushoverUserKey, pushoverSound, telegramChatId, telegramSendSilently, notificationTypes:{<agent>: bitmask}}` to `POST /user/:id/settings/notifications`, only the active agent's fields/bitmask changed. Each has a **Save Changes**/"Saving…" button (disabled while submitting/invalid) and a Notification Types checklist (§5.3).
- **Email**: field **PGP Public Key** (advanced badge) textarea 10 rows monospace, tip "Encrypt email messages using OpenPGP" (link); must match `/-----BEGIN PGP PUBLIC KEY BLOCK-----.+-----END PGP PUBLIC KEY BLOCK-----/s` else "You must provide a valid PGP public key" (empty/null allowed). Types default ALL. Toasts "Email notification settings saved successfully!" / "Email notification settings failed to save."
- **Web Push**: only type checklist (default ALL) + buttons **"Enable web push"**/**"Disable web push"** (browser service-worker subscribe; registers `POST /user/registerPushSubscription`) + Save. Section "Manage Devices": list of subscriptions (`GET /user/:id/pushSubscriptions`) as cards: date created (or "N/A"), device model (or "Unknown"), rows "Operating System", "Browser", "Engine" from user-agent; current browser's card shows disabled button "Active Subscription" (lock icon) else ConfirmButton "Delete Subscription" (→ `DELETE /user/:id/pushSubscription/:encodedEndpoint`, toast "Subscription deleted." / "Something went wrong while deleting the user subscription."). Empty: info Alert "You have no web push subscriptions to show." Toasts: "Web push notification settings saved successfully!", "Web push notification settings failed to save.", "Web push has been enabled.", "Web push has been disabled.", "Something went wrong while enabling web push.", "Something went wrong while disabling web push."
- **Discord**: if server `discordEnabledTypes` is 0 ⇒ warning Alert "The server owner has not enabled Discord notifications. This information will only be used if the server owner configures an external service." Field **User IDs** (`*` when enabled types ≠ 0; tip on own account only: "The multi-digit ID number associated with your user account. For multiple household accounts you can add more than one Discord user ID."): repeatable text inputs (placeholder "Discord User ID"), trash button (title "Remove") on each row when >1 rows, **"Add User ID"** button. Validation: each non-empty ID must match `^\d{17,20}$` else "Each ID must be a valid Discord user ID"; when the bitmask ≠ 0 at least one non-empty ID required (same message). Initial types = `discordEnabledTypes & notificationTypes.discord`; the type list shows only types allowed by `discordEnabledTypes`. Toasts "Discord notification settings saved successfully!" / "Discord notification settings failed to save."
- **Pushbullet**: **Access Token** `*` (sensitive text; tip "Create a token from your Account Settings" shown only if a token is already saved); required "You must provide an access token" when bitmask ≠ 0. Token is returned masked as 16 `*`; sending the masked value keeps the stored one. Toasts "Pushbullet notification settings saved successfully!" / "…failed to save."
- **Pushover**: **Application API Token** `*` (tip "Register an application for use with {applicationTitle}"), **User or Group Key** (tip "Your 30-character user or group identifier"), **Notification Sound** select (disabled until sounds load; option "Device Default" value `''`, then `{name: value, description: label}` from `GET /user/:id/settings/notifications/pushover/sounds`). Both token and key must match `/^([a-z\d]{30}|\*{16})$/i` (error "You must provide a valid application token" / "You must provide a valid user or group key"), required when bitmask ≠ 0. Toasts "Pushover notification settings saved successfully!" / "…failed to save."
- **Telegram**: **Chat ID** `*` (tip when bot username known: "Start a chat, add @get_id_bot, and issue the `/my_id` command"), **Thread/Topic ID** (tip "If your group-chat has topics enabled, you can specify a thread/topic's ID here"), checkbox **Send Silently** (tip "Send notifications with no sound"). Chat ID: `^-?\d+$`, required when bitmask ≠ 0: "You must provide a valid chat ID"; Thread ID `^\d+$` or empty: "The thread/topic ID must be a positive whole number". Toasts "Telegram notification settings saved successfully!" / "…failed to save."

#### 2.4.5 Permissions tab
Title ["Permissions","User Settings",name]. Heading "Permissions". `GET /user/:id/settings/permissions` → `{permissions}`. If `current.id != 1` and `current.id == target.id`: error Alert "You cannot modify your own permissions." Otherwise the PermissionEdit tree (§4, `actingUser=current`, `currentUser=target`, max width 3xl) + **Save Changes** button. Submit `POST …/settings/permissions {permissions}`; toast "Permissions saved successfully!" / "Something went wrong while saving settings."

### 2.5 Requests list / watchlist for a user
Only the reuse matters: Request list page `/users/:id/requests` calls `GET /api/v1/request?take&skip&filter&mediaType&sort&sortDirection&requestedBy=:id`; heading "Requests" with subtext link (displayName → `/users/:id`); server rule: if caller lacks `MANAGE_REQUESTS`/`REQUEST_VIEW` and `requestedBy` ≠ self ⇒ 403 "You do not have permission to view this user's requests."; otherwise it filters to own. Watchlist page reuses Discover watchlist with `/api/v1/user/:id/watchlist`.

---------------------------------------------------------------------------------------------------

## 3. API

Base `/api/v1`. Error body (from global handler): `{ "message": string, "errors"?: string[] }`, HTTP status = `err.status || 500`. `isAuthenticated(perm)` failures return **403** `{status:403, error:"You do not have permission to access this endpoint"}` (also for unauthenticated callers). Auth: session cookie, or header `X-API-Key` (acts as user 1, or as user `X-API-User`). All routes below are under `/user` which requires any authenticated user.
Helpers: `isOwnProfileOrAdmin` = current has `MANAGE_USERS` (ADMIN counts) OR `current.id == :id`, else 403 "You do not have permission to view this user's settings."; `isOwnProfile` = `current.id == :id` else same 403 message. `canModifyUser(target, requester)` = target lacks ADMIN OR requester.id==1 OR requester.id==target.id. `canMakePermissionsChange(bits, requester)` = NOT (bits has ADMIN and requester.id != 1).
User object serialisation `filter(showFiltered)`: always omit `password, resetPasswordGuid, jellyfinDeviceId, jellyfinAuthToken, plexToken`; additionally omit `email, plexId, settings` unless `showFiltered` (caller has `MANAGE_USERS`, or own profile for `GET /:id`). When `settings` is included, `pushbulletAccessToken, pushoverApplicationToken, pushoverUserKey` are stripped. Fields present: `id, displayName, username, plexUsername, jellyfinUsername, jellyfinUserId, userType, permissions, avatar, avatarETag, avatarVersion, movieQuotaLimit, movieQuotaDays, tvQuotaLimit, tvQuotaDays, createdAt, updatedAt, requestCount, warnings, recoveryLinkExpirationDate` (+`email, plexId, settings` when unfiltered). `displayName = username || plexUsername || jellyfinUsername || email`. `userType`: PLEX=1, LOCAL=2, JELLYFIN=3, EMBY=4. Emails are stored lower-cased and unique. Dates ISO strings.

| # | Method + path | Permission | Details |
|---|---|---|---|
| 1 | `GET /user` | any authenticated | Query: `take` (default `max(10, includeIds.length)`; no upper cap, `0` is falsy→default), `skip` (0), `q` (lower-cased; matches `LIKE %q%` on username OR email OR plexUsername OR jellyfinUsername), `sort` ∈ `created`(default, by createdAt) / `updated` / `displayname` (case-insensitive COALESCE of username→plexUsername→jellyfinUsername→email) / `requests` (count of requests) / `usertype` / `role` (owner=0, admin=1, other=2), anything else ⇒ order by `id`; `sortDirection` `asc|desc` (default: displayname/requests/updated… precisely: `displayname`→ASC, `requests` & `updated`→DESC, all others ASC); `includeIds` comma list (restricts to ids). Response `{pageInfo:{pages:ceil(total/take), pageSize:take, results:total, page:ceil(skip/take)+1}, results:User[]}`. Emails etc. hidden unless caller has `MANAGE_USERS`. |
| 2 | `POST /user` | `MANAGE_USERS` | Body `{username, email, password}`; `email = body.email || body.username`. 409 `{message:"User already exists with submitted email.", errors:["USER_EXISTS"]}` if email (lower-cased) taken. If no password given (empty/null) and the email notification agent is disabled ⇒ 500 "Email notifications must be enabled". Creates user: `permissions = settings.main.defaultPermissions` (default `REQUEST`=32), `userType=LOCAL`, `plexToken=''`, avatar = Gravatar URL (`default=mm,size=200`) unless `body.avatar`. Password given ⇒ bcrypt(12) hash; none ⇒ random 16-char password emailed to the user (send failure only logged). 201 + filtered user. No format validation of email/password length server-side (UI enforces ≥8). Missing both email and username ⇒ 500. |
| 3 | `PUT /user` (bulk) | `MANAGE_USERS` | Body `{ids:(string|number)[], permissions:number}`. 403 "You do not have permission to grant this level of access" if `permissions` has ADMIN and caller isn't owner. Owner id (1) is removed from `ids` unless caller is owner; the caller's own id is always skipped; users the caller cannot modify (`canModifyUser`) are skipped silently. Returns 200 array of updated users. Errors ⇒ 500 with message. |
| 4 | `PUT /user/:id` | `MANAGE_USERS` | Body `{username, permissions}` (both assigned as given). 403 "You do not have permission to modify this user" if target is owner and caller isn't, or `!canModifyUser`, or caller edits self with a different `permissions`; 403 "You do not have permission to grant this level of access" per `canMakePermissionsChange`. Any other failure (incl. not found) ⇒ 404 "User not found." Returns 200 filtered user. (Not used by the UI; UI uses #11/#18.) |
| 5 | `DELETE /user/:id` | `MANAGE_USERS` | 404 "User not found."; 405 "This account cannot be deleted." (id 1); 405 "You cannot delete users with administrative privileges." (target ADMIN and caller not owner); otherwise deletes all the user's requests (so media status reverts) then the user (settings/push subs cascade). 200 + filtered user. Other errors 500 "Something went wrong deleting the user". Note: a user can delete themselves if allowed by above (no self check). |
| 6 | `GET /user/:id` | any authenticated | 404 "User not found." Unfiltered (email etc.) if own profile or caller has `MANAGE_USERS`. |
| 7 | `GET /user/jellyfin/:jellyfinUserId` | any authenticated | GUID is normalised; invalid ⇒ 400 "Invalid Jellyfin User ID."; not found ⇒ 404 "User not found."; email hidden unless `MANAGE_USERS`. |
| 8 | `GET /user/:id/requests` | own id, or `MANAGE_REQUESTS`/`REQUEST_VIEW` (or) | Query `take` (20), `skip` (0). 404 "User not found."; 403 "You do not have permission to view this user's requests." Response `{pageInfo, results: MediaRequest[]}` ordered `request.id DESC` (joins media, seasons, modifiedBy, requestedBy). |
| 9 | `GET /user/:id/quota` | own id, or (`MANAGE_USERS` AND `MANAGE_REQUESTS`) | 403 "You do not have permission to view this user's request limits."; 404 with error message if not found. Response `{movie:QuotaStatus, tv:QuotaStatus}`; `QuotaStatus={days?, limit?, used, remaining?, restricted}`. Computation: `canBypass = caller user has MANAGE_USERS` (the *target's* own permissions, ADMIN counts) ⇒ limit 0. `limit = user.movieQuotaLimit ?? settings.main.defaultQuotas.movie.quotaLimit` (tv likewise); `days = user.*QuotaDays ?? default quotaDays`. `used` (only computed if limit truthy): movies = count of the user's movie requests with `status != DECLINED`, `ignoreQuota=false`, and (if days) `createdAt > now - days`; tv = sum of season count over the user's TV requests with same filters. `remaining = limit ? max(0, limit-used) : undefined`; `restricted = limit && limit-used <= 0`. |
| 10 | `GET /user/:id/watchlist` | own id, or `MANAGE_REQUESTS`/`WATCHLIST_VIEW` (or) | Query `page` (1, 20 per page). 403 "You do not have permission to view this user's Watchlist." `{page,totalPages,totalResults,results}`; results are local Watchlist rows (or, if none and user has plexToken, fetched from plex.tv as `{id,ratingKey,title,mediaType,tmdbId}`; no token ⇒ empty). |
| 11 | `GET /user/:id/settings/main` | own or `MANAGE_USERS` | 404 "User not found." Response: `{username,email,locale,discoverRegion,streamingRegion,originalLanguage,movieQuotaLimit,movieQuotaDays,tvQuotaLimit,tvQuotaDays,globalMovieQuotaDays,globalMovieQuotaLimit,globalTvQuotaLimit,globalTvQuotaDays,watchlistSyncMovies,watchlistSyncTv}`. Null/unset values come back as `null`/absent. |
| 12 | `POST /user/:id/settings/main` | own or `MANAGE_USERS` | Body = same fields as #11 write side (`username,email,locale,discoverRegion,streamingRegion,originalLanguage,movieQuota*,tvQuota*,watchlistSyncMovies,watchlistSyncTv`). 404 "User not found."; 403 "You do not have permission to modify this user's settings." if target is owner and caller isn't, or `!canModifyUser`. `username` always overwritten (may become empty). Email: ignored for PLEX-type users; else `email = body.email || jellyfinUsername || existing`. If email changed and another user has it ⇒ **400** `{message:"INVALID_EMAIL"}`. Quotas are written only if the *target* lacks `MANAGE_USERS` (ADMIN counts) AND caller ≠ target (so users cannot set their own quotas; sending null clears the override). Settings row created if missing; locale/regions/language/watchlist flags overwritten with whatever is sent. Returns 200 `{username,locale,discoverRegion,streamingRegion,originalLanguage,watchlistSyncMovies,watchlistSyncTv,email}`. Other errors 500. No server-side email format validation. |
| 13 | `GET /user/:id/settings/password` | own or `MANAGE_USERS` | → `{hasPassword:boolean}`. |
| 14 | `POST /user/:id/settings/password` | own or `MANAGE_USERS` | Body `{currentPassword?, newPassword}`. 400 "Password must be at least 8 characters." (checked first, `newPassword` missing ⇒ 500). 403 "You do not have permission to modify this user's password." if (target is owner and caller isn't) or (target has ADMIN and caller isn't target and caller isn't owner). If caller has `MANAGE_USERS` and ≠ target ⇒ sets password directly, 204. Else if target has an existing password and `currentPassword` missing/wrong ⇒ 403 "Current password is invalid."; else sets (first-time set needs no current), 204. bcrypt cost 12. |
| 15 | `POST /user/:id/settings/linked-accounts/plex` | own profile only | Body `{authToken}`. 404 `{code:"UNAUTHORIZED"}` if no session user; 500 "Plex login is disabled" unless media server = Plex; 422 "This Plex account is already linked to a Seerr user" (plexId used); 422 "This Plex account is registered under a different email address." if plex.tv email ≠ user email; else sets `userType=PLEX, plexId, plexUsername, plexToken`; 204. |
| 16 | `DELETE /user/:id/settings/linked-accounts/plex` | own or `MANAGE_USERS` | 500 "Plex login is disabled"; 404 "User not found."; 400 "Cannot unlink media server accounts for the primary administrator."; 403 "You do not have permission to modify this user's settings."; 400 "User does not have a local email or password set."; else `userType=LOCAL`, clears plexId/plexUsername/plexToken; 204. |
| 17 | `POST /user/:id/settings/linked-accounts/jellyfin` (+ `/jellyfin/quickconnect`) , `DELETE …/jellyfin` | own profile (POST), own or `MANAGE_USERS` (DELETE) | POST body `{username,password}`; 500 "Jellyfin/Emby login is disabled" if not Jellyfin/Emby; 422 "The specified account is already linked to a Seerr user"; bad creds ⇒ 401 `{code:"INVALID_CREDENTIALS"}`; other ⇒ 500 empty. Success sets `userType` (JELLYFIN or EMBY), `jellyfinUserId, jellyfinUsername, jellyfinAuthToken, jellyfinDeviceId` (base64 `BOT_seerr` / `BOT_seerr_<username>`), 204. Quick Connect POST body `{secret}` (hex string 8–128 chars) ⇒ 400 "Invalid secret format"; 403 "Quick Connect is only supported by Jellyfin."; else same linking, 204. DELETE has the same guards/messages as #16 (with Jellyfin text) and clears the jellyfin fields, `userType=LOCAL`. |
| 18 | `GET /user/:id/settings/permissions` | `MANAGE_USERS` | 404 "User not found." → `{permissions:number}`. |
| 19 | `POST /user/:id/settings/permissions` | `MANAGE_USERS` | Body `{permissions}`. 403 "You do not have permission to modify this user" if target is owner OR target is caller (even for the owner), or `!canModifyUser`; 403 "You do not have permission to grant this level of access" per `canMakePermissionsChange`. → 200 `{permissions}`. (Server does **not** re-normalise the bitmask; any integer is accepted.) |
| 20 | `GET /user/:id/settings/notifications` | own or `MANAGE_USERS` | 404 "User not found."; 403 "You do not have permission to view this user's settings." if target is owner and caller isn't, or `!canModifyUser`. Response `{emailEnabled, pgpKey, discordEnabled (= discord agent enabled && enableMentions), discordEnabledTypes (discord agent `types` bitmask or 0), discordIds:string[], pushbulletAccessToken (masked "****************" if set, else undefined), pushoverApplicationToken (masked), pushoverUserKey (masked), pushoverSound, telegramEnabled, telegramBotUsername, telegramChatId, telegramMessageThreadId, telegramSendSilently, webPushEnabled, notificationTypes:{agentKey:int}}`. |
| 21 | `POST /user/:id/settings/notifications` | own or `MANAGE_USERS` | Same 404/403 rules (message "…modify this user's settings."). Body is the field set above (minus read-only ones); `discordIds` empty strings dropped; any token equal to the mask `****************` leaves the stored token unchanged; `notificationTypes` is **merged** into the stored map (`Object.assign`) — only agents present change; unknown agent keys are dropped on save. Returns 200 `{pgpKey, discordIds, pushbulletAccessToken(masked), pushoverApplicationToken(masked), pushoverUserKey(masked), pushoverSound, telegramChatId, telegramMessageThreadId, telegramSendSilently, notificationTypes}`. Stored per-user defaults when never saved: `email = ALL(8190)`, `webpush = ALL`, all other agents 0 (agent keys: discord, email, gotify, ntfy, pushbullet, pushover, slack, telegram, webhook, webpush). Fields omitted (undefined) on an update are left unchanged by the ORM — reimplement as "only update keys present". |
| 22 | `GET /user/:id/settings/notifications/pushover/sounds` | own or `MANAGE_USERS` | 403 `!canModifyUser`; returns `[]` if user has no pushover app token; else Pushover sound list `[{name,description}]`; failure 500 "Unable to retrieve Pushover sounds." |
| 23 | `POST /user/registerPushSubscription` | any authenticated | Body `{endpoint,p256dh,auth,userAgent}`; dedupes by endpoint per user (updating keys if `auth` changed), removes stale same-`auth` subs; 204; failure 500 "Failed to register subscription." |
| 24 | `GET /user/:id/pushSubscriptions` / `GET …/pushSubscription/:endpoint` / `DELETE …/pushSubscription/:endpoint` | own or `MANAGE_USERS` | list `[{id,endpoint,p256dh,auth,userAgent,createdAt,user?}]` (UNSURE whether nested user is serialised); 404 "User subscriptions not found." / "User subscription not found."; DELETE 204 (also if not found), 403 "You do not have permission to modify this user's settings." (`!canModifyUser`), 500 "User push subcription not found". |
| 25 | `POST /user/import-from-plex` | `MANAGE_USERS` | Body `{plexIds?:string[]}` (omitted body = all). Uses owner's plexToken to list plex.tv friends; for each with an email: if matching local user by plexId or email ⇒ refresh avatar/email/plexUsername (and convert LOCAL→PLEX) and count in `refreshedUsers`; else if id selected and plex.tv confirms library access ⇒ create user (`permissions=defaultPermissions`, `userType=PLEX`, `plexId`, avatar=thumb). 201 `{createdUsers:User[], refreshedUsers:int}`. |
| 26 | `GET /settings/plex/users` | `MANAGE_USERS` | → not-yet-imported Plex users `[{id,title,username,email,thumb}]` (excludes anyone whose plexId or email already exists locally). |
| 27 | `POST /user/import-from-jellyfin` | `MANAGE_USERS` | Body `{jellyfinUserIds:string[]}`; creates (skips existing by jellyfinUserId) users with `jellyfinUsername`, `jellyfinUserId`, `email = jellyfin name`, `permissions=defaultPermissions`, avatar `/avatarproxy/<jellyfinId>`, `userType` JELLYFIN or EMBY per server type. 201 array of created users. |
| 28 | `GET /settings/jellyfin/users` | (settings router; UNSURE exact permission — under settings router) | → `[{username,id,thumb:"/avatarproxy/<id>",email:<username>}]`. |
| 29 | `GET /user/:id/watch_data` | own or `MANAGE_USERS` | 404 "Tautulli API not configured." if Tautulli unset; → `{recentlyWatched:Media[], playCount}`; 500 "Failed to fetch user watch data." (UI also requires ADMIN or own, Plex-type only). |
| 30 | `GET /auth/me` | authenticated | current user (`toJSON` + `settings{locale,discoverRegion,streamingRegion,originalLanguage,watchlistSyncMovies,watchlistSyncTv,notificationTypes}`) + `warnings:["userEmailRequired"]` when applicable. Used as `useUser()`; refreshed every 30 s. |
| 31 | `POST /auth/jellyfin/quickconnect/{initiate,authenticate}`, `GET …/check` | authenticated for linking | initiate → `{code,secret}` (403 "Quick Connect is only supported by Jellyfin.", 500 "Failed to initiate quick connect."); check 400 "Invalid secret format", 404 when expired. |
| 32 | `GET /regions`, `GET /languages` | any authenticated | TMDB lists (`Region{iso_3166_1,english_name}`, `Language{iso_639_1,english_name,name}`); 500 "Unable to retrieve regions." / "Unable to retrieve languages." |
| 33 | `GET /settings/public` | public | Fields the Users UI reads: `applicationTitle, applicationUrl, localLogin, mediaServerType (1 Plex,2 Jellyfin,3 Emby,4 not configured), emailEnabled, newPlexLogin, movie4kEnabled, series4kEnabled, plexClientIdentifier, locale, discoverRegion, streamingRegion, originalLanguage, userEmailRequired`. Server settings used: `main.defaultPermissions` (default `REQUEST`=32), `main.defaultQuotas.{movie,tv}.{quotaLimit,quotaDays}`. |

Server-side rule summary: owner (id 1) cannot be deleted, have permissions changed, be edited by others, or have media-server accounts unlinked; only owner may grant/modify ADMIN and edit/delete admins; nobody changes their own permissions via the API (settings/permissions, and `PUT /:id`; bulk skips self); email unique (case-insensitive); password min 8; list default page size 10; `requestCount` counts all of a user's requests regardless of status.

---------------------------------------------------------------------------------------------------

## 4. Permissions

Stored as an integer bitmask in `user.permissions` (default for new users = `defaultPermissions`, 32 = Request). Bits (exact enum): 

| Name | Bit | UI label (exact) | UI description (exact) |
|---|---|---|---|
| NONE | 0 | — | — |
| ADMIN | 2 | Admin | Full administrator access. Bypasses all other permission checks. |
| MANAGE_SETTINGS | 4 | *(not in UI tree — UNSURE where shown; not in PermissionEdit)* | |
| MANAGE_USERS | 8 | Manage Users | Grant permission to manage users. Users with this permission cannot modify users with or grant the Admin privilege. |
| MANAGE_REQUESTS | 16 | Manage Requests | Grant permission to manage media requests. All requests made by a user with this permission will be automatically approved. |
| REQUEST | 32 | Request | Grant permission to submit requests for non-4K media. |
| VOTE | 64 | *(no UI)* | |
| AUTO_APPROVE | 128 | Auto-Approve | Grant automatic approval for all non-4K media requests. |
| AUTO_APPROVE_MOVIE | 256 | Auto-Approve Movies | Grant automatic approval for non-4K movie requests. |
| AUTO_APPROVE_TV | 512 | Auto-Approve Series | Grant automatic approval for non-4K series requests. |
| REQUEST_4K | 1024 | Request 4K | Grant permission to submit requests for 4K media. |
| REQUEST_4K_MOVIE | 2048 | Request 4K Movies | Grant permission to submit requests for 4K movies. |
| REQUEST_4K_TV | 4096 | Request 4K Series | Grant permission to submit requests for 4K series. |
| REQUEST_ADVANCED | 8192 | Advanced Requests | Grant permission to modify advanced media request options. |
| REQUEST_VIEW | 16384 | View Requests | Grant permission to view media requests submitted by other users. |
| AUTO_APPROVE_4K | 32768 | Auto-Approve 4K | Grant automatic approval for all 4K media requests. |
| AUTO_APPROVE_4K_MOVIE | 65536 | Auto-Approve 4K Movies | Grant automatic approval for 4K movie requests. |
| AUTO_APPROVE_4K_TV | 131072 | Auto-Approve 4K Series | Grant automatic approval for 4K series requests. |
| REQUEST_MOVIE | 262144 | Request Movies | Grant permission to submit requests for non-4K movies. |
| REQUEST_TV | 524288 | Request Series | Grant permission to submit requests for non-4K series. |
| MANAGE_ISSUES | 1048576 | Manage Issues | Grant permission to manage media issues. |
| VIEW_ISSUES | 2097152 | View Issues | Grant permission to view media issues reported by other users. |
| CREATE_ISSUES | 4194304 | Report Issues | Grant permission to report media issues. |
| AUTO_REQUEST | 8388608 | Auto-Request | Grant permission to automatically submit requests for non-4K media via Plex Watchlist. |
| AUTO_REQUEST_MOVIE | 16777216 | Auto-Request Movies | Grant permission to automatically submit requests for non-4K movies via Plex Watchlist. |
| AUTO_REQUEST_TV | 33554432 | Auto-Request Series | Grant permission to automatically submit requests for non-4K series via Plex Watchlist. |
| RECENT_VIEW | 67108864 | View Recently Added | Grant permission to view the list of recently added media. |
| WATCHLIST_VIEW | 134217728 | View {mediaServerName} Watchlists (`Plex`/`Jellyfin`/`Emby` per server type) | Grant permission to view other users' {mediaServerName} Watchlists. |
| MANAGE_BLOCKLIST | 268435456 | Manage Blocklist | Grant permission to manage blocklisted media. |
| VIEW_BLOCKLIST | 1073741824 | View blocklisted media. | Grant permission to view blocklisted media. |
(Bit 536870912 is unused. Strings "Blocklist media." / "Grant permission to blocklist media." exist in the message table but are not used by the tree.)

### 4.1 PermissionEdit tree (render order; indentation = child, checkbox + bold label + gray description)
```
Admin
Manage Users
Manage Requests
   Advanced Requests · View Requests · View Recently Added · View {Server} Watchlists
Request
   Request Movies · Request Series
Auto-Approve            (requires REQUEST)
   Auto-Approve Movies  (requires REQUEST or REQUEST_MOVIE)
   Auto-Approve Series  (requires REQUEST or REQUEST_TV)
Auto-Request            (requires REQUEST)
   Auto-Request Movies  (requires REQUEST or REQUEST_MOVIE)
   Auto-Request Series  (requires REQUEST or REQUEST_TV)
Request 4K
   Request 4K Movies · Request 4K Series
Auto-Approve 4K         (requires REQUEST_4K)
   Auto-Approve 4K Movies (requires REQUEST_4K or REQUEST_4K_MOVIE)
   Auto-Approve 4K Series (requires REQUEST_4K or REQUEST_4K_TV)
Manage Issues
   Report Issues · View Issues
Manage Blocklist
   View blocklisted media.
```
Not shown in UI: MANAGE_SETTINGS, VOTE.

### 4.2 Checkbox state rules (evaluated per option, in this order; later rules override)
1. Default: `checked = hasPermission(option, current)`, enabled. Note `hasPermission` makes everything "checked" when ADMIN bit is set.
2. **Disabled + checked** when any: (a) `currentUser` (the target) has `id == 1` (owner: whole tree locked & checked); (b) option is not Admin and the value has ADMIN (Admin grants all); (c) option is one of the six Auto-Approve perms (128, 256, 512, 32768, 65536, 131072) and value has MANAGE_REQUESTS; (d) option has a parent whose bit is set (selecting a parent locks all its children as checked).
3. **Admin option is disabled** (state otherwise unchanged) when `actingUser.id != 1` (only the owner can toggle Admin).
4. **Disabled + unchecked** when: the option's `requires` list isn't satisfied (each requirement uses `and` by default or `or` as listed above, evaluated with the same admin-bypass rule — so with ADMIN set requirements are satisfied), OR 4K gating: `REQUEST_4K` / `AUTO_APPROVE_4K` need **both** public `movie4kEnabled` and `series4kEnabled`; `REQUEST_4K_MOVIE` / `AUTO_APPROVE_4K_MOVIE` need `movie4kEnabled`; `REQUEST_4K_TV` / `AUTO_APPROVE_4K_TV` need `series4kEnabled`. (Rows are never hidden, only greyed 50% opacity.) For Castrarium: with no 4K support, those 7 rows (`Request 4K` tree and `Auto-Approve 4K` tree, all 6 items) always render disabled/unchecked.
5. Toggling: `new = hasPermission(bit, value) ? value - bit : value + bit` (arithmetic, not bitwise; because `hasPermission` is true for any value with ADMIN, toggling while Admin is set subtracts — the UI prevents that by disabling). Disabled children's bits are not cleared/set when a parent toggles — only their rendering changes; the saved integer contains exactly the boxes the user toggled. Unchecking Admin leaves other stored bits as they were.
Descriptions use no hidden/conditional visibility aside from the server-name substitution.

---------------------------------------------------------------------------------------------------

## 5. User settings data model

### 5.1 User row (relevant columns)
`id` pk; `email` unique, stored lower-case; `username` (display-name override, nullable); `plexUsername`, `jellyfinUsername`; `password` (bcrypt, never returned); `resetPasswordGuid`, `recoveryLinkExpirationDate` (24 h); `userType` int (1 Plex, 2 Local, 3 Jellyfin, 4 Emby; default Plex in schema, Local for created users); `plexId`, `jellyfinUserId`, `jellyfinDeviceId`, `jellyfinAuthToken`, `plexToken`; `permissions` int default 0; `avatar` string (URL; `/avatarproxy/<jellyfinId>?v=<avatarVersion>` for Jellyfin/Emby, Gravatar for local, plex thumb); `avatarETag`, `avatarVersion`; `movieQuotaLimit`, `movieQuotaDays`, `tvQuotaLimit`, `tvQuotaDays` (nullable ints; null ⇒ use global default); `createdAt`, `updatedAt`; derived `displayName`, `requestCount`, `warnings`.

### 5.2 UserSettings (1:1, cascade-deleted with user, created lazily on first save)
| Field | Type | Notes |
|---|---|---|
| `locale` | string, default `''` | `''` = use server default |
| `discoverRegion` | string? | ISO 3166-1 code, `all`, or empty/null=server default |
| `streamingRegion` | string? | ISO code or empty |
| `originalLanguage` | string? | `''`/null=server default, `all`, or ISO 639-1 codes joined by `|` |
| `watchlistSyncMovies` / `watchlistSyncTv` | bool? | "Auto-Request Movies/Series" |
| `pgpKey` | string? | email agent |
| `discordIds` | string[] stored as JSON text (null when empty) | |
| `pushbulletAccessToken`, `pushoverApplicationToken`, `pushoverUserKey` | string? | masked in API; never returned in `GET /user/:id` |
| `pushoverSound` | string? | |
| `telegramChatId`, `telegramMessageThreadId` | string? | |
| `telegramSendSilently` | bool? | |
| `notificationTypes` | JSON text `{agentKey:int}` | defaults when null/invalid: `email=ALL`, `webpush=ALL`, `discord/pushbullet/pushover/slack/telegram/webhook=0` (missing email/webpush keys also filled with ALL) |

### 5.3 Notification-type bitmask
`ALL_NOTIFICATIONS = 8190` (sum of every bit below incl. TEST). Test notifications are always treated as enabled when evaluating `hasNotificationType`. Checkbox toggle is arithmetic add/subtract (like permissions). In the user UI the list per user is filtered (`hidden`) and, for agents with `enabledTypes` (Discord), also by what the server enabled. Sorting: entries with `hasNotifyUser=false` first, then `true`, otherwise in the declared order below (derived from lodash `sortBy(…,'hasNotifyUser','DESC')`, which does not actually sort descending — UNSURE whether intended).

| Type | Bit | Label | Description shown when editing a *user* (admin-wide wording differs) | Visible for user when |
|---|---|---|---|---|
| NONE | 0 | | | |
| MEDIA_PENDING | 2 | Request Pending Approval | Get notified when other users submit new media requests which require approval. | user has `MANAGE_REQUESTS` |
| MEDIA_APPROVED | 4 | Request Approved | Get notified when your media requests are approved. | not `allRequestsAutoApproved` (below) |
| MEDIA_AVAILABLE | 8 | Request Available | Get notified when your media requests become available. | always |
| MEDIA_FAILED | 16 | Request Processing Failed | Get notified when media requests fail to be added to Radarr or Sonarr. | `MANAGE_REQUESTS` |
| TEST_NOTIFICATION | 32 | (not listed) | | always implicitly on |
| MEDIA_DECLINED | 64 | Request Declined | Get notified when your media requests are declined. | not `allRequestsAutoApproved` |
| MEDIA_AUTO_APPROVED | 128 | Request Automatically Approved | Get notified when other users submit new media requests which are automatically approved. | `MANAGE_REQUESTS` |
| ISSUE_CREATED | 256 | Issue Reported | Get notified when other users report issues. | `MANAGE_ISSUES` |
| ISSUE_COMMENT | 512 | Issue Comment | Manager: "Get notified when other users comment on issues."; else "Get notified when issues you reported receive new comments." | `MANAGE_ISSUES` or `CREATE_ISSUES` |
| ISSUE_RESOLVED | 1024 | Issue Resolved | Manager: "Get notified when issues are resolved by other users."; else "Get notified when issues you reported are resolved." | same |
| ISSUE_REOPENED | 2048 | Issue Reopened | Manager: "Get notified when issues are reopened by other users."; else "Get notified when issues you reported are reopened." | same |
| MEDIA_AUTO_REQUESTED | 4096 | Request Automatically Submitted | Get notified when new media requests are automatically submitted for items on Your Watchlist. | target has watchlistSyncMovies/Tv enabled AND has any of AUTO_REQUEST/_MOVIE/_TV |
Group label "Notification Types" (no asterisk in the user view). `allRequestsAutoApproved` = target has `MANAGE_REQUESTS`, OR cannot request anything (none of REQUEST, REQUEST_MOVIE, REQUEST_TV, REQUEST_4K, REQUEST_4K_MOVIE, REQUEST_4K_TV), OR (non-4K movie: can't request or has AUTO_APPROVE/_MOVIE) AND (non-4K tv: can't request or has AUTO_APPROVE/_TV) AND (4K movie: 4K movie disabled or can't request 4K movie or has AUTO_APPROVE_4K/_4K_MOVIE) AND (4K tv: likewise).
Admin-level (global agent config, not in this area) wording: "Send notifications when …" variants — out of scope.

Request-quota model (settings): `defaultQuotas.{movie,tv} = {quotaLimit?, quotaDays?}`; per-user override replaces both limit and days only when set (UI always writes both together).

---------------------------------------------------------------------------------------------------

## 6. Parts that depend on a feature Castrarium does not have yet

| Area / element | Needs | Suggested honest stub |
|---|---|---|
| User list "Requests" column, sort `requests`, link `/users/:id/requests` | requests | Return `requestCount: 0`; keep column, sort is a no-op/by id |
| Delete user "all request data removed", request cleanup | requests/media | Just delete the user; keep warning text or drop "request data" clause |
| Profile: Total Requests card, Movie/Series quota cards, "Recent Requests" slider | requests, quotas | Hide cards & slider (or show 0 / "Unlimited") |
| Header mini quota in user dropdown | quotas | Hide (server returns `limit:0` for both) |
| `GET /user/:id/quota`, per-user quota fields, global default quotas, General tab "Movie/Series Request Limit" rows + QuotaSelector | quotas, requests | Hide rows; keep columns null; endpoint returns zeros/unlimited |
| `GET /user/:id/requests`, `/users/:id/requests` page, request filter on RequestList, Requests menu item | requests, media, TMDB | Hide or "coming soon"; 501/empty page |
| Watchlist slider/page, `/user/:id/watchlist`, "Auto-Request Movies/Series" toggles, `watchlistSync*`, permissions Auto-Request(+Movies/Series), notification type "Request Automatically Submitted" | watchlist (Plex), requests, TMDB | Hide toggles; store flags; keep permission bits but mark disabled |
| "Recently Watched" slider, `/user/:id/watch_data` | Plex + Tautulli, media | Omit |
| Request/auto-approve/4K/advanced/issue/blocklist permissions (rows: Request*, Auto-Approve*, Request 4K*, Advanced Requests, View Requests, Manage Requests, Manage Issues/Report/View Issues, Manage Blocklist/View blocklisted, View Recently Added, Watchlists) | requests, 4K arrs, issues, blocklist | Keep bit definitions for compatibility; either render rows (inert) or only render Admin/Manage Users; 4K rows always disabled (no 4K) |
| Discover Region, Discover Language, Streaming Region selectors (`/regions`, `/languages`) | TMDB | Hide, or static ISO lists; store values |
| Email notification sub-tab, PGP key, "Automatically Generate Password", password emails, "email required" warning | email agent + SMTP + applicationUrl | Hide tab; generation checkbox disabled; `POST /user` without password ⇒ 500 "Email notifications must be enabled" (same as upstream) |
| Web Push sub-tab, device list, `registerPushSubscription`, `pushSubscription` endpoints, service worker | web-push (VAPID) | Hide tab |
| Discord, Pushbullet, Pushover (+sounds), Telegram sub-tabs; entire Notifications tab and `/settings/notifications*` | notification agents + global agent config | Hide tab; store nothing; endpoint 20/21 can return empty/501 |
| Notification-type checklist | notifications, requests, issues | n/a |
| Plex import modal, `import-from-plex`, `/settings/plex/users`, Plex linking (OAuth), Plex avatar, Plex badge | Plex integration | Castrarium already has Plex/Jellyfin/Emby media-server code (see `internal/plex`, `internal/jellyfin`) — wire to those or hide per server type |
| Jellyfin/Emby import modal, link Jellyfin modal, Quick Connect modal/endpoints | Jellyfin/Emby integration (+Quick Connect) | Implement against existing `internal/jellyfin`; Quick Connect optional (Jellyfin only) |
| Avatars (`/avatarproxy`, Gravatar, cached images) | image proxy | Use initials/placeholder or direct URL |
| Media-server login toggles (`localLogin`, `newPlexLogin`) used for alerts/tab hiding | auth settings | Map to Castrarium's auth settings or hide alerts |
| Password-tab visibility rule depends on `localLogin` | auth settings | Always show |
