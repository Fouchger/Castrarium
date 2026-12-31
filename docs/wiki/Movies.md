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

Show posters or a table. Sort by title, date added, year, release date or size. Filter by All, Monitored Only,
Unmonitored Only, Missing, Downloaded or Requested, or type in the box. The page remembers your choices. Click a movie
for its details: files (path, video, audio, size, languages, quality, release group), who requested it, and a link to its
Discover page.

## For administrators (Manage Settings)

- **Update All**: re-reads TMDB for every movie and looks at each movie's folder again. It runs in the background.
- **Refresh & Scan**, **Edit** (monitored, root folder, folder path) and **Delete** on a movie.
- **Delete** removes the movie from the library and keeps its requests. There is a box, **Delete the movie folder on
  disk**, unticked. **If you tick it, the movie's whole folder and everything in it is deleted from disk.** It is refused
  unless the folder is inside a Movies root folder and no other movie is in it.

## Library Import

**Library Import** (button on the Movies page) adds movies you already have.

1. Choose a Movies root folder (see [Folders](Folders.md)). Each shows how many folders are waiting.
2. Castrarium reads each sub-folder name and looks it up on TMDB. A name with `tmdb-603`, `{tmdb-603}` or an IMDb id
   (`tt0133093`) matches exactly; otherwise it searches the title and year. Check or change the match for each folder.
   Matches that are exact are pre-ticked.
   If a folder has no match or the wrong one, use the search box on its row: a title and year, an IMDb id (`tt0133093`) or `tmdb:603`.
3. Tick the ones you want and press **Import**. Up to 200 at a time. Any folder that could not be imported stays on the page with the reason under it, so you can fix it and try again.

If you imported a movie that was only requested, Castrarium gives that existing entry the folder instead of adding a second one. A movie that already has a folder is refused, and the message says where it is.

**Files are never moved, renamed or copied.** Import only records the movies in Castrarium. For the best matches, name
folders `Title (Year)`. Only folders directly inside the root are looked at, and files such as trailers, samples and
extras are ignored.

Series and Music pages are not built yet.
