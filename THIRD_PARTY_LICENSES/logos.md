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
| `jellyfin-icon.svg` | Jellyfin | `src/assets/services/jellyfin-icon.svg` | The file carries its own notice: copyright Jellyfin contributors, **CC BY-SA 4.0** (`https://creativecommons.org/licenses/by-sa/4.0/`). Keep that header in the file. CC BY-SA does not license trademarks **The branding guide (see the banner row) allows the logo for interoperability.** |
| `jellyfin.svg` (also `ext/jellyfin.svg`) | Jellyfin | `.../services/jellyfin.svg` (the "banner-dark" logo) | No notice in the file. Jellyfin's branding repository (`github.com/jellyfin/jellyfin-ux`) is CC BY-SA 4.0, and its LICENSE says trademark rights are not licensed. Its branding guide (docs.jellyfin.org) was **not read** **Branding guide read (2027-01-01, jellyfin.org/docs/general/contributing/branding):** the logo may be used "as an indication of interoperability", for example a player listing Jellyfin as a media source. It must not be used as one's own logo, to claim affiliation, or to promote piracy. Castrarium uses it only as the label of the Jellyfin sign-in and link button, which is the permitted case. |
| `emby.svg` (also `ext/emby.svg`), `emby-icon-only.svg` | Emby | `.../services/emby.svg`, `emby-icon-only.svg` | No notice in the files. Emby's terms of service (emby.media/terms.html) say the trademarks belong to Emby or its licensors and grant no logo right. **No press kit or brand page found.** Where Emby publishes its logo is unknown **Looked for a brand or press page (2027-01-01):** emby.media and dev.emby.media link only to Terms, Privacy, downloads and docs; the public MediaBrowser/Emby.Resources repository says only that its genre images are free for non-commercial use with credit. **No published rule for the Emby logo was found**, so the position is the one above: nominative use as the label of the Emby link, no licence either way. Fouchger to decide whether to ask Emby. |
| `plex.svg` (also `ext/plex.svg`) | Plex | `.../services/plex.svg` | No notice in the file (an Adobe Illustrator export). Plex's brand guidelines could **not be read** (plex.tv answers 403 even in a real browser pane, checked 2027-01-01) |

## Link and rating services (`web/static/img/ext/`)

| Files | Brand | Source file in Seerr | Terms found |
|---|---|---|---|
| `tmdb.svg`, `tmdb_logo.svg` | TMDB | `src/assets/services/tmdb.svg`, `src/assets/tmdb_logo.svg` | TMDB's API terms (themoviedb.org/api-terms-of-use, 2023-10-20) require using its logo to identify the use of TMDB, less prominent than the app's own, with this notice shown: "This [product] uses TMDB and the TMDB APIs but is not endorsed, certified, or otherwise approved by TMDB." Tracked in `TODO.md` |
| `imdb.svg` | IMDb | `.../services/imdb.svg` | IMDb's page on its data covers data, not logos: limited non-commercial use, with "Information courtesy of IMDb (https://www.imdb.com). Used with permission." No logo terms found |
| `rt.svg`, `rt_fresh.svg`, `rt_rotten.svg`, `rt_aud_fresh.svg`, `rt_aud_rotten.svg` | Rotten Tomatoes | `.../services/rt.svg`, `src/assets/rt_*.svg` | Fandango's general terms (updated 2026-07-06) name the brand but have no rules for third-party logo use. None found |
| `trakt.svg` | Trakt | `.../services/trakt.svg` | Trakt's branding page could **not be read** (trakt.tv/branding shows a Cloudflare bot check that the browser pane cannot pass, checked 2027-01-01) |
| `tvdb.svg` | TheTVDB | `.../services/tvdb.svg` | TheTVDB's API page requires a link back and the line "Metadata provided by TheTVDB. Please consider adding missing information or subscribing." The page offers two brand logos with no licence text; approval goes through TheTVDB |
| `letterboxd.svg` | Letterboxd | `.../services/letterboxd.svg` | A Sketch export ("letterboxd-logo-alt-neg") with no notice. **Read 2027-01-01 (letterboxd.com/about/brand):** the logo assets on that page may be used "to link to our platform or in editorial content", but not in commercial endeavours or in a way that suggests affiliation. Castrarium links to Letterboxd, which is the permitted use. Letterboxd supplies its own official files (a.ltrbxd.com/logos/); the file here is Seerr's copy and was not compared with them. |
| `simkl.svg` | Simkl | `.../services/simkl.svg` | No notice in the file. **Read 2027-01-01 (simkl.com/about/branding):** Simkl's artwork may be used to identify an actual integration or link to simkl.com, kept separate from the app's own logo and no more prominent than it, using the original files: do not redraw, crop, recolour, outline or combine them with another logo. Simkl also offers "Powered by Simkl" badges. Open: the link in title.js goes to api.simkl.com/redirect, not simkl.com, and the file here was not compared with Simkl's originals. |

## What is still open

- **Plex and Trakt: still unread.** Both block automated and in-app browsers. Someone needs to open plex.tv's brand
  guidelines and trakt.tv/branding in a normal browser and add what they say here.
- Emby has no published logo rule (see its row); Fouchger to decide whether to ask them.
- Simkl: point the Simkl link at simkl.com, or accept the API redirect; compare `simkl.svg` with Simkl's originals.
- Jellyfin icon and banner: the branding guide is read and allows this use. Closed.
- Letterboxd: allowed for linking. Closed, apart from comparing the file with Letterboxd's official one.
- The TMDB, IMDb and TheTVDB notices are shown by PR #164 (issue #162), which also removes the duplicate
  `ext/plex.svg`, `jellyfin.svg` and `emby.svg`.
- If a brand's terms turn out not to allow the logo, replace it with a plain text label. Nothing has been replaced;
  no brand read so far disallows its logo.
