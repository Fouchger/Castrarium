Read CONTRIBUTING.md first; it is how we work.

- Work in your own git worktree on your own branch cut from origin/dev. Related tasks may share one branch and PR (one theme); unrelated work gets its own. Never commit to dev or main.
- Every task has an issue (create one with the Task form if none exists; leave it unassigned until someone works it). The PR closes each issue it covers (`Closes #1, closes #2`), is assigned to Fouchger, targets dev, and names which developer you are. Ask which developer you are if not told.
- Do not change docs/ in a code PR. Hand documentation to the Docs & Wiki session after the code merges.
- Do not merge PRs or change repository settings; Fouchger does that.
- The host has no python or node. Use Docker for anything else.
- Put each issue you work on on the board "Castrarium" (project 16) in progress, and write your name in its "AI Developer" field and set Assignee (Fouchger), always both together and only while you are actively working it. Todo, Backlog and Blocked cards carry no name, and commenting alone adds none. Move the card to In Review when the PR opens; remove your name if you stop. If you cannot continue, set Status to Blocked and fill "Blocked by" with the issue or decision that blocks it. See CONTRIBUTING.md.
