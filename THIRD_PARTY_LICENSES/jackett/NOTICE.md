# Jackett

- **Upstream:** https://github.com/Jackett/Jackett
- **Licence:** GPL-2.0, **no version stated**; Castrarium relies on section 9 of the GPL version 2 and chooses version 3 (decision below)
- **Copyright:** Held by the project's contributors (the licence file carries only the standard FSF text)
- **Verified:** 2026-12-31, by reading the `LICENSE` file of a local clone at `8246eb78bfb5` (commit date 2026-12-30); searched the whole clone for any statement of a version on 2027-01-01 and found none (see below)
- **Status in Castrarium:** Definitions ported from 2027-01-01 (table below), Jackett's own files only; all marked `unverified: true`

## Compatibility with Castrarium's GPL-3.0

**Decision by Fouchger, 2027-01-01** (told to the Project Manager in chat; recorded on #206): Castrarium relies on section 9 of the GPL version 2 for Jackett.

- **Basis:** Jackett's `LICENSE` is the standard GPL version 2 text. Neither its source files, its definition files nor its README state "version 2 only" or "or later". Section 9 says that when the Program does not specify a version number, the recipient may choose any version ever published. Fouchger chooses version 3, so Jackett's own files may be ported into Castrarium (GPL-3.0). This replaces the earlier note in this ledger (#107) that Jackett is "GPL-2.0-only". The V1 ledger (Castrarium_V1, `THIRD_PARTY_LICENSES/jackett/NOTICE.md`) read the same file as "or later"; that reading is weaker than section 9, so section 9 is the stated basis.
- **Scope:** Jackett's own files only (its indexer definitions and what they describe). **Not** the Prowlarr/Indexers repository (it has no licence file of its own), and **not** anything from Prowlarr's Cardigann-derived code.
- **Rules:** the [ledger rules for a port](../README.md#rules-for-a-port) apply to every ported file: a header naming the upstream file, the upstream commit and the GPL version relied on, and a dated row in the table below.
- **Risk accepted:** section 9 has not been tested in court and a contributor could dispute it. The risk is reduced by asking Jackett's maintainers to confirm "or later". Nobody has contacted them, and nobody will without Fouchger's OK.
- **Removal rule:** if a maintainer or contributor objects, the affected files are removed and replaced by definitions written fresh from the tracker's own pages.
- **Not legal advice:** this is the project owner's recorded position, not a legal opinion.

## Search for a stated version (2027-01-01, issue #107): the finding behind the decision above

Searched the whole local clone at `8246eb78bfb5` (commit date 2026-12-30). **No statement of a version was found**; #107 treated Jackett as
**GPL-2.0-only** until the decision above replaced that on the same day.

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

## Ports (dated)

Each ported file's header names the upstream file and the commit. All were fetched on 2027-01-01 from the public repository at commit `615c744175e0b17acdf06f94ddd75e4e03b63fe4` (commit date 2027-01-01) and are unchanged except for a header and the line `unverified: true`. Read only; nothing from Jackett was run.

| Date | Files | Upstream path | Notes |
|---|---|---|---|
| 2027-01-01 | 576 definition files, `internal/cardigann/definitions/*.yml` (0-9 and A-Z by first letter) | `src/Jackett.Common/Definitions/` | Not ported: `tormac` (a YAML escape this parser rejects), and the nine ids that already have a definition written fresh for Castrarium (`bangumi-moe`, `dmhy`, `filemood`, `internetarchive`, `limetorrents`, `linuxtracker`, `rutor`, `thepiratebay`, `torrentkitty`); those stay as they are. |

Verification, 2027-01-01 (#273): 12 of the public definitions passed a slow live search (one request at a time, a pause between sites, no retry after a 403, 429 or browser check) and lost `unverified`; their headers say so.

Second check, 2027-01-01 (#287), after the engine fixes in #284: 11 more passed and lost `unverified` (0magnet, 52bt, anirena, ehentai, mactorrentsdownload, magnetcat, sukebeinyaasi, torrentsome, torrenttip, u3c3, vsthouse). 23 public definitions in total are now verified.

Third check, 2027-01-02 (#206 batch 1), after the search text was URL-encoded in paths: pctorrent passed (search "one piece") and lost `unverified`. mikan and sosulki answer but find nothing; they stay unverified.

Fourth check, 2027-01-02 (#206 batch 2), after the engine fixes for XML feeds, page character sets, templated selectors and date formats: anibt, bigfangroup, megapeer, nekobt, newstudio, nipponsei, noname-club and showrss passed and lost `unverified`. Each had one extra page fetch, kept and read offline, with Fouchger's OK. torrentgalaxyclone answers a cookie page that needs JavaScript (a bot check), so it stays unverified; rutracker-ru no longer answers.

## What Castrarium takes from it

Nothing copied yet. This entry exists so the licence is checked before any code is ported. Its Cardigann-format indexer definitions are the likely source for an indexer catalogue, which is why the question above matters.

## When code is ported

Follow the [rules in the ledger](../README.md#rules-for-a-port): name this project and the upstream file in the
ported file's header, add a dated row here with the upstream commit, and add the licence text to `../LICENSES/` if
it is not GPL-3.0.
