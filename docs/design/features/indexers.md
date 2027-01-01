# Feature: Indexers (Torznab and Newznab)

| | |
|---|---|
| Status | Implemented, slice 1 of [#90](https://github.com/Fouchger/Castrarium/issues/90) (Torznab, Newznab and definition-based indexers; no grabbing; three shipped definitions). Definition-based indexers are [#215](https://github.com/Fouchger/Castrarium/issues/215), on the engine of #205 (section 10) |
| Owner | Fouchger |
| Verified against | `e71c246` (`dev`), `internal/indexers/`, `internal/store/indexers.go`, `internal/server/indexers_api.go`, migration `0015_indexers.sql`, `web/static/js/indexers.js`, `web/static/js/app.js` |
| Issues | [#192](https://github.com/Fouchger/Castrarium/issues/192) (this slice), [#90](https://github.com/Fouchger/Castrarium/issues/90) (stays open) |
| Related | [HTTP API](../reference/api.md#indexers), [data model](../reference/data-model.md), [architecture overview](../architecture/overview.md), user wording in [Indexers](../../wiki/Indexers.md) |

## 1. Summary

An administrator adds **Torznab** (torrent) or **Newznab** (usenet) indexers on the **Indexers** page, tests them, and
searches all enabled indexers at once. Any Torznab or Newznab address works, including the ones Prowlarr and Jackett
show for each of their indexers, and usenet indexers' own. Castrarium talks to the indexer itself: the Torznab and Newznab client in
`internal/indexers` is written from the public Torznab and Newznab specifications and from what the endpoints
return. **Nothing from Jackett or Prowlarr code, or from their indexer definitions, is used** by the client. The separate scraping engine (section 10) has its own ledger entry.

## 2. Goals and non-goals

Goals of this slice: store indexers safely, check that an address and key work, search several at once and merge the
results, and keep a failing indexer from slowing every search.

**Not built yet** (slices of #90 that follow):

- **Only three definitions ship in the box** (section 10): The Pirate Bay, Nyaa and the Internet Archive, the first part of the catalogue ([#206](https://github.com/Fouchger/Castrarium/issues/206)). Other trackers need a definition file added to the config folder, or a Torznab or Newznab address. EZTV, 1337x and BitSearch are not included yet (the developer's reasons are in section 10).
- **No grab or download.** A result cannot be sent anywhere. The result's download address (it carries the API key) is kept on the server and never sent to the browser, for the step that will need it.
- **No downloader link**, no search from a movie, series or album page, no Wanted search, no automation, no search cache (Redis is available when it is wanted).

## 3. The client (`internal/indexers`)

- **Caps.** `t=caps` says what an indexer can do: its title, the modes it offers (`search`, `tv-search`, `movie-search`, `music-search`, `book-search`), the parameters each mode accepts (`supportedParams`) and its categories. It is asked for on **Test**, and once, lazily, the first time an untested indexer is searched; it is stored with the indexer.
- **Search.** Modes are `search`, `tv`, `movie`, `music` and `book`. Only ids the indexer says it accepts are sent (`tmdbid`, `imdbid`, `tvdbid`, `season`, `ep`, `year`, `artist`, `album`, categories). If none of the query's ids suits the indexer and there is no text, the indexer is **skipped** (marked as skipped in the answer, not counted as a failure).
- **Results** carry title, GUID, indexer, protocol, size, publish date, categories, seeders, peers, grabs, info hash, magnet address, info address and whether it is freeleech. Usenet results have no seeders.
- **Fan-out.** Each enabled indexer is asked at the same time, each with a 30 second limit. One indexer failing never fails the search: the answer lists every indexer with its count, time taken and any error.
- **Merge.** The same torrent from several indexers (same info hash) appears once: the copy with more seeders is kept, then the one from the indexer with the lower priority number. Results without an info hash are only merged when indexer and GUID are the same. The list is ordered by seeders, then newest first, and cut to 500.
- The requests carry `User-Agent: Castrarium/<version> (+https://github.com/Fouchger/Castrarium)`. The address must start with `http://` or `https://` and name a host; local-network addresses are allowed on purpose (that is where Prowlarr and Jackett usually run), and only an administrator can add one.

## 4. Health

After a failure an indexer is left alone for **1 minute, doubling each time up to 6 hours**; one success resets it. A search skips a **paused** indexer and says so ("Paused after failures until HH:MM. Use Test to try it again."); **Test** always tries, and a search limited to one indexer (`indexer=`) tries it even when paused. A request the client gave up on is not counted against the indexer. Changing the address, the key or the protocol forgets the remembered caps and health.

Status shown on the page: **Off** (disabled), **Paused**, **Failing** (failed lately, not yet paused or back), **Not tested**, **Working**.

## 5. Data

Migration `0017_indexer_definitions.sql` widens `protocol` to `torznab`, `newznab` or `cardigann` and adds `definition_id` and `settings_enc` (section 10). Migration `0015_indexers.sql`: table `indexers` (`name` unique ignoring case, `protocol` `torznab` or `newznab`, `base_url`, `api_key_enc`, `enabled`, `priority` 1 to 50 default 25, `caps` and `caps_at`, `failures`, `disabled_until`, `last_error`, `last_ok`, `created_at`). The API key is sealed with `internal/secrets` (the same box as the media-server tokens) and is never stored or sent in clear.

## 6. API

[`/api/v1/indexers`](../reference/api.md#indexers); every route needs `MANAGE_SETTINGS`. The list never contains the key (`hasApiKey` says whether one is stored), an update without `apiKey` keeps the stored key, and `""` removes it. Error messages never contain the address or the key.

Definition-based routes are in section 10: `GET /api/v1/indexers/definitions`, and `definitionId` and `settings` on add and update.

## 7. Page

`#/indexers` (administrators only; anyone else is sent to Discover). A table of name, type (Torrent, Usenet or Site), address, priority, what the indexer offers and status (with the last error as a tip), with **Test**, edit and **Delete** per row, **Test all**, and **Add indexer**. The Add or Edit dialog has name, type, address, API key (blank keeps the stored key; a tick removes it), priority and enabled, and **tests the indexer right after saving**. Below, a **Search** box lists the merged results (title, indexer, size, age, seeders, peers, a Freeleech badge) and, above them, which indexers answered and which failed and why. Choosing **Site definition** as the type swaps the address and key for a definition select, an optional site address and the settings the definition asks for (secret ones as password boxes that stay empty and keep the stored value; a line says when the list of definitions is empty and where to put files).

## 8. Security

- The API key is sealed at rest and never returned; the result download address is never returned.
- Only an administrator can add an address, and any http(s) address is accepted, so an administrator can make the server send requests to addresses on its own network. That is the same trust as the other settings, and the reason the page needs `MANAGE_SETTINGS`.
- Storing a key needs a secret key: without `CASTRARIUM_SECRET_KEY` or the generated key file, adding or changing a key answers 503 (`An API key cannot be stored: the app has no secret key (CASTRARIUM_SECRET_KEY).`). If the secret key changed, a test says the stored key cannot be read and asks for it again.

## 9. Tests

`internal/indexers` (caps, a wrong key, an HTML page instead of XML, an unreachable host, a 502, parameters that follow the caps, result parsing, merge and de-duplication, one indexer failing, time-out) and `internal/server/indexers_api_test.go` (permissions, add, edit and delete, the key sealed and never returned, validation, duplicate names, test and health, back-off, search with a lazy caps fetch, a paused indexer skipped, bad parameters), all against a stub Torznab server. The page was tried once in a browser against a stub. **Not tried against a real indexer**, because that needs a real address and key.

## 10. The Cardigann engine (#205) and definition-based indexers (#215)

`internal/cardigann` reads **Cardigann-format definitions** (YAML files that describe how to log in to a tracker's website, how to search it and how to turn the result page into releases) and runs them, for trackers that have no Torznab address. Since #224 the **Indexers page uses it** (below), with **three definitions built into the app** (below); any other tracker needs a definition file added. It is a piece of [#90](https://github.com/Fouchger/Castrarium/issues/90)'s definitions work; the rest of the catalogue is #206.

- **Definition.** `cardigann.Parse` reads the YAML and rejects a definition that cannot work: it needs an `id` (lower-case letters, digits and dashes), at least one http or https link, a search path, a `rows` selector, a `title` field, and one of `download`, `magnet`, `infohash` or `details`; an unknown category is refused. Blocks: `settings` (what the user provides: text, password, checkbox, select), `caps` (categories and `categorymappings`), `login`, `search` (`paths`, `inputs`, `rows`, `fields`), `download` and a `requestdelay` (seconds between requests).
- **Runner** steps: pick the base link (the user's `url` setting first, then each link in order, skipping ones that fail; a link that answers 5xx is kept only as a fallback, used when no other link answers, because some services have no front page at all) then sign in when the definition has a login (`form`, `post`, `get` or `cookie`), checking a login test and the error blocks then search each path (GET or POST; a path that lists categories only applies when the query's categories include one of them) then read the rows then read each field in order (a later field sees earlier ones as `.Result.name`) then a result. HTML and JSON responses are read (any other declared type is read as HTML). If a search finds the session gone, it signs in again once. A failing path does not fail the search while another path answered; at most 100 results are kept unless the query asks for fewer.
- **Selectors and filters.** Selector keys: `selector`, `text`, `attribute`, `remove`, `case`, `optional` and `default`. Filters include `regexp`, `re_replace`, `split`, `replace`, `trim`, `trimprefix`, `trimsuffix`, `append`, `prepend`, `tolower`, `toupper`, `urlencode`, `urldecode`, `htmlencode`, `htmldecode`, `diacritics`, `validfilename`, `validate`, `querystring`, and the date readers `dateparse` (also `timeparse`) and `timeago` (`fuzzytime`, `reltime`). Sizes such as "1.4 GB" become bytes.
- **Templates.** Values in a definition may hold Go template actions: `{{ .Config.name }}` (the user's settings over the setting defaults), `{{ .Keywords }}`, `{{ .Query.Season }}` (also `.Ep`, `.Year`, `.IMDBID`, `.IMDBIDShort`, `.TMDBID`, `.TVDBID`), `{{ .Categories }}` (the tracker's category codes for the query) and `{{ .Today.Year }}`.
- **Categories.** A tracker's categories are mapped to the standard Newznab list (`internal/indexers/categories.go`, now shared with the Torznab client).
- **Limits and safety.** Each request has a 30 second limit and a page is read up to 16 MiB; links must be http or https; `requestdelay` spaces requests out.
- **Cloudflare hook.** A `Solver` interface is the hook for the browser-check work in [#91](https://github.com/Fouchger/Castrarium/issues/91). The runner recognises a check (a `cf-mitigated` header, or a 403, 429 or 503 page with a known title such as "Just a moment"), hands that one request to the solver once, and keeps the cookies and user agent it returns. With no solver set it returns `ErrChallenge`. **The Go adapter exists** (`internal/solver`, [#213](https://github.com/Fouchger/Castrarium/issues/213)) and the sidecar it calls exists, see [Locksmith](locksmith.md), but **nothing sets the solver on an indexer's runner since #242**: with `CASTRARIUM_SOLVER_URL` set, a site behind such a check is passed through Locksmith; with it empty, Test and search show "the site asks for a browser check (Cloudflare). Set CASTRARIUM_SOLVER_URL to a Locksmith solver to pass it".
- **Licence.** Ported in part from the MIT-licensed original, [cardigann/cardigann](https://github.com/cardigann/cardigann): the block names and shape of a definition, the selector and filter meanings and the login order (see `THIRD_PARTY_LICENSES/cardigann/NOTICE.md`; its 58 definitions are **not** copied). The engine accepts more keys than the original (`categorymappings`, `search.paths`, `login.cookies`, JSON responses and others). Their names are the ones used by the wider Cardigann ecosystem, Jackett and Prowlarr's format, and **were written from memory, not copied from any Jackett or Prowlarr file**. The notice records that some of those names may originate in Jackett's schema, and that Fouchger decided on 2027-01-01 to keep them for compatibility. (Jackett's licence is GPL version 2 with no version stated; the ledger records that Castrarium relies on section 9 of it, and nothing from Jackett is ported.) Nothing from Jackett or Prowlarr's definitions is used.
- **Definitions on the page (#215, #224).** `indexers_defs.go` runs a definition as an indexer next to Torznab and Newznab, and `indexers.Source` has an optional `Search` function so the merging search treats both kinds alike.
  - **Where definitions come from.** The catalogue (`cardigann.Catalog`) reads every `.yml` and `.yaml` file in the **`definitions` folder of the config directory**, once **at start-up** (add a file, then restart). A file that cannot be read is listed as a problem and shown on the page. The catalogue is first filled from the definitions **built into the app** (`cardigann.Builtin`, embedded from `internal/cardigann/definitions/`), then from the folder; **a file in the folder replaces a built-in definition with the same id**.
  - **The three shipped definitions (#237, #239)** are all public sites, written for Castrarium from each site's own answers or pages (never from Jackett's or Prowlarr's files), each checked by the developer against the live site on 2027-01-01 (`TestLiveBuiltin`, off by default, repeats the check): **The Pirate Bay** (searched through `apibay.org`, the JSON service its own site uses, which only answers when `q` comes before `cat`), **Nyaa** (`nyaa.si`) and the **Internet Archive** (`archive.org`, its advanced-search service; it publishes no swarm counts, so its seeders show as 0). Fixture tests run each definition against a page shaped like the real one, and a test checks that every shipped definition parses and has its metadata. **Not included:** EZTV (its API has no text search and its site search answers 403 to plain requests), 1337x (403 from Cloudflare) and BitSearch (521); they wait for the solver or another route. Those reasons are the developer's, not checked by me. The ledger lists each definition and where its facts came from (`THIRD_PARTY_LICENSES/cardigann/NOTICE.md`).
  - **Unverified definitions (#258, #261).** A definition can say `unverified: true` (a private or Cloudflare-blocked site, or one ported without a live check); shipped, live-checked definitions leave the key out. `GET /indexers/definitions` returns `unverified`, and the Add or Edit dialog shows "(unverified)" after the name in the definition list and a plain sentence when one is chosen. It is **not shown in the indexer list yet**, only when choosing or editing a definition. This exists so that any definition derived from Jackett (not shipped yet) is labelled before it ships; the page was not clicked through (developer's note).
  - **Two engine changes that came with them.** A link whose front page answers 5xx is a fallback instead of refused (apibay has no front page), and a definition can send its query string **exactly as written** by giving a lone `$raw` input (the order of the parameters is kept); with other inputs, `$raw` is merged into them as before.
  - **Data.** Migration `0017`: protocol `cardigann`, `definition_id`, and `settings_enc` (the user's settings for the definition, such as username, password and cookie, as one JSON object sealed with `internal/secrets`, the same box as API keys). Saving settings needs the app's secret key (503 without it).
  - **Secrets never come back.** A setting is secret if its type is `password` or its name contains `cookie` or `apikey`. The list returns ordinary settings (for example the username) in `settings`, and for secrets only their names in `secretsSet`. An update that leaves a secret out keeps the stored value, as long as the definition is the same. The settings are not checked for missing values when saved: a test shows what is wrong.
  - **Session.** One running session per indexer is kept between searches (so the login is reused) and is rebuilt when the definition, the site address or the settings change, after a failed test or search, and after an update. A search that finds the login lost signs in again once (section 10, runner).
  - **Test.** The same Test button runs the definition end to end (address, login, a search) with a 60 second limit and shows the site's own message on a failed login. The caps are built from the definition's categories (tv, movie, music, book) and shown like a Torznab indexer's.
  - **Site address.** Optional. Empty means the first link in the definition that answers.
  - **Tests.** A server test with a fixture site: the list of definitions, an unknown definition refused, add with settings, the password in no response, test, search, an update that keeps the password, and a wrong password giving the site's message. The page was checked in the browser pane against a real server with a demo definition. Not tried against a real tracker.
- **Modules.** The engine adds `goquery` (BSD-3-Clause) and `yaml.v3` to the Go module list.
- **Tests** (`internal/cardigann`): local fixture sites for a form login with a hidden token, a wrong-password message, HTML search (size, seeders, dates, category map, a `case` rule for free-leech), JSON search, a challenge handed to a solver, rejected definitions, filters and sizes. Not tried against a real tracker.

## 11. Open questions

- The next slices of #90: more definitions (#206), the human-solve session for checks that cannot be passed ([#212](https://github.com/Fouchger/Castrarium/issues/212)), grabbing, the downloader link, and searching from the library pages.
