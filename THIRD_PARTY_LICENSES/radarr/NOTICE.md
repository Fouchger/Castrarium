# Radarr

- **Upstream:** https://github.com/Radarr/Radarr
- **Licence:** GPL-3.0
- **Copyright:** Held by the project's contributors (the licence file carries only the standard FSF text)
- **Verified:** 2026-12-31, by reading the `LICENSE` file of a local clone at `214e453efb4a` (commit date 2026-12-28)
- **Status in Castrarium:** Ported in part (see the table below)

## Compatibility with Castrarium's GPL-3.0

GPL-3.0 is the same licence as Castrarium's own ([`LICENSE`](../../LICENSE)), so code can be combined and distributed under it. Copyleft is inherited: the combined work stays GPL-3.0.

## What Castrarium takes from it

The folder-name and quality parsing and the unmapped-folder import flow of the movie library are translated (see below). The rest of the movie library, import, search and grab, naming and collections behaviour is the reference.

## When code is ported

Follow the [rules in the ledger](../README.md#rules-for-a-port): name this project and the upstream file in the
ported file's header, add a dated row here with the upstream commit, and add the licence text to `../LICENSES/` if
it is not GPL-3.0.

## Ports

| Date | Castrarium file | Upstream file (commit `214e453efb4a`) | What |
|---|---|---|---|
| 2026-12-31 | `internal/server/library_movies_parse.go` | `src/NzbDrone.Core/Parser/QualityParser.cs`, `MetadataSource/SkyHook/SkyHookProxy.cs`, `MediaFiles/DiskScanService.cs` | Quality names from a file name; id, title and year from a folder name; which files are extras or samples |
| 2026-12-31 | `internal/server/library_movies_import.go` | `src/NzbDrone.Core/RootFolders/RootFolderService.cs`, `MetadataSource/SkyHook/SkyHookProxy.cs` | Unmapped folders of a root folder, and looking each up on TMDB (Castrarium's own code, same behaviour) |
| 2027-01-01 | `internal/organize/naming.go` | `src/NzbDrone.Core/Organizer/FileNameBuilder.cs`, `Organizer/NamingConfig.cs` | The default movie file and folder formats, the movie name tokens and CleanFileName |
| 2027-01-01 | `internal/server/library_movies_rename.go` | `src/NzbDrone.Core/MediaFiles/RenameMovieFileService.cs`, `MediaFiles/MovieFileMovingService.cs` | Preview the new names, then rename; files stay inside the movie folder and nothing is overwritten |
| 2027-01-02 | `internal/organize/config.go`, `internal/server/library_naming_api.go` | `src/NzbDrone.Core/Organizer/NamingConfig.cs`, `Organizer/FileNameBuilder.cs` | The naming settings (formats, colon replacement) and their sample names |
| 2027-01-02 | `internal/server/library_movies_import.go` (Monitor choices), `internal/db/migrations/0018_movie_collection_monitored.sql` | `src/NzbDrone.Core/Movies/MonitoringOptions.cs`, `Movies/MovieScannedHandler.cs`, `Movies/RefreshMovieService.cs` | The Movie Only, Movie and Collection and None choices of an added movie; Movie and Collection is kept on the movie when it belongs to a collection (Radarr sets the collection's Monitored flag) |
| 2027-01-01 | `internal/organize/extras.go` | `src/NzbDrone.Core/Extras/Subtitles/SubtitleFileExtensions.cs`, `Extras/Subtitles/ExistingSubtitleImporter.cs`, `Extras/Subtitles/SubtitleService.cs` (`MoveFilesAfterRename`) | Subtitle files beside a video are renamed with it: which extensions, that a file belongs to the video whose name it starts with, and that the part after the name is kept |
| 2027-01-02 | `web/static/js/movies.js`, `web/static/js/filters.js`, `internal/db/migrations/0023_movie_more_metadata.sql` | `frontend/src/Movie/Index/` (the Movies index: Posters, Table and Overview views, Options, Sort, Filter and Custom Filters menus) | Layout, menu names and the filter and sort lists follow Radarr; written fresh in plain JavaScript, no code copied. Radarr is GPL-3.0. #432 |
| 2027-01-02 | `internal/server/quality_defs.go`, `internal/server/quality_profiles.go`, `web/static/js/profiles.js`, `internal/db/migrations/0026_quality_profile_rules.sql` | `src/NzbDrone.Core/Qualities/Quality.cs`, `Profiles/Qualities/QualityProfileService.cs`, `frontend/src/Settings/Profiles/Quality/` | The quality list and order, the WEB groups, the stock profiles, and the profile editor rules (upgrades, cutoff, groups, checks) | Lists and rules mirrored, code written anew |
