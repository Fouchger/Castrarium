# Settings: General, Users, Media Server and Quality Profiles

**Settings**, **Settings > Users** and **Settings > Media Server** are for administrators: the menu shows them only to an administrator.
They let you change what you chose in the setup wizard, which has no Back button. (The Folders and Naming pages under
Settings are described in [Folders](Folders.md) and [Naming](Naming.md).)

## General

Press **Save Changes** to keep your changes.

- **Application Title** and **Application URL.** Set the URL if Castrarium is reached through a reverse proxy; it is used in links in emails. The title also names every browser tab, as "Users - My Media", and changes at once when you save it.
- **Display Language**: the language of titles from TMDB for people who have not chosen their own. It is a drop-down list of 37 languages.
- **Discover Region** (a drop-down list of all countries, with a search box; `GET /api/v1/regions`), **Streaming Region** (the streaming regions, with a search box) and **Discover Language** (it used to be called Original Language). "Default (US)" and "Default (All Languages)" mean nothing is chosen.
- **API Key**: press to make a new key. **It is shown once**; Castrarium keeps only a fingerprint of it, so copy it then. Making a new key stops the old one working.

## Users

**Settings > Users** (administrators) has the sign-in and request-limit settings that used to be on General. Press **Save Changes** to keep them.

- **Enable Local Sign-In**: lets people sign in with an email address and password.
- **Enable *media server* Sign-In** and **Enable New *media server* Sign-In**: lets people sign in with their Plex, Jellyfin or Emby account, and lets people who have not signed in before create an account that way.
- **Global Movie Request Limit** and **Global Series Request Limit**: how many requests a person may make in how many days (0 means Unlimited; the default is Unlimited over 7 days). See [Request limits](Users.md#request-limits).
- **Default Permissions**: what a user created by an import or a first sign-in may do. New users are never administrators. See [Users and permissions](Users.md).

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

## Notifications > Email

**Settings > Notifications > Email** (administrators) sets up the mail server Castrarium sends e-mail through. Today e-mail is used for only three things: the **password reset** link, the password of a new local user when you choose **Automatically Generate Password**, and the test message.

- **Enable Notifications** switches e-mail on. While it is off, the **Forgot Password** page stays hidden.
- **Sender Name** and **Sender Address**, **SMTP Host** and **SMTP Port** (587 is filled in), **Encryption**: **STARTTLS**, **TLS** from the start, or none, and **Allow Self-Signed Certificates**.
- **SMTP Username** and **SMTP Password**. The password is stored encrypted and is never shown again; leave it empty to keep the one you saved. Castrarium refuses to sign in to the mail server over an unencrypted connection.
- **Send Test Notification** saves the form and sends a message to your own address. If the mail server refuses, its answer is shown on the page.
- The reset link in the e-mail also needs the **Application URL** on the General page.

**Not tested against a real mail server.** The page and the code were tried with a fake mail server and only the plain, no-sign-in path ran; please try STARTTLS (port 587) and TLS (port 465) with a real provider and report what happens. There are no e-mails for requests or issues, and no other notification channels, yet.

## Quality Profiles

**Settings > Quality Profiles** (people with **Manage Settings**) is where you add, rename and delete the profiles a request can name, separately for **Movies** and **Series**. The first profile of a kind becomes its default; **Make Default** changes it, and deleting the default hands it to another profile of that kind.

- A request made with no choice gets the default profile of its kind. People with **Request Advanced** or **Manage Requests** get a **Quality Profile** drop-down in the request dialog and in **Edit Request** and **Approve Request**; anyone else who sends a profile is refused. The request card shows "Profile <name>" under its date. The quick **Approve** buttons approve with the profile already on the request; only Edit Request lets you change it.
- Movies and series in your library have a profile too: see [Movies](Movies.md) and [Series](Series.md).
- These profiles are Castrarium's own, kept in its database. **Today a profile is only a name.** What a profile asks of a download (qualities, sizes, cut-offs) comes with the downloader, planned for 0.0.5.

## What is not here

- **Planned, not built:** Settings pages for Media Management, Profiles (Movies and Series), Custom Formats, Import Lists, Metadata, Tags and UI, more than one media server, and the other notification services. The pages that are planned, and what each will hold, are in the [developer notes](../design/features/settings-pages.md). Calendar, Wanted, Statistics, Queue, History and Blocklist are planned too ([notes](../design/features/activity-pages.md)), and so is a Collections page under Movies ([notes](../design/features/movie-collections.md)).
- **Changing the media server type** (for example from Plex to Jellyfin) is not built; it waits for a decision.
- There are no Radarr, Sonarr or Seerr settings, and there never will be: Castrarium does their work itself.
- The Jellyfin and Emby pages were tried against a real Jellyfin. **The Plex page was not tried against a live Plex server** (it was checked with made-up answers), so report anything odd.
