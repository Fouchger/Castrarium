# Feature: the Music library

| | |
|---|---|
| Status | Implemented (library, monitoring flags, Library Import with import now and match later; no downloading) |
| Owner | Fouchger |
| Verified against | `0db656f` (`dev`), `internal/musicbrainz/client.go`, `internal/server/library_music_{api,import,scan}.go`, migration `0013_music_library.sql`, `web/static/js/music.js`, `web/static/js/library.js` |
| Issues | [#2](https://github.com/Fouchger/Castrarium/issues/2) |
| Related | [Series library](series-library.md) and [Movies library](folders-and-movies.md) (root folders, the shared import and scan code), [HTTP API](../reference/api.md#the-music-library), [data model](../reference/data-model.md), [configuration](../reference/configuration.md#outbound-connections) |

## 1. Summary

Castrarium's own music library, in the same shape as the Movies and Series libraries: artists, their albums and tracks are
rows in the database, and the audio files found in each artist folder are matched to them. Artists come **only from Library
Import**. Metadata comes from **MusicBrainz**, covers from the **Cover Art Archive**. The pages follow Lidarr's layout.
Nothing is downloaded, searched for, retagged or sent to Lidarr. Track files are renamed only when an administrator asks, after a preview (section 6a). The user's wording is in [Music](../../wiki/Music.md).

Non-goals today: downloading, indexer search, quality and metadata profiles, retag, rename without a preview, Manage Tracks, history, Manual
Import, Unmapped Files, custom filters, an "Add artist" search, and any music request flow.

## 2. Where the data comes from

| Data | Source | Who fetches it |
|---|---|---|
| Artist, release groups (albums), tracklists, ratings, genres | MusicBrainz web service, `https://musicbrainz.org/ws/2` | The server |
| Album covers | `https://coverartarchive.org/release-group/<id>/front-250` (lists) and `front-500` (headers) | **The server**, when an artist is added, imported or refreshed (never when a page asks), then kept on disk (see Covers). It follows the archive's redirect to archive.org hosts only |

**MusicBrainz client.** No key. One request at a time through a single limiter, 1.1 seconds apart. On HTTP 429 or 503 it
retries up to three times after 3, 6 and 9 seconds (it does not read `Retry-After`). Answers are cached **in memory** for 15
minutes (dropped entirely above 400 entries); a refresh skips the cache. Timeout 20 seconds, no redirects, link-local
addresses refused. It can only call `/artist`, `/release-group` and `/release` with lower-case UUIDs, so user input reaches
only query values. The `User-Agent` is `Castrarium/<version> ( https://github.com/Fouchger/Castrarium )`. The version is `server.Version`, set at build time (`-ldflags -X`, Docker `ARG VERSION`). The `dev-merge` workflow builds with `dev-<first 7 characters of the commit>`, a local build says `dev`, and a release re-tags the image built on `dev`, so a published release also reports `dev-<commit>`, not its release number. `inc` lists are sent with a literal `+` (`genres+ratings`), the way MusicBrainz reads them. The base URL, rate and cache time are not settings.

**Covers.** Covers belong to library albums, the way Lidarr keeps its MediaCover folder (`MediaCoverService.cs`). The page loads `/api/v1/library/covers/albums/{id}/{size}` for an album and `/api/v1/library/covers/artists/{id}/{size}` for an artist (its cover is the cover of its latest album) as lazy `<img>` tags, with the library ids (size 250 for lists, 500 for headers; any other size is 404). The routes only serve files already on disk, to any signed-in user, and answer 404 for anything not in the library, so a visitor cannot make the server download an arbitrary MusicBrainz id. The server fetches the covers when an artist is added, imported or refreshed (`storeAlbums`, the one place albums are written), at both sizes, from `https://coverartarchive.org/release-group/<mbid>/front-<size>`, in the background, so a cover can appear a moment after the artist is added (a reload shows it). Only what is missing is fetched. Files are kept in `<CASTRARIUM_CONFIG_DIR>/covers/albums/<album id>/cover-<size>.<ext>`. The archive sees only this server's address; a visitor's browser never contacts it. Redirects are followed only to archive.org (up to 3); the answer must be an image (jpeg, png, webp or gif) of at most 4 MB. "No cover" is kept as `cover-<size>.none` and tried again after 24 hours, at the next refresh; a failed download is tried again at the next refresh. A stored cover is served with `Cache-Control: private, max-age=86400`. Deleting an artist, or a refresh that drops an album MusicBrainz no longer lists, removes the album's cover folder. Once at start-up, and at the end of Update All, the cover folder is cleaned: files of the older layout (`<mbid>-<size>.<ext>`, straight in the folder) and folders of albums that no longer exist are removed, so after an upgrade each artist's covers are fetched again at its next refresh. A cover that fails to load becomes a grey gradient. **Candidates in Library Import** (artists not in the library yet) get a cover through a proxy modelled on Lidarr's `MediaCoverProxy` (`library_music_coverproxy.go`): each candidate carries `cover`, a server-made address `/api/v1/library/cover-proxy/<hash>`, where the hash is the SHA-256 of the artist's MusicBrainz id. Making the address costs no request. The server remembers each hash for 24 hours in memory (at most 2000 at once, the oldest dropped first; lost on restart). `GET /library/cover-proxy/{hash}` (any signed-in user) refuses a hash the server did not make (404 `Cover not found.`). For a known hash it finds the cover when the image is asked for: it looks up the artist's albums on MusicBrainz once (the answer is kept with the hash), takes the latest released standard album (the choice the library makes for an artist it holds), and streams that cover (always the 250 size) from the Cover Art Archive with the same 4 MB cap and redirect rule. **Nothing is stored.** An artist with no cover gives 404 `No cover.` and the page keeps its "?" box. A search itself makes no extra MusicBrainz request, and the images load one after another (MusicBrainz allows one request a second), so they appear in a short sequence. The browser still never contacts the archive. The links on the pages to
MusicBrainz, Last.fm and Discogs only open when clicked.

**Artists have no photo.** The picture is the front cover of the latest album released on or before today (else the
newest undated or future one).

**Which albums are kept.** Primary type Album, EP or Single, and **none** of these secondary types: compilation, soundtrack,
spoken word, interview, audiobook, live, remix, DJ-mix, mixtape/street, demo, audio drama, field recording. Broadcast and
Other never appear. This is not configurable.

## 3. How an artist gets in

Only by **Library Import** (section 6). There is no add-artist route and nothing is picked up from requests: no request kind
creates an artist, and `source` is always `import` (`request` and `manual` exist in the schema only). A root folder for
music is a [root folder](folders-and-movies.md#3-folders) whose kind is Music.

Import fetches the artist and **every** release group (100 per page, up to 20 pages), stores the albums, scans the folder
and applies the Monitor option. Tracklists are fetched later: when an administrator opens an album (anyone else sees what is stored), and in a background pass after import
or refresh for albums that have files (30 minutes at most, failures only logged).

## 4. Scanning

An artist with a root folder and no path looks for an immediate sub-folder of the root whose name, ignoring case and
punctuation and with a trailing `(mbid)` removed, equals the artist's name; it adopts it if it exists inside the root and no
other artist uses it. Only the database changes. **The scan reads no audio tags**; everything there comes from folder and file names. (Library Import does read tags, section 6.)

- **Layout.** Only files at least two levels down count: `<artist>/<album folder>/[CD n/]<file>`. Loose files directly in the
  artist folder are ignored, and so are non-audio files. There is no extras or sample exclusion. Symlinks and dot-folders
  are skipped.
- **Quality** is the file extension: `.flac` FLAC, `.mp3` MP3, `.m4a` and `.aac` AAC, `.ogg` and `.oga` OGG Vorbis, `.opus`
  Opus, `.wav` WAV, `.wma` WMA, `.ape` APE, `.alac` ALAC, `.wv` WavPack, `.aiff` and `.aif` AIFF. No bitrate. The "best"
  quality of an artist ranks FLAC, ALAC, WAV and AIFF, APE and WavPack, Opus, OGG, AAC and MP3, then WMA.
- **Track numbers** come from the file name: `CD2-03`, `1-05 Title`, `101` (disc 1, track 1, unless a `CD n` folder was
  seen), or a leading number (`01 - Title`). A `CD n`, `Disc n` or `Disk n` folder sets the disc. Files with no leading number
  are ignored.
- **Album match.** The album folder name loses trailing bracket groups, a year and a leading `Artist - `, then is compared
  to each album title: an exact match scores 4, a prefix (4 or more characters) 2, a whole-word contains 1, and a matching
  year adds 2. Highest score wins; a folder that matches nothing is not stored.
- A rescan upserts the files found, links each to its track when one has the same disc and number, and **deletes the file
  rows no longer present**; a missing folder removes them all. Refreshing an artist also **deletes an album that
  MusicBrainz no longer lists as a standard album, but only if it has no files**; an answer with no standard albums at all
  removes nothing (the albums already known are kept) and is not an error: an artist with only live records or compilations simply has no albums. Scans run on import, on `PUT` with a root or path change (with or without [Move Files](folders-and-movies.md#4a-move-files-101)), on Refresh & Scan and on Update All.
  Nothing runs on a timer.

## 5. Monitoring and counts

Monitoring is a flag on each album and the artist, and does nothing yet (no downloads). **Monitor** options set every
album of the artist:

| Option | Albums monitored |
|---|---|
| `all` | Every album |
| `future` | Release date missing or today and later |
| `missing` | Albums with no file |
| `existing` | Albums with at least one file |
| `latest` | The album released closest to today and not in the future (if none is released yet, the nearest upcoming one; undated albums come last) |
| `first` | The earliest-dated album |
| `none` | Nothing, and the artist becomes unmonitored |
| `noChange` | Accepted by `PUT .../monitoring`, does nothing; refused by Library Import |

Every option except `none` also sets the artist monitored. "Monitor New Albums" (`all` or `none`) applies only to albums
found on a later refresh: they are monitored if the artist is and the setting is `all`. Unmonitoring an artist unmonitors
every album; monitoring it again does not restore them. Monitoring an album also monitors the artist.

An album's track total is its tracklist once read, otherwise the number of distinct disc and track numbers among its files.
So an album that has never been opened and has no files counts as 0 of 0 and never shows as missing; **missing tracks only
appear for albums whose tracklist has been read**. The album table shows `- / -` until then.

## 6. Library Import for music

Admins only (the folder list is readable by any signed-in user). Same pages and flow as [Movies](folders-and-movies.md#5-library-import):
a start page of music root folders, then one page listing every unmapped folder (an immediate, non-hidden, non-system
sub-folder that is not an artist's path), a **Find Artist** button per row and **Search N Folders** for all of them.

- **Not an artist.** The lookup first classifies the folder (`kind`). A folder whose sub-folders each hold album folders with audio (so it is a library of artists) is `library`, and a folder with no audio the scanner can use is `empty`; neither is looked up (no MusicBrainz call), the row says "Not an artist" with the reason, and it cannot be imported. Audio files sitting loose in the root folder are counted and reported as `looseFiles` on the folder list.
- **Tags first (#265, #277).** For an artist folder, one file from each of up to **8 album folders** is read (`internal/audiotags`, new code with no new dependency: MP3 ID3v2.2/2.3/2.4, FLAC, Ogg Vorbis, Opus, MP4/M4A). The **album-artist MusicBrainz id** (else the artist id) that most of those files agree on selects the artist, whatever the folder is called, and is the preferred candidate (`selected`), and the response carries `tagged` (`mbid`, `name`, counts). This is a strong match, not a guarantee: a folder of mixed artists follows the majority. Files are only read, never written.
- **Match.** Otherwise a folder name ending in `(<mbid>)` or `[<mbid>]` gives that artist (a single candidate; an unknown id falls
  back to a name search), or a MusicBrainz search on the name, up to five candidates.
- **Honest MusicBrainz errors.** `musicbrainz.Error` carries a kind: busy (503), rateLimited (429), blocked (403), timeout, network or other, with the status. The lookup answers with a `problem` (`kind`, `status`, a sentence) instead of a bare 502, logs the real status, and the search box route answers 502 with that sentence. **A failed lookup no longer blocks the row:** if the tags named an artist, it is still offered, marked `fromTags` ("from the file tags"), so it can be imported without MusicBrainz confirming it; every failed row has **Try again**.
- **Probably the same artist.** The folder list marks `duplicateOf` when two folder names give the same set of artist names ("A & B", "A; B", "A feat. B" and a trailing id are treated alike, in any order). The later one is not ticked automatically and says so; looking it up clears that.
- **Import now, match later (#265 part 2, #286, migration `0019`).**
  - **Tagged folders import at once.** On Import, the server itself reads the tags of the folder (not the page's word for it); if they name the artist being imported, the artist is created from the tags alone (name from the tags, `match_state` not `ready`) and the import does not wait for MusicBrainz. When MusicBrainz failed in the last **60 seconds** (any failure sets a shared pause) the import does not even try it. When it answers, the details are read at once as before. The worker (below) reads the details and albums later.
  - **Untagged folders: Match later.** `POST /libraryimport/music/queue` takes 1 to **500** folders `[{path, monitor, monitorNewAlbums}]` and puts them in `library_match_queue` (a folder already queued is reset; a folder an artist already uses is skipped with a reason). A background worker (started with the music library, checking every **3 seconds**, one MusicBrainz request a second through the client's pacing) searches by the folder name (a trailing `(mbid)` is used) and imports the folder when there is an **exact name match** (the same strict rule as the page) that is not already in the library. Otherwise the row becomes `nomatch` with the reason (no artist of that name, or N near matches) and stays on the import page to search by hand. A folder that has disappeared is dropped.
  - **Failures are kept, shown and retried.** A busy (503), rate-limited (429), blocked (403) or timed-out answer keeps its own state (`busy`, `blocked`, `timeout`) and message. The next try comes after **30 seconds, doubling to at most 30 minutes** (a block waits **one hour**); **Retry** (`POST .../queue/{id}/retry`) and **Remove** (`DELETE .../queue/{id}`) are on the row. An artist whose details are still to come has the same states (`matching`, `busy`, `blocked`, `timeout`) and **Retry now** (`POST /library/artists/{id}/match/retry`); an artist id MusicBrainz does not know becomes `notfound` with a note and is **not retried**. A restart keeps all of this, because it is in the database.
  - **What the user sees.** The import page has a **Waiting for MusicBrainz** panel that refreshes itself and a **Match N folders later** button next to Search; rows show Match later; the artist page has a banner with Retry now while details are still to come.
  - **A limit the developer states:** an artist made from tags while MusicBrainz is down is monitored or not as the Monitor option says, but the finer album choices (Future, Missing, Existing, Latest, First) are **not applied to albums that arrive later**; they can be set on the artist afterwards.
  - **Tested:** `TestMusicImportNowMatchLater` (503 on import with no further requests, queue, worker leaves MusicBrainz alone while it fails, details and matching after recovery, no-match reason, 429 backoff and Retry, unknown id) and `TestMatchBackoff`; and in a browser on a throwaway stack with a MusicBrainz stub switched to 503 and back. **Not shown in the browser:** the banner on an artist page that is still waiting. Not tried against the real MusicBrainz.
- **`CASTRARIUM_MUSICBRAINZ_URL`** (optional) points the server at a MusicBrainz mirror or caching proxy (must start with `http://` or `https://`, else it is ignored with a warning; unset means `https://musicbrainz.org/ws/2`). It is read when the server starts.
- **Preselection is strict.** A candidate is chosen automatically only if its name equals the folder name (ignoring case and
  punctuation) and it is not already in the library; failing that, the first exact name even if it is in the library.
  **A near-miss is never picked**: the row says "No exact match. Pick one or search." and waits for the admin.
- **Import** takes up to **10** folders per call. Per folder: the path must be inside a music root. An artist that is
  already in the library **without** a folder is given the folder (no albums are re-fetched); one that has a folder is refused
  with its path; a folder another artist uses is refused. Otherwise the artist is created as above. Import never moves or
  renames files (the page now says files are only read).
- The language control is hidden for music, and the page no longer sends `language` to the music routes.

## 6a. Renaming files (Preview Rename)

The one place, besides the optional delete in section 7, where the music library writes to the disk: on an explicit action, after a preview, with Lidarr's default names (`internal/organize/music.go`, `library_music_rename.go`; it follows Lidarr's `RenameTrackFileService` and `TrackFileMovingService`, see the ledger). It works like the series one ([Series library, section 5a](series-library.md#5a-renaming-files-preview-rename)).

- **Preview.** `GET /library/artists/{id}/rename` (sign-in): `{items: [{fileId, album, from, to, status}]}`, paths relative to the artist folder. `status` is `rename`, `exists`, `conflict`, `missing` or `unknown`. `unknown` means the track's title is not known yet (the album's tracklist has not been read, see section 9), so the file is listed with no new name and left alone rather than renamed to a guess. Errors: 404 `Artist not found.`; 409 `This artist has no folder yet.`, `The artist folder is not there.` or `The artist folder is not inside a root folder.`
- **Apply.** `POST /library/artists/{id}/rename` (`MANAGE_SETTINGS`), body `{fileIds}` (1 to 5000, else 400). The names are worked out again, so a file that changed since the preview is skipped. Reply `{renamed, results: [{fileId, status}]}` (`renamed`, `exists`, `conflict`, `missing`, `unknown`, `failed` or `unchanged`). A renamed file's `relative_path` is updated and emptied folders are removed, but never the artist folder.
- **Names** come from the [Naming settings](naming-settings.md) (a `/` in the track format starts a folder); the defaults give `Album (Year)/Artist - Album - 01 - Title.ext`, and for an album that has files on more than one disc `Album (Year)/Disc 01/Artist - Album - 01 - Title.ext`. A file with no title, no album name or a track number of 0 gets no name at all and is listed as `unknown`. The year is the album's release year and is dropped with its brackets when unknown. Characters a name cannot hold are replaced as Sonarr and Lidarr do (`AC/DC` becomes `AC+DC`). Lidarr's `{Medium Format}` is the medium's format (`CD`, `Vinyl`); Castrarium does not store it, so it is always `Disc`, which the scan reads back as a disc folder.
- **The artist folder is not renamed**, and files stay inside it (the same mover as series and movies: no overwrite, no `..`, links not followed).
- **Scan reads the new names back.** `Artist - Album - 01 - Title` resolves to disc 1 (or the disc of its `Disc n` folder) and track 1, so a refresh after renaming keeps every file. Nothing is renamed by a scan or a refresh.

## 7. Deleting

`DELETE /library/artists/{id}` removes the artist, albums, tracks and file rows and keeps the files. With `deleteFiles=true`
and a path it runs `RemoveAll` on the artist folder, the only disk write in the music code. It is allowed only if the path
is strictly inside a registered music root (never the root itself) after symlinks are resolved, is a directory, and no other
artist's folder equals it or lies inside it, and the folder does not lie inside another artist's folder (409). A folder outside any music root is refused and the artist is **not** deleted. Bulk delete does the same
for each artist.

## 8. Availability elsewhere

A library artist does **not** change Discover, title pages or any request status: `title_state.go` and `requests_manage.go`
were not changed and read only the movie library. A music root folder in use cannot be deleted or have its kind changed.

## 9. Pages

- `#/music`: Posters (square covers, default), Table or Overview; sort (13 options), filter (All, Monitored Only,
  Unmonitored Only, Continuing Only, Ended Only, Missing Tracks), *Options* and *Table Options*, an A to Z bar when sorted by
  name. All artists load at once, no paging, and are sorted and filtered in the browser. A colour legend and totals sit under
  the posters. Choices are kept in the browser (`castrarium.musicView`). With Manage Settings: Update All, Select Artists (bulk
  Edit, Set Tags, Update Monitoring, Delete) and per-artist Refresh and Edit.
- `#/music/artist/{id}`: header, albums grouped Album, EP and Single, each with a monitor toggle, release date, rating and a
  `have / total` status; with Manage Settings Refresh & Scan, Preview Rename, Artist Monitoring, Edit and Delete. A Links menu opens MusicBrainz,
  Last.fm and Discogs. Footer: "Only albums, EPs and singles are listed."
- `#/music/album/{id}`: tracks per disc (`CD n`) with duration, file, quality and status, and links to the previous and next
  album. **Opened by an administrator it reads the tracklist from MusicBrainz the first time**; for anyone else it shows what is stored (no tracks until then).
- `#/music/import`, `#/music/import/{rootId}` or `all`: Library Import (Manage Settings).

## 10. Data and API

[Data model](../reference/data-model.md): `library_artists`, `library_albums`, `library_tracks`, `library_track_files`.
[API](../reference/api.md#the-music-library). Reading needs sign-in, writing `MANAGE_SETTINGS`.

## 11. Configuration and security

No new settings. New outbound hosts (server): `musicbrainz.org` and `coverartarchive.org` (with archive.org by redirect). No security-header change was needed. The editor and bulk-delete routes take up to 2000 artists, which fits the 16 KB body limit.

## 12. Tests

`TestParseTrackNumber` (including Lidarr's own names), `TestTrackPath` and `TestMusicRenameFiles` (two-disc and one-disc albums, an unknown title, permission, apply, disc folders, the emptied folder, a refresh that finds the files again), `TestAlbumFolderMatching`, `TestMusicLibraryImportEditDelete` and `TestMusicBrainzClient` (against a
stub). The test stub rejects an `inc` sent as `%2B`, but the live service was not checked. Not covered: the 429 retry path and the pages.

## 13. Known gaps

- Monitoring has no effect yet; there is no downloading, search or retag. Preview Rename leaves the artist folder and any sidecar files (for example `.lrc` or cover images) alone.
- The `inc=genres+ratings` encoding (a literal `+`) has not been checked against the live service.
- A release image reports `dev-<commit>` in its `User-Agent`, not its release number.
