# Design documentation (developers)

How Castrarium is built, and why. Start with the [architecture overview](architecture/overview.md) and the
[glossary](architecture/glossary.md). Conventions and the "where does it live" table are in the
[documentation guide](../README.md).

## Index

| Document | Kind | Status |
|---|---|---|
| [Architecture overview](architecture/overview.md) | Architecture | Accepted |
| [Glossary](architecture/glossary.md) | Architecture | Accepted |
| [First run, sign-in, sessions and users](features/auth-and-first-run.md) | Feature | Draft (phase 1 built and verified; phases 2 and 3 are notes for code not yet on `dev`) |
| [Reference: permissions](reference/permissions.md) | Reference | Implemented |
| [Reference: configuration](reference/configuration.md) | Reference | Implemented |
| [Reference: data model](reference/data-model.md) | Reference | Implemented |
| [Reference: HTTP API](reference/api.md) | Reference | Implemented |
| [Upstream analysis: Seerr users area](upstream/seerr-users-area.md) | Upstream | Accepted |
| [ADR 0001: the media server holds the identities](adr/0001-media-server-holds-identities.md) | Decision | Accepted |
| [ADR 0002: one source for documentation, generated wiki](adr/0002-single-source-documentation.md) | Decision | Accepted |

Still to do (tracked on the project board): fold the phase 2 and 3 build notes into the feature design when that code
lands on `dev`, and add the media-server routes, tables and settings to the reference pages as they are built.

## Status values

`Draft` (under review, may change) → `Accepted` (agreed, being or ready to be built) → `Implemented` (built and
verified against the commit named in the control block) → `Superseded` (replaced; link to the successor).

## Adding a document

Copy [`_template-feature.md`](_template-feature.md) into `features/`, fill the control block, add a row to the
index above. For a decision, copy [`adr/_template.md`](adr/_template.md) and take the next number.
