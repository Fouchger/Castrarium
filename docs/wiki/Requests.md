# Requests, issues and watchlist

These are the buttons on titles in [Discover](Discover.md), and the **Requests** page. What you can do depends on your
[permissions](Users.md).

## Important: requests are not fulfilled yet

When you request a title, Castrarium records it. **Castrarium does not use Radarr or Sonarr: it does that work itself**, and it has no downloader yet, so
nothing is downloaded. Approving a request changes its status, and an approved movie or series request is also added to your Movies or Series library as Requested. There are also no 4K
requests and no request limits (quotas). A movie request is marked **Failed** if TMDB no longer has the title. **Retry** puts it back to Approved, and it fails again at once if TMDB still lacks it.

## Requesting a title

You need the **Request** permission (or **Request Movies** or **Request Series** for just one kind).

- **Movie:** click **Request** on the title page, or on the card when you hover over it, and confirm.
- **Series:** tick the seasons you want (there is a select-all box), then confirm. Seasons that are already requested or
  in your library are greyed out. Specials (season 0) cannot be requested.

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
  Unavailable or Deleted. Declined requests show under All only. Deleted is always empty today.
- **Sort** by most recent or last modified, either way round, and choose 5, 10, 25, 50 or 100 a page. Castrarium
  remembers your choices in your browser. The first time, you see Pending.
- Each row shows the title, its status, who asked and when, and the seasons asked for.

Buttons on a row:

| Button | Who | When |
|---|---|---|
| Approve, Decline | Manage Requests | Request is pending |
| Edit Request | Manage Requests, or the person who asked (for a movie they also need Advanced Requests) | Request is pending. For a series you change the seasons; if all the chosen seasons are already taken, nothing changes and you are told so |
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

The warning button appears on titles Castrarium already knows about (in your library, requested, or with an issue already). There is no page that lists
all issues or shows the conversation yet; people with Manage Issues see a title's issues in the Manage
panel.

## Watchlist

The star on a title page adds it to your own watchlist, and removes it again. Any signed-in user can add to it. Seeing
it as a row on Discover, and its page, needs the **View Plex/Jellyfin/Emby Watchlists** permission; the page is at `#/discover/watchlist`
in the address bar. This is Castrarium's own list. It is not connected to your Plex watchlist.
