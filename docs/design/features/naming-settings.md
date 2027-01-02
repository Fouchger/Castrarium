# Feature: Naming settings (Preview Rename)

| | |
|---|---|
| Status | Implemented |
| Owner | Fouchger |
| Verified against | `d2374e1` (`dev`), `internal/organize/config.go`, `internal/organize/defaults.go`, `internal/organize/naming.go`, `internal/server/library_naming_api.go`, migration `0016_naming_config.sql`, `web/static/js/naming.js` |
| Issues | [#168](https://github.com/Fouchger/Castrarium/issues/168), [#85](https://github.com/Fouchger/Castrarium/issues/85) (file management, closed by this slice) |
| Related | Preview Rename in [Series](series-library.md#5a-renaming-files-preview-rename), [Movies](folders-and-movies.md#4-the-movies-library) and [Music](music-library.md#6a-renaming-files-preview-rename), [HTTP API](../reference/api.md#naming-settings), user wording in [Naming](../../wiki/Naming.md) |

## 1. Summary

**Settings > Naming** (`#/settings/naming`, administrators only) chooses how Preview Rename names files and folders, like
the Media Management pages of Sonarr (series), Radarr (movies) and Lidarr (music). There is one set of settings for each
of the three apps. Nothing is renamed by changing them: files are renamed only when someone opens Preview Rename on an
item and ticks them (see the three pages above). With nothing saved, Sonarr's, Radarr's and Lidarr's defaults are used, and they give exactly the names the first Preview Rename releases gave.

## 2. The settings

| Setting | Series | Movies | Music |
|---|---|---|---|
| Rename (on by default) | Rename Episodes | Rename Movies | Rename Tracks |
| Replace Illegal Characters (on) and Colon Replacement (`smart`) | yes | yes | yes |
| Multi-Episode Style (`prefixedRange`) | yes | | |
| File formats | Standard, Daily, Anime episode | Standard movie | Standard track, Multi-disc track |
| Folder formats | Season, Specials, Series | Movie | Artist |

- **Rename** is stored, and governs files Castrarium imports itself: the importer of finished downloads (#138, PR #522) uses the names and, with Rename Movies or Rename Episodes off, keeps the downloaded name. **Preview Rename always works, and only on the files you tick**, whatever this toggle says.
- **Replace Illegal Characters** on: `\ / < > ? * | "` are replaced as Sonarr does (`+`, `+`, nothing, nothing, `!`, `-`, nothing, nothing). Off: those characters and colons are simply dropped.
- **Colon Replacement:** `delete`, `dash`, `spaceDash`, `spaceDashSpace` or `smart` (`: ` becomes ` - `, a bare `:` becomes `-`). With illegal characters off, colons are deleted.
- **Multi-Episode Style** (for a file with several episodes, the `S{season}E{episode}` part only): `extend` (`S01E01-02-03`), `duplicate` (`S01E01.S01E02`), `repeat` (`S01E01E02`), `scene` (`S01E01-E02`, and `S01E01-E02-E03` for three), `range` (`S01E01-02`, first and last) and `prefixedRange` (`S01E01-E02`, and `S01E01-E03` for three; the default). **Deviation from Sonarr:** `duplicate` joins the episodes with a `.` instead of reading the separator from the format.
- **Tokens.** Series: `{Series Title}`, `{Series CleanTitle}`, `{Series TitleYear}`, `{season}`, `{episode}`, `{Episode Title}`, `{Air-Date}`, `{Quality Full}`, `{Quality Title}`. Movies: `{Movie Title}`, `{Movie CleanTitle}`, `{Release Year}`, `{ImdbId}`, `{TmdbId}` (Radarr's names, #434; a movie with no IMDb id gets no empty brackets), `{Quality Full}`, `{Quality Title}`. Music: `{Artist Name}`, `{Artist CleanName}`, `{Album Title}`, `{Album CleanTitle}`, `{Release Year}`, `{Track Title}`, `{Track CleanTitle}`, `{track}`, `{medium}`, `{Medium Format}` (always "Disc"). A number token takes zero padding (`{season:00}`).
- **Defaults.** Standard and anime episode `{Series Title} - S{season:00}E{episode:00} - {Episode Title} {Quality Full}`; daily `{Series Title} - {Air-Date} - {Episode Title} {Quality Full}`; season folder `Season {season}`; specials folder `Specials`; series folder `{Series Title}`. Movie `{Movie Title} ({Release Year}) {Quality Full}`, folder `{Movie Title} ({Release Year}) ({ImdbId})`, for example "10 Things I Hate About You (1999) (tt0147800)" (#434, as Fouchger confirmed; it used to be `{Movie Title} ({Release Year})`). **A Naming page that was saved before keeps the folder format it saved**; the new default applies until someone saves their own. Preview Rename proposes nothing for a folder that already has the name the format gives, and proposes the corrected name when the stored IMDb id differs. Track `{Album Title} ({Release Year})/{Artist Name} - {Album Title} - {track:00} - {Track Title}`; multi-disc track `{Album Title} ({Release Year})/{Medium Format} {medium:00}/{Artist Name} - {Album Title} - {track:00} - {Track Title}`; artist folder `{Artist Name}`. **A `/` in a music track format starts a folder** (each part is cleaned on its own); in every other format a slash is refused.
- **Which format is used.** A series marked **Anime** uses the anime format, a **Daily** series uses the daily format for an episode that has an air date, and everything else the standard format. The season folder is used when the series' Season Folder setting is on.
- **Not used yet.** The series folder and artist folder formats are stored and can be edited, but Preview Rename does not rename those folders (the page says so). The movie folder format is used when the person ticks the folder.

## 3. Validation

Every save, and every live example, is checked first, so a renamed file can still be read by the scan. A 400 (or, for the example route, `{error}`) names the first problem: the colon replacement or style is not one of the allowed values; a format is empty, over 300 characters, has an unclosed `{` or `}`, contains `..`, a backslash or a leading slash, contains a slash where only music track formats may; has a token that is not known (`{x}`); or lacks a token the scan needs (`{season}` and `{episode}` for standard and anime episodes, `{Air-Date}` for daily, `{season}` for the season folder, `{Movie Title}` for the movie file, `{track}` for tracks, and `{medium}` too for multi-disc tracks).

## 4. Data and API

Migration `0016_naming_config.sql`: table `naming_config` (`media_type` `series`, `movie` or `music`, primary key; `config` JSONB; `updated_at`). One row per app; **no row means the defaults**, and a saved row that lacks a field keeps that field's default. [API](../reference/api.md#naming-settings): `GET /settings/naming` (any signed-in user), `PUT /settings/naming/{media}` and `POST /settings/naming/{media}/example` (`MANAGE_SETTINGS`). Rename's three plan functions read the saved settings every time (`library_series_rename.go`, `library_movies_rename.go`, `library_music_rename.go`).

## 5. Page

Three tabs (TV Series, Movies, Music), each with the toggle, the two replacement selects, the formats with a one-line hint of what each needs, the list of tokens, **live example names** as you type (single, multi-episode and daily episode, season and specials folder; movie file and folder; single-disc and multi-disc track and artist folder), **Save** and **Reset to Defaults**. The examples come from the server, so they are the real result.

## 6. Tests

`TestNamingSettings` in `internal/organize` (every multi-episode style and colon mode, dropped illegal characters, anime, a custom music format, a table of validation cases) and a server test (defaults, permissions, 404 for an unknown media type, the validation message, examples, save, Preview Rename using the saved format). The page was checked in a browser on a throw-away instance: it loads, the Music tab shows the defaults and live examples, and saving a format without `{track}` shows the message.

## 7. Known gaps

- The Rename toggle governs the import of finished downloads (#138); it has no other effect, and Rename Tracks has none yet (music is not imported).
- The series folder and artist folder formats are stored but not applied.
- Sonarr's remaining tokens (for example release group, audio and video codec, and the `{Original Title}` family) are not offered.
