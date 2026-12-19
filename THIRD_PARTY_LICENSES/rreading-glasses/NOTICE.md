# rreading-glasses

- **Upstream:** https://github.com/blampe/rreading-glasses
- **License:** GPL-3.0 (confirmed via GitHub repository metadata 2026-12-19)
- **Copyright:** held collectively by the project's contributors
- **Local copy of license text:** this repo's own [`LICENSE`](../../LICENSE) (identical GPL-3.0
  text) satisfies the "give recipients a copy of this License" requirement
- **What it actually is:** a Go service implementing an API-compatible, coalescing read-through
  cache for Readarr's metadata client, backed by Goodreads or Hardcover. It is **not** a book
  library manager — it replaces only Readarr's (now defunct) metadata backend. Its `Getter`
  interface (`GetWork`/`GetAuthor`/`GetBook`) is the pattern to study for Castrarium's own books
  metadata source.
- **Why it's here instead of Readarr for the books phase:** Readarr itself is archived/
  unmaintained upstream (see `readarr/NOTICE.md`) with a broken metadata service; its own
  retirement notice points to this project (and forks built on it) as the way forward. Castrarium
  uses rreading-glasses' approach for *metadata only* — the actual book-search/automation engine
  still has to be designed fresh, informed by Readarr's historical feature set as a UX reference.

## Compatibility

Direct GPL-3.0 -> GPL-3.0, no compatibility concerns. Being Go (matching Castrarium's own stack)
makes this one of the more directly reusable sources for the books phase's metadata layer.

## What's been ported

Nothing yet. When code is ported or closely translated from this project:

1. Add a header comment in the affected file naming this project, the specific upstream file(s)
   it's based on, and this license.
2. Record the file(s) ported and the date in a table below.

| Date | Castrarium file(s) | Upstream source | Notes |
|---|---|---|---|
| — | — | — | — |
