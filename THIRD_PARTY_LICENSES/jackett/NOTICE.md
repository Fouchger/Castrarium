# Jackett

- **Upstream:** https://github.com/Jackett/Jackett
- **Licence:** GPL-2.0 (an "or later" grant was **not** found; see below)
- **Copyright:** Held by the project's contributors (the licence file carries only the standard FSF text)
- **Verified:** 2026-12-31, by reading the `LICENSE` file of a local clone at `8246eb78bfb5` (commit date 2026-12-30)
- **Status in Castrarium:** Planned, nothing copied

## Compatibility with Castrarium's GPL-3.0

**Unresolved.** The `LICENSE` file is the plain GPL-2.0 text. The "any later version" wording in it is the generic *how to apply* template at the end of every GPL-2.0 file; it is not a grant by the project. Unlike autobrr, Jackett's README says nothing about the licence version and no source file or project file was found that says "or later". Until the project confirms a GPL-2.0-or-later grant, treat it as **GPL-2.0-only**, which cannot be combined into a GPL-3.0 work. **Do not port Jackett code or definitions until this is settled** (ask the project, or find a grant). The V1 ledger records Jackett as "or later"; that rests on the template text and should be rechecked.

## What Castrarium takes from it

Nothing copied yet. This entry exists so the licence is checked before any code is ported. Its Cardigann-format indexer definitions are the likely source for an indexer catalogue, which is why the question above matters.

## When code is ported

Follow the [rules in the ledger](../README.md#rules-for-a-port): name this project and the upstream file in the
ported file's header, add a dated row here with the upstream commit, and add the licence text to `../LICENSES/` if
it is not GPL-3.0.
