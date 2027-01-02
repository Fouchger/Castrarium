# Indexers

**Indexers** are the search engines for torrents and usenet. Castrarium can now connect to them and search them, but it
**does not import or download by itself**. The Indexers page is for administrators only (it needs the **Manage Settings**
permission); other people do not see it.

## What you can add

**Torznab** (torrents) and **Newznab** (usenet) addresses, and **site definitions** (below). Most people already have these: **Prowlarr** and
**Jackett** show a Torznab address and an API key for every indexer they manage, and usenet indexers give a Newznab address and key of their own.
## Sites without a Torznab address (site definitions)

A tracker that has no Torznab or Newznab address can be added with a **site definition**: a small text file (`.yml`) that tells Castrarium how to sign in to the site and read its search results.

- **About 590 sites are built in.** They appear in the definition list without any setup. **39 have been checked against the live site** (as of 2027-01-02) and work as far as the developers could tell, including **The Pirate Bay**, **Nyaa**, the **Internet Archive**, **Anime Tosho**, **EZTV** (latest releases and IMDb searches only), **Knaben**, **LimeTorrents**, **Rutor**, **SubsPlease** and **Torrents.csv**. (The Internet Archive does not publish seeder counts, so its seeders show as 0.) **The other 552 are marked "(unverified)"**: most came from the Jackett project's site list and have not been tried, so they may fail or find nothing. Private sites need your account on the site, and none of the private ones has been tried. For a site that is not in the list, you need a definition file: put it in the **`definitions` folder inside Castrarium's config folder** and **restart Castrarium**. A file there with the same id as a built-in one replaces it. The dialog tells you if a file could not be read.
- Choose **Site definition** as the type, pick the definition, and fill in what it asks for (a username and password, a cookie, or nothing). The **Site address** can stay empty: Castrarium then uses the first address in the definition that answers.
- **Your password or cookie is stored encrypted and is never shown again.** When you edit the indexer the box stays empty; leave it empty to keep the saved one. Storing it needs Castrarium's secret key to be set.
- **Test** signs in and runs a search, and shows the site's own message if the login fails. Castrarium stays signed in between searches.
- **Sites that use a browser check** (Cloudflare) are passed by a helper called **Locksmith**, which is part of Castrarium: it starts with everything else (`docker compose up -d`) and is set up already (`CASTRARIUM_SOLVER_URL` is `http://solver:6970` unless you emptied it). Without the helper running or the setting, such a site shows a message saying so on Test and on search. Locksmith is large (the image is about 3.5 GB) and is not tested against a real protected site yet.
- **"The solver (Locksmith) did not answer"** means Castrarium could not reach Locksmith at all: it may still be starting after an install or upgrade (the first start can take a while), or it is stopped. Try again in a minute. The indexer is **not** marked as failing for this. If it keeps happening, check that the `solver` container is running.
- **"Solving this site's browser check. Try again in a minute."** means Locksmith is working on that site in the background. Search again in a minute: the result of the solve is kept, and the indexer is not marked as failing meanwhile. This has not been tried against a real protected site.
- **"Blocked by a challenge"** on Test or search means Locksmith tried every way it has and the site still showed its browser check. It does not mean Locksmith is down. Try **Solve in browser** below, or leave that site. This message fixes how the problem is reported; it does not make Locksmith get through more sites, and it has not been tried against a real protected site.
- **Solve in browser.** If a site still will not let Castrarium in, open the indexer, press **Solve in browser** and you see a live browser on that site: pass the check yourself (tick the box, type a code, even log in), then press **Done**. Castrarium keeps the result with that indexer (the row says "Browser session saved" with the date), tests the indexer, and uses that browser session from then on. **Cancel** ends it without saving. Up to 3 people can do this at once, a session ends after 10 minutes or 2 minutes of no activity, and the saved session lasts only as long as the site accepts it, so solve again when it stops working. It has been shown working against a test site; **it has not yet been tried on a real Cloudflare-protected site**.
- **"(unverified)"** next to a definition's name means nobody has checked it against the live site. It may not work. The built-in sites without that label were checked. Many unverified sites sit behind a browser check and need Locksmith, see above.
- Like Torznab indexers, these are only searched; nothing is grabbed or downloaded yet.

## Add an indexer

1. Open **Indexers** in the sidebar and press **Add indexer**.
2. Give it a name, choose **Torznab (torrents)** or **Newznab (usenet)**, and paste the address and the API key. The address looks like `http://prowlarr:9696/1/api`.
3. Press **Add**. Castrarium tests it straight away and shows **Working** or the reason it failed.

**Priority** is a number from 1 to 50 (1 is preferred). When two indexers offer the same release, Castrarium keeps the
copy with more seeders, and then the one from the indexer with the lower number.

The API key is stored encrypted and is never shown again. When you edit an indexer, leave the key blank to keep it, or tick **Remove the stored key**.
Changing the address, key or type makes Castrarium forget what it knew about the indexer and test it again.

## Test, and what the status means

**Test** checks one indexer and **Test all** checks every one. The status is:

- **Working**: the last request worked.
- **Not tested**: added, but not tried yet.
- **Failing**: the last request failed. Hover the badge, or read the line under it, for the reason.
- **Paused**: it failed and Castrarium is leaving it alone for a while, starting at 1 minute and doubling after each failure up to 6 hours. Searches skip a paused indexer and tell you so. **Test** tries it again at once, and one success puts it back to normal.
- **Off**: you switched it off. Searches ignore it.

## Search

Type what you are looking for and press **Search**. Castrarium asks every enabled indexer at the same time and shows one list,
with the most seeders first. Each row shows the title, the indexer, the size, the age, and for torrents the seeders and peers;
**Freeleech** is marked when the indexer says so. Above the list you see how many indexers answered and which failed and why.
If one indexer is down the others still answer.

## Searching from a title page, and the query limit

You can also search for one title: **Search** on a series page (and on each season), an album page, or the magnifying glass on the Movies list. The window asks your indexers by the title's ids and its name, has a **category** drop-down, and for a series **Season** and **Episode** boxes. Asking again within 10 minutes is answered from a cache (it says how old; **Search again** asks afresh). Each indexer has a **Query Limit** on its form: searches per hour, 0 means none; an indexer over it is left out with a line saying so. On the Indexers page a **category** drop-down sits next to the search box.

With the **Manage Downloads** permission each torrent has a **Grab** button that sends it to qBittorrent: see [Downloaders](Downloaders.md).

## What is not there yet

- **Downloading needs a set-up downloader.** Until you set up qBittorrent (see [Downloaders](Downloaders.md)) there is nowhere to send a result, and a finished movie or series download is copied into your library by Castrarium itself.
- **Nothing searches by itself.** Monitoring still does nothing.
- **Only Torznab and Newznab addresses**, as above.
- It has **not been tried against a real indexer** by the developers yet, only against a test stand-in.

Castrarium uses nothing from Prowlarr, and no Jackett code. Most built-in site definitions were taken from Jackett's public site list (its licence is recorded in the project's licence notes); the Torznab and Newznab support itself only speaks the public protocols.
