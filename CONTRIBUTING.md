# Contributing to Castrarium

## Branches

- **`dev`** is the default branch and where all work comes together. Nobody commits to it directly.
- **`main`** holds only the published release package (compose file, install script, README). It is never merged into by hand.
- Every change lives on a branch cut from `dev`, named `type/topic`: `feat/`, `fix/`, `docs/`, `chore/`, `revert/`.
- One worktree per branch. A developer may group several related tasks on one branch (one theme, for example `fix/series-gaps`), which means fewer PRs, test runs and image builds. Keep unrelated work on separate branches. Remove the worktree and branch after the merge. Create with `git worktree add ../Castrarium_topic -b fix/topic origin/dev`.

## Flow

1. **Issue.** Every piece of work has an issue, made with the Task form (blank issues are off).
2. **Branch and PR into `dev`.** The description closes every issue it covers (`Closes #1, closes #2`), the PR is assigned to Fouchger and names the developer or session that made it. The `test`, `enforce-branch-policy` and `require-linked-issue` checks must pass.
3. **Merge.** The administrator merges. The merge builds the images once (`dev-merge`).
4. **Release.** If `go.mod` changed, first run `scripts/licence-report.sh` (Docker) and merge the regenerated `THIRD_PARTY_LICENSES/go-modules.md` into `dev`: `propose` fails when that file, or the image list in `container-images.md`, is out of date. Run the `release` workflow by hand with `step=propose` and a version. It opens a `release/vX.Y.Z` branch and a PR into `main` (the repository setting that lets Actions create PRs is off, so it prints a link and you open the PR from it). The administrator merges that PR, which is the approval; the release is then published automatically within about 10 minutes (the same workflow, on a schedule; `step=publish` is the manual fallback). Images are re-tagged, never rebuilt.

## Board

Work is tracked on the project board "Castrarium" (https://github.com/users/Fouchger/projects/16). Every issue is on it.

- **Status:** Todo, In Progress (a branch exists), In Review (PR open), Blocked, On Hold, Done (merged). Move your own card, except On Hold, which only Fouchger sets.
- **Blocked:** set Status to Blocked and write the blocker in the "Blocked by" field: an issue or PR number (for example `#67`) or "Decision needed from Fouchger". A blocked card carries no AI Developer name and no Assignee: clear both when you move a card to Blocked. When the blocker clears, move it back to Todo or In Progress and set both again.
- **On Hold:** Fouchger has paused the card by decision. Do not start it. An On Hold card carries no AI Developer name and no Assignee. Blocked is different: it waits on another issue or PR, or on a decision.
- **AI Developer:** type your name on each card you work on (Developer 1, Developer 2, Docs & Wiki, or a human's name). It stays on the card through In Review and Done, so a finished card records who did the work.
- **Names stay with the card, and are set together.** AI Developer and Assignee are always set, changed and cleared together: never one without the other. Since Fouchger is the only GitHub user, Assignee is Fouchger; AI Developer says which developer. Set both when you start a card (In Progress) and leave them on through In Review and Done: they hold the last developer who worked the card, so closed cards keep a record of who did the work. When another developer takes a card over, change both to that developer. They are blank only while a card is Backlog, Todo, Blocked or On Hold (not started or paused); clear both when a card goes back to one of those. If you only comment on an issue, add no name. A PR is assigned to Fouchger and names the developer.
- **Area and Priority** come from the Task form. Fix them on the card if they are wrong.

## Rules

- Code PRs do not change `docs/`. Documentation is its own PR into `dev`, written from the merged code (Docs & Wiki).
- Do not edit a migration that has been merged; add a new one.
- Several developers may work at once, human or AI. Do not touch another developer's branch or worktree. If two tasks need the same files, one waits.
- Each developer commits under their own name where they can, and always names themselves in the PR.
- Third-party code follows the ledger in `THIRD_PARTY_LICENSES/`.

## Reviews

Fouchger is the only administrator. `dev` and `main` require one approval and a code-owner review (`.github/CODEOWNERS`), and the administrator may bypass both, so Fouchger can still merge their own PRs. A second GitHub user needs Write access and a CODEOWNERS entry for what they own; their PRs then need Fouchger's approval, and the `test`, `enforce-branch-policy` and `require-linked-issue` checks. They work as everyone else does, on a branch of this repository.
