# Requests, issues and watchlist

These are the buttons on titles in [Discover](Discover.md). What you can do depends on your
[permissions](Users.md).

## Important: requests are not fulfilled yet

When you request a title, Castrarium records it. **Nothing is sent to Radarr, Sonarr or any downloader yet**, and
nothing is added to your library. Approving a request changes its status and nothing more. There are also no 4K
requests and no request limits (quotas).

## Requesting a title

You need the **Request** permission (or **Request Movies** or **Request Series** for just one kind).

- **Movie:** click **Request** on the title page, or on the card when you hover over it, and confirm.
- **Series:** tick the seasons you want (there is a select-all box), then confirm. Seasons that are already requested or
  in your library are greyed out. Specials (season 0) cannot be requested.

If you have an Auto Approve permission, your request is approved straight away. Otherwise it waits as **Pending**.

You cannot request a title that:

- is already in your library, or has been marked available (message: this title is already available);
- already has a pending, approved or completed request covering the same seasons;
- is on the blocklist.

A declined request does not stop you asking again. You can withdraw your own request while it is pending.

## Approving requests

People with **Manage Requests** see **Approve** and **Decline** on a pending request, on the title page. There is no
page that lists all requests yet, so approvals happen one title at a time. A request can be approved or declined again
later; its status is simply changed.

## The Manage panel

People with Manage Requests, Manage Issues or Manage Blocklist see a cog button on a title page. It holds:

- the requests for the title, with Approve, Decline and Delete;
- open issues, with Resolve or Reopen;
- a **Blocklist** switch (Manage Blocklist);
- under Advanced (Manage Requests): **Mark (All Seasons) as Available**, for when the title is in your library but Castrarium has
  not seen it, and **Clear Data**.

**Clear Data** deletes the title's requests and issues **and the library record Castrarium holds for it**. It asks
you to click twice. If the title is still on your media server it comes back at the next library scan. Blocklist and
watchlist entries are kept.

**Mark as Available** on one season of a series makes the whole series show as Available.

## Reporting an issue

If a title is in your library and something is wrong with it, click the warning button on the title page, choose
**Video**, **Audio**, **Subtitles** or **Other**, say which season and episode (leave blank for all), describe the
problem, and send. You need the **Create Issues** permission.

An issue can be reported for any title TMDB knows, even one that is not in your library. There is no page that lists
issues or shows the conversation yet; people with Manage Issues see open issues in the Manage panel, without the
message.

## Watchlist

The star on a title page adds it to your own watchlist, and removes it again. Any signed-in user can do this. Your
watchlist page is at `#/discover/watchlist` in the address bar; there is no link to it yet. This is Castrarium's own
list. It is not connected to your Plex watchlist.
