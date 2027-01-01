# camoucore

- **Upstream:** https://github.com/CamouBrowser/camoucore
- **Licence:** MIT
- **Copyright:** Copyright (c) 2026 JWriter20 and the CamouCore contributors; Copyright (c) 2024-2026 daijro and the Camoufox contributors
- **Verified:** 2026-12-31, by reading the `LICENSE` file of a local clone at `0912d72807fa` (commit date 2026-12-30)
- **Status in Castrarium:** In use, unmodified: installed into the solver image (see [locksmith](../locksmith/NOTICE.md)). Nothing copied into Castrarium source

## Compatibility with Castrarium's GPL-3.0

MIT is permissive and can be included in a GPL-3.0 work. Keep both copyright lines and the permission notice. Its release tag at the checked commit is v0.11.1.

## What Castrarium takes from it

Nothing copied yet. This entry exists so the licence is checked before any code is ported. The browser core of the anti-bot sidecar; the sidecar's Dockerfile comment says it will wrap camoucore.

## When code is ported

Follow the [rules in the ledger](../README.md#rules-for-a-port): name this project and the upstream file in the
ported file's header, add a dated row here with the upstream commit, and add the licence text to `../LICENSES/` if
it is not GPL-3.0.
