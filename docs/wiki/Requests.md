# Requests, issues and watchlist

These are the buttons on titles in [Discover](Discover.md), and the **Requests** page. What you can do depends on your
[permissions](Users.md).

## Important: requests are not fulfilled yet

When you request a title, Castrarium records it. **Castrarium does not use Radarr or Sonarr: it does that work itself**, and it has its own downloader (see [Downloaders](Downloaders.md)). It sends a release to qBittorrent only when an administrator grabs one in Interactive Search: **approving a request does not start a download by itself** (automatic search is not built). Approving a request changes its status, and an approved movie or series request is also added to your Movies or Series library as Requested. There are also no 4K
requests. Request limits (quotas) are built: see [Request limits](Users.md#request-limits). A movie request is marked **Failed** if TMDB no longer has the title, and an approved movie or series request is marked **Failed** when its download failed and nothing is downloading or in the library for it. **Retry** puts it back to Approved; it fails again at once if TMDB still lacks the title, and after a failed download only if a later download fails.

**Processing.** An approved request whose title is being downloaded shows **Processing** with a percentage, a tooltip line for each download and, for a series, a chip for each episode (S1E3; S1 for a whole season). With nothing downloading it still says **Requested**.

**Completed.** When the title reaches your library (a series: all the seasons asked for), the approved request becomes **Completed** by itself. If a completed request's title later leaves the library (deleted, or a media-server scan no longer lists it), the request shows **Deleted** and the title can be requested again.

## Requesting a title

You need the **Request** permission (or **Request Movies** or **Request Series** for just one kind).

- **Movie:** click **Request** on the title page, or on the card when you hover over it, and confirm.
- **Series:** tick the seasons you want (there is a select-all box), then confirm. The table has the columns **Season**, **# of Episodes** and **Status**, and each season shows Not Requested, Pending, Requested, Partially Available or Available. Seasons that are already requested by anyone, or in your library, are ticked and locked. The button reads **Select Season(s)** (and is off) until you tick one, then **Request 1 Season** or **Request N Seasons**, and **Already Requested** (off) when every season is taken. Specials (season 0) cannot be requested.
- **Request limit:** if you have a limit, the dialog shows how many requests you have left, and for a series what your chosen seasons would leave. **Request** stays off when they do not fit.
- **Quality Profile:** people with **Request Advanced** or **Manage Requests** can pick a profile in the dialog (the default of that kind is chosen for you). Profiles are set up in [Settings](Settings.md#profiles). Today a profile is only a name; what it asks of a download comes with the downloader.

If you have an Auto-Approve permission, your request is approved straight away. Otherwise it waits as **Pending**. An approved movie request is also added to the [Movies](Movies.md) library as Requested, and a TV request to the [Series](Series.md) library the next time that page is opened or refreshed.

You cannot request a title that:

- is already in your library, or has been marked available (message: this title is already available). A series that is
  only partly in your library can be requested for the missing seasons;
- already has a pending, approved or completed request covering the same seasons;
- is on the blocklist.

A declined request does not stop you asking again.

## The Requests page

Open **Requests** in the sidebar. You see your own requests. People with **Manage Requests** or **View Requests** see
everyone's, and a pending count appears beside the sidebar link. People with those permissions can also open one person's requests at `#/users/<their id>/requests`.

- **Filter** by kind (movies or series) and by All, Pending, Approved, Completed, Processing, Failed, Available,
  Unavailable or Deleted. Declined requests show under All only. Deleted lists completed requests whose title has left the library.
- **Sort** by most recent or last modified, either way round, and choose 5, 10, 25, 50 or 100 a page. Castrarium
  remembers your choices in your browser. The first time, you see Pending.
- Each row shows the title, its status, who asked and when, the seasons asked for, and "Profile <name>" when the request has one. A request whose title was deleted shows **Deleted** (or Pending, if it was pending). For people who manage requests the status badge opens that title's Manage panel.
- The first visit shows **Pending**, as in Seerr, and Castrarium remembers the filter you pick. An approved request is not pending, so a first visit can say "No results." until you choose **Show All Requests**.

Buttons on a row:

| Button | Who | When |
|---|---|---|
| Approve, Decline | Manage Requests | Request is pending |
| Edit Request | Manage Requests, or the person who asked (for a movie they also need Advanced Requests) | Request is pending. The dialog is titled **Pending Movie Request** or **Pending Request** (series). For a series you change the seasons; if all the chosen seasons are already taken, nothing changes and you are told so. People with Request Advanced or Manage Requests can also change the **Quality Profile** (Manage Requests: the button reads **Approve Request**). The movie dialog has a red **Cancel Request** button for the person who asked; the series dialog has none |
| Retry | Manage Requests | Request has failed |
| Delete Request | Manage Requests | Request is not pending. Needs a second click |
| Cancel Request | The person who asked | Request is pending. Needs a second click |

Approving or declining a request that someone else already handled is refused. If you are not allowed to delete a
request you are told so.

## The Manage panel

People with Manage Requests, Manage Issues or Manage Blocklist see a cog button on a title page. It holds:

- the requests for the title, with Approve, Decline and Delete;
- issues for the title, newest first, with who reported them, the message, and Resolve or Reopen;
- an **Add to Blocklist** / **Remove from Blocklist** button (Manage Blocklist);
- under Advanced (Manage Requests): **Mark (All Seasons) as Available**, for when the title is in your library but
  Castrarium has not seen it, and **Clear Data**.

**Clear Data** deletes the title's requests and issues **and the library record Castrarium holds for it**. It asks
you to click twice. If the title is still on your media server it comes back at the next library scan. Blocklist and
watchlist entries are kept.

**Mark as Available** on one season of a series makes the whole series show as Available.

## Reporting an issue

If something is wrong with a title, click the warning button on the title page, choose **Video**, **Audio**,
**Subtitles** or **Other**, say which season and episode (leave blank for all), describe the problem, and send. You
need the **Report Issues** or **Manage Issues** permission.

The **Report an Issue** button appears **only when the title is Available** (a series that is partly available counts) and you have **Report Issues** or **Manage Issues**. A title that is only requested or pending cannot be reported: the server refuses it (409), and a title Castrarium has no record of answers 404. There is no page that lists
all issues or shows the conversation yet; people with Manage Issues see a title's issues in the Manage
panel.

## Watchlist

The star on a title page adds it to your own watchlist, and removes it again. Any signed-in user can add to it. Seeing
it as a row on Discover, and its page, needs the **View Plex/Jellyfin/Emby Watchlists** permission; the page is at `#/discover/watchlist`
in the address bar. The star is Castrarium's own list. **Auto-Request** is the exception: for people who signed in with Plex and switched it on, Castrarium reads the Plex watchlist every 3 minutes and requests new titles for them (see [Users and permissions](Users.md#your-own-profile)). Each person's watchlist has a page on their profile.
