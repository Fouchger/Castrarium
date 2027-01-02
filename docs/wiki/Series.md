# Series

**Series** in the sidebar is Castrarium's own TV library. Everyone who is signed in can see it. It works like
[Movies](Movies.md): nothing is downloaded and nothing is sent to Sonarr.

## What is in it

- **Requested series.** When a TV request is approved (or already was), the series is added automatically, with all its
  seasons and episodes from TMDB. Only the seasons you asked for are monitored (all, if the request names none). It lands in your first TV root folder. It may take a moment, and it appears the next
  time the page is opened or **Update All** is run.
- **Series you import** from a folder (below).

Series that are only sitting in a folder are **not** found automatically. There is no scheduled scan. Use
**Refresh & Scan** on a series or **Update All** after you add files.

Series do not change **Available** on Discover: that still comes from your media server's scan (see
[Libraries](Libraries.md)).

## How files are matched

Castrarium looks in the series' folder, normally `<root>/Title (Year)`, for video files and reads the season and episode
from the file name: `S01E02`, `S01E02E03`, `S01E02-E04`, `1x02`, or `E05` / `Episode 05` inside a folder called
`Season 1` or `Specials`. Files whose names have no episode number are ignored, and so are trailers, samples and extras.
For a series whose type is **daily**, a file named by date (`Show.2024.03.15.mkv`) is matched by air date. For **anime**, a file with an absolute number (`[Group] Show - 012 [1080p].mkv`, or `012-014`) is matched by counting episodes in aired order, Specials left out.

## The list

Choose **Posters**, **Table** or **Overview**. Sort by title, network, next or previous airing, date added, seasons,
episodes, size, rating and more. Filter by All, Monitored Only, Unmonitored Only, Continuing Only, Upcoming Only, Ended Only or Missing
Episodes. A series that has not started airing shows as **Upcoming**. **Options** and **Table Options** choose what each poster or column shows. The page remembers your choices.

**Quality Profile.** Each series has a quality profile, shown in its header and changed in **Edit**; a new series gets the default profile, or the one its request asked for. **Library Import** has a Quality Profile selector in its defaults bar and on each row, with **Apply to Selected**. On the Series page the option, sort and column that said Quality now say **Quality Profile** and show the profile's name (the quality of the files still shows in the series header). Profiles are set up in [Settings](Settings.md#quality-profiles); **today a profile is only a name**, and the bulk **Edit Selected** does not have the field yet.

**Dates** show a two-digit day, for example "06 Apr 2025", in the British style whatever your language. The **episode dialog** also shows the Network, Media Info (resolution and the video and audio codec), Languages and Release Group.

**Status Chip.** In **Options** tick **Continuing**, **Upcoming** and/or **Ended** and posters of series with that status get a small coloured chip in the top-left corner. Nothing is ticked by default, and the choice is kept in your browser.

**Table columns.** The table has 23 columns (the newest: Status, Series Type, Runtime, Certification, Episode Count, Latest Season, First Aired and Last Aired). In **Table Options** you choose which to show and move every column up or down; the table keeps that order.

**Custom Filters.** The **Filter** menu lists the filters you saved and has a **Custom Filters** entry. It opens a dialog where you add, edit and delete filters. A filter has a label and one or more conditions, and a series must meet all of them. The fields are Monitored, Status, Series Type, Title, Network, Original Language, Certification, Path, Genres, Tags, Year, Rating, Runtime, Seasons, Episode Files, Missing Episodes, Size on Disk and Added (days ago), each with the operators that fit it. **Your filters are kept in this browser** with the sort and view, not on the server, so another browser starts without them.

**Search.** On this page the search box at the top works as Sonarr's does. **Existing Series** lists up to six series from your library, best match first, matched loosely on the title and on the other names of a series ("Also known as ..." shows when it matched by one); it forgives small slips, so "braking bd" finds Breaking Bad, and numbers count, so "1923" finds 1923. **Add New Series** ("Search for <text>") opens [Search Results](Discover.md), where a series is requested and added. Up and Down move, **Enter** opens the highlighted entry (a library match first, else Add New), and Escape or the clear button closes the list. Other names come from TMDB when a series is added or refreshed, so **a series that is already in your library has none until you refresh it** (Update All, or Refresh & Scan); its own title matches at once. Everywhere else the box is unchanged, and the Movies page does not have this yet.
The bar under each poster shows files found against episodes aired.

## A series page

Shows the seasons, newest first, each with its episodes and a status: the quality when there is a file, **Unaired**,
**Missing** or **Unmonitored**. **Expand All** and **Collapse All** open them. **Links** opens TheTVDB, IMDb, TMDB, Trakt
or MDBList. **On Discover** opens the title page.

## For administrators (Manage Settings)

