# Prowlarr

- **Upstream:** https://github.com/Prowlarr/Prowlarr
- **License:** GPL-3.0 (verified 2026-12-25, `LICENSE` at repo root — byte-identical to
  Sonarr/Radarr/Lidarr/Readarr's standard FSF GPL-3.0 text, no filled-in copyright holder, no
  section 7 additional permissions/restrictions)
- **Copyright:** held collectively by the project's contributors
- **Local copy of license text:** this repo's own [`LICENSE`](../../LICENSE) (identical GPL-3.0
  text) satisfies the "give recipients a copy of this License" requirement
- **Note:** upstream also has a `CLA.md` — that governs *contributing to* Prowlarr itself, and
  has no bearing on porting their already-published GPL-3.0 code into Castrarium.

## Compatibility

Direct GPL-3.0 -> GPL-3.0, no compatibility concerns.

## Upstream reference

None yet — nothing has been ported. Castrarium's existing indexer feature
(`internal/indexers/torznab.go`, Settings > Indexers) is an original Torznab client built for
this project, not a port of Prowlarr's own source, even though it serves a similar purpose. On
the first real port, record the upstream commit and release here (see the ledger README).

## What's been ported

Nothing yet. When code is ported or closely translated from this project:

1. Add a header comment in the affected file naming this project, the specific upstream file(s)
   it's based on, and this license.
2. Record the file(s) ported and the date in a table below.

| Date | Castrarium file(s) | Upstream source | Notes |
|---|---|---|---|
| — | — | — | — |
