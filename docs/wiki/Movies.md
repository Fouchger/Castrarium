# Movies

**Movies** in the sidebar is Castrarium's own movie library. Everyone who is signed in can see it.

## What is in it

- **Requested movies.** When a movie request is approved (or was already approved), the movie is added automatically
  with the status **Requested**. Nothing is downloaded: Castrarium does not send it anywhere yet.
- **Movies you import** from a folder (below).

Movies that are only sitting in a folder are **not** found automatically. There is no scheduled scan and no folder
watching. If you add files, use **Refresh & Scan** on the movie or **Update All**.

## Status

| Status | Meaning |
|---|---|
| Downloaded (shows the quality, e.g. Bluray-1080p) | At least one video file was found in the movie's folder |
| Requested | Someone asked for it and it was approved, but there is no file yet |
| Missing | It is monitored, has no file and was not requested |
| Unmonitored | You switched monitoring off |

A movie with a file also shows as **Available** on Discover and its title page, and cannot be requested again.

## The list

The Movies page is built like [Series](Series.md). Choose **Posters**, **Table** or **Overview** under **View**.

- **Posters** have a bar under the picture (green downloaded, red missing, blue requested, grey unmonitored), a Monitored line, refresh and edit buttons when you hover, and an A to Z bar to jump along the list. **Options** sets the poster size, the detailed progress bar, and whether to show the title, Monitored, the cinema, digital and physical release dates, the TMDb rating and the Quality Profile.
- **Table** shows Studio, Quality Profile and Status by default, and 19 columns in all. In **Table Options** you choose which to show and move each one up or down.
- **Sort** has 16 choices: Monitored/Status, Title, Studio, Added, Year, In Cinemas, Digital Release, Physical Release, Release Date, TMDb Rating, Popularity, Path, Size on Disk, Certification, Original Title and Original Language, and Quality Profile. Click the same choice again to reverse it.
- **Filter:** All, Monitored Only, Unmonitored Only, Missing (any movie without a file), **Wanted** (monitored and without a file), Downloaded, Requested, and **Custom Filters**, the same saved filters as on the Series page (see [Series](Series.md)); they are kept in your browser.
- **Search** in the header lists **Existing Movies** (matched loosely on the title and the original title) and **Add New Movie**, which opens [Search Results](Discover.md). For a movie added before those columns existed, the rating, popularity and original title are filled in by itself: two minutes after Castrarium starts, it refreshes all your movies once in the background (you can watch it like Update All). Until then the TMDb rating and Popularity columns and sorts are empty.

The page remembers your choices in your browser. Click a movie
for its details: files (path, video, audio, size, languages, quality, release group), who requested it, and a link to its
Discover page.

## For administrators (Manage Settings)

