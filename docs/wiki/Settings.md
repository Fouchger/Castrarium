# Settings: General, Users, Network, Media Server and Profiles

**Settings**, **Settings > Users** and **Settings > Media Server** are for administrators: the menu shows them only to an administrator.
They let you change what you chose in the setup wizard, which has no Back button. (The Folders and Naming pages under
Settings are described in [Folders](Folders.md) and [Naming](Naming.md).)

## General

Press **Save Changes** to keep your changes.

- **Application Title** and **Application URL.** Set the URL if Castrarium is reached through a reverse proxy; it is used in links in emails. The title also names every browser tab, as "Users - My Media", and changes at once when you save it.
- **Display Language**: the language of titles from TMDB for people who have not chosen their own. It is a drop-down list of 37 languages.
- **Discover Region** (a drop-down list of all countries, with a search box; `GET /api/v1/regions`), **Streaming Region** (the streaming regions, with a search box) and **Discover Language** (it used to be called Original Language). "Default (US)" and "Default (All Languages)" mean nothing is chosen.
- **Global Movie Request Limit** and **Global Series Request Limit** (the same two settings as on Settings > Users: either page shows and saves the same values).
- **Allow Partial Series Requests** (when off, a series can only be requested as a whole), **Allow Special Episodes Requests** (lets season 0 be requested; off by default) and **YouTube URL** (the base address of trailer links, for a self-hosted YouTube; it must be a valid address).
- **Hide Available Media**, **Hide Blocklisted Items** and **Hide Requested Media**: leave those titles out of the Discover lists (the blocklisted ones only for people who manage the blocklist).
- **Blocklisted Tags** and **Limit Content Blocklisted per Tag**: pick TMDB keywords; every film and series that TMDB files under one is put on the blocklist (as many pages of each TMDB list per tag as the limit says, default 50). It runs when you save and once a day; titles you blocklisted by hand are never touched.
- **Enable Image Caching**: keeps pictures on Castrarium's own disk (up to 1 GB, for a week). **This differs from Seerr:** pictures always come through Castrarium and never straight from TMDB, whether the switch is on or off; the switch only decides whether they are kept.
- **Version Check**: automatically checks GitHub for a newer version. It is locked off when `CASTRARIUM_UPDATE_CHECK=false` is set, which wins over the switch.
- **API Key**: press to make a new key. **It is shown once**; Castrarium keeps only a fingerprint of it, so copy it then. Making a new key stops the old one working.

## Users

**Settings > Users** (administrators) has the sign-in and request-limit settings that used to be on General. Press **Save Changes** to keep them.

- **Enable Local Sign-In**: lets people sign in with an email address and password.
- **Enable *media server* Sign-In** and **Enable New *media server* Sign-In**: lets people sign in with their Plex, Jellyfin or Emby account, and lets people who have not signed in before create an account that way.
- **Global Movie Request Limit** and **Global Series Request Limit**: how many requests a person may make in how many days (0 means Unlimited; the default is Unlimited over 7 days). See [Request limits](Users.md#request-limits).
- **Default Permissions**: what a user created by an import or a first sign-in may do. New users are never administrators. See [Users and permissions](Users.md).

## Network

**Settings > Network** (people with **Manage Settings**) is Seerr's page. Changes apply as soon as you save. Network settings of your container or system should be used in preference to these.

- **Enable Proxy Support**: believe the client address in `X-Forwarded-For`. Turn it on only behind a reverse proxy you control. Locked on when `CASTRARIUM_TRUST_PROXY` is set, which wins.
- **Enable CSRF Protection**: makes external API access read-only (needs HTTPS). Leave it off unless you know why you want it.
- **Force IPv4 Resolution First** and **DNS Cache** (with a **Minimum TTL** and a **Maximum TTL** in milliseconds; -1 means no limit).
- **API Request Timeout**: how many seconds to wait for TMDB, your media server and other outside services (default 10; 0 means no timeout).
- **HTTP(S) Proxy**: send all outgoing requests through a proxy: host name, port, **Use SSL For Proxy**, user name, password (never shown again), **Proxy Ignored Addresses** and **Bypass Proxy for Local Addresses** (on by default).

A wrong host, port, timeout or TTL is refused with a message. Not every outgoing request was checked against a real proxy.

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

## Profiles

**Settings > Profiles** (people with **Manage Settings**) has a **Movies** and a **Series** switch. Each side lists its quality profiles as cards (the allowed qualities, highest first) with **Edit**, **Clone**, **Make Default**, **Delete** and **Add Profile**.

- **The editor** (as Radarr and Sonarr have it): **Name**, **Upgrades Allowed** ("If disabled qualities will not be upgraded."), **Upgrade Until** (the quality at which upgrading stops), and the list of qualities, highest first, with up and down buttons (there is no drag and drop). **Edit Groups** lets you tick two or more qualities, name the group and press **Create Group**; **Ungroup** undoes it.
- **Rules when you save:** every quality appears exactly once, a group needs a name of its own and at least two qualities, at least one quality must be allowed, and the cut-off must be an allowed quality.
- **The quality lists differ per side, as in Radarr and Sonarr.** Movies: WORKPRINT, CAM, TELESYNC, TELECINE, REGIONAL, DVDSCR, Remux-1080p, Remux-2160p, BR-DISK and the rest. Series: WEBRip, Raw-HD, Bluray-1080p Remux and Bluray-2160p Remux and the rest.
- **Stock profiles** come with a fresh install: Any, SD, HD-720p, HD-1080p, Ultra-HD and **HD - 720p/1080p** (upgrades on, cut-off Bluray-1080p). A profile made before this reads as Any. **Any is the default profile** of each kind for new requests.
- A request made with no choice gets the default profile of its kind. People with **Request Advanced** or **Manage Requests** get a **Quality Profile** drop-down in the request dialog and in **Edit Request** and **Approve Request**; anyone else who sends a profile is refused.
- Movies and series in your library have a profile too: see [Movies](Movies.md) and [Series](Series.md).
- **What a profile does to a download is not built.** A grab from Interactive Search does not look at a profile yet, and there are no custom formats, delay profiles, release profiles or quality size settings (planned: [Settings pages](../design/features/settings-pages.md)).

## What is not here

- **Planned, not built:** Settings pages for Media Management, Custom Formats, delay and release profiles, Import Lists, Metadata, Tags and UI, more than one media server, and the other notification services. The pages that are planned, and what each will hold, are in the [developer notes](../design/features/settings-pages.md). Calendar, Wanted, Statistics, Queue, History and Blocklist are planned too ([notes](../design/features/activity-pages.md)), and so is a Collections page under Movies ([notes](../design/features/movie-collections.md)).
- **Changing the media server type** (for example from Plex to Jellyfin) is not built; it waits for a decision.
- There are no Radarr, Sonarr or Seerr settings, and there never will be: Castrarium does their work itself.
- The Jellyfin and Emby pages were tried against a real Jellyfin. **The Plex page was not tried against a live Plex server** (it was checked with made-up answers), so report anything odd.
