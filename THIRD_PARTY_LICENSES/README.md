# Third-party provenance ledger

Each subdirectory here corresponds to one upstream project Castrarium ports or translates code
from. A `NOTICE.md` in that subdirectory records the project's license as actually verified, why
it's compatible with Castrarium's own GPL-3.0 (see [`LICENSE`](../LICENSE)), the upstream
reference the port is audited against, and a table of what's been ported from it. `LICENSES/`
holds the full text of any license that isn't GPL-3.0.

This mirrors the same provenance-ledger structure built in
[Castrarium_V2](https://github.com/Fouchger/Castrarium_V2/tree/dev/THIRD_PARTY_LICENSES), a
parallel rewrite effort, scoped down to what this repo actually uses.

## What's covered

| Project | License | Notes |
|---|---|---|
| [Seerr](seerr/NOTICE.md) | MIT | This codebase's primary upstream reference — see its NOTICE for scope. |

**qBittorrent** and **Gluetun** are explicitly *not* ported from: Castrarium only runs their
official Docker images (`docker-compose.yml`) and talks to their already-published HTTP APIs
(`internal/downloaders`), never copies their source. No provenance entry is needed for either.

## Rules for a port

1. A file that is a close translation or port of a specific upstream file should say so in its
   own header/doc comment, naming the upstream project and (where practical) the specific
   upstream file it's based on — the convention this codebase already uses throughout
   (`// X mirrors upstream's Y`), not a new one introduced by this ledger.
2. A specific, well-defined, individually-tracked port (lifting one function, one API shape, one
   component wholesale on a given date) gets a dated row in the relevant project's `NOTICE.md`.
3. Castrarium's own standing rule is to replicate Seerr's look and feel 100% (see
   [`CLAUDE.md`](../CLAUDE.md)) — this makes the Seerr translation continuous and codebase-wide
   rather than a one-time batch, so its own `NOTICE.md` documents representative examples rather
   than attempting to enumerate every file that has ever mirrored an upstream shape; the
   per-file comment convention above is the actual, current source of truth for any one file.
4. Copyleft obligations are inherited: the combined work stays GPL-3.0. A permissively-licensed
   (MIT) upstream project folds in without issue; don't relicense GPL-licensed upstream code
   into something more permissive.
