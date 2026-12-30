# ADR 0002: one source for documentation, generated wiki

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-31 |
| Issues | [#2](https://github.com/Fouchger/Castrarium/issues/2) |

## Context

Documentation existed only as design files, with status and "differs from the design" notes mixed into them. A GitHub
wiki is a separate git repository, so edits there skip pull-request review and can contradict the repository.

## Decision

- All documentation lives in `docs/` on `dev`: `docs/design/` for developers, `docs/wiki/` for users.
- The GitHub wiki is generated from `docs/` by `tools/docsite` when a pull request merges to `dev`, and is never
  edited by hand. It has two sections: User Manual and Developer.
- Each fact has one owning document. Other documents link to it.
- Diagrams are Mermaid, inline in the markdown.

## Consequences

- Docs change through pull requests, with review, like code.
- The wiki only ever shows what has landed in `dev`.
- Broken internal links fail the publish, so contradictions between pages surface as errors where they are
  mechanical (links, anchors) and through review where they are not.
- The wiki must be initialised once by creating its first page on github.com, because GitHub creates the wiki
  repository only then.

## Alternatives considered

Editing the GitHub wiki directly: rejected, no review and a second copy. Exporting diagrams as images: rejected,
creates a second copy of each diagram.
