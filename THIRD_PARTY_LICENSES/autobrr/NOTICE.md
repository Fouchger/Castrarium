# autobrr

- **Upstream:** https://github.com/autobrr/autobrr
- **Licence:** GPL-2.0-or-later
- **Copyright:** Copyright (c) 2021 - 2025, Ludvig Lundgren and the autobrr contributors (from the source file headers)
- **Verified:** 2026-12-31, by reading the `LICENSE` file of a local clone at `556ba71332af` (commit date 2026-12-29)
- **Status in Castrarium:** Planned, nothing copied

## Compatibility with Castrarium's GPL-3.0

The `LICENSE` file is the plain GPL-2.0 text, but the project states GPL-2.0-or-later in its README and in each source file's `SPDX-License-Identifier: GPL-2.0-or-later` header (for example `cmd/autobrr/main.go`). The "or later" grant therefore lets code be combined and distributed under GPL-3.0. Do not assume the same for another GPL-2.0 project: look for the grant in its README or source headers, as the licence text alone does not give it.

## What Castrarium takes from it

Nothing copied yet. This entry exists so the licence is checked before any code is ported. The IRC announce and filter engine is the behaviour reference.

## When code is ported

Follow the [rules in the ledger](../README.md#rules-for-a-port): name this project and the upstream file in the
ported file's header, add a dated row here with the upstream commit, and add the licence text to `../LICENSES/` if
it is not GPL-3.0.
