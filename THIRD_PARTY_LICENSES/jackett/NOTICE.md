# Jackett

- **Upstream:** https://github.com/Jackett/Jackett
- **Licence:** GPL-2.0 (an "or later" grant was **not** found; see below)
- **Copyright:** Held by the project's contributors (the licence file carries only the standard FSF text)
- **Verified:** 2026-12-31, by reading the `LICENSE` file of a local clone at `8246eb78bfb5` (commit date 2026-12-30); searched the whole clone for an "or later" grant on 2027-01-01 and found none (see below)
- **Status in Castrarium:** Planned, nothing copied

## Compatibility with Castrarium's GPL-3.0

**Unresolved.** The `LICENSE` file is the plain GPL-2.0 text. The "any later version" wording in it is the generic *how to apply* template at the end of every GPL-2.0 file; it is not a grant by the project. Unlike autobrr, Jackett's README says nothing about the licence version and no source file or project file was found that says "or later". Until the project confirms a GPL-2.0-or-later grant, treat it as **GPL-2.0-only**, which cannot be combined into a GPL-3.0 work. **Do not port Jackett code or definitions until this is settled** (ask the project, or find a grant). The V1 ledger records Jackett as "or later"; that rests on the template text and should be rechecked.

## Search for an "or later" grant (2027-01-01, issue #107)

Searched the whole local clone at `8246eb78bfb5` (commit date 2026-12-30). **No grant was found**, so Jackett stays
**GPL-2.0-only** here until its maintainers say otherwise.

- `LICENSE` (340 lines) is the plain GPL-2.0 text. The only "or later" wording in the clone is the "How to Apply These
  Terms to Your New Programs" template at its end, which is the FSF's generic wording, not a statement by Jackett.
- `README.md` ends with a "License and Credits" section that only says "an open-source project maintained by the
  community". It names no licence or version. `CONTRIBUTING.md`, `SECURITY.md`, `docs/` and `.github/` name none either.
- The build files (`src/Directory.Build.props`, the `.csproj` files, `Installer.iss`) carry no licence field or
  licence expression. The one mention is the `LICENSE` file being copied into the server build.
- None of the 301 C# source files has a Jackett licence header. The only licence header is a Microsoft MIT one on a
  test helper (`src/Jackett.IntegrationTests/WebDriverFactory.cs`). The 582 indexer definitions
  (`src/Jackett.Common/Definitions/*.yml`) and the one JSON file beside them carry no licence line (one YAML file says
  "License`s" only as the name of a tracker category).
- So there is no per-file or per-project statement that turns GPL-2.0 into "GPL-2.0 or later". Without one, GPL-2.0-only
  code cannot be combined into Castrarium's GPL-3.0 work, and nothing may be ported or copied from Jackett, including
  its indexer definitions.

**To settle it** only Jackett's maintainers can help (or every copyright holder): ask whether Jackett is meant to be
"GPL-2.0-or-later", and ask that the answer be written into the README or the file headers. That question has not been
sent; the wording is prepared by the developer and is for Fouchger to send if wanted. Until then, do not port Jackett
code or definitions. Indexer definitions for a catalogue can come from a project whose licence is already settled.

## What Castrarium takes from it

Nothing copied yet. This entry exists so the licence is checked before any code is ported. Its Cardigann-format indexer definitions are the likely source for an indexer catalogue, which is why the question above matters.

## When code is ported

Follow the [rules in the ledger](../README.md#rules-for-a-port): name this project and the upstream file in the
ported file's header, add a dated row here with the upstream commit, and add the licence text to `../LICENSES/` if
it is not GPL-3.0.
