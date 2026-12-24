# Jackett

- **Upstream:** https://github.com/Jackett/Jackett
- **License:** GPL-2.0, *or (at your option) any later version* (verified 2026-12-24 directly
  against upstream's own `LICENSE` file — standard FSF GPLv2 text with the "or later" clause
  intact in its "How to Apply" section, same pattern as [autobrr](../autobrr/NOTICE.md))
- **Copyright:** held collectively by the project's contributors
- **Local copy of license text:** [`../LICENSES/GPL-2.0-jackett.txt`](../LICENSES/GPL-2.0-jackett.txt)
- **Why Jackett, not just Prowlarr:** Castrarium's Cardigann-compatible indexer engine (see
  [#186](https://github.com/Fouchger/Castrarium/issues/186)) targets the same per-site YAML
  definition format both projects use. Prowlarr's own `Indexers` definitions repo
  (github.com/Prowlarr/Indexers) ships with no LICENSE file at all, so Jackett — the original
  source those definitions are synced from, and explicitly GPL-2.0-or-later — is the actual
  licensed upstream any ported definition is audited and attributed against.

## Compatibility

Because Jackett's own license permits licensees to apply "any later version" of the GPL,
definitions and code ported from it may be combined into and distributed under Castrarium's
GPL-3.0. As with autobrr, don't assume this for a different GPL-2.0 project without checking the
same clause is present in its own license text.

## Upstream reference

None yet — nothing has been ported. On the first port, record the upstream commit and release
here (see the ledger README).

## What's been ported

When a definition or code is ported or closely translated from this project:

1. Add a header comment in the affected file naming this project, the specific upstream file(s)
   it's based on, and that it's licensed GPL-2.0-or-later, now distributed under GPL-3.0 per that
   clause.
2. Record the file(s) ported and the date in the table below.

| Date | Castrarium file(s) | Upstream source | Notes |
|---|---|---|---|
| 2026-12-24 | `internal/cardigann/catalog/1337x.yml` | `src/Jackett.Common/Definitions/1337x.yml` | Simplified for the v1 Cardigann engine's scope (no `.Config`/`.Query` template vars, no `keywordsfilters`, no `dateparse`/`fuzzytime`) -- a working single search path, not the full upstream feature set. See #193. |
