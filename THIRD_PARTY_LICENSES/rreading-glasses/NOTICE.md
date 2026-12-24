# rreading-glasses

- **Upstream:** https://github.com/blampe/rreading-glasses
- **License:** GPL-3.0 (confirmed via GitHub repository metadata, 2026-12-25)
- **Copyright:** held collectively by the project's contributors
- **Local copy of license text:** this repo's own [`LICENSE`](../../LICENSE) (identical GPL-3.0
  text) satisfies the "give recipients a copy of this License" requirement
- **What it actually is:** a Go service implementing an API-compatible, coalescing read-through
  cache for Readarr's metadata client, backed by Goodreads or Hardcover. It is **not** a book
  library manager — it replaces only Readarr's (now defunct) metadata backend.
- **Why it's listed here instead of Readarr for any future books feature:** Readarr itself is
  archived upstream (see `readarr/NOTICE.md`) with a broken metadata service; this project is
  what a books feature would realistically draw metadata-layer design from, since Readarr's own
  isn't usable. There is no books feature in Castrarium today.

## Compatibility

Direct GPL-3.0 -> GPL-3.0, no compatibility concerns. Being Go (matching Castrarium's own stack)
would make this one of the more directly reusable sources if a books feature is ever built.

## Upstream reference

None yet — nothing has been ported, and this project has no integration in Castrarium today. On
the first port, record the upstream commit and release here (see the ledger README).

## What's been ported

Nothing yet. When code is ported or closely translated from this project:

1. Add a header comment in the affected file naming this project, the specific upstream file(s)
   it's based on, and this license.
2. Record the file(s) ported and the date in a table below.

| Date | Castrarium file(s) | Upstream source | Notes |
|---|---|---|---|
| — | — | — | — |
