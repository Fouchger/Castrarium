# Third-party licences

This folder is Castrarium's ledger of the upstream projects it is built from or takes things from. Each
subfolder has a `NOTICE.md` for one project: its licence as checked, why it may be combined with Castrarium's own
GPL-3.0 licence ([`LICENSE`](../LICENSE)), the upstream commit checked, and what was taken. `LICENSES/` holds the
full text of any licence that is not GPL-3.0 and applies to something actually used.

The structure follows the ledger in
[Castrarium_V1](https://github.com/Fouchger/Castrarium_V1/tree/dev/THIRD_PARTY_LICENSES). This one is limited to
what this repository does, and says plainly where a claim could not be checked.

This is a record kept by developers, not legal advice.

## What is covered

All projects below were checked on **2026-12-31** by reading the licence file, and the source headers where the
licence text alone is not enough, in a local clone of each project. The commit checked is in each `NOTICE.md`.

| Project | Licence | Status in Castrarium |
|---|---|---|
| [Seerr](seerr/NOTICE.md) | MIT | **In use.** Behaviour, numbers and layout are ported; ten image files are copied as they are |
| [Sonarr](sonarr/NOTICE.md) | GPL-3.0 | Planned. Nothing copied |
| [Radarr](radarr/NOTICE.md) | GPL-3.0 | Planned. Nothing copied |
| [Prowlarr](prowlarr/NOTICE.md) | GPL-3.0 | Planned. Nothing copied |
| [Lidarr](lidarr/NOTICE.md) | GPL-3.0 | Planned. Nothing copied |
| [Bazarr](bazarr/NOTICE.md) | GPL-3.0 | Planned. Nothing copied. Its vendored libraries need their own check |
| [Byparr](byparr/NOTICE.md) | GPL-3.0 | Planned. Nothing copied |
| [autobrr](autobrr/NOTICE.md) | GPL-2.0-or-later | Planned. Nothing copied. "Or later" confirmed in its source headers |
| [Jackett](jackett/NOTICE.md) | GPL-2.0, **"or later" not confirmed** | Planned. Nothing copied. **Do not port until the licence question is settled** |
| [cross-seed](cross-seed/NOTICE.md) | Apache-2.0 | Planned. Nothing copied |
| [qbit_manage](qbit_manage/NOTICE.md) | MIT | Planned. Nothing copied |
| [camoucat](camoucat/NOTICE.md) | MPL-2.0 | Planned for the solver sidecar (a placeholder image today). Nothing copied |
| [camoucore](camoucore/NOTICE.md) | MIT | Planned for the solver sidecar. Nothing copied |
| [camouwolf](camouwolf/NOTICE.md) | BSD-3-Clause | Planned for the solver sidecar. Nothing copied |

"Planned" entries exist so the licence is known before the first line is ported. Add the licence text to `LICENSES/`
at the first port of a project whose licence is not GPL-3.0 (only Seerr's is there today).

**Not covered.** Readarr, rreading-glasses and cfsolver-py are in the V1 ledger but have no local copy here to check,
so they have no entry. **qBittorrent** and **Gluetun** are only run as their official Docker images and called
through their published APIs; none of their source is copied, so they need no entry. The Go modules in `go.mod`
and the container images in `docker-compose.yml` are not covered by this ledger; see the open items.

## Rules for a port

1. A file that closely translates or copies an upstream file says so in its own header comment, naming the project
   and the upstream file.
2. A specific port (one function, one API shape, one component, one data file) gets a dated row in that project's
   `NOTICE.md`, with the upstream commit it was taken from.
3. Check the licence **before** porting: the `NOTICE.md` must say the project is compatible. If it says
   unresolved, stop and ask.
4. The combined work stays GPL-3.0. Permissive code (MIT, BSD, Apache-2.0) folds in; keep its notice. Do not relicense
   GPL code under something more permissive. GPL-2.0-only code cannot be combined with GPL-3.0 code.
5. Copying an upstream file as it is (an image, a data file) needs a row too, and its notice must go with it.

## Bundled images

Ten files in `web/static/img/ext/` are identical to Seerr's. Seerr's MIT licence covers Seerr's own work, **not the
logos**: the TMDB, IMDb, Rotten Tomatoes, Trakt and TheTVDB marks belong to their owners, who set their own rules
for showing them (TMDB, for example, requires its logo and an attribution line wherever its data is shown). The
other files in `web/static/img/` (`plex`, `jellyfin`, `emby`, Letterboxd and Simkl marks and the Castrarium logos)
do not match any file in the local upstream clones, so where they came from is **not recorded**. See the open items.

## Open items for the owner

1. **Jackett:** find out whether it grants "or later". Until then no Jackett code or definitions go in. The V1
   ledger treats it as "or later"; the licence text alone does not show that.
2. **The temporary TMDB key** is Seerr's (see [Seerr's notice](seerr/NOTICE.md#open-points)). Replace it, and show
   TMDB's attribution where its data appears if that is not done yet.
3. **Where the other logos came from** (`plex.svg`, `jellyfin*.svg`, `emby*.svg`, Letterboxd, Simkl): record the
   source and the terms of use, or replace them.
4. **Go modules and container images:** add a dependency licence report (a list of every module and its licence,
   regenerated on release) and note which images are shipped to users.
5. **Source headers:** the ported Go and JavaScript files should carry the header comment from rule 1.
   The files in the Seerr table do for the Go code; the JavaScript and CSS files only partly.
