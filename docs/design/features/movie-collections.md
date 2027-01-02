# Feature: Movie collections

| | |
|---|---|
| Status | **Specified, not built yet.** What exists: a movie stores the TMDB collection it belongs to and the "Movie and Collection" Monitor choice, and the detail page shows the collection name; nothing uses the flag, and `#/movies/collections` falls back to Discover |
| Owner | Fouchger |
| Verified against | `7976e32` (`dev`), `scripts/test/install/movies-sweep.js` (K-DIFF-1 to K-DIFF-6) and the body of [#231](https://github.com/Fouchger/Castrarium/issues/231) |
| Issues | [#231](https://github.com/Fouchger/Castrarium/issues/231) (consider two pull requests: the page, then the monitoring logic), quality profile and minimum availability need [#446](https://github.com/Fouchger/Castrarium/issues/446) |
| Based on | `scripts/test/install/movies-sweep.js`: K-DIFF-1 to 6; the Radarr spec in #231 |
| Related | [Movies library](folders-and-movies.md), [Upstream map](../reference/upstream-map.md), [Test pack](../reference/test-pack.md) |

## 1. Summary

A TMDB collection groups films (for example a trilogy). Radarr has a **Collections** page under Movies that lists each
collection in the library, how many of its movies are missing, and can monitor the collection so that its other movies are
added as missing. Castrarium follows Radarr. Radarr's own Discover page is **not** built: Castrarium's Discover replaces it.

## 2. Where it lives

**Collections is a subpage of Movies in the sidebar**, next to Library Import, route `#/movies/collections` (Fouchger,
2027-01-02). **K-DIFF-1:** the sidebar has a Collections link under Movies. **K-DIFF-2:** the page exists (not Discover, not
a stub).

## 3. The page (from Radarr's `/collections`)

- **Toolbar (K-DIFF-3):** Refresh Collections, Select All, Options, Sort, Filter.
- **Sort (K-DIFF-6):** Title, Missing. **Filter:** All, Missing, Complete, Custom Filters (shared with the
  [Movies page](folders-and-movies.md#6-pages)).
- **Options dialog, "Collection Options":** Poster Size (Medium), Detailed Progress Bar, Show Collection Status, Show
  Overview, Show Posters.
- **One block per collection**, with an A to Z jump bar (**K-DIFF-4**): a checkbox, a **Monitored** toggle, the title, an
  Edit icon; chips "N missing movie(s) from library", the quality profile, the root folder and the genres; the overview; and
  a row of the collection's movie posters (in the library: the poster with its quality bar; missing: a title card without a
  poster).
- **Bulk footer** (always visible, acts on the ticked collections) (**K-DIFF-5**): Monitor Collection, Monitor Movies,
  Quality Profile, Minimum Availability, Root Folder, Search Movies on Add (each "No Change" by default), "N collection(s)
  selected" and **Update Selected**.
- **Edit Collection dialog:** Monitored ("Monitor to automatically have movies from this collection added to the
  library"), Minimum Availability (Released), Quality Profile, Root Folder (with free space), Tags, Search on Add; Cancel
  and Save.
- **Add Movie dialog**, opened by clicking a missing movie's poster: overview, Root Folder (it shows the movie subfolder
  that will be created), Monitor (Movie Only, and the others), Minimum Availability, Quality Profile, Tags, "Start search for
  missing movie" and Add Movie.
- **Defaults (production):** collection monitored on, Minimum Availability Released, Search on Add off.

## 4. Behaviour

1. The movie page and the list show which TMDB collection a movie belongs to (name, poster, id). The name is shown today.
2. When a collection is monitored, its other movies (from TMDB collection data) are added to the library as **missing and
   monitored**, at the next metadata refresh and when the choice is saved. Removing monitoring stops adding new ones and
   **never deletes anything**.
3. The stored `collection_monitored` choice from the import and Edit dialogs is used, and both stay in step (Radarr has one
   flag per collection; the pull request says how the per-movie flag maps to it).
4. The root folder, quality and monitor defaults are respected when adding. **No downloading is involved.**

## 5. Not built and why

Minimum Availability and Quality Profile on a collection need the profile work (#446; quality profiles on movies exist, #426).
Tags need the Tags page ([Settings pages](settings-pages.md#8-tags-451)). *Search on Add* and *Start search for missing
movie* need the downloader (#281).
