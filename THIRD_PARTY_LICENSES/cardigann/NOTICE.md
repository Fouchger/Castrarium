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
| `runner.go` | `runner.go`, `catmap.go` | The order of login (form, post, get, cookie), the login test, error blocks, and the category resolution. Re-written on `net/http`; the solver hook and the session re-login are new |

The upstream's `definitions/` folder (58 definitions, 2016 to 2020) is **not** copied. Nothing here comes from Jackett or
from Prowlarr's definitions repository; see [../jackett/NOTICE.md](../jackett/NOTICE.md).
