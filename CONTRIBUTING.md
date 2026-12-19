# Contributing to Castrarium

This repo is built by multiple developers, human and AI, working concurrently. This document is
the actual workflow everyone (and every agent) follows — see also `AGENTS.md` for licensing,
stack, and working agreements.

## Branches

- `main` only moves forward via releases. Nothing is committed to it directly.
- `dev` is the integration branch. All feature/fix work merges into `dev` through a pull request.
- Feature work happens in its own branch, checked out in its own git worktree, branched from
  `dev`. On a successful merge, both the worktree and the branch are deleted — this is the
  default, not something that only happens when asked.

## Pull requests

- Every PR is opened and merged under the `Fouchger` GitHub account, regardless of who (or what)
  authored the commits inside it.
- A PR can and typically will contain multiple commits, and commits may have multiple
  co-authors — including AI agents, credited with a `Co-Authored-By:` trailer. This is expected,
  not an exception.
- A PR targets `dev`, never `main` directly.

## Issues and the Project board

- Open a GitHub issue for the work before or as you start it.
- Keep the [Project board](https://github.com/users/Fouchger/projects/11) current — it's the
  actual project plan, not a secondary record of it.
- An issue is only closed once it's linked to the commit that closes it (e.g. `Closes #12` in
  the commit message). One commit may close multiple issues. Never close an issue with no linked
  commit.

### Status column

Every issue's `Status` field should reflect its actual state:

| Column | Meaning |
|---|---|
| **Backlog** | Not yet scoped. |
| **Ready** | Scoped and free to pick up. |
| **In Progress** | A worktree/branch exists for it; it's actively being worked. |
| **In Review** | A PR into `dev` is open for it. |
| **Done** | Merged; the issue is closed with a linked commit. |

Move an issue to **In Progress** when its worktree/branch is created, to **In Review** when its
PR opens, and to **Done** only once that PR is merged and the issue is closed.

## Wiki

Update the [wiki](https://github.com/Fouchger/Castrarium/wiki) when architecture, deployment, or
policy changes as part of a feature — not as a separate follow-up task.
