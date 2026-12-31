# Users and permissions

You need the **Manage Users** permission (or to be the owner) to manage other people. Everyone can edit their own
profile.

## Add people

- **Import from your media server:** choose between 1 and 500 people from the list of Plex or Jellyfin and Emby
  accounts that are not yet users, and import them. Each gets the default permissions and signs in with their
  media-server account. Plex people appear only if you have shared your server with them and they have an email.
- **Create a local user:** give an email address and a password of 8 to 128 characters.

## Permissions

An administrator sets each person's permissions on their profile. The owner cannot be changed, you cannot change
your own permissions, and only an administrator can give someone administrator rights. The list of permissions and
what each number means is in the [permissions reference](../design/reference/permissions.md).

## Your own profile

- You can change your display name and email, except that **Plex** users keep the email from Plex. An email already used
  by someone else is refused.
- Your display language is saved. **Discover Region**, **Streaming Region** and **Original Language** are chosen on the General tab (blank means the global default). Your **notification details** (Discord user IDs, Pushbullet, Pushover and Telegram) are saved: the
  tokens are encrypted and shown masked, but **Castrarium does not send notifications yet**, and the "auto-request"
  watchlist switches do nothing yet.
- Use **Delete** on the Linked Accounts tab to unlink a media-server account and turn it into a plain local account. You need a Castrarium password first, and
  the owner cannot be unlinked. The **Link Account** button is there, but linking is not available yet.
- **Manage Settings** has no checkbox in the permission list: an administrator has it.
