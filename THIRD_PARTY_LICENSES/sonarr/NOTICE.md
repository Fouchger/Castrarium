# Sonarr

- **Upstream:** https://github.com/Sonarr/Sonarr
- **Licence:** GPL-3.0
- **Copyright:** Held by the project's contributors (the licence file carries only the standard FSF text)
- **Verified:** 2026-12-31, by reading the `LICENSE.md` file of a local clone at `47a64489a6ae` (commit date 2026-12-29)
- **Status in Castrarium:** Partly ported (series library, see Ports)

## Compatibility with Castrarium's GPL-3.0

GPL-3.0 is the same licence as Castrarium's own ([`LICENSE`](../../LICENSE)), so code can be combined and distributed under it. Copyleft is inherited: the combined work stays GPL-3.0.

## What Castrarium takes from it

Episode-number parsing and the "Monitor" choices for the series library are translated from it. The series library, quality profiles, decision rules, naming and import behaviour are the reference for Castrarium's own series management.

## When code is ported

Follow the [rules in the ledger](../README.md#rules-for-a-port): name this project and the upstream file in the
ported file's header, add a dated row here with the upstream commit, and add the licence text to `../LICENSES/` if
it is not GPL-3.0.

## Ports

| Date | Castrarium file | Upstream file (commit `47a64489a6ae`) | What |
|---|---|---|---|
| 2026-12-31 | `internal/server/library_series_scan.go` | `src/NzbDrone.Core/Parser/Parser.cs`, `Tv/MonitoringOptions`, `Tv/EpisodeMonitoredService.cs` | Season and episode numbers in a file name (S01E02, S01E02E03, ranges, 1x02); what each "Monitor" choice selects |
| 2026-12-31 | `internal/server/library_series_import.go` | `src/NzbDrone.Core/RootFolders/RootFolderService.cs`, `MetadataSource/SkyHook/SkyHookProxy.cs` | Unmapped folders of a root folder, and looking each up on TMDB (Castrarium's own code, same behaviour) |
| 2027-01-01 | `internal/organize/naming.go` | `src/NzbDrone.Core/Organizer/FileNameBuilder.cs`, `Organizer/NamingConfig.cs` | The default episode, daily, season and specials formats, the name tokens, the multi-episode range (`S01E02-E03`) and CleanFileName (colon and bad-character replacement) |
| 2027-01-01 | `internal/server/library_series_rename.go` | `src/NzbDrone.Core/MediaFiles/RenameEpisodeFileService.cs`, `MediaFiles/EpisodeFileMovingService.cs` | Preview the new names, then rename; files stay inside the series folder and nothing is overwritten |
| 2026-12-31 | `web/static/css/theme.css` | `frontend/src/Styles/Themes/themes.css` (commit `f8e9c8e`, v5.0.0.3190, not the commit in this table's heading) | The colour theme; only the hue of the neutral and accent colours is changed (see the file header) |
| 2027-01-02 | `internal/server/library_move.go` | `src/NzbDrone.Core/Tv/MoveSeriesService.cs` | Moving the folder of a series (and here of a movie or artist) to the new root folder or path when it is changed with Move Files; the same-file-system rename instead of Sonarr's disk transfer |
| 2027-01-02 | `internal/server/library_series_order.go` | `src/NzbDrone.Core/Tv/SeasonType.cs`, `Tv/Series.cs` (`SeriesType`), `MetadataSource/SkyHook/SkyHookProxy.cs` | Choosing an alternate episode order of a series (DVD, absolute and so on) and numbering its seasons and episodes by it; the orders come from TMDB episode groups instead of Sonarr's own metadata service |
| 2027-01-02 | `internal/organize/config.go`, `internal/server/library_naming_api.go` | `src/NzbDrone.Core/Organizer/NamingConfig.cs`, `Organizer/FileNameBuilder.cs`, `Organizer/MultiEpisodeStyle.cs` | The naming settings (formats, colon replacement, multi-episode styles) and their sample names |
| 2027-01-01 | `internal/organize/extras.go` | `src/NzbDrone.Core/Extras/Subtitles/SubtitleFileExtensions.cs`, `Extras/Subtitles/SubtitleService.cs` (`MoveFilesAfterRename`) | Subtitle files beside an episode are renamed with it (same code as for movies) |
| 2027-01-01 | `web/static/js/series.js` (series page), `internal/server/library_series_rename.go` (`deleteFiles`) | `frontend/src/Series/Details/SeriesDetails.tsx`, `SeriesDetailsSeason.tsx`, `Episode/Editor/...` (Manage Episodes), `EpisodeRow`, `Series/Details/Season/SeasonTableOptions` | The series page toolbar (Manage Episodes, Series Monitoring), per-season Preview Rename and Manage Episodes icons, the episode table options (column choice) and details button, and the series type, tag, next airing and free space chips; deleting episode files is library-only (files inside the series folder) |
| 2027-01-02 | `internal/server/quality_defs.go`, `internal/server/quality_profiles.go`, `web/static/js/profiles.js`, `internal/db/migrations/0026_quality_profile_rules.sql` | `src/NzbDrone.Core/Qualities/Quality.cs`, `Profiles/Qualities/QualityProfileService.cs`, `frontend/src/Settings/Profiles/Quality/` | The quality list and order, the WEB groups, the stock profiles, and the profile editor rules (upgrades, cutoff, groups, checks) | Lists and rules mirrored, code written anew |
