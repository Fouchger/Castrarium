# Users and permissions

You need the **Manage Users** permission (or to be the owner) to manage other people. Everyone can edit their own
profile.

## The user list

The list names each person the way Seerr does: their username if they set one, else their Jellyfin or Emby name, else
their Plex name, else their email address. The email is shown underneath, unless it is the same as the name.
The **Requests** column shows how many requests the person has made, and sorting by it sorts by that number. A person's profile has a **Total Requests** card and, once they have made requests, a **Recent Requests** row with their latest ten.

A person who signed in with **Jellyfin or Emby** shows the picture their media server holds, as in Seerr. Someone without one keeps their initials.

## Add people

- **Import from your media server:** choose between 1 and 500 people from the list of Plex or Jellyfin and Emby
  accounts that are not yet users, and import them. Each gets the default permissions and signs in with their
  media-server account.
- **Create Local User:** give an email address and a password of 8 to 128 characters, or tick **Automatically Generate Password**: Castrarium picks one and e-mails it to the new person with the address of Castrarium. That box is available only when [e-mail is on](Settings.md#notifications--email) and the Application URL is set (reload the page after changing them). If the e-mail cannot be sent, the new user is not kept. The button is first on the page. In
  the dialog **Create** comes before **Cancel** in the tab order (on screen Cancel is on the left), as in Seerr.
- **Plex:** the dialog lists every Plex friend who has an email and is not a user yet, whether or not they can use your
  server. **Import** creates the ones you tick, but only if they have access to your server. When the list is empty
  the dialog says "There are no Plex users to import." and its button is **Sync**. Sync (and Import too) refreshes every
  friend who is already a user: email, Plex username and picture. A local account with the same email becomes a Plex
  account. A person's Plex sign-in token is not touched.

## Permissions

An administrator sets each person's permissions on their profile. The owner cannot be changed, you cannot change
your own permissions, and only an administrator can give someone administrator rights. The list of permissions and
what each number means is in the [permissions reference](../design/reference/permissions.md).

## Request limits

As in Seerr, you can limit how many requests a person makes in a number of days.

- **Global limits** are set on **Settings > Users** ([Settings](Settings.md)): a **Movie** limit and a **Series** limit
  (0 to 100, 0 meaning Unlimited), each over a number of days (default 7). A series counts its seasons.
- **One person's limit:** on their **General** tab, people who manage users see **Override Global Limit** for someone
  who cannot manage users themselves. Saving with the switch off removes the override.
- Someone who can manage users has no limit. A declined request stops counting. People who manage requests can make a
  request that does not count towards the limit.
- When the limit is used up the request is refused: "Movie Quota exceeded." or "Series Quota exceeded.". A series
  needs as many seasons left as it asks for. The request dialog shows what is left, and for a series what the seasons
  you chose would leave; **Request** stays off when they do not fit. Profile cards show "Movie Requests (past 7 days)"
  and the series equivalent, with how many remain, in red when none are left, or Unlimited.
- Not done yet: changing the owner or the seasons of a request that already exists is not checked against the limit.

## Your own profile

- You can change your display name and email, except that **Plex** users keep the email from Plex. An email already used
  by someone else is refused.
- **General:** your display language is saved. **Discover Region**, **Streaming Region** and **Discover Language** are
  chosen from drop-down lists (blank means the global default).
- **Password:** every field is checked as you type, and a message shows under a field once you leave it. **Save** stays off
  while anything is wrong, and pressing it on an untouched form shows every message. Under **New Password** a hint says
  "At least 8 characters.".
- **Notifications:** the tabs are **Discord**, **Pushbullet** and **Pushover**. Email, Web Push and Telegram are not
  shown: Seerr shows them only when the server owner has turned them on, and Castrarium has no server-wide agents yet.
  The types you can choose depend on your permissions, as in Seerr: with only Request you see Request Approved, Request
  Declined and Request Available; the pending, automatically approved and failed types need Manage Requests; the issue
  types need Manage Issues or Create Issues. Discord takes one or more **user IDs** (17 to 20 digits each; **Add User ID**
  adds a row). Pushbullet needs an **Access Token**, and Pushover an application token and a user key (30 letters or
  digits each). A message under the field says what is wrong. Tokens are stored encrypted and shown masked. **Castrarium
  does not send notifications yet** (a banner says so).
- **Auto-Request Movies** and **Auto-Request Series** (on your profile, for people who signed in with **Plex** and have the Auto-Request permission) now work, as Seerr's Plex Watchlist Sync. Every **3 minutes** Castrarium reads the newest 20 titles on your Plex watchlist and requests them for you through the **ordinary request rules**: a title that is blocklisted, already in the library, already requested or over your request limit is skipped quietly, and auto-approve applies as usual. Each title is auto-requested **once per person**: if your auto-request was declined it is not asked for again (if someone deletes it, it can come back on the next run). These requests are marked as automatic.
- Use **Delete** on the Linked Accounts tab to unlink a media-server account and turn it into a plain local account. You need a Castrarium password first, and
  the owner cannot be unlinked.
- **Link Account** ties a Plex, Jellyfin or Emby account to your own local account, as Seerr does. **Only you** can do it for your own account, **only while no account is linked**, and only for the media server Castrarium is set up with. For Jellyfin or Emby enter your user name and password there (the media server checks them, and Castrarium does not keep the password); for Plex a Plex window opens. An account that another person already holds is refused ("already linked"). Afterwards you are a media-server user and keep your email. **Not tried against a real Jellyfin, Emby or Plex server by the developers.**
- **Your watchlist page.** The profile has a **Watchlist** page ("Plex Watchlist" for a Plex user, "<name>'s Watchlist" for others), 20 titles to a page. You see your own; you see anyone else's only with **Manage Users** or **View Plex/Jellyfin/Emby Watchlists**.
- **Manage Settings** has no checkbox in the permission list: an administrator has it.

Plex import and Sync were checked with automated tests only, not against a live Plex server.
