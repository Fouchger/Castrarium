# Release notes

## 0.0.4 (published 1 January 2027)

*This lists what is in this release and, as plainly, what is not, or not proven. Changes made after 0.0.4 was cut are listed under [Since 0.0.4](#since-004-on-dev-not-released-yet).*

### Upgrading from 0.0.3

0.0.3 has no upgrade script. Run the installer again, as in [Production deployment](Production-Deployment.md): it keeps
your `.env` and your data, downloads the new compose file (which now includes Locksmith) and `upgrade.sh`, and restarts what
changed. From then on use `./upgrade.sh`, or the **Upgrade** button in the app. Locksmith is a 3.5 GB image, so the first
pull takes a while. **The upgrade from 0.0.3 to 0.0.4 on a real 0.0.3 install has not been tested**: it was postponed. It has
been tested between development builds.

### New

- **Upgrading.** `upgrade.sh` backs up the database, upgrades in place and goes back if the new version is not healthy. The app tells people who manage settings when a new version is out, and an **Upgrade** button does the same steps from the browser.
- **Locksmith** is part of the normal stack (no longer optional). It passes a Cloudflare check for a page, and has a **Solve in browser** session for the checks it cannot pass by itself.
- **Indexers.** Torznab and Newznab indexers, a search across all of them, and a built-in catalogue of **591 site definitions**. **39** were checked against the live site (as of 2027-01-02); the other **552 are marked "(unverified)"** and may not work.
- **Settings > General and Media Server**: change what you chose in setup (title, sign-in methods, default permissions, regions, API key, media-server address, libraries, scan, Jellyfin/Emby Sign In Again, optional Tautulli connection). See [Settings](Settings.md).
- **Setup wizard**: three steps, keyboard and screen-reader fixes, and the port you type is kept when you switch SSL.
- **Series page**: Manage Episodes (with Delete), season actions, table options, episode orders from TMDB.
- **Music import**: reads tags, can import now and match later.
- **Naming settings and Preview Rename** for series, movies and music; subtitle files are renamed with the video.
- **Move Files** when you change a movie's or series' root folder.

### Not in this release, or not proven

- **No downloading.** There is no downloader, no grabbing of releases, no quality profiles and no queue. Monitoring is bookkeeping. These are planned for 0.0.5, with private trackers.
- **Sites behind a Cloudflare check are not proven.** Locksmith reports a check it cannot pass as "blocked by a challenge"; it has not been shown to get through real protected sites.
- **Changing the media server type** (for example Plex to Jellyfin) is not built.
- **Music import was not part of the test pass** and the Plex settings page was not tried against a live Plex server.
- **Tautulli** is stored but not used.
- Calendar, Activity, Wanted, Downloaders, Subtitles and Automation in the sidebar are placeholders.
- Castrarium never connects to Radarr, Sonarr or Seerr.

## Since 0.0.4 (on dev, not released yet)

These were merged after 0.0.4 was cut, so they are not in it. Each is described on its own page.

- **Users:** the list names people as Seerr does, request limits (a global one on **Settings > Users** and one per person), the Password and Notifications tabs, Plex **Sync**, and Create Local User. See [Users and permissions](Users.md).
- **Setup:** **Finish Setup** refuses until a media server and a library are saved, ports outside 1 to 65535 are refused, and the hostname is checked as you type. See [Create the first account](First-Account.md).
- **Discover:** Recent Requests and Your Watchlist rows and the request card buttons (Approve, Decline, Retry, Edit, Cancel), a **Search Results** page for the header search, tab titles that name the page, and the Filters panel closing with its page. See [Discover](Discover.md).
- **Settings:** General uses drop-down lists and **Discover Language**, and there is a new **Quality Profiles** page. See [Settings](Settings.md).
- **Requests:** the season dialog, card status, the edit dialog and a Quality Profile picker. See [Requests](Requests.md).
- **System > About** matches Seerr's, and the sidebar shows a version badge. See [Production deployment](Production-Deployment.md).
- **Series:** search in the header (existing series and add new), Custom Filters and 23 reorderable table columns. See [Series](Series.md).
- **Downloaders:** **Settings > Downloaders** sets up qBittorrent behind a VPN (gluetun), starts and stops the containers, and **Grab** in Interactive Search sends a torrent to qBittorrent; the Activity pages list the queue (with Time Left, Languages and Grab Selected), the history and blocked releases. Requests become **Completed** by themselves when the title is in the library, show **Processing** with progress while it downloads, and show **Deleted** when it leaves the library. A finished movie or series download is **copied** into the library (music is not imported yet). The Queue has empty Time Left, Formats and Languages columns. Not tried against a real VPN, qBittorrent or tracker. See [Downloaders](Downloaders.md).
- **Interactive Search** from movie, series, season and album pages, with a search cache, a **Query Limit** per indexer and a category filter. See [Indexers](Indexers.md).
- **Settings:** **Network** (proxy, CSRF, DNS cache, timeout), **Profiles** with a quality profile editor for movies and series, the request limits on **General** too, partial series requests, special episodes, a YouTube URL, **Version Check**, Hide Available, Blocklisted and Requested media, **Blocklisted Tags** and **Enable Image Caching**. See [Settings](Settings.md).
- **Users and requests:** request counts and Recent Requests on profiles, Jellyfin and Emby avatars, the media server's **Forgot Password** link, **Auto-Request** from the Plex watchlist every 3 minutes, **Link Account**, watchlist pages, and **Report Issue** only for titles that are Available. See [Users and permissions](Users.md) and [Requests](Requests.md).
- **Movies:** Minimum Availability, tags, Set Tags, Manage Files, and cast and crew on the movie page. See [Movies](Movies.md).
- **Releases:** the release workflow also publishes after every push to `dev`, so a release should appear within about half an hour of its pull request being merged. Not shown on a real release yet.
- **Movies page** built like the Series page (Posters, Table and Overview, 16 sorts, Wanted and Custom Filters shared with Series, Select Movies, A-Z bar, search). See [Movies](Movies.md). No IMDb, Rotten Tomatoes or Trakt ratings and no tags yet.
- **Quality profiles on movies and series** in your library: headers, Edit dialogs and both Library Import pages.
- **E-mail:** **Settings > Notifications > Email** sets up a mail server. Castrarium then sends the password reset link, shows **Forgot Password** on the sign-in page, and can e-mail a generated password to a new local user. Not tried with a real mail server yet. See [Settings](Settings.md#notifications--email).
- **Series page:** the detail page and Manage Episodes follow Sonarr more closely, Library Import offers 53 metadata languages, and there is a **Status Chip** option. See [Series](Series.md).
- **Movie folders** are now named `Title (Year) (ttXXXXXXX)` by default, with `{ImdbId}` and `{TmdbId}` naming tokens; a Naming page you saved earlier keeps its own format. See [Naming](Naming.md).
- Movies added before the newer columns are refreshed once in the background after a start.
- Quality profiles are names only for now: what a profile asks of a download comes with the downloader (0.0.5).
