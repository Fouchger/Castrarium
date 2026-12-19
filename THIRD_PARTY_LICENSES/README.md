# Third-party provenance ledger

Each subdirectory here corresponds to one upstream project Castrarium ports or translates code
from, per the policy in [`AGENTS.md`](../AGENTS.md). A `NOTICE.md` in that subdirectory records
the project's license as actually verified, why it's compatible with Castrarium's GPL-3.0, and a
table of what's been ported from it and when. `LICENSES/` holds the full text of any license
that isn't GPL-3.0 (this repo's own [`LICENSE`](../LICENSE) already covers that case).

No code has been ported yet (every NOTICE's table is empty) — this ledger exists ahead of time so
the attribution habit and the compliance record are in place before the first port, not bolted on
after.

| Project | License | Notes |
|---|---|---|
| [Seerr](seerr/NOTICE.md) | MIT | Permissive, folds into GPL-3.0 |
| [Sonarr](sonarr/NOTICE.md) | GPL-3.0 | Verified |
| [Radarr](radarr/NOTICE.md) | GPL-3.0 | Verified |
| [Prowlarr](prowlarr/NOTICE.md) | GPL-3.0 | Verified |
| [Lidarr](lidarr/NOTICE.md) | GPL-3.0 | Verified |
| [Readarr](readarr/NOTICE.md) | GPL-3.0 | Verified; **officially retired upstream** — UX/feature reference only, see rreading-glasses for metadata |
| [Bazarr](bazarr/NOTICE.md) | GPL-3.0 | Verified; vendored libs under `libs/` need separate checks |
| [autobrr](autobrr/NOTICE.md) | GPL-2.0-or-later | Verified; upgrades into GPL-3.0 via its own "or later" clause |
| [Byparr](byparr/NOTICE.md) | GPL-3.0 | Verified |
| [rreading-glasses](rreading-glasses/NOTICE.md) | GPL-3.0 | Verified; Castrarium's actual books-metadata reference (Readarr's own metadata service is dead) |
