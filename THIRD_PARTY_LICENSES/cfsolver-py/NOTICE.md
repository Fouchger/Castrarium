# cfsolver-py runtime dependencies

This entry is a different category from the rest of this ledger (see the ledger
[`README`](../README.md)): it's not an upstream *project* Castrarium ports or translates code
from — it's the third-party packages `cfsolver-py` depends on at runtime and whose compiled
binaries/source get bundled into the `castrarium-cfsolver` image Castrarium builds and
redistributes via GHCR. Unlike qBittorrent/Gluetun (run as separate, unmodified official
containers — no redistribution of their code happens), these are installed *inside* an image
Castrarium itself ships, which is why they're tracked here even though no code is ported from
them.

| Dependency | License | Role | License text |
|---|---|---|---|
| [Camoucat](https://github.com/daijro/camoucat) (browser patches) | MPL-2.0 | Tier-3 Cloudflare-bypass browser (`app/browser.py`) | [`MPL-2.0-camoucat.txt`](../LICENSES/MPL-2.0-camoucat.txt) |
| [camoucore](https://github.com/CamouBrowser/camoucore) (Camoucat's launcher/driver) | MIT | Launches/drives Camoucat | [`MIT-camoucore.txt`](../LICENSES/MIT-camoucore.txt) |
| [curl_cffi](https://github.com/lexiforest/curl_cffi) | MIT | Tier-1 fast path: TLS/JA3/JA4+HTTP2 impersonation (`app/fastpath.py`) | [`MIT-curl_cffi.txt`](../LICENSES/MIT-curl_cffi.txt) |
| [Playwright](https://github.com/microsoft/playwright) (+ bundled Firefox) | Apache-2.0 | Tier-2 browser automation (`app/browser.py`, `app/stealth.py`) | [`Apache-2.0-playwright.txt`](../LICENSES/Apache-2.0-playwright.txt) |

## Compatibility

All four are permissive (MIT, Apache-2.0) or weak-copyleft-at-the-file-level (MPL-2.0) and fold
into Castrarium's GPL-3.0 without issue:

- **MIT / Apache-2.0** (curl_cffi, camoucore, Playwright): no restriction on combining with
  GPL-3.0 code; attribution via this notice + the bundled license text satisfies their terms.
- **MPL-2.0** (Camoucat): file-level copyleft — only applies to Camoucat's own source files, and
  explicitly permits combining with a GPL-licensed "Larger Work" (MPL-2.0 §3.3). Castrarium
  doesn't modify Camoucat's source; it consumes the published `camoucat` PyPI package as-is, so
  there's no modified-file source-disclosure obligation beyond what Camoucat's own public
  GitHub repo already provides at the exact version pinned in `cfsolver-py/requirements.txt`.

## What's actually shipped

Nothing here is ported or translated into Castrarium's own source — `cfsolver-py` only calls
these as libraries (`requirements.txt`). The only reason this entry exists is that the
`castrarium-cfsolver` Docker image bundles their compiled/installed form for redistribution,
which is a distribution-time obligation (give credit + license text), not a code-provenance one.
If `cfsolver-py` ever vendors or closely translates a specific function from one of these
(rather than just calling its public API), that gets its own dated row per the ledger's normal
port-tracking rule.

| Date | Dependency | Version pinned | Notes |
|---|---|---|---|
| 2026-12-25 | curl_cffi | `0.7.*` (`requirements.txt`) | Verified via `curl_cffi` 0.7.4 behavior testing in #242/#243 |
| 2026-12-25 | Playwright | `1.49.*` (`requirements.txt`) | Firefox channel only; verified real fingerprint in #242/#243 |
| 2026-12-25 | Camoucat / camoucore | latest (`camoucat fetch` at image build time, unpinned) | Confirmed free/open-source per camoubrowser.com; **consider pinning a version** instead of always fetching latest, for reproducible builds |