- **Update All** and **Refresh & Scan**: re-read TMDB and look at the folder again. Update All shows how far it is ("Updating 12 of 40") and the list reloads when it finishes.
- **Edit**: monitored, monitor new seasons, season folder, series type, language, root folder, path and tags. Changing only the root folder is refused if the series' folder is not inside the new root: give a path inside it as well. Files are not moved unless you tick **Move Files** ([below](#moving-a-folder-move-files)). Series type
  tells Castrarium how to read file names that have no `S01E02`. **Season Folder** decides whether **Preview Rename** puts files in season folders. **Episode Order** is Aired Order unless TMDB has other orders for the show (for example DVD or Absolute order). Choosing one renumbers the seasons and episodes to match it and scans the folder again. **Your files are not renamed**, and they are matched by the `S01E01` numbers in their names, so pick the order your files already use, or choose it and then use Preview Rename. If TMDB cannot be reached, only Aired Order is offered, and an order that cannot be read is not saved.
- **Preview Rename** (on a series page): shows the files whose name would change, old and new, with the ones that can be renamed ticked. Nothing is renamed until you press **Rename**, and nothing is renamed by a scan or refresh. Names follow Sonarr's defaults, for example `Show - S01E02 - Title WEBDL-1080p.mkv` (`Show - 2024-03-15 - Title` for a daily show, `S01E02-E03` for a file with two episodes), and you can change them in [Naming](Naming.md). Files stay in the series folder: in `Season 1` folders when the series' Season Folder setting is on, otherwise straight in the series folder. A file is never overwritten: if the new name is already taken, or two files would get the same name, that file is skipped and the row says why. **Subtitle files next to an episode are renamed with it** (for example `.en.srt`), with the same rules as for movies; the preview lists them under the episode. Emptied season folders are removed. The button is shown with Manage Settings.
- **Manage Episodes** (on the series page, and on a season that has files): lists the episode files with a season filter and the columns Relative Path, Season, Episodes, Release Group, Quality, Languages and Size. Tick files and press the red **Delete** to **remove them from your disk and from Castrarium**: the episodes stay and show **Missing**. It only deletes files inside that series' folder, and never follows a shortcut (link) out of it. You need permission to manage settings. **There is no undo.**
- **Season and episode tools.** Each season has **Preview Rename** (for that season only) and **Manage Episodes**. The gear above the episode table, **Table Options**, picks extra columns (Path, Relative Path, Runtime, Quality, Size, Video Codec, Audio Codec, Languages, Release Group); your choice is kept in your browser. A clock icon marks an unaired episode, a warning icon a missing one, and **Episode details** opens one episode. The top of the page shows the series type, its tags, the next airing and the free space of the folder.
- **Monitoring** (a bookmark per episode and season, and **Episode Monitoring** on the page, or **Update Monitoring** for
  several series): chooses which episodes count as monitored (all, future, missing, existing, recent, pilot, first season,
  last season, specials, none). Monitoring is bookkeeping for now, because Castrarium does not download anything yet.
  Unmonitoring a whole series clears every episode, and switching it on again turns every season back on except Specials. Saving the Edit window without changing the Monitored switch leaves episodes alone.
- **Select Series** lets you Edit, Set Tags, Update Monitoring or Delete several at once. A very large selection is sent in several requests.
- **Delete** removes the series from the library and keeps its requests. **Delete Files**, unticked, deletes the series'
  whole folder from disk, but only if it is inside a TV root folder and holds no other series. A series that came
  from an approved request stays deleted until that request is updated again (for example approved again).

## Moving a folder (Move Files)

When you change a series' **Root Folder** or **Path** in **Edit**, Castrarium normally only changes where it looks: your folder stays where it is. Tick **Move Files** to have Castrarium move the folder for you. The same box is in the Edit dialogs for movies and artists and in the bulk Edit for series and artists.

- Changing the root moves the folder into the new root and **keeps its name**. Changing the path moves it to that path. Folders that are missing on the way are made.
- The move is done by renaming, so it **only works inside one drive or file system**. If the new root is on another drive, Castrarium refuses and tells you to move the folder yourself and then save the new path **without** Move Files. It never copies and deletes.
- It never moves a folder onto something that is already there, into itself, through a shortcut (link), or onto a path another item uses. A refusal leaves your folder where it was.
- **In a bulk edit, each folder is moved in turn.** If one is refused part-way, the request stops with the reason and the folders already moved **stay moved**.
- Unticked, everything works as before.

## Library Import

Under **Series > Library Import**. Same steps as [Movies](Movies.md#library-import), for TV root folders (see
[Folders](Folders.md)): choose a folder (or **Import All Folders**), press **Search N Folders** (or **Find Series** on one row), check each match,
and press **Import**. For each series you can choose how to monitor it, the series type, the season-folder setting
and the metadata language (a list of 53 languages that TMDB can answer in; it was compared with TMDB, **not with Sonarr's own list**), set on each row (**Apply to Selected** sets it for the ticked rows). A matched row has **Change match** and a **View on TMDB** link. Up to 25 are sent at a time. **Files are never moved, renamed or copied.** A requested series
that has no folder is given the folder instead of being added twice.

Music works the same way: see [Music](Music.md).