- **Update All**: re-reads TMDB for every movie and looks at each movie's folder again. It runs in the background: the button shows how far it is ("Updating 12 of 40") and the list reloads when it finishes.
- **Refresh & Scan**, **Edit** (monitored, root folder, folder path, **Move Files**, see [Series](Series.md#moving-a-folder-move-files)), **Preview Rename** and **Delete** on a movie.
- **Preview Rename** (on a movie page): shows the movie's folder and the files whose name would change, old and new, with the ones that can be renamed ticked. Nothing is renamed until you press **Rename**, and nothing is renamed by a scan or refresh. Names follow Radarr's defaults: the file is `Title (Year) Quality`, for example `Heat (1995) Bluray-1080p.mkv`, and the folder is `Title (Year)`. You can change them in [Naming](Naming.md). Renaming the folder is a tick box of its own, and the movie keeps working after it. A file or folder is never overwritten: if the new name is taken, or two files would get the same name, it is skipped and the row says why. **Subtitle files go with the video.** A subtitle file next to a video (for example `Heat.en.srt` or `Heat.de.forced.srt`) is renamed with it and keeps its language part, so `Heat (1995) Bluray-1080p.en.srt` still matches. The preview lists them under the video. Other files, such as notes or `.nfo` files, are left alone. If a subtitle file cannot be renamed the video still is, and the result says which one kept its old name.
- **Select Movies** (on the Movies page): tick movies, then **Monitor**, **Unmonitor** or **Delete** them. The changes are made one movie after another.
- **Quality Profile:** each movie has one, shown in its header and changed in **Edit**. A new movie gets the default profile (or the one its request asked for). **Library Import** has a Quality Profile selector in its defaults bar and on each row, and **Apply to Selected** copies the default onto the ticked rows. Profiles are set up in [Settings](Settings.md#profiles); **today a profile is only a name**. The bulk editor does not have it yet.
- **Minimum Availability** (Announced, In Cinemas or Released; default Announced) and **Tags** are in **Edit**, in **Library Import** (a default and a choice per row) and in **Select Movies** (Edit, with "No Change" until you choose; **Set Tags** adds, removes or replaces tags and shows the result first). Tags are lower case, sorted, with no duplicates.
- **Manage Files** (on a movie page) lists the movie's files (Relative Path, Release Group, Quality, Languages, Size) with tick boxes and **Delete**. It deletes only files inside that movie's own folder. It does not edit quality, languages or release group, because a scan works those out from the file name again.
- The movie page shows **Cast** and the main **Crew** (director, writers, producers, composer, photography), from TMDB. The header says **Downloaded** with the quality shown apart, the original language by name ("English"), the TMDb rating, Minimum Availability and the tags.
- **Delete** removes the movie from the library and keeps its requests. There is a box, **Delete the movie folder on
  disk**, unticked. **If you tick it, the movie's whole folder and everything in it is deleted from disk.** It is refused
  unless the folder is inside a Movies root folder and no other movie is in it.

The movie page has an **Interactive Search** button (the releases, with **Grab**) and, if you have **Manage Downloads**, a **History** section of what was grabbed, completed, failed, imported or removed for this movie.

**Not built yet (#510, #443):** ratings from IMDb and Rotten Tomatoes, a Formats column, and the automatic **Search Movie** button.

## Library Import

**Library Import** (in the sidebar) adds movies you already have. It needs the Manage Settings permission.

1. Choose a Movies root folder, or press **Import All Folders** (if no folder is set yet, the page says so and links to **Settings > Folders**, where you add one; the TV and Music import pages do the same) to look at all of them together. Each folder
   shows its free space and how many folders are waiting. Folders are added and removed under **Settings > Folders**, not
   here (see [Folders](Folders.md)).
2. The next page lists **all** the folders waiting, at once. Each row shows a poster, the folder, and once matched the title and its details, with the options on the right. Press **Find Movie** on a row, or **Search N Folders** to look
   up every row (you can **Stop** it). Castrarium reads the folder's files and looks the movie up on TMDB. A name with
   `tmdb-603`, `{tmdb-603}` or an IMDb id (`tt0133093`) matches exactly; otherwise it searches the title and year. Exact
   matches are ticked for you.
3. If a folder has no match or the wrong one, use the search box on its row: a title and year, an IMDb id or `tmdb:603`.
   Matches already in your library show "requested or in library".
4. The bar at the bottom has a select-all box with counters ("N of M selected"), **Compact rows**, **Metadata Settings** (source and language) and **Apply to Selected**. Choose how to **Monitor** the movies: **Movie Only** (the default), **Movie and Collection** or **None** (imported but not monitored), and the metadata language (it changes the language of searches and of folders named with a TMDB id),
   tick the ones you want and press **Import**. Any folder that could not be imported stays on the page with the reason
   under it, so you can fix it and try again.

If you imported a movie that was only requested, Castrarium gives that existing entry the folder instead of adding a second
one. A movie that already has a folder is refused, and the message says where it is.

**Import never moves, renames or copies files.** It only records the movies in Castrarium. **Movie and Collection** is saved, but Castrarium does not add the other movies of a collection yet, so for now it works like Movie Only. (Renaming is a separate action, Preview Rename, on the movie page.) For the best matches, give each
movie its own folder, named `Title (Year)`, with the quality in the file name (for example `movie.2008.bluray.mkv`). Only
folders directly inside the root are looked at, and files such as trailers, samples and extras are ignored.

Series and Music work the same way: see [Series](Series.md) and [Music](Music.md).
