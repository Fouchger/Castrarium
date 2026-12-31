# Castrarium documentation

There is exactly **one copy** of every piece of documentation, and it lives in the `dev` branch. If two places
disagree, that is a bug in the docs: fix it at the owning document (see "Where does it live?").

| Audience | Source folder | Published as |
|---|---|---|
| Developers: how it is built and why | [`design/`](design/README.md) | GitHub wiki, **Developer** section (generated) |
| Users: how to install and use it | [`wiki/`](wiki/Home.md) | GitHub wiki, **User Manual** section (generated) |

The GitHub wiki is **generated and read-only**. Never edit it on github.com: the next publish overwrites the edit.
Change the file under `docs/` and merge it to `dev`.

## Where does it live?

Each fact has one home. Everything else links to it and does not restate it.

| Fact | Owner (the only place it is written down) |
|---|---|
| Why a decision was taken | `design/adr/` |
| System shape, components, boundaries | `design/architecture/` |
| How a feature works (flow, rules, security, tests) | `design/features/<feature>.md` |
| Data model, permission values, API surface, configuration | `design/reference/` |
| Analysis of upstream applications (Seerr and others) | `design/upstream/` |
| Terms | `design/architecture/glossary.md` |
| How a user does a task | `wiki/` |
| Settings and environment variables | `.env.example` is the code-side source; `wiki/Configuration.md` explains them to users; design pages link to it |
| Phase and task status | The project board ([project 16](https://github.com/users/Fouchger/projects/16)) and its milestones. Docs link to issues and do not keep their own status copy |

The wiki explains tasks and links to the design docs for detail. Design docs never contain user how-tos.

## Rules for writing

1. **Current truth only.** A design doc describes how the system works now, or is marked `Draft` / `Proposed`.
   History belongs in git. The reasoning behind a change belongs in an ADR. No "differs from this document" appendices.
2. **Every doc starts with a control block** (see `design/_template-feature.md`): Status, Owner, Verified against
   (a commit), Issues.
3. **Link, never copy.** Use a relative link such as `[permissions](../reference/permissions.md)`. The publisher turns
   it into a wiki link.
4. **Diagrams are Mermaid, inline**, so they diff as text and render on GitHub and in the wiki. No exported
   images, so there is no second copy to go stale. Types: `flowchart` for processes, `sequenceDiagram` for
   exchanges between components, `stateDiagram-v2` for lifecycles, `erDiagram` for data, `flowchart` with
   subgraphs for context and container views. Give each diagram a one-line caption.
5. **NZ English**, plain sentences, present tense. User pages are written for a non-technical reader: say what to
   click and what they will see, and avoid jargon (or link to the glossary).
6. **Names match the code.** Use the same identifiers, paths, flags and environment variables as the code.
7. A change in behaviour ships with its documentation change in the same PR.

## Publishing

On merge to `dev` the `docs` workflow builds the wiki from `docs/` with `tools/docsite`, checks that every internal
link and anchor resolves, and pushes the result to the wiki. Files starting with `_` (templates) are not published.
A second workflow, `wiki-drift`, runs whenever someone edits a wiki page on github.com. It compares the live wiki
with what `docs/` would publish and, if they differ, opens (or comments on) an issue labelled `wiki-drift` that
names the editor and the changed pages. It only reports: the next publish overwrites the edit. To restrict who can
edit at all, use the repository setting *Restrict editing to collaborators only* (Settings, Features, Wikis).

Run the same check locally:

```powershell
docker run --rm -v "${PWD}:/src" -w /src golang:1.26 go run ./tools/docsite -check
```
