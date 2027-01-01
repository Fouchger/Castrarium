# Music

**Music** in the sidebar is Castrarium's own music library. Everyone who is signed in can see it. It works like
[Movies](Movies.md) and [Series](Series.md): nothing is downloaded and nothing is sent to Lidarr.

## What is in it

Artists you **import** from a folder (see below). Nothing else adds artists: there is no search-and-add and approved
requests do not create them.

## Where the information comes from

- **Artist and album details** (names, albums, release dates, genres, ratings, track lists) come from **MusicBrainz**, a free
  public music database. Your Castrarium server asks MusicBrainz for them, one request a second, so a large artist can take a
  moment. Track lists are read the first time an administrator opens an album (and in the background after an import or refresh, for albums that have files).
- **Covers** come from the **Cover Art Archive**. Your Castrarium server downloads each cover when an artist is added, imported or refreshed and keeps a copy, so your browser never contacts the archive and it only sees your server's address. A cover can appear a moment after you add an artist: reload the page. Covers are removed with the album. If a cover cannot be fetched, a plain grey tile is shown instead; it is tried again at the next refresh. After an upgrade from an older version, covers are fetched again at each artist's next refresh. On **Library Import**, the artists found on MusicBrainz show a cover too. The server looks it up when the picture is asked for, so they appear one after another over a few seconds, and an artist with no cover keeps a "?" box. These covers are not kept.
- Artists have no photo: the picture is their latest album's cover.
- Only **Albums, EPs and Singles** are listed. Compilations, live albums, remixes, soundtracks and similar are left out.

## How files are matched

Castrarium looks in the artist's folder, normally `<root>/Artist Name`, at the folders inside it:
`Artist Name/Album Name (Year)/01 - Song.flac`. It matches an album folder to an album by its name, and a file to a track by
the number at the start of its name (`01 - Title`, `1-05 Title`, or `CD2-03`; a folder called `CD 2` or `Disc 2` sets the disc).
**The library scan does not read audio tags**, so correct folder and file names matter (Library Import does, see below). Files directly inside the artist folder, files with no
leading number and non-audio files are ignored. A file named the way **Preview Rename** names it (`Artist - Album - 01 - Title`) is read correctly too. The quality shown is just the file type (FLAC, MP3, AAC and so on).

Nothing runs on a schedule. Use **Refresh & Scan** on an artist, or **Update All**, after you add files.

Music does not change **Available** on Discover.

## The list

Choose **Posters**, **Table** or **Overview**. Sort by name, type, quality, next or last album, date added, albums, tracks,
size and more. Filter by All, Monitored Only, Unmonitored Only, Continuing Only, Ended Only or Missing Tracks. **Options** and
**Table Options** choose what each poster or column shows. The page remembers your choices. Under the posters are a colour
legend and totals (artists, tracks, files, total size).

## An artist and an album

An artist page lists albums grouped as Album, EP and Single, each with its release date, rating and how many tracks have a
file. It shows `- / -` for an album until an administrator has opened it once, because the track list is read then. **Missing tracks are only
counted for albums that have been opened or that have files.** **Links** opens MusicBrainz, Last.fm or Discogs. An album page
lists the tracks of each disc with the file and quality.

## For administrators (Manage Settings)

- **Update All**, **Refresh & Scan**: re-read MusicBrainz and look at the folder again. Update All shows how far it is ("Updating 12 of 40") and the list reloads when it finishes. A refresh removes an album that
  MusicBrainz no longer lists as a standard album, but only if Castrarium has no files for it. If MusicBrainz lists no
  standard albums for an artist at all (an artist with only live records or compilations, say), the artist simply has none, and nothing is removed. Files on disk are never touched.
- **Edit** (monitored, monitor new albums, root folder, path, tags), **Select Artists** for bulk Edit, Set Tags, Update
  Monitoring and Delete. A bulk edit is checked as a whole: if any part is wrong, nothing changes. Changing only the root folder is refused when an artist's folder is not inside the new root; give a path inside it too, or tick **Move Files** (see [Series](Series.md#moving-a-folder-move-files)). Update Monitoring on several artists is one request.
- **Preview Rename** (on an artist page): shows the track files whose name would change, old and new, with the ones that can be renamed ticked. Nothing is renamed until you press **Rename**, and nothing is renamed by a scan or refresh. Names follow Lidarr's defaults: `Album (Year)/Artist - Album - 01 - Title.flac`, and for an album on several discs `Album (Year)/Disc 01/...`. You can change them in [Naming](Naming.md). Files stay inside the artist's folder (the artist folder itself is not renamed) and emptied folders are removed. A file is never overwritten: if the new name is taken, or two files would get the same name, it is skipped and the row says why. A track whose title Castrarium does not know yet (open the album once as an administrator to read its tracklist) is left alone. Only the audio files Castrarium has recorded are renamed; lyrics, cover images and other extras keep their names.
- **Monitoring** chooses which albums are monitored (all, future, missing, existing, latest, first, none). It is bookkeeping
  for now, since Castrarium does not download. Unmonitoring an artist unmonitors all its albums, and switching it on again does
  not turn them back on.
- **Delete** removes the artist from the library. **Delete Files**, unticked, deletes the artist's whole folder from disk, but
  only if it is inside a Music root folder, no other artist's folder is the same or inside it, and it is not itself inside another artist's folder.

## Library Import

Under **Music > Library Import**, for Music root folders (see [Folders](Folders.md)). Choose a folder (or **Import All Folders**), press **Search N Folders**
(or **Find Artist** on one row) and check each match. A folder named like `Artist Name (<MusicBrainz id>)` matches exactly. **If your files carry MusicBrainz tags** (as files tagged by MusicBrainz Picard do), Castrarium reads a few of them (MP3, FLAC, Ogg, Opus and M4A) and picks the artist they name, whatever the folder is called. Files are only read, never changed.
Castrarium only picks an artist for you when the name is an **exact** match; a close one is left for you to choose or search.
Choose how to monitor the albums and press **Import**. Up to 10 are sent at a time. **Import never moves, renames or
copies files.** A folder that holds artist folders (your whole library) or has no usable music shows **"Not an artist"** with the reason. Two folders that look like the same artist ("A & B" and "A; B") are flagged and not ticked. If MusicBrainz is busy or refuses the request, the row says which (busy, too many requests, blocked, no answer, cannot connect) and has a **Try again** button; a tagged folder is still offered, marked **from the file tags**.

**Import now, match later.** A folder whose files carry the artist's MusicBrainz id is imported at once, even when MusicBrainz is busy: the artist appears straight away and its albums and details are filled in a little later. For folders without tags, press **Match later** on a row (or **Match N folders later** for all waiting rows) and Castrarium looks each one up in the background, one a second, and imports it when the name matches **exactly**; otherwise it stays on the page as "No match" with the reason, so you can search by hand. If MusicBrainz is busy, too busy or blocking you, the row says so and tries again by itself (after 30 seconds, then longer, up to 30 minutes; an hour if blocked), and has **Retry** and **Remove**. A **Waiting for MusicBrainz** list on the import page shows what is queued. An artist made from tags whose details have not arrived yet shows a banner on its page with **Retry now**. If MusicBrainz does not know the id in the tags, the artist says so and is not retried: check the tags, or remove it and import again. Limit: for an artist made while MusicBrainz was down, the finer album choices (Future, Missing, Existing, Latest, First) are not applied to albums that arrive later; set them on the artist afterwards. Tried on a test setup with a stand-in MusicBrainz, not the real one. An artist that is already in the library without a folder is given the folder instead of being added twice.
