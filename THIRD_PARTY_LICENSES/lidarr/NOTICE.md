# Lidarr

- **Upstream:** https://github.com/Lidarr/Lidarr
- **Licence:** GPL-3.0
- **Copyright:** Held by the project's contributors (the licence file carries only the standard FSF text)
- **Verified:** 2026-12-31, by reading the `LICENSE.md` file of a local clone at `f6025269321d` (commit date 2026-12-20)
- **Status in Castrarium:** Partly ported (music library, see Ports)

## Compatibility with Castrarium's GPL-3.0

GPL-3.0 is the same licence as Castrarium's own ([`LICENSE`](../../LICENSE)), so code can be combined and distributed under it. Copyleft is inherited: the combined work stays GPL-3.0.

## What Castrarium takes from it

File-name parsing, the "Monitor" choices and what an artist refresh keeps are translated from it. Music library management is the reference.

## When code is ported

Follow the [rules in the ledger](../README.md#rules-for-a-port): name this project and the upstream file in the
ported file's header, add a dated row here with the upstream commit, and add the licence text to `../LICENSES/` if
it is not GPL-3.0.

## Ports

| Date | Castrarium file | Upstream file (commit `f6025269321d`) | What |
|---|---|---|---|
| 2026-12-31 | `internal/server/library_music_scan.go` | `src/NzbDrone.Core/Parser/Parser.cs`, `Parser/QualityParser.cs`, `Music/Services/RefreshArtistService.cs`, `Music/Services/RefreshAlbumService.cs`, `Music/Model/MonitoringOptions` | Track and disc numbers and audio formats in a file name; which albums the standard metadata profile keeps; what a refresh keeps and adds; what each "Monitor" choice selects |
| 2026-12-31 | `internal/server/library_music_import.go` | `src/NzbDrone.Core/RootFolders/RootFolderService.cs`, `MetadataSource/SkyHook/SkyHookProxy.cs` | Unmapped folders of a root folder, and looking each up on MusicBrainz (Castrarium's own code, same behaviour) |
| 2027-01-01 | `internal/server/library_music_cover.go` | `src/NzbDrone.Core/MediaCover/MediaCoverService.cs`, `src/Lidarr.Api.V1/MediaCovers/MediaCoverController.cs` | Where album covers are kept (one folder per library album), when they are fetched (when an artist is added or refreshed, never when a page asks), serving only files that are on disk, and deleting an album's covers with the album or artist (Castrarium's own code, same behaviour) |
| 2027-01-01 | `internal/server/library_music_coverproxy.go` | `src/NzbDrone.Core/MediaCover/MediaCoverProxy.cs`, `src/Lidarr.Http/Frontend/Mappers/MediaCoverProxyMapper.cs` | Covers of artists that are not in the library yet: the server makes a hash for each, remembers it for 24 hours, serves the image behind that hash and stores nothing (Castrarium's own code, same behaviour) |
| 2027-01-02 | `internal/organize/music.go` | `src/NzbDrone.Core/Organizer/FileNameBuilder.cs`, `Organizer/NamingConfig.cs` | The default track (single and multi-disc) and artist formats and the music name tokens |
| 2027-01-02 | `internal/server/library_music_rename.go` | `src/NzbDrone.Core/MediaFiles/RenameTrackFileService.cs`, `MediaFiles/TrackFileMovingService.cs` | Preview the new names, then rename; files stay inside the artist folder and nothing is overwritten |
| 2027-01-02 | `internal/organize/config.go`, `internal/server/library_naming_api.go` | `src/NzbDrone.Core/Organizer/NamingConfig.cs`, `Organizer/FileNameBuilder.cs` | The naming settings (track, multi-disc and artist formats, colon replacement) and their sample names |
