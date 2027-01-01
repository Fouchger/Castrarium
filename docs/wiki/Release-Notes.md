# Release notes

## 0.0.4 (draft, not yet published)

*Draft for Fouchger to edit. It lists what is in this release and, as plainly, what is not, or not proven.*

### Upgrading from 0.0.3

0.0.3 has no upgrade script. Run the installer again, as in [Production deployment](Production-Deployment.md): it keeps
your `.env` and your data, downloads the new compose file (which now includes Locksmith) and `upgrade.sh`, and restarts what
changed. From then on use `./upgrade.sh`, or the **Upgrade** button in the app. Locksmith is a 3.5 GB image, so the first
pull takes a while. **The upgrade from 0.0.3 to 0.0.4 on a real 0.0.3 install has not been tested**: it was postponed. It has
been tested between development builds.

### New

- **Upgrading.** `upgrade.sh` backs up the database, upgrades in place and goes back if the new version is not healthy. The app tells people who manage settings when a new version is out, and an **Upgrade** button does the same steps from the browser.
- **Locksmith** is part of the normal stack (no longer optional). It passes a Cloudflare check for a page, and has a **Solve in browser** session for the checks it cannot pass by itself.
- **Indexers.** Torznab and Newznab indexers, a search across all of them, and a built-in catalogue of **591 site definitions**. **38** were checked against the live site; the other **553 are marked "(unverified)"** and may not work.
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
