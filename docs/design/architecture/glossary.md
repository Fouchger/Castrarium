# Glossary

| Term | Meaning |
|---|---|
| Owner | The first user, created at first run. Has id 1 and the `ADMIN` permission. Cannot be deleted. |
| Media server | Plex, Jellyfin or Emby. Holds the identities Castrarium trusts. |
| Local user | A user with an email and password stored by Castrarium, for people without a media-server account. |
| First run | The state before `public.initialized` is set. Only `/setup` is reachable. |
| Initialised | First run finished. Setup-only behaviour is refused from then on. |
| Permission | A bit in an integer bitmask on the user. `ADMIN` passes every check. |
| Session | A signed-in browser, held in Redis with a 30-day sliding lifetime. |
| Quick Connect | Jellyfin sign-in by entering a code on an already signed-in device. Jellyfin only. |
| Solver | The sidecar container that gets past Cloudflare challenges for indexer features. Castrarium's own is [Locksmith](../features/locksmith.md). |
| Torznab, Newznab | The search protocols of torrent and usenet indexers (Prowlarr and Jackett speak Torznab). Castrarium's [Indexers](../features/indexers.md) page connects to addresses that speak them. |
| Seerr | The upstream request application whose behaviour Castrarium ports. |
| ADR | Architecture decision record: a short note of one decision and why. |
| Root folder | A folder under `/data` that holds one kind of media (movies, series, music or other). The library reads from it. See [folders and movies](../features/folders-and-movies.md). |
| External Folder | A folder on the Docker host mapped into the app at `/data/<name>` (Settings > Folders). Adding one restarts the app. |
| Library Import | The admin page that adds media already on disk to Castrarium's own library. It reads folders and writes only the database. |
| Library (Castrarium's own) | The movies, series and music held in Castrarium's database, with the files found on disk. Not the same as a media-server library, which is what the scan reads. |
| Socket proxy | The helper container that is the only service connected to the Docker socket. See [ADR 0003](../adr/0003-docker-access-for-external-folders.md). |
| Partially Available | A series with some, but not all, of its seasons in the library. Decided per season. |
| Blocklist | Titles that have been blocked from being requested. A blocklisted title shows status 6, unless it is already Available. |
| Mark available | A manual override that makes a title Available without a library row (stored in `media_overrides`). |
