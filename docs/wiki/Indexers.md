# Indexers

**Indexers** are the search engines for torrents and usenet. Castrarium can now connect to them and search them, but it
**does not download anything yet**. The Indexers page is for administrators only (it needs the **Manage Settings**
permission); other people do not see it.

## What you can add

**Torznab** (torrents) and **Newznab** (usenet) addresses, and **site definitions** (below). Most people already have these: **Prowlarr** and
**Jackett** show a Torznab address and an API key for every indexer they manage, and usenet indexers give a Newznab address and key of their own.
## Sites without a Torznab address (site definitions)

A tracker that has no Torznab or Newznab address can be added with a **site definition**: a small text file (`.yml`) that tells Castrarium how to sign in to the site and read its search results.

- **Three sites are built in:** **The Pirate Bay**, **Nyaa** and the **Internet Archive**. They are public sites, so they ask for no account, and they appear in the definition list without any setup. (The Internet Archive does not publish seeder counts, so its seeders show as 0.) More are planned, but for any other site you need a definition file: put it in the **`definitions` folder inside Castrarium's config folder** and **restart Castrarium**. A file there with the same id as a built-in one replaces it. The dialog tells you if a file could not be read.
- Choose **Site definition** as the type, pick the definition, and fill in what it asks for (a username and password, a cookie, or nothing). The **Site address** can stay empty: Castrarium then uses the first address in the definition that answers.
- **Your password or cookie is stored encrypted and is never shown again.** When you edit the indexer the box stays empty; leave it empty to keep the saved one. Storing it needs Castrarium's secret key to be set.
- **Test** signs in and runs a search, and shows the site's own message if the login fails. Castrarium stays signed in between searches.
- **Sites that use a browser check** (Cloudflare) need a helper called **Locksmith**. Start it with `docker compose --profile solver up -d` and make sure `CASTRARIUM_SOLVER_URL` is `http://solver:6970` (the example `.env` file already has that line); without the helper running or the setting, such a site shows a message saying so on Test and on search. Locksmith is large (the image is about 3.5 GB) and is not tested against a real protected site yet.
- **"(unverified)"** next to a definition's name means nobody has checked it against the live site. It may not work. The three built-in sites are checked.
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

## What is not there yet

- **No downloading.** You cannot send a result to a download client yet, and there is no link to a downloader.
- **No searching from a movie, series or album page**, and nothing searches by itself. Monitoring still does nothing.
- **Only Torznab and Newznab addresses**, as above.
- It has **not been tried against a real indexer** by the developers yet, only against a test stand-in.

Castrarium uses nothing from Jackett or Prowlarr's code or indexer lists; it only speaks the public Torznab and Newznab protocols.
