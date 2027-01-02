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
| [Cardigann](cardigann/NOTICE.md) | MIT | **In use.** The definition format and parts of the engine in `internal/cardigann` follow it; the three shipped definitions are written from the sites' own pages (see its NOTICE) |
| [Sonarr](sonarr/NOTICE.md) | GPL-3.0 | Ported in part: episode-number parsing, the monitoring options and the file naming, naming settings, rename and folder move of the series library, and the colour theme (see its NOTICE) |
| [Radarr](radarr/NOTICE.md) | GPL-3.0 | Ported in part: movie library parsing and import, and the file and folder naming, naming settings and rename of the movie library (see its NOTICE) |
| [IMDb datasets](imdb/NOTICE.md) | IMDb's non-commercial terms (personal use; not a software licence) | **In use.** Each installation downloads `title.ratings.tsv.gz` itself for the IMDb rating; nothing is redistributed |
| [Prowlarr](prowlarr/NOTICE.md) | GPL-3.0 | Planned. Nothing copied |
| [Lidarr](lidarr/NOTICE.md) | GPL-3.0 | Ported in part: file-name parsing, the monitoring options, what a refresh keeps, and the track naming, naming settings and rename of the music library (see its NOTICE) |
| [Bazarr](bazarr/NOTICE.md) | GPL-3.0 | Planned. Nothing copied. Its vendored libraries need their own check |
| [Byparr](byparr/NOTICE.md) | GPL-3.0 | Reference only: the `/v1` protocol shape. Nothing copied |
| [autobrr](autobrr/NOTICE.md) | GPL-2.0-or-later | Planned. Nothing copied. "Or later" confirmed in its source headers |
| [Jackett](jackett/NOTICE.md) | GPL-2.0, **no version stated**; section 9 relied on, version 3 chosen (Fouchger, 2027-01-01) | May be ported, Jackett's own files only (not the Prowlarr/Indexers repository). Nothing copied yet |
| [cross-seed](cross-seed/NOTICE.md) | Apache-2.0 | Planned. Nothing copied |
| [qbit_manage](qbit_manage/NOTICE.md) | MIT | Planned. Nothing copied |
| [camoucat](camoucat/NOTICE.md) | MPL-2.0 | **In use**, unmodified, in the solver image: the browser tier (see [locksmith](locksmith/NOTICE.md)) |
| [camoucore](camoucore/NOTICE.md) | MIT | **In use**, unmodified, in the solver image: launches the browser (see [locksmith](locksmith/NOTICE.md)) |
| [camouwolf](camouwolf/NOTICE.md) | BSD-3-Clause | Not used. Optional second browser tier later; nothing copied |

"Planned" entries exist so the licence is known before the first line is ported. Add the licence text to `LICENSES/`
at the first port of a project whose licence is not GPL-3.0 (only Seerr's is there today).

**Not covered.** Readarr, rreading-glasses and cfsolver-py are in the V1 ledger but have no local copy here to check,
so they have no entry. **qBittorrent** and **Gluetun** are only run as their official Docker images and called
through their published APIs; none of their source is copied, so they need no entry. The Go modules in `go.mod`
and the container images in `docker-compose.yml` are not covered by this ledger; see `TODO.md`.

## Code from the owner's own V1 repository

These files were ported from [Castrarium_V1](https://github.com/Fouchger/Castrarium_V1), which has the same author, so
they are GPL-3.0 like the rest of Castrarium and need no third-party notice. They are listed so the origin is not lost.

| Castrarium file | Ported from | Origin statement in the file |
|---|---|---|
| `internal/dockerctl/dockerctl.go` | V1 `internal/dockerctl` | Yes: "Ported from Castrarium V1 (internal/dockerctl), same author, GPL-3.0" |
| `scripts/setup-shared-drive.sh` | V1 branch `V1_20261228`, `scripts/setup-shared-drive.sh` (small wording changes), per the developer who ported it; not checked by the docs owner | Yes: "Ported from Castrarium V1 (Fouchger/Castrarium_V1, branch V1_20261228, scripts/setup-shared-drive.sh), same author; Castrarium is GPL-3.0" (added in PR #24) |
| `internal/server/folders_api.go` | V1's Settings > Folders backend | Yes: "Ported from Castrarium V1" |
| `web/static/js/folders.js` | V1's Settings > Folders page (layout only) | Yes: "Layout follows Castrarium V1's Settings > Folders" |
| `release/install.sh` | V1's installer (modelled on it, not copied line for line) | Yes: "Modelled on the installer of Castrarium V1" |
| `solver/app/certpin.py`, `errors.py` and their tests | V1 branch `V1_20261228`, `cfsolver-py/app/` (unchanged); the rest of `solver/app/` was rewritten from the same design | Yes: see `locksmith/NOTICE.md` |

## Rules for a port

1. A file that closely translates or copies an upstream file says so in its own header comment, naming the project
   and the upstream file.
2. A specific port (one function, one API shape, one component, one data file) gets a dated row in that project's
   `NOTICE.md`, with the upstream commit it was taken from.
3. Check the licence **before** porting: the `NOTICE.md` must say the project is compatible. If it says
   unresolved, stop and ask.
4. The combined work stays GPL-3.0. Permissive code (MIT, BSD, Apache-2.0) folds in; keep its notice. Do not relicense
   GPL code under something more permissive. Code whose licence says "version 2 only" cannot be combined with GPL-3.0 code. Code under the plain GPL-2.0 text with no version stated can be, by relying on section 9 of that licence, but only through a recorded decision by Fouchger in the project's NOTICE (today: Jackett).
5. Copying an upstream file as it is (an image, a data file) needs a row too, and its notice must go with it.

## Bundled images

Every third-party logo in `web/static/img/` (the ten in `img/ext/` and the Plex, Jellyfin, Emby, Letterboxd and Simkl
files) is identical to a file in Seerr's `src/assets`, ignoring line endings. Seerr's MIT licence covers Seerr's own
work, **not the logos**: each mark belongs to its owner, who sets their own rules for showing it (TMDB, for example,
requires its logo and an attribution line wherever its data is shown). Each file's source and the terms found are in
[logos.md](logos.md); the terms of Plex, Trakt, Letterboxd and Simkl could not be read yet.

## Go modules and container images

- [go-modules.md](go-modules.md): every Go package in the binary with its licence. It is generated: run
  `scripts/licence-report.sh` (Docker only) and commit the result. The release's `propose` step fails when the committed file is out of date.
- [container-images.md](container-images.md): the images `docker-compose.yml` runs, which of them Castrarium ships, and
  their licences.
  Redis 8 is used unmodified, as a separate container, under its AGPL-3.0 option (decision recorded there, with what would change it).

## Open items

They are in [`TODO.md`](../TODO.md) (the temporary TMDB key and TMDB attribution, and source headers), so there is one list. Jackett is covered by a recorded decision (section 9 of the GPL version 2), see [jackett/NOTICE.md](jackett/NOTICE.md); asking its maintainers to confirm "or later" is optional and waits for Fouchger; the logo terms still to read are at the end of [logos.md](logos.md).
