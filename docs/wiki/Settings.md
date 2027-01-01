# Settings: General and Media Server

**Settings** and **Settings > Media Server** are for administrators: the menu shows them only to an administrator.
They let you change what you chose in the setup wizard, which has no Back button. (The Folders and Naming pages under
Settings are described in [Folders](Folders.md) and [Naming](Naming.md).)

## General

Press **Save Changes** to keep your changes.

- **Application Title** and **Application URL.** Set the URL if Castrarium is reached through a reverse proxy; it is used in links in emails.
- **Enable Local Sign-In**: lets people sign in with an email address and password.
- **Enable *media server* Sign-In** and **Enable New *media server* Sign-In**: lets people sign in with their Plex, Jellyfin or Emby account, and lets people who have not signed in before create an account that way.
- **Display Language**: the language of titles from TMDB for people who have not chosen their own (empty means English). **Discover Region**, **Streaming Region** (two-letter country codes, empty means US) and **Original Language**.
- **Default Permissions**: what a user created by an import or a first sign-in may do. New users are never administrators. See [Users and permissions](Users.md).
- **API Key**: press to make a new key. **It is shown once**; Castrarium keeps only a fingerprint of it, so copy it then. Making a new key stops the old one working.

## Media Server

The page matches the server you chose in setup.

### Jellyfin or Emby

- **External URL**: the address people use from outside your network. **Forgot Password URL**: where the sign-in page sends someone who forgot their media-server password. Both must be web addresses, and both can be emptied.
- **API key**: you can replace the key. Castrarium tests the new key against the server first, and refuses one the server does not accept. The key is never shown again.
- **Sign In Again**: if the stored key stops working, sign in with an administrator account of the same server to get a new one. It must be the same server and the account must be an administrator there.
- **Libraries**: tick the libraries to scan, press **Sync Libraries**, and start or watch a scan. See [Libraries and scanning](Libraries.md).

### Plex

- Choose one of the servers your Plex account owns, or enter **Hostname or IP Address**, **Port** and whether to use SSL by hand (**Manual configuration**), and the **Web App URL**. A server that does not belong to the owner's Plex account is refused.
- **Libraries** and scanning work as for Jellyfin.
- **Tautulli** (optional): its **Hostname**, **Port**, **Use SSL**, **URL Base**, **External URL** and **API key**. Castrarium checks that the server answers and accepts the key before it saves it; the key is never shown again, and leaving it empty keeps the stored one. **Remove** clears the connection. **Castrarium does not use Tautulli for anything yet**: this only stores the connection.

## What is not here

- **Changing the media server type** (for example from Plex to Jellyfin) is not built; it waits for a decision.
- There are no Radarr, Sonarr or Seerr settings, and there never will be: Castrarium does their work itself.
- The Jellyfin and Emby pages were tried against a real Jellyfin. **The Plex page was not tried against a live Plex server** (it was checked with made-up answers), so report anything odd.
