Read CONTRIBUTING.md first; it is how we work.

- Work in your own git worktree on your own branch cut from origin/dev. Related tasks may share one branch and PR (one theme); unrelated work gets its own. Never commit to dev or main.
- Every task has an issue (create one with the Task form if none exists; leave it unassigned until someone works it). The PR closes each issue it covers (`Closes #1, closes #2`), is assigned to Fouchger, targets dev, and names which developer you are. Ask which developer you are if not told.
- Do not change docs/ in a code PR. Hand documentation to the Docs & Wiki session after the code merges.
- Do not merge PRs or change repository settings; Fouchger does that.
- The host has no python or node. Use Docker for anything else.
- Put each issue you work on on the board "Castrarium" (project 16) in progress, and write your name in its "AI Developer" field and set Assignee (Fouchger), always both together. Leave both on the card through In Review and Done (they hold the last developer who worked it; change both if another developer takes it over). They are blank only while a card is Todo, Backlog, Blocked or On Hold: clear both when a card goes back to one of those. Commenting alone adds none. Move the card to In Review when the PR opens. If you cannot continue, set Status to Blocked (clearing both) and fill "Blocked by" with the issue or decision that blocks it. See CONTRIBUTING.md.
