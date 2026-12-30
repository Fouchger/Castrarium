# Bazarr

- **Upstream:** https://github.com/morpheus65535/bazarr
- **Licence:** GPL-3.0
- **Copyright:** Held by the project's contributors (the licence file carries only the standard FSF text)
- **Verified:** 2026-12-31, by reading the `LICENSE` file of a local clone at `5406d98d5efa` (commit date 2026-12-13)
- **Status in Castrarium:** Planned, nothing copied

## Compatibility with Castrarium's GPL-3.0

GPL-3.0 is the same licence as Castrarium's own ([`LICENSE`](../../LICENSE)), so code can be combined and distributed under it. Copyleft is inherited: the combined work stays GPL-3.0. Bazarr vendors third-party libraries under `libs/`; each has its own licence and needs a separate check before anything from there is used.

## What Castrarium takes from it

Nothing copied yet. This entry exists so the licence is checked before any code is ported. Subtitle management is the reference.

## When code is ported

Follow the [rules in the ledger](../README.md#rules-for-a-port): name this project and the upstream file in the
ported file's header, add a dated row here with the upstream commit, and add the licence text to `../LICENSES/` if
it is not GPL-3.0.
