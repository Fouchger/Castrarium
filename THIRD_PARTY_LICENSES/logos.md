# Logos and brand images

Where each logo in `web/static/img/` comes from, and what is known about the right to show it. Checked 2027-01-01.
Every file below is byte-for-byte identical (ignoring line endings) to a file in **Seerr**'s `src/assets`
(clone at commit `40978f2`), which is how Castrarium got them. Castrarium's own logos (`castrarium-icon.svg`,
`logo_*.svg`, `poster-empty.svg`) are its own work and are not listed.

**Seerr's MIT licence covers Seerr's own code and artwork, not other companies' logos.** A brand's logo stays under
its owner's terms wherever it is copied from. Showing a logo as the label of the matching sign-in or link button is the
normal, nominative use; none of the owners is affiliated with Castrarium and none endorses it.

## Media servers

| Files | Brand | Source file in Seerr | Terms found |
|---|---|---|---|
| `jellyfin-icon.svg` | Jellyfin | `src/assets/services/jellyfin-icon.svg` | The file carries its own notice: copyright Jellyfin contributors, **CC BY-SA 4.0** (`https://creativecommons.org/licenses/by-sa/4.0/`). Keep that header in the file. CC BY-SA does not license trademarks |
| `jellyfin.svg` (also `ext/jellyfin.svg`) | Jellyfin | `.../services/jellyfin.svg` (the "banner-dark" logo) | No notice in the file. Jellyfin's branding repository (`github.com/jellyfin/jellyfin-ux`) is CC BY-SA 4.0, and its LICENSE says trademark rights are not licensed. Its branding guide (docs.jellyfin.org) was **not read** |
| `emby.svg` (also `ext/emby.svg`), `emby-icon-only.svg` | Emby | `.../services/emby.svg`, `emby-icon-only.svg` | No notice in the files. Emby's terms of service (emby.media/terms.html) say the trademarks belong to Emby or its licensors and grant no logo right. **No press kit or brand page found.** Where Emby publishes its logo is unknown |
| `plex.svg` (also `ext/plex.svg`) | Plex | `.../services/plex.svg` | No notice in the file (an Adobe Illustrator export). Plex's brand guidelines could **not be read** (the site refused the request) |

## Link and rating services (`web/static/img/ext/`)

| Files | Brand | Source file in Seerr | Terms found |
|---|---|---|---|
| `tmdb.svg`, `tmdb_logo.svg` | TMDB | `src/assets/services/tmdb.svg`, `src/assets/tmdb_logo.svg` | TMDB's API terms (themoviedb.org/api-terms-of-use, 2023-10-20) require using its logo to identify the use of TMDB, less prominent than the app's own, with this notice shown: "This [product] uses TMDB and the TMDB APIs but is not endorsed, certified, or otherwise approved by TMDB." Tracked in `TODO.md` |
| `imdb.svg` | IMDb | `.../services/imdb.svg` | IMDb's page on its data covers data, not logos: limited non-commercial use, with "Information courtesy of IMDb (https://www.imdb.com). Used with permission." No logo terms found |
| `rt.svg`, `rt_fresh.svg`, `rt_rotten.svg`, `rt_aud_fresh.svg`, `rt_aud_rotten.svg` | Rotten Tomatoes | `.../services/rt.svg`, `src/assets/rt_*.svg` | Fandango's general terms (updated 2026-07-06) name the brand but have no rules for third-party logo use. None found |
| `trakt.svg` | Trakt | `.../services/trakt.svg` | Trakt's branding page could **not be read** (the site refused the request) |
| `tvdb.svg` | TheTVDB | `.../services/tvdb.svg` | TheTVDB's API page requires a link back and the line "Metadata provided by TheTVDB. Please consider adding missing information or subscribing." The page offers two brand logos with no licence text; approval goes through TheTVDB |
| `letterboxd.svg` | Letterboxd | `.../services/letterboxd.svg` | A Sketch export ("letterboxd-logo-alt-neg") with no notice. Letterboxd's pages could **not be read** (the site refused the request) |
| `simkl.svg` | Simkl | `.../services/simkl.svg` | No notice in the file. Simkl's site could **not be read** (the site refused the request) |

## What is still open

- Read the pages that refused automated requests (Plex, Trakt, Letterboxd, Simkl) and Jellyfin's branding guide in a
  normal browser, and add what they say here.
- Emby: find where the logo is meant to be obtained.
- Show the TMDB notice and the TheTVDB and IMDb attribution lines wherever that data is shown (`TODO.md`).
- `web/static/img/ext/plex.svg`, `jellyfin.svg` and `emby.svg` are the same files as the ones in `web/static/img/`.
  One copy of each would do; that is a code change and is left for a separate task.
- If a brand's terms turn out not to allow the logo, replace it with a plain text label. Nothing has been replaced.
