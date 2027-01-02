# Naming (how Preview Rename names files)

**Settings > Naming** decides how **Preview Rename** names your files and folders. It is for administrators (it needs
the **Manage Settings** permission). Nothing is renamed by changing these settings: files are only renamed when you open
**Preview Rename** on a series, movie or artist, tick them and press **Rename**.

There is one tab for each of **TV Series**, **Movies** and **Music**. If you never change anything, Castrarium uses the
same defaults as Sonarr, Radarr and Lidarr, for example:

- Series: `Show - S01E02 - Episode Title WEBDL-1080p.mkv`, in a `Season 1` folder.
- Movies: `Heat (1995) Bluray-1080p.mkv`, in a folder called `Heat (1995) (tt0113277)`, which keeps the movie's IMDb id (a movie without one gets no empty brackets). The tokens `{ImdbId}` and `{TmdbId}` are available. **If you saved the Naming page before this change, your saved folder format is kept**; change it on the Movies tab if you want the new one. **Preview Rename** proposes nothing for a folder that already has the right name.
- Music: `Album (2019)/Artist - Album - 01 - Title.flac`, with a `Disc 01` folder when an album has several discs.

## What you can change

- **Rename Episodes, Rename Movies, Rename Tracks.** This is for files Castrarium imports itself from a finished download (movies and series; music is not imported yet). With the switch off the downloaded name is kept. **Preview Rename always works, and only on the files you tick.**
- **Replace Illegal Characters.** On: characters a file name cannot hold are swapped for something safe. Off: they are simply dropped, and so are colons.
- **Colon Replacement.** What a colon becomes: nothing, a dash, a space and a dash, a dash with spaces, or **Smart Replace** (the default: `: ` becomes ` - `).
- **Multi-Episode Style** (series). How a file that holds two or more episodes is named: Extend, Duplicate, Repeat, Scene, Range or **Prefixed Range** (the default, `S01E01-E02`).
- **Formats.** The pattern for each kind of file and folder, made of words and `{tokens}` such as `{Series Title}` or `{season:00}` (the number of zeros sets the padding). The page lists the tokens that each tab accepts. In a music track format a `/` starts a folder.

As you type, the page shows **example names** built from your formats. **Save** keeps them, **Reset to Defaults** puts the defaults back for the tab you are on.

## Rules that keep your library working

Castrarium reads file names when it scans, so a format must keep what the scan needs. If a format leaves something out, or uses a token that does not exist, **Save refuses it and says why**. For example, an episode format needs `{season}` and `{episode}`, a daily format needs `{Air-Date}`, a movie format needs `{Movie Title}`, and a music track format needs `{track}` (and `{medium}` for albums on several discs).

## What is not used yet

- The **Series Folder** and **Artist Folder** formats can be saved, but Preview Rename does not rename those folders yet.
- The **Rename** switch only matters once Castrarium imports files itself.
