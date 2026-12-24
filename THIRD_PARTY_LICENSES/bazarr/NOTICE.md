# Bazarr

- **Upstream:** https://github.com/morpheus65535/bazarr
- **License:** GPL-3.0 (verified 2026-12-25, `LICENSE` at repo root — standard FSF text, no
  filled-in copyright holder, no section 7 additional permissions/restrictions)
- **Copyright:** held collectively by the project's contributors
- **Local copy of license text:** this repo's own [`LICENSE`](../../LICENSE) (identical GPL-3.0
  text) satisfies the "give recipients a copy of this License" requirement
- **Note:** Bazarr vendors a number of third-party Python libraries directly in its `libs/`
  directory (e.g. subliminal and friends), each under its own license. If code is ever ported
  from inside `libs/` rather than Bazarr's own application code, that specific library's license
  must be checked and recorded separately here — don't assume it's GPL-3.0 just because Bazarr is.

## Compatibility

Direct GPL-3.0 -> GPL-3.0, no compatibility concerns, for Bazarr's own application code.

## Upstream reference

None yet — nothing has been ported, and this project has no integration in Castrarium today. On
the first port, record the upstream commit and release here (see the ledger README).

## What's been ported

Nothing yet. When code is ported or closely translated from this project:

1. Confirm whether the source is Bazarr's own code or a vendored library under `libs/` — if the
   latter, check that library's license before porting.
2. Add a header comment in the affected file naming this project, the specific upstream file(s)
   it's based on, and this license.
3. Record the file(s) ported and the date in a table below.

| Date | Castrarium file(s) | Upstream source | Notes |
|---|---|---|---|
| — | — | — | — |
