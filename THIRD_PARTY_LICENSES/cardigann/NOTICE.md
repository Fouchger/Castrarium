# Cardigann

- **Upstream:** https://github.com/cardigann/cardigann (the original Cardigann, written in Go)
- **Licence:** MIT
- **Copyright:** Copyright (c) 2016 lxt, as in the `LICENSE` file
- **Verified:** 2027-01-01, by reading the `LICENSE` file of a local clone at `4ad57c5e08e9` (its head at that date)
- **Local copy of the licence text:** [`../LICENSES/MIT-cardigann.txt`](../LICENSES/MIT-cardigann.txt)
- **Status in Castrarium:** In use. The indexer definition format and parts of the engine follow this project. Route
  approved by Fouchger in chat on 2027-01-01.

## Compatibility with Castrarium's GPL-3.0

MIT is permissive and can be included in a GPL-3.0 work. The copyright and permission notice travel with "all copies or
substantial portions"; the text is kept in `../LICENSES/` and this page is the notice.

## What is taken

The package is `internal/cardigann`. Each file says in its header comment what it follows.

| Castrarium file | Taken from `indexer/` upstream | How |
|---|---|---|
| `definition.go` | `parser.go` | The block names and shape of a definition (site, settings, caps, login, ratio, search with rows and fields), the category list and the rule that a definition needs a title. Re-written on `yaml.v3`, with additions (several search paths, JSON, `categorymappings`, `download`, headers, request delay, `optional`/`default`) |
| `extract.go` | `selector.go` | Reading a value: selector, text, attribute, remove, case, filters. Re-written; adds JSON nodes |
| `filters.go` | `filters.go` | Filter names and meaning: `querystring`, `timeparse`/`dateparse`, `regexp`, `split`, `replace`, `trim`, `append`, `prepend`, and the time-ago reading. Re-written without the fuzzytime library; more filters added |
| `runner.go` | `runner.go`, `catmap.go` | The order of login (form, post, get, cookie), the login test, error blocks, and the category resolution. Re-written on `net/http`; the session re-login and the solver hook (one solve per request) are new |

The upstream's `definitions/` folder (58 definitions, 2016 to 2020) is **not** copied. Nothing here comes from Jackett or
from Prowlarr's definitions repository; see [../jackett/NOTICE.md](../jackett/NOTICE.md).

## Where the extra definition keys came from

`definition.go` accepts more keys than the MIT original has. Recorded plainly, 2027-01-01, for Fouchger to decide on:

- **In the MIT original** (`indexer/parser.go`): `site`, `name`, `description`, `language`, `links`, `settings` (name, type, label), `caps` (`categories`, `modes`), `login` (path, form, method, inputs, error, test), `ratio`, `search` (path, method, inputs, rows with after/remove/dateheaders, fields), selector keys (`selector`, `text`, `attribute`, `remove`, `filters`, `case`), `args` on filters.
- **Not in the MIT original:** `id`, `type`, `encoding`, `legacylinks`, `requestdelay`, `caps.categorymappings` (id, cat, desc, default), `caps.allowrawsearch`, `login.cookies`, `login.headers`, `login.selectors`, `search.paths` (with `categories`, `inheritinputs`, `followredirect`, `response`), `search.keywordsfilters`, `search.headers`, `search.response` (`type`, `noresultsmessage`), `rows.multiple`, `rows.count`, `download` (`selectors`, `method`), selector `optional` and `default`, a `$raw` search input, the `_optional` field-name suffix, and filters beyond the original's (`tolower`, `toupper`, `urldecode`, `urlencode`, `htmldecode`, `htmlencode`, `diacritics`, `validfilename`, `validate`, `re_replace`, `trimprefix`, `trimsuffix`), and the template variables `.Query.*`, `.Categories`, `.Keywords`.
- **Source of those names:** the author's general knowledge of the wider Cardigann-format ecosystem (the format Jackett and Prowlarr use). They were **not copied from a Jackett or Prowlarr file, and no such file was open while `definition.go` was written**, but the names are the ones that ecosystem uses, so they are **not an independent design**, and this entry does not claim they are. The meaning and the code behind each key are written here from scratch. Fouchger decides whether that is acceptable or whether the keys are to be renamed (a rename would make our definitions incompatible with the ecosystem's, which is what "replicate as close as possible" asks to avoid).

**Decision: keep the names.** By Fouchger, 2027-01-01 (relayed by the Project Manager). The names stay, for compatibility with the Jackett and Prowlarr format. The risk, accepted, is that some names originate in Jackett's GPL-2.0-only schema. The code and the meaning are ours; names only, no text or definitions copied. Definitions are written fresh from each tracker's own pages: key names only, never a definition file or text from Jackett.

## Shipped definitions

`internal/cardigann/definitions/` holds the definitions Castrarium ships. Each is written for Castrarium from the tracker's own pages or service and checked against the live site (the date is in the file header; `TestLiveBuiltin` repeats the check). None is taken from Jackett, Prowlarr or the upstream `definitions/` folder.

| Definition | Source of the facts | Checked |
|---|---|---|
| `thepiratebay` | The answers of apibay.org, the JSON service thepiratebay.org uses for search (a request is only answered when `q` comes before `cat`) | 2027-01-01 |
| `nyaa` | nyaa.si's own search page and its category list | 2027-01-01 |
| `internetarchive` | archive.org's advanced-search service and download addresses | 2027-01-01 |
| `animetosho` | animetosho.org's own search page | 2027-01-01 |
| `bangumi-moe` | bangumi.moe's own search service (`/api/v2/torrent/search`) | 2027-01-01 |
| `dmhy` | dmhy.org's own search page and category list | 2027-01-01 |
| `eztv` | eztvx.to's own torrent list service (`/api/get-torrents`; it has no text search) | 2027-01-01 |
| `filemood` | filemood.com's own search page | 2027-01-01 |
| `knaben` | knaben.org's own search page | 2027-01-01 |
| `limetorrents` | limetorrents.fun's own search page | 2027-01-01 |
| `linuxtracker` | linuxtracker.org's own torrent list | 2027-01-01 |
| `rutor` | rutor.info's own search page and category list | 2027-01-01 |
| `subsplease` | subsplease.org's own search service | 2027-01-01 |
| `torrentkitty` | torrentkitty.tv's own search page | 2027-01-01 |
| `torrentscsv` | torrents-csv's own search service | 2027-01-01 |
