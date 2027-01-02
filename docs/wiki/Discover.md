# Discover

Discover is where you browse films and series and open a title. It opens when you sign in. Everything here comes from
TMDB (The Movie Database), through your Castrarium server, so your browser never contacts TMDB itself.

You need to be signed in. Castrarium needs a TMDB key to show anything; see [Configuration](Configuration.md).

## The pages

- **Discover** (home): rows of titles you can scroll sideways: Recently Added (titles found in your libraries),
  Recent Requests, Your Watchlist, Trending, Popular Movies, Movie Genres, Upcoming Movies, Studios, Popular Series, Series Genres, Upcoming Series
  and Networks. Each row ends with a **See More** card.
- **Search Results**: type in the box at the top ("Search Movies & Series") and the page opens after a short pause with movies, series and people that match, as cards with status and a **Request** button. Scrolling loads more, and "No results." shows when nothing matches. **Enter** just leaves the box, the clear button empties it and takes you back to where you were, and Back works as you would expect. You can also search with `tmdb:603` (a title or person by its TMDB number), `imdb:tt0133093` or `imdb:nm0000206`, `tvdb:78804`, or `year:2021 words` (films and series from that year). On the Series library page the same box works differently: see [Series](Series.md).
- **Movies** and **Series**: every title, with sorting and a filter panel. Scrolling loads more. The header shows how
  many filters are active, and **Clear Active Filters** resets them.
- Pages for one genre, studio, network, original language or keyword. Click the name on a title page, or a row's card. The browser tab carries the name once it has loaded ("Marvel Studios Movies", "Action Movies", a network's name plus Series), and every tab title ends with the Application Title.
- **Upcoming** movies and series, and **Trending**.

### Recent Requests and Your Watchlist

**Recent Requests** shows the 10 newest requests as cards (backdrop, poster, year, title, who asked, seasons for a series and the status), to everyone: a person without the right to see everyone's requests sees only their own. "Requested by" shows only to people with **Manage Requests** or **View Requests**. The card has buttons as in Seerr: **Approve** and **Decline** on a pending request (Manage Requests), **Retry** on a failed one (Manage Requests), **Edit** on your own pending request (a series, or a movie when you have Advanced Requests) and **Cancel** on your own pending request (no question asked). After a change the card repaints, and a request that is cancelled or deleted leaves the row. A request whose title can no longer be read shows a **Movie Not Found** or **Series Not Found** card with its status, and **Delete** for people who manage requests. The card does not show download progress and is not refreshed by itself.

**Your Watchlist** stays hidden while it is empty unless you sync your watchlist (movies or series); then it says "Media added to your Plex Watchlist will appear here."

The **Filters** panel closes when you go to another page (for example from Movies to Series) but stays open while you change a filter.

### Sorting and filtering

You can sort by popularity, release date (first air date for series), TMDB rating or title, either way round. The
filter panel has: release dates, studio (movies), genres, status (series), keywords, keywords to leave out,
original language, content rating, running time, TMDB score, number of votes, and streaming services.

Titles, release dates, content ratings and streaming services follow your language and region settings (only the display language can be changed in the interface so far), then the
administrator's, then English and the United States. The filter panel's content-rating country and the provider
region it starts with follow those settings too, and title pages show dates and numbers in your language's style. The Series and Music pages still show dates in British style.

## A title page

Open a title to see its poster, rating chips, overview, cast, crew, keywords, trailer, and (for series) a list of
seasons you can open to read the episodes. Below are **Recommendations** and **Similar** titles, and **View
full cast** and **View full crew** links.

The facts panel shows scores from Rotten Tomatoes (critics and audience), IMDb (movies only) and TMDB; the release
dates, running time, budget and revenue; countries with flags; networks or studios; where it is streaming (in your streaming region: the United States unless you or an administrator set another); and links to TMDB, TheTVDB, IMDb, Rotten Tomatoes, Trakt, Simkl and Letterboxd, as they apply. An IMDb score carries IMDb's "Information courtesy of IMDb" line, and every page ends with a footer that carries the notices TMDB and Jellyfin ask for.

Scores are fetched from Rotten Tomatoes and IMDb when you open a title and kept for a day. If either cannot be
reached, its score is simply left out.

**Play on Plex** or **Play on Jellyfin** appears when the title is in your library and the server's address is saved
in Castrarium. The link uses the address Castrarium has saved. If that is an address only your server can reach (for
example a Jellyfin address inside your home network), the link will not work from elsewhere. There is no Play link for Emby.

People and collections have their own pages (a person's films and series; a collection's parts).

## What the labels mean

A title can carry a status badge:

| Badge | Meaning |
|---|---|
| Available | The title was found in a library scan, or an administrator marked it available |
| Partially Available | A series where your library has some seasons, but not all of them |
| Pending | Someone requested it and it is waiting for approval |
| Requested | It was requested and approved and nothing is downloading for it yet; see [Requests, issues and watchlist](Requests.md) |
| Processing | It is downloading now; the card shows the progress |
| Deleted | It was in your library, and is not any more; it can be requested again |
| Blocklisted | An administrator stopped it being requested |

No badge means nobody has requested it and it is not in your libraries.

Partially Available needs the library scan to have read the seasons. A series scanned before that was added shows as
Available until the library is scanned again, and so does one where Castrarium cannot tell which seasons exist.

Some rows are hidden unless you have the permission: Recently Added needs **View Recently Added**, and Your Watchlist needs **View Plex/Jellyfin/Emby Watchlists**.

## Not available yet

- Changing, hiding or reordering the rows, and hiding available or requested titles.
- Pages that list all issues or the blocklist. (Requests have their own page: see [Requests, issues and watchlist](Requests.md).)
- Your watchlist is under Discover, and each person's profile has a **Watchlist** page (see [Users and permissions](Users.md)).
